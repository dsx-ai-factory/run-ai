/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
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
    WorkflowProgressEntryStatus,
    WorkflowSpecSpec,
    WorkflowStorageType
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(
        `Native Workflow Lifecycle & DAG API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`,
        { tag: [tags.tool.api, tags.resource.workloads, tags.teams.loong] },
        function () {
            const PHASE_TIMEOUT_SEC = 120;
            let defaultNodePoolId: string;
            let defaultNodePoolName: string;
            let project: Project;
            let projectNs: string;
            let createdWorkflowIds: string[] = [];

            const track = (id: string): string => {
                createdWorkflowIds.push(id);
                return id;
            };
            const untrack = (id: string): void => {
                createdWorkflowIds = createdWorkflowIds.filter((item) => item !== id);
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
                    name: objectGenerator.generateNameByPrefix('nw-life'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        {
                            nodePool: { id: defaultNodePoolId, name: defaultNodePoolName },
                            gpu: { deserved: 8 }
                        }
                    ]
                });
                projectNs = project.requestedNamespace || `runai-${project.name}`;
            });

            test.beforeEach(() => {
                createdWorkflowIds = [];
            });

            test.afterEach(async () => {
                await Promise.allSettled(createdWorkflowIds.map((id) => workflowUtils.deleteWorkflow(id)));
                createdWorkflowIds = [];
            });

            test.afterAll(async () => {
                if (project?.id) {
                    await orgUnitUtils
                        .deleteProject(project.id)
                        .catch((e) => logger.error('Cleanup project failed', e));
                }
            });

            test('Delete a workflow and clean up its generated resources (T6741000)', async () => {
                let doneWf: Workflow;
                let runWf: Workflow;
                let ctrlWf: Workflow;

                await test.step('Submit completed, running, and control workflows', async () => {
                    [doneWf, runWf, ctrlWf] = await Promise.all([
                        submitCpu('wf-del-done', {
                            groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'echo DONE')] }]
                        }),
                        submitCpu('wf-del-run', {
                            groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 120')] }]
                        }),
                        submitCpu('wf-ctrl', {
                            groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 120')] }]
                        })
                    ]);
                    track(doneWf.workloadId);
                    track(runWf.workloadId);
                    track(ctrlWf.workloadId);

                    await Promise.all([
                        workflowUtils.waitForWorkflowPhase(
                            doneWf.workloadId,
                            [Phase.Completed],
                            PHASE_TIMEOUT_SEC
                        ),
                        workflowUtils.waitForWorkflowPhase(
                            runWf.workloadId,
                            [Phase.Running],
                            PHASE_TIMEOUT_SEC
                        ),
                        workflowUtils.waitForWorkflowPhase(
                            ctrlWf.workloadId,
                            [Phase.Running],
                            PHASE_TIMEOUT_SEC
                        )
                    ]);
                });

                await test.step('Delete completed and running workflows and verify K8s cleanup', async () => {
                    await Promise.all([
                        workflowUtils.deleteWorkflowAndWaitCleanup(doneWf.workloadId, doneWf.name, projectNs),
                        workflowUtils.deleteWorkflowAndWaitCleanup(runWf.workloadId, runWf.name, projectNs)
                    ]);
                    untrack(doneWf.workloadId);
                    untrack(runWf.workloadId);
                });

                await test.step('Verify deleted workflows left active list and unrelated workflow remains running', async () => {
                    const activeList = await workflowUtils.listWorkloads([
                        'type==Workflow',
                        `projectId==${project.id}`
                    ]);
                    expect(
                        activeList.some((w) => w.id === doneWf.workloadId || w.id === runWf.workloadId)
                    ).toBe(false);
                    const ctrlPods = await workflowUtils.listWorkflowPods(projectNs, ctrlWf.name);
                    expect(ctrlPods.length).toBeGreaterThan(0);
                });
            });

            test('Report representative submission and dependency validation errors before execution (T6741019)', async () => {
                const invalidCases: Array<{ label: string; spec: WorkflowSpecSpec }> = [
                    {
                        label: 'dependency cycle',
                        spec: {
                            groups: [
                                {
                                    name: 'a',
                                    dependsOn: ['b'],
                                    tasks: [workflowUtils.buildShellTask('a', 'echo a')]
                                },
                                {
                                    name: 'b',
                                    dependsOn: ['a'],
                                    tasks: [workflowUtils.buildShellTask('b', 'echo b')]
                                }
                            ]
                        }
                    },
                    {
                        label: 'missing dependsOn group',
                        spec: {
                            groups: [
                                {
                                    name: 'a',
                                    dependsOn: ['missing'],
                                    tasks: [workflowUtils.buildShellTask('a', 'echo a')]
                                }
                            ]
                        }
                    },
                    {
                        label: 'Argo template {{ in name',
                        spec: {
                            groups: [
                                {
                                    name: 'bad-{{group}}',
                                    tasks: [workflowUtils.buildShellTask('t1', 'echo x')]
                                }
                            ]
                        }
                    },
                    {
                        label: 'non-existent computeRef',
                        spec: {
                            groups: [
                                {
                                    name: 'a',
                                    tasks: [
                                        workflowUtils.buildShellTask('a', 'echo a', { computeRef: 'missing' })
                                    ]
                                }
                            ]
                        }
                    },
                    {
                        label: 'non-existent storageRef',
                        spec: {
                            groups: [
                                {
                                    name: 'a',
                                    tasks: [
                                        workflowUtils.buildShellTask('a', 'echo a', {
                                            storageRef: [{ name: 'bad-s3', type: WorkflowStorageType.S3 }]
                                        })
                                    ]
                                }
                            ]
                        }
                    },
                    {
                        label: 'omitted mandatory command',
                        spec: {
                            groups: [
                                { name: 'a', tasks: [{ name: 'a', image: 'busybox', computeRef: 'cpu' }] }
                            ]
                        }
                    }
                ];

                for (const invalid of invalidCases) {
                    await test.step(`Reject ${invalid.label} with 400 and no pods created`, async () => {
                        const wfName = objectGenerator.generateNameByPrefix('wf-bad');
                        const status = await workflowUtils.extractHttpStatus(() =>
                            workflowUtils.submitWorkflow({
                                name: wfName,
                                clusterId: flowRootState.cluster.uuid,
                                projectId: String(project.id),
                                spec: {
                                    nodePools: [defaultNodePoolName],
                                    compute: [workflowUtils.buildCpuCompute()],
                                    ...invalid.spec
                                }
                            })
                        );
                        expect(status).toBe(StatusCodes.BAD_REQUEST);
                        const pods = await workflowUtils.listWorkflowPods(projectNs, wfName);
                        expect(pods).toHaveLength(0);
                    });
                }
            });

            test('Keep an independent branch running after an upstream task fails (T6740990)', async () => {
                let wfId = '';

                await test.step('Submit branching workflow with one failing branch and one healthy branch', async () => {
                    const created = await submitCpu('wf-branch-fail', {
                        groups: [
                            { name: 'prep', tasks: [workflowUtils.buildShellTask('prep', 'echo PREP')] },
                            {
                                name: 'fail-branch',
                                dependsOn: ['prep'],
                                tasks: [workflowUtils.buildShellTask('fail-task', 'exit 7')]
                            },
                            {
                                name: 'ok-branch',
                                dependsOn: ['prep'],
                                tasks: [workflowUtils.buildShellTask('ok-task', 'sleep 5; echo OK')]
                            },
                            {
                                name: 'join',
                                dependsOn: ['fail-branch', 'ok-branch'],
                                tasks: [workflowUtils.buildShellTask('join-task', 'echo NO')]
                            }
                        ]
                    });
                    wfId = track(created.workloadId);
                });

                await test.step('Verify failed branch stops join (Omitted) while independent branch completes', async () => {
                    await workflowUtils.waitForWorkflowPhase(wfId, [Phase.Failed], PHASE_TIMEOUT_SEC);
                    const entries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (list) =>
                            list.find((e) => e.path === 'ok-branch(1).ok-task')?.status ===
                                WorkflowProgressEntryStatus.Completed &&
                            list.find((e) => e.path === 'join')?.status ===
                                WorkflowProgressEntryStatus.Omitted,
                        'Wait for ok-branch task to complete and join group to be Omitted in /progress',
                        90
                    );
                    expect(entries.find((e) => e.path === 'fail-branch(1).fail-task')?.status).toBe(
                        WorkflowProgressEntryStatus.Failed
                    );
                });
            });

            test('Run multi-branch fan-out and 8-way join DAG with mixed CPU and GPU groups (T6741010)', async () => {
                const branches = Array.from({ length: 8 }, (_, i) => `b${i + 1}`);
                let wfId = '';

                await test.step('Submit 8-branch fan-out / join DAG with mixed CPU and GPU tasks', async () => {
                    const created = await submitCpu('wf-fanout-8', {
                        compute: [workflowUtils.buildCpuCompute(), workflowUtils.buildGpuCompute()],
                        groups: [
                            { name: 'root', tasks: [workflowUtils.buildShellTask('root', 'echo ROOT')] },
                            ...branches.map((b, idx) => ({
                                name: b,
                                dependsOn: ['root'],
                                tasks: [
                                    workflowUtils.buildShellTask(b, `echo ${b}`, {
                                        computeRef: idx < 4 ? 'gpu' : 'cpu'
                                    })
                                ]
                            })),
                            {
                                name: 'quality-check',
                                dependsOn: branches,
                                tasks: [workflowUtils.buildShellTask('quality-check', 'echo OK')]
                            }
                        ]
                    });
                    wfId = track(created.workloadId);
                });

                await test.step('Wait for completion and verify 8-way join stage completed', async () => {
                    await workflowUtils.waitForWorkflowPhase(wfId, [Phase.Completed], PHASE_TIMEOUT_SEC);
                    const entries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (list) =>
                            list.find((e) => e.path === 'quality-check(1).quality-check')?.status ===
                            WorkflowProgressEntryStatus.Completed,
                        'Wait for quality-check join task to reach Completed in /progress',
                        60
                    );
                    expect(entries.find((e) => e.path === 'quality-check(1).quality-check')?.status).toBe(
                        WorkflowProgressEntryStatus.Completed
                    );
                });
            });

            test('Enforce gang scheduling and native peer communication for a multi-task group (T6740991)', async () => {
                let wfId = '';

                await test.step('Submit 3-task GPU gang group with peer HTTP checks', async () => {
                    const created = await workflowUtils.createWorkflow(
                        objectGenerator.generateNameByPrefix('wf-gang'),
                        flowRootState.cluster.uuid,
                        String(project.id),
                        workflowUtils.buildSingleGroupSpec(
                            defaultNodePoolName,
                            [
                                workflowUtils.buildPythonTask(
                                    'lead',
                                    workflowUtils.buildPeerHttpScript('lead', 8001, [
                                        ['RUNAI_HOST_WORKER_A', 8002],
                                        ['RUNAI_HOST_WORKER_B', 8003]
                                    ]),
                                    { computeRef: 'gpu' }
                                ),
                                workflowUtils.buildPythonTask(
                                    'worker-a',
                                    workflowUtils.buildPeerHttpScript('worker-a', 8002, [
                                        ['RUNAI_HOST_LEAD', 8001],
                                        ['RUNAI_HOST_WORKER_B', 8003]
                                    ]),
                                    { computeRef: 'gpu' }
                                ),
                                workflowUtils.buildPythonTask(
                                    'worker-b',
                                    workflowUtils.buildPeerHttpScript('worker-b', 8003, [
                                        ['RUNAI_HOST_LEAD', 8001],
                                        ['RUNAI_HOST_WORKER_A', 8002]
                                    ]),
                                    { computeRef: 'gpu' }
                                )
                            ],
                            true
                        )
                    );
                    wfId = track(created.workloadId);
                });

                await test.step('Verify all 3 gang tasks completed peer communication', async () => {
                    await workflowUtils.waitForWorkflowPhase(wfId, [Phase.Completed], PHASE_TIMEOUT_SEC);
                    const entries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (list) =>
                            ['g1(1).lead', 'g1(1).worker-a', 'g1(1).worker-b'].every(
                                (p) =>
                                    list.find((e) => e.path === p)?.status ===
                                    WorkflowProgressEntryStatus.Completed
                            ),
                        'Wait for all 3 gang tasks (lead, worker-a, worker-b) to complete in /progress',
                        60
                    );
                    for (const p of ['g1(1).lead', 'g1(1).worker-a', 'g1(1).worker-b']) {
                        expect(entries.find((e) => e.path === p)?.status).toBe(
                            WorkflowProgressEntryStatus.Completed
                        );
                    }
                });
            });

            test('Wait for all tasks when a group has no lead (T6740995)', async () => {
                let wfId = '';

                await test.step('Submit no-lead group where worker-a fails early and worker-b runs longer', async () => {
                    const wfFail = await submitCpu('wf-nolead-fail', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('worker-a', 'exit 7'),
                                    workflowUtils.buildShellTask('worker-b', 'sleep 15; echo WB_DONE')
                                ]
                            }
                        ]
                    });
                    wfId = track(wfFail.workloadId);
                });

                await test.step('Verify group waits for worker-b while worker-a fails early', async () => {
                    const midEntries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (list) =>
                            list.find((e) => e.path === 'g1(1).worker-a')?.status ===
                            WorkflowProgressEntryStatus.Failed,
                        'Wait for worker-a to fail while worker-b is still running in /progress',
                        90
                    );
                    const wbMid = midEntries.find((e) => e.path === 'g1(1).worker-b');
                    if (wbMid?.status !== WorkflowProgressEntryStatus.Completed) {
                        const { body: midWf } = await workflowUtils.getWorkflow(wfId);
                        expect(midWf.actualPhase).not.toBe(Phase.Failed);
                    }

                    await workflowUtils.waitForWorkflowPhase(wfId, [Phase.Failed], PHASE_TIMEOUT_SEC);
                    const entries = await workflowUtils.waitForWorkflowProgress(
                        wfId,
                        (list) =>
                            list.find((e) => e.path === 'g1(1).worker-a')?.status ===
                                WorkflowProgressEntryStatus.Failed &&
                            list.find((e) => e.path === 'g1(1).worker-b')?.status ===
                                WorkflowProgressEntryStatus.Completed,
                        'Wait for worker-a to fail and worker-b to complete in /progress',
                        60
                    );
                    expect(entries.find((e) => e.path === 'g1(1).worker-a')?.status).toBe(
                        WorkflowProgressEntryStatus.Failed
                    );
                    expect(entries.find((e) => e.path === 'g1(1).worker-b')?.status).toBe(
                        WorkflowProgressEntryStatus.Completed
                    );
                });
            });
        }
    );
});
