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
    workflowUtils,
    workloadsUtilsV2
} from '../../../../../../modules/helpers';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import { Project } from '../../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { Workflow } from '../../../../../../modules/api/apis/workloadsApi/generated/api';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(`Native Workflow Serial API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`, function () {
        test.skip(
            true,
            'Blocked by https://github.com/run-ai/devops-tracker/issues/143: CI cluster lacks Argo Workflow CRD at v1alpha1'
        );

        const PHASE_TIMEOUT_SEC = 120;
        let defaultNodePoolId: string;
        let defaultNodePoolName: string;
        let createdWorkflowIds: string[] = [];
        let createdProjectIds: string[] = [];
        let createdNodePools: Array<{ id: number; name: string; nodeName: string; labelKey: string }> = [];

        test.beforeAll(async () => {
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
    });
});
