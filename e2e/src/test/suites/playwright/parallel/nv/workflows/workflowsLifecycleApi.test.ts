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
    UidGidSource,
    Workflow,
    WorkflowProgressEntryStatus,
    WorkflowSpecSpec,
    WorkflowStorageType
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(`Native Workflow Lifecycle & DAG API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`, function () {
        const PHASE_TIMEOUT_SEC = 120;
        let defaultNodePoolId: string;
        let defaultNodePoolName: string;
        let project: Project;
        let projectNs: string;
        let createdWorkflowIds: string[] = [];
        let minioDeployed = false;
        let minioSecretName: string | undefined;

        const setupMinioAndSeed = async (): Promise<{
            bucket: string;
            endpointUrl: string;
            secretName: string;
        }> => {
            const bucket = objectGenerator.generateNameByPrefix('wf-s3');
            const secretName = objectGenerator.generateNameByPrefix('wf-s3-sec');
            minioDeployed = true;
            minioSecretName = secretName;

            await kubeCli.deployMinio(projectNs);
            await kubeCli.createMinioService(projectNs);
            await waitUtils.waitForService('minio-service', projectNs);
            await kubeCli.createSecret(secretName, projectNs, {
                AccessKeyId: Buffer.from('minioadmin').toString('base64'),
                SecretKey: Buffer.from('minioadmin').toString('base64')
            });

            await kubeCli.createS3Bucket('minio-seed-pod', projectNs, bucket, 'existing-dir/seed.txt');

            return {
                bucket,
                endpointUrl: `http://minio-service.${projectNs}.svc.cluster.local:9000`,
                secretName
            };
        };

        const track = (id: string): string => {
            createdWorkflowIds.push(id);
            return id;
        };

        const untrack = (id: string): void => {
            createdWorkflowIds = createdWorkflowIds.filter((item) => item !== id);
        };

        const submitCpuAndTrack = async (prefix: string, spec: WorkflowSpecSpec): Promise<Workflow> => {
            const wf = await workflowUtils.createWorkflow(
                objectGenerator.generateNameByPrefix(prefix),
                flowRootState.cluster.uuid,
                String(project.id),
                { nodePools: [defaultNodePoolName], compute: [workflowUtils.buildCpuCompute()], ...spec }
            );
            track(wf.workloadId);
            return wf;
        };

        test.beforeAll(async () => {
            test.skip(!(await isArgoWorkflowsInstalled()), 'Requires the Argo Workflow CRD serving v1alpha1');

            const defaultNp = await nodePoolUtils.getDefaultNodePoolFromBackend();
            defaultNodePoolId = String(defaultNp.id);
            defaultNodePoolName = defaultNp.name;
            project = await orgUnitUtils.createProjectAndValidate({
                name: objectGenerator.generateNameByPrefix('nw-life'),
                clusterId: flowRootState.cluster.uuid,
                resources: [
                    { nodePool: { id: defaultNodePoolId, name: defaultNodePoolName }, gpu: { deserved: 8 } }
                ]
            });
            projectNs = project.requestedNamespace || `runai-${project.name}`;
        });

        test.beforeEach(() => {
            createdWorkflowIds = [];
        });

        test.afterEach(async () => {
            const results = await Promise.allSettled(
                createdWorkflowIds.map(async (id) => {
                    const { body: workflow } = await workflowUtils.getWorkflow(id);
                    await workflowUtils.deleteWorkflowAndWaitCleanup(id, workflow.name, projectNs);
                })
            );
            results.forEach((res, idx) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed cleanup for workflow ${createdWorkflowIds[idx]}: ${res.reason}`);
                }
            });
            createdWorkflowIds = [];

            if (minioDeployed) {
                const cleanups: Promise<unknown>[] = [
                    kubeCli.deletePod('minio-seed-pod', projectNs),
                    kubeCli.deleteMinioService(projectNs),
                    kubeCli.deleteMinio(projectNs)
                ];

                if (minioSecretName) {
                    cleanups.push(kubeCli.deleteSecret(minioSecretName, projectNs));
                }

                const minioResults = await Promise.allSettled(cleanups);

                minioResults.forEach((res) => {
                    if (res.status === 'rejected') {
                        logger.warn(`Failed MinIO cleanup: ${res.reason}`);
                    }
                });

                minioDeployed = false;
                minioSecretName = undefined;
            }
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

            await test.step('Submit completed, running 2-task group, and control workflows', async () => {
                const settled = await Promise.allSettled([
                    submitCpuAndTrack('wf-del-done', {
                        groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'echo DONE')] }]
                    }),
                    submitCpuAndTrack('wf-del-run', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'sleep 120'),
                                    workflowUtils.buildShellTask('t2', 'sleep 120')
                                ]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-ctrl', {
                        groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 120')] }]
                    })
                ]);

                const rejected = settled.find((r): r is PromiseRejectedResult => r.status === 'rejected');

                if (rejected) {
                    throw rejected.reason;
                }

                [doneWf, runWf, ctrlWf] = settled.map((r) => (r as PromiseFulfilledResult<Workflow>).value);

                await Promise.all([
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [doneWf.workloadId],
                        Phase.Completed,
                        PHASE_TIMEOUT_SEC
                    ),
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [runWf.workloadId, ctrlWf.workloadId],
                        Phase.Running,
                        PHASE_TIMEOUT_SEC
                    )
                ]);

                const beforeRes = await workflowUtils.listWorkflowServicesAndPodGroups(projectNs, runWf.name);
                expect(beforeRes.servicesCount).toBeGreaterThan(0);
                expect(beforeRes.podGroupsCount).toBeGreaterThan(0);
            });

            await test.step('Delete completed and running workflows and verify K8s cleanup', async () => {
                await Promise.all([
                    workflowUtils.deleteWorkflowAndWaitCleanup(doneWf.workloadId, doneWf.name, projectNs),
                    workflowUtils.deleteWorkflowAndWaitCleanup(runWf.workloadId, runWf.name, projectNs)
                ]);
                untrack(doneWf.workloadId);
                untrack(runWf.workloadId);

                const afterRes = await workflowUtils.listWorkflowServicesAndPodGroups(projectNs, runWf.name);
                expect(afterRes.servicesCount).toBe(0);
                expect(afterRes.podGroupsCount).toBe(0);
            });

            await test.step('Verify deleted workflows left active list and unrelated workflow remains running', async () => {
                const { body: activeRes } = await workloadsUtilsV2.getAllWorkloads(undefined, [
                    'type==Workflow',
                    `projectId==${project.id}`
                ]);
                expect(
                    activeRes.workloads.some((w) => w.id === doneWf.workloadId || w.id === runWf.workloadId)
                ).toBe(false);

                const ctrlPods = await workflowUtils.listWorkflowPods(projectNs, ctrlWf.name);
                expect(ctrlPods.length).toBeGreaterThan(0);
            });
        });

        test('Run a CMD-only image with its default command and with task arguments (T6741024)', async () => {
            // BusyBox defaults to sh with no ENTRYPOINT. With stdin closed, sh exits successfully.
            const task = { image: 'busybox:1.37', computeRef: 'cpu' };
            const workflow = await submitCpuAndTrack('wf-image-cmd', {
                groups: [
                    { name: 'defaults', tasks: [{ ...task, name: 'shell' }] },
                    {
                        name: 'override',
                        tasks: [
                            {
                                ...task,
                                name: 'custom',
                                args: 'sh -c "exit 7"',
                                successExitCodes: [{ from: 7, to: 7 }]
                            }
                        ]
                    }
                ]
            });

            await workloadsUtilsV2.waitForWorkloadsPhase(
                [workflow.workloadId],
                Phase.Completed,
                PHASE_TIMEOUT_SEC
            );

            const entries = await workflowUtils.waitForWorkflowProgress(
                workflow.workloadId,
                (list) =>
                    ['defaults(1).shell', 'override(1).custom'].every(
                        (path) =>
                            list.find((entry) => entry.path === path)?.status ===
                            WorkflowProgressEntryStatus.Completed
                    ),
                'Wait for both tasks to complete in /progress',
                60
            );
            expect(entries.find((entry) => entry.path === 'defaults(1).shell')?.exitCode).toBe(0);
            expect(entries.find((entry) => entry.path === 'override(1).custom')?.exitCode).toBe(7);
        });

        test('Report representative submission and dependency validation errors before execution (T6741019)', async () => {
            const invalidCases: Array<{ label: string; expectedPattern: RegExp; spec: WorkflowSpecSpec }> = [
                {
                    label: 'dependency cycle',
                    expectedPattern: /cycle|dependsOn/i,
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
                    expectedPattern: /missing|dependsOn|not found/i,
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
                    expectedPattern: /\{\{|name|character|invalid/i,
                    spec: {
                        groups: [
                            { name: 'bad-{{group}}', tasks: [workflowUtils.buildShellTask('t1', 'echo x')] }
                        ]
                    }
                },
                {
                    label: 'non-existent computeRef',
                    expectedPattern: /compute|missing/i,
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
                    expectedPattern: /storage|bad-s3/i,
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
                    label: 'explicitly blank command',
                    expectedPattern: /command/i,
                    spec: {
                        groups: [
                            {
                                name: 'a',
                                tasks: [{ name: 'a', image: 'busybox', command: '   ', computeRef: 'cpu' }]
                            }
                        ]
                    }
                }
            ];

            for (const invalid of invalidCases) {
                await test.step(`Reject ${invalid.label} with 400 and no pods created`, async () => {
                    const wfName = objectGenerator.generateNameByPrefix('wf-bad');
                    const { statusCode, message } = await workflowUtils.extractHttpError(() =>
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
                    expect(statusCode).toBe(StatusCodes.BAD_REQUEST);
                    expect(message).toMatch(invalid.expectedPattern);

                    const pods = await workflowUtils.listWorkflowPods(projectNs, wfName);
                    expect(pods).toHaveLength(0);
                });
            }
        });

        test('Keep an independent branch running after an upstream task fails (T6740990)', async () => {
            let wfId = '';

            await test.step('Submit branching workflow with one failing branch and one healthy branch', async () => {
                const created = await submitCpuAndTrack('wf-branch-fail', {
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
                wfId = created.workloadId;
            });

            await test.step('Verify failed branch stops join (Omitted) while independent branch completes', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase([wfId], Phase.Failed, PHASE_TIMEOUT_SEC);

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfId,
                    (list) =>
                        list.find((e) => e.path === 'ok-branch(1).ok-task')?.status ===
                            WorkflowProgressEntryStatus.Completed &&
                        list.find((e) => e.path === 'join')?.status === WorkflowProgressEntryStatus.Omitted,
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
                const created = await submitCpuAndTrack('wf-fanout-8', {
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
                wfId = created.workloadId;
            });

            await test.step('Wait for completion and verify 8-way join stage completed', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase([wfId], Phase.Completed, PHASE_TIMEOUT_SEC);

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
                await workloadsUtilsV2.waitForWorkloadsPhase([wfId], Phase.Completed, PHASE_TIMEOUT_SEC);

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
            let wfFail: Workflow;

            await test.step('Submit no-lead group where worker-a fails early and worker-b waits for release signal', async () => {
                wfFail = await submitCpuAndTrack('wf-nolead-fail', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask('worker-a', 'exit 7'),
                                workflowUtils.buildShellTask(
                                    'worker-b',
                                    'while [ ! -f /tmp/release ]; do sleep 1; done; echo WB_DONE'
                                )
                            ]
                        }
                    ]
                });
            });

            await test.step('Verify group remains active after worker-a fails, then release worker-b and verify Failed', async () => {
                await workflowUtils.waitForWorkflowProgress(
                    wfFail.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'g1(1).worker-a')?.status ===
                            WorkflowProgressEntryStatus.Failed &&
                        list.find((e) => e.path === 'g1(1).worker-b')?.status ===
                            WorkflowProgressEntryStatus.Running,
                    'Wait for worker-a to fail while worker-b is Running in /progress',
                    90
                );

                const { body: midWf } = await workflowUtils.getWorkflow(wfFail.workloadId);
                expect(midWf.actualPhase).not.toBe(Phase.Failed);

                const pods = await workflowUtils.listWorkflowPods(projectNs, wfFail.name);
                const workerBPod = pods.find(
                    (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'worker-b'
                );
                expect(workerBPod?.metadata?.name).toBeDefined();

                await kubeCli.execInPod(
                    workerBPod?.metadata?.name as string,
                    projectNs,
                    ['touch', '/tmp/release'],
                    'main'
                );

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfFail.workloadId],
                    Phase.Failed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfFail.workloadId,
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

        test('Run sequential DAG workflow with S3 artifact passing, non-root read-only inputs, and existing-path checks (T6740988)', async () => {
            test.setTimeout(240000);
            const minio = await setupMinioAndSeed();
            const s3Storage = {
                s3: [
                    {
                        name: 'data',
                        bucket: minio.bucket,
                        url: minio.endpointUrl,
                        accessKeySecret: minio.secretName
                    }
                ]
            };
            const s3OutputRef = [
                { name: 'data', type: WorkflowStorageType.S3, output: { mountPath: '/mnt/out' } }
            ];

            await test.step('Verify 3-stage S3 DAG with non-root read-only process and post-completion spec', async () => {
                const wf = await submitCpuAndTrack('wf-s3-dag', {
                    storage: s3Storage,
                    groups: [
                        {
                            name: 'fetch',
                            tasks: [
                                workflowUtils.buildPythonTask(
                                    'fetch',
                                    workflowUtils.buildS3StageScript('fetch'),
                                    {
                                        storageRef: s3OutputRef
                                    }
                                )
                            ]
                        },
                        {
                            name: 'process',
                            dependsOn: ['fetch'],
                            tasks: [
                                workflowUtils.buildPythonTask(
                                    'process',
                                    workflowUtils.buildS3StageScript('process', 'fetch', true),
                                    {
                                        security: {
                                            uidGidSource: UidGidSource.Custom,
                                            runAsUid: 1000,
                                            runAsGid: 1000,
                                            runAsNonRoot: true
                                        },
                                        storageRef: [
                                            {
                                                name: 'data',
                                                type: WorkflowStorageType.S3,
                                                inputs: [
                                                    {
                                                        group: 'fetch',
                                                        task: 'fetch',
                                                        mountPath: '/mnt/in/fetch'
                                                    }
                                                ],
                                                output: { mountPath: '/mnt/out' }
                                            }
                                        ]
                                    }
                                )
                            ]
                        },
                        {
                            name: 'aggregate',
                            dependsOn: ['process'],
                            tasks: [
                                workflowUtils.buildPythonTask(
                                    'aggregate',
                                    workflowUtils.buildS3StageScript('aggregate', 'process'),
                                    {
                                        storageRef: [
                                            {
                                                name: 'data',
                                                type: WorkflowStorageType.S3,
                                                inputs: [
                                                    {
                                                        group: 'process',
                                                        task: 'process',
                                                        mountPath: '/mnt/in/process'
                                                    }
                                                ]
                                            }
                                        ]
                                    }
                                )
                            ]
                        }
                    ]
                });

                await workloadsUtilsV2.waitForWorkloadsPhase([wf.workloadId], Phase.Completed, 240);

                const { body: fetched } = await workflowUtils.getWorkflow(wf.workloadId);
                expect(fetched.spec?.groups).toHaveLength(3);
                expect(fetched.spec?.storage?.s3?.[0]?.bucket).toBe(minio.bucket);
            });

            await test.step('Verify empty upstream output creates empty folder for downstream', async () => {
                const wfEmpty = await submitCpuAndTrack('wf-s3-empty', {
                    storage: s3Storage,
                    groups: [
                        {
                            name: 'empty-producer',
                            tasks: [
                                workflowUtils.buildShellTask('producer', 'echo NO_OUTPUT', {
                                    storageRef: s3OutputRef
                                })
                            ]
                        },
                        {
                            name: 'empty-consumer',
                            dependsOn: ['empty-producer'],
                            tasks: [
                                workflowUtils.buildShellTask(
                                    'consumer',
                                    'test -d /mnt/in/p && test -z "$(ls -A /mnt/in/p)"',
                                    {
                                        storageRef: [
                                            {
                                                name: 'data',
                                                type: WorkflowStorageType.S3,
                                                inputs: [
                                                    {
                                                        group: 'empty-producer',
                                                        task: 'producer',
                                                        mountPath: '/mnt/in/p'
                                                    }
                                                ]
                                            }
                                        ]
                                    }
                                )
                            ]
                        }
                    ]
                });

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfEmpty.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );
            });

            await test.step('Verify existing S3 directory succeeds and missing directory fails', async () => {
                const settled = await Promise.allSettled([
                    submitCpuAndTrack('wf-s3-exist', {
                        storage: s3Storage,
                        groups: [
                            {
                                name: 'read-existing',
                                tasks: [
                                    workflowUtils.buildShellTask('reader', 'test -f /mnt/in/seed.txt', {
                                        storageRef: [
                                            {
                                                name: 'data',
                                                type: WorkflowStorageType.S3,
                                                inputs: [
                                                    {
                                                        directory: 'existing-dir',
                                                        mountPath: '/mnt/in'
                                                    }
                                                ]
                                            }
                                        ]
                                    })
                                ]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-s3-missing', {
                        storage: s3Storage,
                        groups: [
                            {
                                name: 'read-missing',
                                tasks: [
                                    workflowUtils.buildShellTask('reader', 'ls /mnt/in', {
                                        storageRef: [
                                            {
                                                name: 'data',
                                                type: WorkflowStorageType.S3,
                                                inputs: [
                                                    {
                                                        directory: 'does-not-exist',
                                                        mountPath: '/mnt/in'
                                                    }
                                                ]
                                            }
                                        ]
                                    })
                                ]
                            }
                        ]
                    })
                ]);

                const rejected = settled.find((r): r is PromiseRejectedResult => r.status === 'rejected');

                if (rejected) {
                    throw rejected.reason;
                }

                const [wfExist, wfMissing] = settled.map(
                    (r) => (r as PromiseFulfilledResult<Workflow>).value
                );

                await Promise.all([
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfExist.workloadId],
                        Phase.Completed,
                        PHASE_TIMEOUT_SEC
                    ),
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfMissing.workloadId],
                        Phase.Failed,
                        PHASE_TIMEOUT_SEC
                    )
                ]);
            });
        });

        test('Run simulator and policy through native hostnames and lead completion (T6740989)', async () => {
            let wf: Workflow;

            await test.step('Submit collect-style workflow with leader=simulator and long-running policy', async () => {
                wf = await submitCpuAndTrack('wf-sim-policy', {
                    groups: [
                        {
                            name: 'sim-group',
                            leader: 'simulator',
                            tasks: [
                                workflowUtils.buildPythonTask(
                                    'policy',
                                    workflowUtils.buildPeerHttpScript('policy', 8080, [], 180),
                                    {}
                                ),
                                workflowUtils.buildPythonTask(
                                    'simulator',
                                    workflowUtils.buildPeerHttpScript('simulator', 8081, [
                                        ['RUNAI_HOST_POLICY', 8080]
                                    ]),
                                    {}
                                )
                            ]
                        },
                        {
                            name: 'collect',
                            dependsOn: ['sim-group'],
                            tasks: [workflowUtils.buildShellTask('collect', 'echo COLLECTED')]
                        }
                    ]
                });
            });

            await test.step('Verify simulator completes, stops policy, and collect runs to completion', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wf.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'collect(1).collect')?.status ===
                            WorkflowProgressEntryStatus.Completed &&
                        list.find((e) => e.path === 'sim-group(1).policy')?.status ===
                            WorkflowProgressEntryStatus.Completed &&
                        list.find((e) => e.path === 'sim-group(1).policy')?.message ===
                            'Stopped when the leader ended.',
                    'Wait for collect and leader-stopped policy entry in /progress',
                    60
                );
                expect(entries.find((e) => e.path === 'sim-group(1).simulator')?.status).toBe(
                    WorkflowProgressEntryStatus.Completed
                );

                const policyEntry = entries.find((e) => e.path === 'sim-group(1).policy');
                expect(policyEntry).toBeDefined();
                expect(policyEntry?.status).toBe(WorkflowProgressEntryStatus.Completed);
                expect(policyEntry?.message).toBe('Stopped when the leader ended.');
            });
        });

        test('Use the lead result even when another task has failed (T6740994)', async () => {
            let wfPass: Workflow;
            let wfFail: Workflow;

            await test.step('Submit lead-wins-pass and lead-fails workflows', async () => {
                [wfPass, wfFail] = await Promise.all([
                    submitCpuAndTrack('wf-lead-pass', {
                        groups: [
                            {
                                name: 'g1',
                                leader: 'lead',
                                tasks: [
                                    workflowUtils.buildShellTask('lead', 'sleep 6; echo LEAD_OK'),
                                    workflowUtils.buildShellTask('worker-a', 'exit 7')
                                ]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-lead-fail', {
                        groups: [
                            {
                                name: 'g1',
                                leader: 'lead',
                                tasks: [
                                    workflowUtils.buildShellTask('lead', 'sleep 3; exit 7'),
                                    workflowUtils.buildShellTask('worker-a', 'sleep 60')
                                ]
                            }
                        ]
                    })
                ]);
            });

            await test.step('Verify lead success completes group and lead failure fails group', async () => {
                await Promise.all([
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfPass.workloadId],
                        Phase.Completed,
                        PHASE_TIMEOUT_SEC
                    ),
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfFail.workloadId],
                        Phase.Failed,
                        PHASE_TIMEOUT_SEC
                    )
                ]);
            });
        });

        test('Synchronize group task commands after preparation (explicitly enabled and default) (T6740993)', async () => {
            let wfSync: Workflow;
            let wfTimeout: Workflow;

            await test.step('Submit synchronizedStart enabled=true and timeout=15 workflows', async () => {
                [wfSync, wfTimeout] = await Promise.all([
                    submitCpuAndTrack('wf-sync-on', {
                        groups: [
                            {
                                name: 'g1',
                                synchronizedStart: { enabled: true },
                                tasks: [
                                    workflowUtils.buildShellTask('fast-a', 'echo FAST_A'),
                                    workflowUtils.buildShellTask('fast-b', 'echo FAST_B'),
                                    workflowUtils.buildShellTask('slow-c', 'echo SLOW_C')
                                ]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-sync-timeout', {
                        groups: [
                            {
                                name: 'g1',
                                leader: 'fast',
                                synchronizedStart: { enabled: true, timeoutSeconds: 15 },
                                tasks: [
                                    workflowUtils.buildShellTask('fast', 'echo FAST'),
                                    workflowUtils.buildShellTask('never-ready', 'sleep 60', {
                                        image: 'invalid.local/does-not-exist:1'
                                    })
                                ]
                            }
                        ]
                    })
                ]);
            });

            await test.step('Verify synchronized group completes cleanly', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfSync.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );
            });

            await test.step('Verify synchronizedStart timeout triggers failure with timeout message when peer is delayed', async () => {
                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfTimeout.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'g1(1).fast')?.status ===
                        WorkflowProgressEntryStatus.Failed,
                    'Wait for fast task to fail on synchronizedStart timeout in /progress',
                    90
                );

                const fastEntry = entries.find((e) => e.path === 'g1(1).fast');
                expect(fastEntry?.status).toBe(WorkflowProgressEntryStatus.Failed);
                expect(fastEntry?.message ?? '').toMatch(/synchroniz|timeout/i);
            });
        });

        test('Allow independent command start when synchronization is disabled (T6741011)', async () => {
            let wf: Workflow;

            await test.step('Submit group with synchronizedStart.enabled=false and unready peer', async () => {
                wf = await submitCpuAndTrack('wf-sync-off', {
                    groups: [
                        {
                            name: 'g1',
                            synchronizedStart: { enabled: false },
                            tasks: [
                                workflowUtils.buildShellTask('fast', 'echo FAST_DONE'),
                                workflowUtils.buildShellTask('slow', 'sleep 60', {
                                    image: 'invalid.local/does-not-exist:1'
                                })
                            ]
                        }
                    ]
                });
            });

            await test.step('Verify fast task completes while unready peer is still not completed', async () => {
                const entries = await workflowUtils.waitForWorkflowProgress(
                    wf.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'g1(1).fast')?.status ===
                        WorkflowProgressEntryStatus.Completed,
                    'Wait for fast task to complete independently while slow peer is unready',
                    90
                );

                expect(entries.find((e) => e.path === 'g1(1).fast')?.status).toBe(
                    WorkflowProgressEntryStatus.Completed
                );
                expect(entries.find((e) => e.path === 'g1(1).slow')?.status).not.toBe(
                    WorkflowProgressEntryStatus.Completed
                );
            });
        });

        test('Cancel queued and running workflows while retaining status and logs (T6740999)', async () => {
            const cancelMarker = 'BEFORE_CANCEL';
            let wfRunning: Workflow;
            let wfPending: Workflow;
            let t1PodName: string | undefined;

            await test.step('Submit running workflow and unschedulable pending workflow', async () => {
                const settled = await Promise.allSettled([
                    submitCpuAndTrack('wf-cancel-run', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [workflowUtils.buildShellTask('t1', `echo ${cancelMarker}; sleep 120`)]
                            },
                            {
                                name: 'g2',
                                dependsOn: ['g1'],
                                tasks: [workflowUtils.buildShellTask('t2', 'echo SHOULD_NOT_RUN')]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-cancel-pend', {
                        compute: [workflowUtils.buildGpuCompute(999)],
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'echo NEVER_RUN', {
                                        computeRef: 'gpu'
                                    })
                                ]
                            }
                        ]
                    })
                ]);

                const rejected = settled.find((r): r is PromiseRejectedResult => r.status === 'rejected');

                if (rejected) {
                    throw rejected.reason;
                }

                [wfRunning, wfPending] = settled.map((r) => (r as PromiseFulfilledResult<Workflow>).value);

                await Promise.all([
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfRunning.workloadId],
                        Phase.Running,
                        PHASE_TIMEOUT_SEC
                    ),
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfPending.workloadId],
                        Phase.Pending,
                        PHASE_TIMEOUT_SEC
                    )
                ]);
            });

            await test.step('Verify running pod logs contain marker before cancellation', async () => {
                const runEntries = await workflowUtils.waitForWorkflowProgress(
                    wfRunning.workloadId,
                    (list) => Boolean(list.find((e) => e.path === 'g1(1).t1')?.podId),
                    'Wait for running podId in /progress',
                    60
                );

                const t1PodUid = runEntries.find((e) => e.path === 'g1(1).t1')?.podId;
                const pods = await workflowUtils.listWorkflowPods(projectNs, wfRunning.name);
                t1PodName = pods.find((p) => p.metadata?.uid === t1PodUid)?.metadata?.name;
                expect(t1PodName).toBeDefined();

                let podLog = '';
                await waitUtils.waitForCondition(
                    async () => {
                        podLog = await kubeCli.CoreV1Api.readNamespacedPodLog({
                            name: t1PodName as string,
                            namespace: projectNs,
                            container: 'main'
                        }).catch(() => '');

                        return podLog.includes(cancelMarker);
                    },
                    `Wait for ${cancelMarker} in pod ${t1PodName} logs before cancel`,
                    true,
                    30,
                    2
                );

                expect(podLog).toContain(cancelMarker);
            });

            await test.step('Cancel both workflows and verify Stopped status', async () => {
                await Promise.all([
                    workflowUtils.cancelWorkflow(wfRunning.workloadId),
                    workflowUtils.cancelWorkflow(wfPending.workloadId)
                ]);

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfRunning.workloadId, wfPending.workloadId],
                    Phase.Stopped,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfRunning.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'g1(1).t1')?.status ===
                        WorkflowProgressEntryStatus.Stopped,
                    'Wait for canceled task t1 to show Stopped in /progress',
                    60
                );

                expect(entries.find((e) => e.path === 'g1(1).t1')?.status).toBe(
                    WorkflowProgressEntryStatus.Stopped
                );

                expect(entries.find((e) => e.path === 'g2')?.status).toBe(
                    WorkflowProgressEntryStatus.NotStarted
                );

                const retainedLog = await kubeCli.CoreV1Api.readNamespacedPodLog({
                    name: t1PodName as string,
                    namespace: projectNs,
                    container: 'main'
                });

                expect(retainedLog).toContain(cancelMarker);
            });
        });
    });
});
