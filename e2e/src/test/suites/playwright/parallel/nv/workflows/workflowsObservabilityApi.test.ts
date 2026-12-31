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
    waitUtils,
    workflowUtils,
    workloadsUtilsV2
} from '../../../../../../modules/helpers';
import { isArgoWorkflowsInstalled } from '../../../../../../modules/helpers/utils/IsInstalledUtils';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import { kubeCli } from '../../../../../../modules/cli';
import { Project } from '../../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import {
    HistoryRecord,
    HistoryRecordType,
    Workload,
    Workflow,
    WorkflowProgressEntry,
    WorkflowProgressEntryStatus,
    WorkflowProgressEntryType,
    WorkflowSpecSpec
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(`Native Workflow Observability API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`, function () {
        const PHASE_TIMEOUT_SEC = 120;
        let defaultNodePoolId: string;
        let defaultNodePoolName: string;
        let project: Project;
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
            test.skip(!(await isArgoWorkflowsInstalled()), 'Requires the Argo Workflow CRD serving v1alpha1');

            const defaultNp = await nodePoolUtils.getDefaultNodePoolFromBackend();
            defaultNodePoolId = String(defaultNp.id);
            defaultNodePoolName = defaultNp.name;
            project = await orgUnitUtils.createProjectAndValidate({
                name: objectGenerator.generateNameByPrefix('nw-obs'),
                clusterId: flowRootState.cluster.uuid,
                resources: [
                    { nodePool: { id: defaultNodePoolId, name: defaultNodePoolName }, gpu: { deserved: 2 } }
                ]
            });

            const settled = await Promise.allSettled([
                submitCpu('wf-obs-retry', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask('t1', 'echo ATTEMPT_POD=$HOSTNAME; exit 7', {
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

            if (settled[0].status === 'fulfilled') {
                sharedRetryWf = settled[0].value;
            }

            if (settled[1].status === 'fulfilled') {
                sharedFourStageWf = settled[1].value;
            }

            const rejected = settled.find((r): r is PromiseRejectedResult => r.status === 'rejected');

            if (rejected) {
                throw rejected.reason;
            }

            await Promise.all([
                workloadsUtilsV2.waitForWorkloadsPhase(
                    [sharedRetryWf.workloadId],
                    Phase.Failed,
                    PHASE_TIMEOUT_SEC
                ),
                workloadsUtilsV2.waitForWorkloadsPhase(
                    [sharedFourStageWf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                )
            ]);

            await Promise.all([
                workflowUtils.waitForWorkflowProgress(
                    sharedRetryWf.workloadId,
                    (list) =>
                        list.filter((e) => e.type === WorkflowProgressEntryType.Task && e.name === 't1')
                            .length === 2,
                    'Wait for both retry attempts of sharedRetryWf in /progress',
                    60
                ),
                workflowUtils.waitForWorkflowProgress(
                    sharedFourStageWf.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'g4(1).t4')?.status ===
                        WorkflowProgressEntryStatus.Completed,
                    'Wait for sharedFourStageWf completion in /progress',
                    60
                )
            ]);
        });

        test.beforeEach(() => {
            createdWorkflowIds = [];
        });

        test.afterEach(async () => {
            const results = await Promise.allSettled(
                createdWorkflowIds.map((id) => workflowUtils.deleteWorkflow(id))
            );

            results.forEach((res, idx) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed cleanup for workflow ${createdWorkflowIds[idx]}: ${res.reason}`);
                }
            });

            createdWorkflowIds = [];
        });

        test.afterAll(async () => {
            const sharedResults = await Promise.allSettled(
                [sharedRetryWf, sharedFourStageWf]
                    .filter((wf) => wf?.workloadId)
                    .map((wf) => workflowUtils.deleteWorkflow(wf.workloadId))
            );

            sharedResults.forEach((res) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed shared workflow cleanup: ${res.reason}`);
                }
            });

            if (project?.id) {
                await orgUnitUtils
                    .deleteProject(project.id)
                    .catch((e) => logger.error('Cleanup project failed', e));
            }
        });

        test('Read live workflow, group and task progress through the API (T6741001)', async () => {
            let wf: Workflow;
            const projectNs = project.requestedNamespace || `runai-${project.name}`;

            await test.step('Submit 2-stage workflow where g1 waits for release signal', async () => {
                wf = await submitCpu('wf-live-prog', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask(
                                    't1',
                                    'while [ ! -f /tmp/release ]; do sleep 1; done; echo G1'
                                )
                            ]
                        },
                        {
                            name: 'g2',
                            dependsOn: ['g1'],
                            tasks: [workflowUtils.buildShellTask('t2', 'echo G2')]
                        }
                    ]
                });
                track(wf.workloadId);
            });

            await test.step('Verify Running g1 and NotStarted g2 appear in live /progress, then release g1', async () => {
                const liveEntries = await workflowUtils.waitForWorkflowProgress(
                    wf.workloadId,
                    (entries: WorkflowProgressEntry[]) =>
                        entries.some(
                            (e) => e.path === 'g1(1).t1' && e.status === WorkflowProgressEntryStatus.Running
                        ),
                    'Wait for group g1 task t1 (attempt 1) to reach Running in /progress',
                    90
                );
                expect(liveEntries.find((e) => e.path === 'g2')?.status).toBe(
                    WorkflowProgressEntryStatus.NotStarted
                );

                const pods = await workflowUtils.listWorkflowPods(projectNs, wf.name);
                const t1Pod = pods.find((p) => p.metadata?.labels?.['run.ai/workflow-task'] === 't1');
                expect(t1Pod?.metadata?.name).toBeDefined();

                await kubeCli.execInPod(
                    t1Pod?.metadata?.name as string,
                    projectNs,
                    ['touch', '/tmp/release'],
                    'main'
                );
            });

            await test.step('Wait for completion and verify podId and nodeName are populated', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wf.workloadId,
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
                let wfList: Workload[] = [];
                let taskList: Workload[] = [];

                await waitUtils.waitForCondition(
                    async () => {
                        const [wfRes, taskRes] = await Promise.all([
                            workloadsUtilsV2.getAllWorkloads(
                                undefined,
                                ['type==Workflow', `projectId==${project.id}`],
                                sharedRetryWf.name
                            ),
                            workloadsUtilsV2.getAllWorkloads(
                                undefined,
                                ['type==Task', `projectId==${project.id}`],
                                sharedRetryWf.name
                            )
                        ]);
                        wfList = wfRes.body.workloads;
                        taskList = taskRes.body.workloads;
                        return wfList.some((w) => w.id === sharedRetryWf.workloadId) && taskList.length >= 2;
                    },
                    'Wait for Workflow and Task attempt records in /api/v1/workloads',
                    true,
                    60,
                    3
                );

                expect(wfList.every((w) => w.type === 'Workflow')).toBe(true);
                expect(wfList.some((w) => w.id === sharedRetryWf.workloadId)).toBe(true);
                expect(taskList.every((w) => w.type === 'Task')).toBe(true);
                expect(taskList.length).toBeGreaterThanOrEqual(2);
            });
        });

        test('Read separate task-attempt logs after success and failure (T6741003)', async () => {
            await test.step('Verify separate logs are readable via Cluster API using externalWorkloadName', async () => {
                let taskWorkloads: Workload[] = [];
                await waitUtils.waitForCondition(
                    async () => {
                        const { body } = await workloadsUtilsV2.getAllWorkloads(
                            undefined,
                            ['type==Task', `projectId==${project.id}`],
                            sharedRetryWf.name
                        );
                        taskWorkloads = body.workloads;
                        return (
                            taskWorkloads.length === 2 &&
                            taskWorkloads.every((w) => Boolean(w.externalWorkloadName))
                        );
                    },
                    'Wait for both attempt task workloads in /api/v1/workloads',
                    true,
                    60,
                    3
                );
                expect(taskWorkloads).toHaveLength(2);

                const logsByAttempt = await Promise.all(
                    taskWorkloads.map((w) =>
                        workflowUtils.getTaskAttemptLogs(project.name, w.externalWorkloadName as string)
                    )
                );

                const markers = logsByAttempt.map((log) => log.match(/ATTEMPT_POD=([^\s]+)/)?.[1]);
                expect(markers[0]).toBeTruthy();
                expect(markers[1]).toBeTruthy();
                expect(markers[0]).not.toBe(markers[1]);
                expect(logsByAttempt[0]).not.toContain(`ATTEMPT_POD=${markers[1]}`);
                expect(logsByAttempt[1]).not.toContain(`ATTEMPT_POD=${markers[0]}`);
            });
        });

        test('Record workflow actions in workload history (T6741017)', async () => {
            let wf: Workflow;

            await test.step('Submit and cancel a workflow', async () => {
                wf = await submitCpu('wf-history', {
                    groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 120')] }]
                });
                track(wf.workloadId);

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Running,
                    PHASE_TIMEOUT_SEC
                );

                await workflowUtils.cancelWorkflow(wf.workloadId);
                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Stopped,
                    PHASE_TIMEOUT_SEC
                );
            });

            await test.step('Verify workload history records Stopped PhaseUpdate after cancellation', async () => {
                const isStoppedUpdate = (r: HistoryRecord): boolean =>
                    r.meta.type === HistoryRecordType.PhaseUpdate &&
                    r.spec.phaseUpdate?.phase === Phase.Stopped;
                let historyRecords: HistoryRecord[] = [];

                await waitUtils.waitForCondition(
                    async () => {
                        const { body } = await workloadsUtilsV2.getWorkloadHistory(wf.workloadId);
                        historyRecords = body.records ?? [];

                        return historyRecords.some(isStoppedUpdate);
                    },
                    `Wait for Stopped PhaseUpdate in workload history for ${wf.workloadId}`,
                    true,
                    60,
                    3
                );

                expect(historyRecords.some(isStoppedUpdate)).toBe(true);
            });
        });
    });
});
