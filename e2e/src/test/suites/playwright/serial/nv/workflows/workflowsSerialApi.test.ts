/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import {
    flowRootState,
    logger,
    nodePoolUtils,
    nodeUtils,
    objectGenerator,
    orgUnitUtils,
    tags,
    waitUtils,
    workflowUtils,
    workloadsUtilsV2
} from '../../../../../../modules/helpers';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import { kubeCli } from '../../../../../../modules/cli';
import { Project } from '../../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import {
    Preemptibility,
    Workflow,
    WorkflowProgressEntry,
    WorkflowProgressEntryStatus,
    WorkflowProgressEntryType
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(`Native Workflow Serial API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`, function () {
        const PHASE_TIMEOUT_SEC = 120;
        const KAI_EVICTION_ARG = 'update-pod-eviction-condition';
        let defaultNodePoolId: string;
        let defaultNodePoolName: string;
        let createdWorkflowIds: string[] = [];
        let createdProjectIds: string[] = [];
        let createdNodePools: Array<{ id: number; name: string; nodeName: string; labelKey: string }> = [];
        let kaiFlagModified = false;
        let prevEvictionArg: string | undefined;

        test.beforeAll(async () => {
            test.skip(
                !(await workflowUtils.hasArgoWorkflowCrd()),
                'Requires the Argo Workflow CRD serving v1alpha1'
            );

            const defaultNp = await nodePoolUtils.getDefaultNodePoolFromBackend();
            defaultNodePoolId = String(defaultNp.id);
            defaultNodePoolName = defaultNp.name;
        });

        test.beforeEach(() => {
            createdWorkflowIds = [];
            createdProjectIds = [];
            createdNodePools = [];
        });

        test.afterEach(async () => {
            const wfResults = await Promise.allSettled(
                createdWorkflowIds.map((id) => workflowUtils.deleteWorkflow(id))
            );

            wfResults.forEach((res, idx) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed cleanup for workflow ${createdWorkflowIds[idx]}: ${res.reason}`);
                }
            });

            const npResults = await Promise.allSettled([
                ...createdProjectIds.map((id) => orgUnitUtils.deleteProject(id)),
                ...createdNodePools.map((np) =>
                    nodePoolUtils.deleteNodePoolByIdWithWait(String(np.id), np.name)
                )
            ]);

            npResults.forEach((res) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed project/nodePool cleanup: ${res.reason}`);
                }
            });

            const unlabelResults = await Promise.allSettled(
                createdNodePools.map((np) => nodeUtils.unlabelNodes(np.nodeName, [np.labelKey]))
            );

            unlabelResults.forEach((res) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed node unlabel cleanup: ${res.reason}`);
                }
            });

            createdWorkflowIds = [];
            createdProjectIds = [];
            createdNodePools = [];

            if (kaiFlagModified) {
                await kubeCli
                    .setSchedulingShardArg(KAI_EVICTION_ARG, prevEvictionArg ?? null)
                    .catch((e) => logger.warn('Failed to restore KAI update-pod-eviction-condition flag', e));
                kaiFlagModified = false;
                prevEvictionArg = undefined;
            }
        });

        test('Select different node pools for different groups (T6741018)', async () => {
            const labelKey = objectGenerator.generateNameByPrefix('wf-np-key');
            const labelValue = 'pool-b';
            let poolBName = '';
            let poolBNode = '';
            let npProject: Project;
            let wf: Workflow;

            await test.step('Create second node pool and project with access to both pools', async () => {
                const np = await nodePoolUtils.createNodePoolAndLabelNodeToAssignToNodePool(
                    labelKey,
                    labelValue
                );
                poolBName = np.nodePoolName;
                poolBNode = np.nodeName;
                createdNodePools.push({
                    id: np.nodePoolId,
                    name: poolBName,
                    nodeName: np.nodeName,
                    labelKey
                });

                npProject = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateNameByPrefix('nw-np'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        {
                            nodePool: { id: defaultNodePoolId, name: defaultNodePoolName },
                            gpu: { deserved: 1 }
                        },
                        { nodePool: { id: String(np.nodePoolId), name: poolBName }, gpu: { deserved: 1 } }
                    ]
                });

                createdProjectIds.push(npProject.id);
            });

            await test.step('Submit 2-group workflow targeting default and second node pool', async () => {
                wf = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-multi-np'),
                    flowRootState.cluster.uuid,
                    String(npProject.id),
                    {
                        nodePools: [defaultNodePoolName],
                        compute: [workflowUtils.buildCpuCompute()],
                        groups: [
                            { name: 'prepare', tasks: [workflowUtils.buildShellTask('prep', 'echo PREP')] },
                            {
                                name: 'execute',
                                dependsOn: ['prepare'],
                                nodePools: [poolBName],
                                tasks: [workflowUtils.buildShellTask('exec', 'echo EXEC')]
                            }
                        ]
                    }
                );

                createdWorkflowIds.push(wf.workloadId);
                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );
            });

            await test.step('Verify execute task scheduled onto the second node pool node', async () => {
                const npProjectNs = npProject.requestedNamespace || `runai-${npProject.name}`;
                const pods = await workflowUtils.listWorkflowPods(npProjectNs, wf.name);
                const execPod = pods.find((p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'exec');
                expect(execPod).toBeDefined();
                expect(execPod?.spec?.nodeName).toBe(poolBNode);
            });
        });

        test('Preempt a workflow task and apply its retry policy (T6740998)', async () => {
            test.setTimeout(300000);
            let lowProject: Project;
            let highProject: Project;
            let nodeGpuCounts: number[] = [16];
            let contenderGpus = 16;
            let lowCompute = [workflowUtils.buildGpuCompute(16, 'gpu-0')];

            const isPreemptedTask = (e: WorkflowProgressEntry): boolean =>
                e.type === WorkflowProgressEntryType.Task &&
                e.status === WorkflowProgressEntryStatus.Preempted;

            await test.step('Enable update-pod-eviction-condition on KAI scheduler', async () => {
                kaiFlagModified = true;
                prevEvictionArg = await kubeCli.setSchedulingShardArg(KAI_EVICTION_ARG, 'true');
            });

            await test.step('Create low-quota and high-quota projects on default node pool', async () => {
                const nodes = await kubeCli.CoreV1Api.listNode();
                nodeGpuCounts = [];

                for (const node of nodes.items) {
                    const pool = node.metadata?.labels?.['runai/node-pool'];
                    const gpus = Number(node.status?.allocatable?.['nvidia.com/gpu'] ?? '0');

                    if ((!pool || pool === defaultNodePoolName) && gpus > 0) {
                        nodeGpuCounts.push(gpus);
                    }
                }

                expect(nodeGpuCounts.length).toBeGreaterThan(0);

                contenderGpus = Math.min(...nodeGpuCounts);
                lowCompute = nodeGpuCounts.map((gpus, i) => workflowUtils.buildGpuCompute(gpus, `gpu-${i}`));
                const totalGpus = nodeGpuCounts.reduce((sum, c) => sum + c, 0);

                lowProject = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateNameByPrefix('nw-low'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        {
                            nodePool: { id: defaultNodePoolId, name: defaultNodePoolName },
                            gpu: { deserved: 0 }
                        }
                    ]
                });
                createdProjectIds.push(lowProject.id);

                highProject = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateNameByPrefix('nw-high'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        {
                            nodePool: { id: defaultNodePoolId, name: defaultNodePoolName },
                            gpu: { deserved: totalGpus }
                        }
                    ]
                });

                createdProjectIds.push(highProject.id);
            });

            await test.step('Verify preemptible retryable task is marked Preempted and resumes after contender finishes', async () => {
                const wfLow = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-preempt-retry'),
                    flowRootState.cluster.uuid,
                    String(lowProject.id),
                    {
                        nodePools: [defaultNodePoolName],
                        priorityClass: 'low',
                        preemptibility: Preemptibility.Preemptible,
                        compute: lowCompute,
                        groups: [
                            {
                                name: 'g1',
                                tasks: nodeGpuCounts.map((_, i) =>
                                    workflowUtils.buildPythonTask(
                                        `t${i + 1}`,
                                        'import signal, time; signal.signal(signal.SIGTERM, lambda *_: time.sleep(4)); time.sleep(20)',
                                        { computeRef: `gpu-${i}`, retry: { limit: 1 } }
                                    )
                                )
                            }
                        ]
                    }
                );
                createdWorkflowIds.push(wfLow.workloadId);

                await workflowUtils.waitForWorkflowProgress(
                    wfLow.workloadId,
                    (list) => {
                        const taskEntries = list.filter((e) => e.type === WorkflowProgressEntryType.Task);

                        return (
                            taskEntries.length === nodeGpuCounts.length &&
                            taskEntries.every((e) => e.status === WorkflowProgressEntryStatus.Running)
                        );
                    },
                    'Wait for all low-priority tasks to reach Running and hold GPUs',
                    PHASE_TIMEOUT_SEC
                );

                const wfHigh = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-contender-1'),
                    flowRootState.cluster.uuid,
                    String(highProject.id),
                    {
                        nodePools: [defaultNodePoolName],
                        priorityClass: 'high',
                        preemptibility: Preemptibility.NonPreemptible,
                        compute: [workflowUtils.buildGpuCompute(contenderGpus)],
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'sleep 5; echo HIGH_DONE', {
                                        computeRef: 'gpu'
                                    })
                                ]
                            }
                        ]
                    }
                );
                createdWorkflowIds.push(wfHigh.workloadId);

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfHigh.workloadId, wfLow.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfLow.workloadId,
                    (list) => list.some(isPreemptedTask),
                    'Wait for at least one preempted attempt in /progress',
                    60
                );

                expect(entries.some(isPreemptedTask)).toBe(true);
            });

            await test.step('Verify retry.limit=0 task fails on first preemption while preserving Preempted status', async () => {
                const wfNoRetry = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-preempt-noretry'),
                    flowRootState.cluster.uuid,
                    String(lowProject.id),
                    {
                        nodePools: [defaultNodePoolName],
                        priorityClass: 'low',
                        preemptibility: Preemptibility.Preemptible,
                        compute: lowCompute,
                        groups: [
                            {
                                name: 'g1',
                                tasks: nodeGpuCounts.map((_, i) =>
                                    workflowUtils.buildPythonTask(
                                        `t${i + 1}`,
                                        'import signal, time; signal.signal(signal.SIGTERM, lambda *_: time.sleep(4)); time.sleep(60)',
                                        { computeRef: `gpu-${i}`, retry: { limit: 0 } }
                                    )
                                )
                            }
                        ]
                    }
                );
                createdWorkflowIds.push(wfNoRetry.workloadId);

                await workflowUtils.waitForWorkflowProgress(
                    wfNoRetry.workloadId,
                    (list) => {
                        const taskEntries = list.filter((e) => e.type === WorkflowProgressEntryType.Task);

                        return (
                            taskEntries.length === nodeGpuCounts.length &&
                            taskEntries.every((e) => e.status === WorkflowProgressEntryStatus.Running)
                        );
                    },
                    'Wait for all non-retryable low-priority tasks to reach Running and hold GPUs',
                    PHASE_TIMEOUT_SEC
                );

                const wfHigh2 = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-contender-2'),
                    flowRootState.cluster.uuid,
                    String(highProject.id),
                    {
                        nodePools: [defaultNodePoolName],
                        priorityClass: 'high',
                        preemptibility: Preemptibility.NonPreemptible,
                        compute: [workflowUtils.buildGpuCompute(contenderGpus)],
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'echo HIGH2', {
                                        computeRef: 'gpu'
                                    })
                                ]
                            }
                        ]
                    }
                );
                createdWorkflowIds.push(wfHigh2.workloadId);

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfNoRetry.workloadId],
                    Phase.Failed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfNoRetry.workloadId,
                    (list) => list.some(isPreemptedTask),
                    'Wait for non-retryable preempted task to show Preempted in /progress',
                    60
                );

                expect(entries.some(isPreemptedTask)).toBe(true);
            });
        });
    });
});
