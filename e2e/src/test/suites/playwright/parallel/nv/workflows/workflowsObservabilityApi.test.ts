/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import {
    flowRootState,
    logger,
    nodePoolUtils,
    objectGenerator,
    orgUnitUtils,
    tags,
    workflowUtils
} from '../../../../../../modules/helpers';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import { Project } from '../../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import {
    Workflow,
    WorkflowProgressEntry,
    WorkflowProgressEntryStatus,
    WorkflowProgressEntryType,
    WorkflowSpecSpec
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(
        `Native Workflow Observability API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`,
        { tag: [tags.tool.api, tags.resource.workloads, tags.teams.loong] },
        function () {
            const PHASE_TIMEOUT_SEC = 120;
            let defaultNodePoolId: string;
            let defaultNodePoolName: string;
            let project: Project;
            let projectNs: string;
            let sharedRetryWf: Workflow;
            let sharedFourStageWf: Workflow;
            let createdWorkflowIds: string[] = [];

            const track = (id: string): string => {
                createdWorkflowIds.push(id);
                return id;
            };
            const submitCpu = (prefix: string, spec: WorkflowSpecSpec): Promise<Workflow> =>
                workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix(prefix),
                    flowRootState.cluster.uuid,
                    String(project.id),
                    { nodePools: [defaultNodePoolName], compute: [workflowUtils.buildCpuCompute()], ...spec }
                );

            test.beforeAll(async () => {
                const defaultNp = await nodePoolUtils.getDefaultNodePoolFromBackend();
                defaultNodePoolId = String(defaultNp.id);
                defaultNodePoolName = defaultNp.name;
                project = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateNameByPrefix('nw-obs'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        {
                            nodePool: { id: defaultNodePoolId, name: defaultNodePoolName },
                            gpu: { deserved: 2 }
                        }
                    ]
                });
                projectNs = project.requestedNamespace || `runai-${project.name}`;

                [sharedRetryWf, sharedFourStageWf] = await Promise.all([
                    submitCpu('wf-obs-retry', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'echo ATTEMPT_FAIL; exit 7', {
                                        retry: { limit: 1, onExitCodes: [{ from: 7, to: 7 }] }
                                    })
                                ]
                            }
                        ]
                    }),
                    submitCpu('wf-obs-pages', {
                        groups: [
                            { name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'echo G1')] },
                            {
                                name: 'g2',
                                dependsOn: ['g1'],
                                tasks: [workflowUtils.buildShellTask('t2', 'echo G2')]
                            },
                            {
                                name: 'g3',
                                dependsOn: ['g2'],
                                tasks: [workflowUtils.buildShellTask('t3', 'echo G3')]
                            },
                            {
                                name: 'g4',
                                dependsOn: ['g3'],
                                tasks: [workflowUtils.buildShellTask('t4', 'echo G4')]
                            }
                        ]
                    })
                ]);
                await Promise.all([
                    workflowUtils.waitForWorkflowPhase(
                        sharedRetryWf.workloadId,
                        [Phase.Failed],
                        PHASE_TIMEOUT_SEC
                    ),
                    workflowUtils.waitForWorkflowPhase(
                        sharedFourStageWf.workloadId,
                        [Phase.Completed],
                        PHASE_TIMEOUT_SEC
                    )
                ]);
            });

            test.beforeEach(() => {
                createdWorkflowIds = [];
            });

            test.afterEach(async () => {
                await Promise.allSettled(createdWorkflowIds.map((id) => workflowUtils.deleteWorkflow(id)));
                createdWorkflowIds = [];
            });

            test.afterAll(async () => {
                await Promise.allSettled(
                    [sharedRetryWf, sharedFourStageWf]
                        .filter((wf) => wf?.workloadId)
                        .map((wf) => workflowUtils.deleteWorkflow(wf.workloadId))
                );
                if (project?.id) {
                    await orgUnitUtils
                        .deleteProject(project.id)
                        .catch((e) => logger.error('Cleanup project failed', e));
                }
            });

            test('Read live workflow, group and task progress through the API (T6741001)', async () => {
                let wfId = '';

                await test.step('Submit 2-stage workflow with sleep in stage 1', async () => {
                    const wf = await submitCpu('wf-live-prog', {
                        groups: [
                            { name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 8; echo G1')] },
                            {
                                name: 'g2',
                                dependsOn: ['g1'],
                                tasks: [workflowUtils.buildShellTask('t2', 'echo G2')]
                            }
                        ]
                    });
                    wfId = track(wf.workloadId);
                });

                await test.step('Verify Running g1 and NotStarted g2 appear in live /progress', async () => {
                    const liveEntries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (entries: WorkflowProgressEntry[]) =>
                            entries.some(
                                (e) =>
                                    e.path === 'g1(1).t1' && e.status === WorkflowProgressEntryStatus.Running
                            ),
                        'Wait for group g1 task t1 (attempt 1) to reach Running in /progress',
                        90
                    );
                    expect(liveEntries.find((e) => e.path === 'g2')?.status).toBe(
                        WorkflowProgressEntryStatus.NotStarted
                    );
                });

                await test.step('Wait for completion and verify podId and nodeName are populated', async () => {
                    await workflowUtils.waitForWorkflowPhase(wfId, [Phase.Completed], PHASE_TIMEOUT_SEC);
                    const entries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (list) =>
                            list.find((e) => e.path === 'g2(1).t2')?.status ===
                            WorkflowProgressEntryStatus.Completed,
                        'Wait for group g2 task t2 (attempt 1) to reach Completed in /progress',
                        60
                    );
                    const t2 = entries.find((e) => e.path === 'g2(1).t2');
                    expect(t2?.podId).toBeTruthy();
                    expect(t2?.nodeName).toBeTruthy();
                });
            });

            test('Read a multi-page progress response without losing entries (T6741020)', async () => {
                await test.step('Fetch /progress with limit=3 and verify union matches limit=200', async () => {
                    const { body: firstPage } = await workflowUtils.getWorkflowProgress(
                        sharedFourStageWf.workloadId,
                        0,
                        3
                    );
                    expect(firstPage.next).toBeDefined();

                    const { body: full } = await workflowUtils.getWorkflowProgress(
                        sharedFourStageWf.workloadId,
                        0,
                        200
                    );
                    const paged = await workflowUtils.getAllWorkflowProgressEntries(
                        sharedFourStageWf.workloadId,
                        3
                    );
                    expect(paged.map((e) => e.path)).toEqual(full.entries.map((e) => e.path));
                });
            });

            test('List and filter workflows and one workload per task attempt (T6741002)', async () => {
                await test.step('Filter /api/v1/workloads by type=Workflow and type=Task', async () => {
                    const wfList = await workflowUtils.listWorkloads(
                        ['type==Workflow', `projectId==${project.id}`],
                        sharedRetryWf.name
                    );
                    expect(wfList.every((w) => w.type === 'Workflow')).toBe(true);
                    expect(wfList.some((w) => w.id === sharedRetryWf.workloadId)).toBe(true);

                    const taskList = await workflowUtils.listWorkloads(
                        ['type==Task', `projectId==${project.id}`],
                        sharedRetryWf.name
                    );
                    expect(taskList.every((w) => w.type === 'Task')).toBe(true);
                    expect(taskList.length).toBeGreaterThanOrEqual(2);
                });
            });

            test('Read separate task-attempt logs after success and failure (T6741003)', async () => {
                await test.step('Verify separate logs are readable for each task attempt pod', async () => {
                    const entries = await workflowUtils.getAllWorkflowProgressEntries(
                        sharedRetryWf.workloadId
                    );
                    const attempts = entries.filter(
                        (e) => e.type === WorkflowProgressEntryType.Task && e.name === 't1'
                    );
                    expect(attempts).toHaveLength(2);

                    for (const attempt of attempts) {
                        const logText = await workflowUtils.getTaskAttemptLogs(
                            projectNs,
                            sharedRetryWf.name,
                            attempt.podId as string
                        );
                        expect(logText).toContain('ATTEMPT_FAIL');
                    }
                });
            });
        }
    );
});
