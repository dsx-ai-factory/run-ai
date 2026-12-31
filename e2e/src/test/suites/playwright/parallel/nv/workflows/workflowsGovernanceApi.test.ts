/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import {
    credentialUtils,
    dataSourcesUtils,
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
import { Scope } from '../../../../../../modules/api/apis/assetsApi';
import { Project } from '../../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { PhaseReason } from '../../../../../../modules/api/apis/workloadsApi/generated/model/phaseReason';
import {
    ImagePullPolicy,
    Workflow,
    WorkflowProgressEntryStatus,
    WorkflowProgressEntryType,
    WorkflowSpecSpec
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';
import { kubeCli } from '../../../../../../modules/cli';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(`Native Workflow Governance, Options & Security API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`, function () {
        const PHASE_TIMEOUT_SEC = 120;
        let defaultNodePoolId: string;
        let defaultNodePoolName: string;
        let project: Project;
        let projectNs: string;
        let createdWorkflowIds: string[] = [];
        let createdConfigMaps: string[] = [];
        let createdSecrets: string[] = [];
        let createdRegistryAssetIds: string[] = [];
        let createdProjectIds: string[] = [];

        const track = (id: string): string => {
            createdWorkflowIds.push(id);
            return id;
        };
        const untrack = (id: string): void => {
            createdWorkflowIds = createdWorkflowIds.filter((item) => item !== id);
        };
        const submitCpuAndTrack = async (
            prefix: string,
            spec: WorkflowSpecSpec,
            targetProject = project
        ): Promise<Workflow> => {
            const wf = await workflowUtils.createWorkflow(
                objectGenerator.generateNameByPrefix(prefix),
                flowRootState.cluster.uuid,
                String(targetProject.id),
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
                name: objectGenerator.generateNameByPrefix('nw-gov'),
                clusterId: flowRootState.cluster.uuid,
                resources: [
                    { nodePool: { id: defaultNodePoolId, name: defaultNodePoolName }, gpu: { deserved: 8 } }
                ]
            });
            projectNs = project.requestedNamespace || `runai-${project.name}`;
        });

        test.beforeEach(() => {
            createdWorkflowIds = [];
            createdConfigMaps = [];
            createdSecrets = [];
            createdRegistryAssetIds = [];
            createdProjectIds = [];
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
            const resourceCleanups = await Promise.allSettled([
                ...createdConfigMaps.map((name) => kubeCli.deleteConfigMap({ name, namespace: projectNs })),
                ...createdSecrets.map((name) => kubeCli.deleteSecret(name, projectNs)),
                ...createdRegistryAssetIds.map((id) => credentialUtils.deleteDockerRegistryAsset(id)),
                ...createdProjectIds.map((id) => orgUnitUtils.deleteProject(id))
            ]);
            resourceCleanups.forEach((res) => {
                if (res.status === 'rejected') {
                    logger.warn(`Failed resource cleanup: ${res.reason}`);
                }
            });
            createdWorkflowIds = [];
            createdConfigMaps = [];
            createdSecrets = [];
            createdRegistryAssetIds = [];
            createdProjectIds = [];
        });

        test.afterAll(async () => {
            if (project?.id) {
                await orgUnitUtils
                    .deleteProject(project.id)
                    .catch((e) => logger.error('Cleanup project failed', e));
            }
        });

        test('Interpret configured exit codes as success, failure, or retry and honor retry limits (T6740996)', async () => {
            let wfOk: Workflow;
            let wfFail: Workflow;
            let wfRetry: Workflow;

            await test.step('Submit workflows for successExitCodes=7, unmapped exit 7, and retry on exit 7', async () => {
                const settled = await Promise.allSettled([
                    submitCpuAndTrack('wf-exit-ok', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'exit 7', {
                                        successExitCodes: [{ from: 7, to: 7 }]
                                    })
                                ]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-exit-fail', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [workflowUtils.buildShellTask('t1', 'exit 7', { retry: { limit: 0 } })]
                            }
                        ]
                    }),
                    submitCpuAndTrack('wf-exit-retry', {
                        groups: [
                            {
                                name: 'g1',
                                tasks: [
                                    workflowUtils.buildShellTask('t1', 'exit 7', {
                                        retry: { limit: 2, onExitCodes: [{ from: 7, to: 7 }] }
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

                [wfOk, wfFail, wfRetry] = settled.map((r) => (r as PromiseFulfilledResult<Workflow>).value);
            });

            await test.step('Wait for all three workflows to reach expected terminal phases', async () => {
                await Promise.all([
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfOk.workloadId],
                        Phase.Completed,
                        PHASE_TIMEOUT_SEC
                    ),
                    workloadsUtilsV2.waitForWorkloadsPhase(
                        [wfFail.workloadId, wfRetry.workloadId],
                        Phase.Failed,
                        PHASE_TIMEOUT_SEC
                    )
                ]);
            });

            await test.step('Verify retry workflow recorded 3 attempts triggered by exit code 7', async () => {
                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfRetry.workloadId,
                    (list) =>
                        list.filter((e) => e.type === WorkflowProgressEntryType.Task && e.name === 't1')
                            .length === 3,
                    'Wait for all 3 retry attempts of task t1 to appear in /progress',
                    60
                );

                const attempts = entries.filter(
                    (e) => e.type === WorkflowProgressEntryType.Task && e.name === 't1'
                );
                expect(attempts).toHaveLength(3);
                expect(attempts[0].exitCode).toBe(7);
                expect(attempts[1].exitCode).toBe(7);

                const failEntries = await workflowUtils.getAllWorkflowProgressEntries(wfFail.workloadId);
                expect(
                    failEntries.filter((e) => e.type === WorkflowProgressEntryType.Task && e.name === 't1')
                ).toHaveLength(1);
            });
        });

        test('Use registry, storage and generic Secret references without exposing values (T6741004)', async () => {
            const secretName = objectGenerator.generateNameByPrefix('wf-sec');
            const pullSecretAssetName = objectGenerator.generateNameByPrefix('wf-reg');
            let pullSecretName = '';
            let wf: Workflow;

            await test.step('Create generic and registry Secret fixtures in project namespace', async () => {
                await kubeCli.createSecret(secretName, projectNs, {
                    token: Buffer.from('super-secret-val').toString('base64')
                });
                createdSecrets.push(secretName);

                const regAsset = await credentialUtils.createDockerRegistryAsset({
                    meta: { name: pullSecretAssetName, scope: Scope.Project, projectId: Number(project.id) },
                    spec: {
                        user: 'reg-user',
                        password: 'reg-secret-password',
                        url: 'https://index.docker.io/v1/'
                    }
                });
                createdRegistryAssetIds.push(regAsset.meta.id);

                pullSecretName = regAsset.clusterInfo?.resources?.[0]?.name as string;
                expect(pullSecretName).toBeTruthy();

                await waitUtils.waitForSecret(pullSecretName, projectNs);
            });

            await test.step('Submit workflow referencing imagePullSecrets, secret env, and secretVolume', async () => {
                wf = await submitCpuAndTrack('wf-secrets', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask(
                                    'secret-task',
                                    'test -n "$SECRET_ENV" && test -f /mnt/sec/token',
                                    {
                                        imagePullPolicy: ImagePullPolicy.IfNotPresent,
                                        imagePullSecrets: [{ name: pullSecretName }],
                                        environmentVariables: [
                                            { name: 'SECRET_ENV', secret: { name: secretName, key: 'token' } }
                                        ],
                                        storage: {
                                            secretVolume: [{ secret: secretName, mountPath: '/mnt/sec' }]
                                        }
                                    }
                                )
                            ]
                        }
                    ]
                });

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );
            });

            await test.step('Verify Secret references exist on Pod and plaintext is not exposed', async () => {
                const { body: fetched } = await workflowUtils.getWorkflow(wf.workloadId);
                expect(JSON.stringify(fetched)).not.toContain('super-secret-val');

                const pods = await workflowUtils.listWorkflowPods(projectNs, wf.name);
                expect(pods.length).toBeGreaterThan(0);
                expect(JSON.stringify(pods)).not.toContain('super-secret-val');
                expect(JSON.stringify(pods)).not.toContain('reg-secret-password');
                expect(pods[0]?.spec?.imagePullSecrets?.some((s) => s.name === pullSecretName)).toBe(true);
            });
        });

        test('Honor per-task CPU options, metadata, environment and mounted volumes (T6741015)', async () => {
            let cmName = '';
            const secretName = objectGenerator.generateNameByPrefix('wf-sec');
            let wfId = '';

            await test.step('Create ConfigMap and Secret fixtures in project namespace', async () => {
                const cmMeta = await dataSourcesUtils.createConfigMapResource('wf-cm', projectNs);
                cmName = cmMeta.name as string;
                createdConfigMaps.push(cmName);

                await kubeCli.createSecret(secretName, projectNs, {
                    token: Buffer.from('super-secret-val').toString('base64')
                });

                createdSecrets.push(secretName);
            });

            await test.step('Submit workflow with configured task options and unconfigured sibling', async () => {
                const wf = await submitCpuAndTrack('wf-opts', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask(
                                    'configured',
                                    'test "$(pwd)" = "/tmp/work" && test "$CUSTOM_ENV" = "hello" && test -f /mnt/cm/key1 && test -f /mnt/sec/token && touch /mnt/scratch/ok',
                                    {
                                        workingDir: '/tmp/work',
                                        labels: [{ name: 'qa-task', value: 'configured' }],
                                        annotations: [{ name: 'qa-note', value: 'yes' }],
                                        environmentVariables: [
                                            { name: 'CUSTOM_ENV', value: 'hello' },
                                            { name: 'SECRET_ENV', secret: { name: secretName, key: 'token' } }
                                        ],
                                        storage: {
                                            configMapVolume: [{ configMap: cmName, mountPath: '/mnt/cm' }],
                                            secretVolume: [{ secret: secretName, mountPath: '/mnt/sec' }],
                                            emptyDirVolume: [{ name: 'scratch', path: '/mnt/scratch' }]
                                        }
                                    }
                                ),
                                workflowUtils.buildShellTask(
                                    'sibling',
                                    'test -z "$CUSTOM_ENV" && test ! -d /mnt/cm'
                                )
                            ]
                        }
                    ]
                });
                wfId = wf.workloadId;
            });

            await test.step('Verify completion, pod metadata isolation, and Secret non-exposure', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase([wfId], Phase.Completed, PHASE_TIMEOUT_SEC);

                const { body: fetched } = await workflowUtils.getWorkflow(wfId);
                expect(JSON.stringify(fetched)).not.toContain('super-secret-val');

                const pods = await workflowUtils.listWorkflowPods(projectNs, fetched.name);
                const cfgPod = pods.find(
                    (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'configured'
                );
                const sibPod = pods.find((p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'sibling');

                expect(cfgPod).toBeDefined();
                expect(sibPod).toBeDefined();
                expect(cfgPod?.metadata?.labels?.['qa-task']).toBe('configured');
                expect(cfgPod?.metadata?.annotations?.['qa-note']).toBe('yes');
                expect(sibPod?.metadata?.labels?.['qa-task']).toBeUndefined();
                expect(sibPod?.metadata?.annotations?.['qa-note']).toBeUndefined();
            });
        });

        test('Apply project quota and resource accounting to workflow tasks (T6741005)', async () => {
            let quotaProject: Project;
            let wf1Id = '';
            let wf2Id = '';

            await test.step('Create 1-GPU quota project', async () => {
                quotaProject = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateNameByPrefix('nw-quota'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        {
                            nodePool: { id: defaultNodePoolId, name: defaultNodePoolName },
                            gpu: { deserved: 1, limit: 1 }
                        }
                    ]
                });

                createdProjectIds.push(quotaProject.id);
            });

            await test.step('Submit 1-GPU workflow and verify it runs within 1-GPU quota', async () => {
                const wf1 = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-q1'),
                    flowRootState.cluster.uuid,
                    String(quotaProject.id),
                    workflowUtils.buildSingleGroupSpec(
                        defaultNodePoolName,
                        [workflowUtils.buildShellTask('t1', 'sleep 120', { computeRef: 'gpu' })],
                        true
                    )
                );

                wf1Id = track(wf1.workloadId);
                await workloadsUtilsV2.waitForWorkloadsPhase([wf1Id], Phase.Running, PHASE_TIMEOUT_SEC);
            });

            await test.step('Submit second 1-GPU workflow and verify it stays Pending with OverLimit reason', async () => {
                const wf2 = await workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix('wf-q2'),
                    flowRootState.cluster.uuid,
                    String(quotaProject.id),
                    workflowUtils.buildSingleGroupSpec(
                        defaultNodePoolName,
                        [workflowUtils.buildShellTask('t1', 'echo UNBLOCKED', { computeRef: 'gpu' })],
                        true
                    )
                );

                wf2Id = track(wf2.workloadId);
                const pendingWf = await workloadsUtilsV2.waitForWorkloadPendingReason(
                    wf2Id,
                    [PhaseReason.OverLimit, PhaseReason.NonPreemptibleOverQuota],
                    60
                );

                expect(pendingWf.phaseReason).toBe(PhaseReason.OverLimit);
            });

            await test.step('Delete first workflow and verify second workflow unblocks and completes', async () => {
                await workflowUtils.deleteWorkflow(wf1Id);
                untrack(wf1Id);
                await workloadsUtilsV2.waitForWorkloadsPhase([wf2Id], Phase.Completed, PHASE_TIMEOUT_SEC);
            });
        });

        test('Enforce workflow permissions for Viewer role (T6741006)', async () => {
            const viewerToken = flowRootState.users.viewer.accessToken;
            let wfId = '';

            await test.step('Create workflow as admin', async () => {
                const wf = await submitCpuAndTrack('wf-perm', {
                    groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 60')] }]
                });
                wfId = wf.workloadId;
            });

            await test.step('Verify Viewer can read workflow and progress', async () => {
                expect((await workflowUtils.getWorkflow(wfId, viewerToken)).response.statusCode).toBe(
                    StatusCodes.OK
                );

                expect(
                    (await workflowUtils.getWorkflowProgress(wfId, undefined, undefined, viewerToken))
                        .response.statusCode
                ).toBe(StatusCodes.OK);
            });

            await test.step('Verify Viewer is denied create and delete', async () => {
                const createErr = await workflowUtils.extractHttpError(() =>
                    workflowUtils.submitWorkflow(
                        {
                            name: objectGenerator.generateNameByPrefix('wf-deny'),
                            clusterId: flowRootState.cluster.uuid,
                            projectId: String(project.id),
                            spec: workflowUtils.buildSingleGroupSpec(defaultNodePoolName, [
                                workflowUtils.buildShellTask('t1', 'echo x')
                            ])
                        },
                        viewerToken
                    )
                );

                expect([StatusCodes.FORBIDDEN, StatusCodes.NOT_FOUND]).toContain(createErr.statusCode);

                const deleteErr = await workflowUtils.extractHttpError(() =>
                    workflowUtils.deleteWorkflow(wfId, viewerToken)
                );

                expect([StatusCodes.FORBIDDEN, StatusCodes.NOT_FOUND]).toContain(deleteErr.statusCode);
            });
        });

        test('Run allowed privileged and host-network workflow tasks (T6741009)', async () => {
            let wf: Workflow;

            await test.step('Submit workflow with privileged/hostNetwork/hostIpc task and normal sibling', async () => {
                wf = await submitCpuAndTrack('wf-hostnet', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask('net-task', 'echo OK', {
                                    security: { privileged: true, hostNetwork: true, hostIpc: true }
                                }),
                                workflowUtils.buildShellTask('normal-task', 'echo OK')
                            ]
                        }
                    ]
                });

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );
            });

            await test.step('Verify privileged, hostNetwork, and ClusterFirstWithHostNet apply only to net-task', async () => {
                const pods = await workflowUtils.listWorkflowPods(projectNs, wf.name);
                const netPod = pods.find((p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'net-task');
                const normalPod = pods.find(
                    (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'normal-task'
                );

                expect(netPod).toBeDefined();
                expect(normalPod).toBeDefined();

                const netMain = netPod?.spec?.containers?.find((c) => c.name === 'main');
                const normalMain = normalPod?.spec?.containers?.find((c) => c.name === 'main');

                expect(netMain).toBeDefined();
                expect(normalMain).toBeDefined();
                expect(netMain?.securityContext?.privileged).toBe(true);
                expect(netPod?.spec?.hostNetwork).toBe(true);
                expect(netPod?.spec?.dnsPolicy).toBe('ClusterFirstWithHostNet');
                expect(normalMain?.securityContext?.privileged).toBeFalsy();
                expect(normalPod?.spec?.hostNetwork).toBeFalsy();
            });
        });

        test('Restart the group when its deciding task retries (T6740997)', async () => {
            let wf: Workflow;

            await test.step('Submit leader group with synchronizedStart and retry on exit code 6', async () => {
                wf = await submitCpuAndTrack('wf-lead-restart', {
                    groups: [
                        {
                            name: 'g1',
                            leader: 'lead',
                            synchronizedStart: { enabled: true },
                            tasks: [
                                workflowUtils.buildShellTask('lead', 'sleep 3; exit 6', {
                                    retry: { limit: 1, onExitCodes: [{ from: 6, to: 6 }] }
                                }),
                                workflowUtils.buildShellTask('worker', 'sleep 60')
                            ]
                        }
                    ]
                });
            });

            await test.step('Verify both lead and worker get new Pod UIDs on attempt 2 and old pods terminate', async () => {
                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Failed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wf.workloadId,
                    (list) =>
                        list.filter((e) => e.type === WorkflowProgressEntryType.Task && e.name === 'lead')
                            .length === 2 &&
                        list.filter((e) => e.type === WorkflowProgressEntryType.Task && e.name === 'worker')
                            .length === 2,
                    'Wait for 2 attempts of both lead and worker in /progress',
                    60
                );

                for (const taskName of ['lead', 'worker']) {
                    const attempts = entries.filter(
                        (e) => e.type === WorkflowProgressEntryType.Task && e.name === taskName
                    );

                    expect(attempts[0].podId).toBeTruthy();
                    expect(attempts[1].podId).toBeTruthy();
                    expect(attempts[0].podId).not.toBe(attempts[1].podId);
                }
            });
        });

        test('Restart a no-lead group when a task reschedules or its pod is deleted (T6741023)', async () => {
            await test.step('Verify reschedule on one task stops sibling and restarts whole no-lead group', async () => {
                const wfResched = await submitCpuAndTrack('wf-nolead-resched', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask('t1', 'sleep 3; exit 7', {
                                    retry: { limit: 1, onExitCodes: [{ from: 7, to: 7 }] }
                                }),
                                workflowUtils.buildShellTask('t2', 'sleep 60')
                            ]
                        }
                    ]
                });

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wfResched.workloadId],
                    Phase.Failed,
                    PHASE_TIMEOUT_SEC
                );

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfResched.workloadId,
                    (list) =>
                        list.filter((e) => e.type === WorkflowProgressEntryType.Task && e.name === 't2')
                            .length === 2,
                    'Wait for t2 to be restarted with 2 attempts in /progress',
                    60
                );

                const t2Attempts = entries.filter(
                    (e) => e.type === WorkflowProgressEntryType.Task && e.name === 't2'
                );

                expect(t2Attempts[0].podId).toBeTruthy();
                expect(t2Attempts[1].podId).toBeTruthy();
                expect(t2Attempts[0].podId).not.toBe(t2Attempts[1].podId);
            });

            await test.step('Verify deleting one task pod stops sibling and restarts whole no-lead group', async () => {
                const wfPodDel = await submitCpuAndTrack('wf-nolead-poddel', {
                    groups: [
                        {
                            name: 'g1',
                            tasks: [
                                workflowUtils.buildShellTask('t1', 'sleep 120', { retry: { limit: 1 } }),
                                workflowUtils.buildShellTask('t2', 'sleep 120')
                            ]
                        }
                    ]
                });

                const runningEntries = await workflowUtils.waitForWorkflowProgress(
                    wfPodDel.workloadId,
                    (list) => {
                        const t1 = list.find((e) => e.path === 'g1(1).t1');
                        const t2 = list.find((e) => e.path === 'g1(1).t2');

                        return (
                            t1?.status === WorkflowProgressEntryStatus.Running &&
                            Boolean(t1?.podId) &&
                            t2?.status === WorkflowProgressEntryStatus.Running &&
                            Boolean(t2?.podId)
                        );
                    },
                    'Wait for g1(1).t1 and g1(1).t2 to reach Running with podId in /progress',
                    90
                );

                const t1PodUid = runningEntries.find((e) => e.path === 'g1(1).t1')?.podId;
                const pods = await workflowUtils.listWorkflowPods(projectNs, wfPodDel.name);
                const t1Pod = pods.find((p) => p.metadata?.uid === t1PodUid);
                expect(t1Pod?.metadata?.name).toBeDefined();

                await kubeCli.deletePod(t1Pod?.metadata?.name as string, projectNs);

                const entries = await workflowUtils.waitForWorkflowProgress(
                    wfPodDel.workloadId,
                    (list) => {
                        const t2Entries = list.filter(
                            (e) => e.type === WorkflowProgressEntryType.Task && e.name === 't2'
                        );

                        return (
                            t2Entries.length === 2 &&
                            t2Entries[0].status !== WorkflowProgressEntryStatus.Running &&
                            t2Entries.every((e) => Boolean(e.podId))
                        );
                    },
                    'Wait for t2 attempt 1 to stop and attempt 2 to start with podId after t1 pod deletion',
                    90
                );

                const t2Attempts = entries.filter(
                    (e) => e.type === WorkflowProgressEntryType.Task && e.name === 't2'
                );

                expect([WorkflowProgressEntryStatus.Failed, WorkflowProgressEntryStatus.Stopped]).toContain(
                    t2Attempts[0].status
                );
                expect(t2Attempts[0].podId).toBeTruthy();
                expect(t2Attempts[1].podId).toBeTruthy();
                expect(t2Attempts[0].podId).not.toBe(t2Attempts[1].podId);
            });
        });

        test('Retry a non-lead task without restarting healthy peers (T6741012)', async () => {
            const retryMarker = 'WORKER_TRY';
            let wf: Workflow;

            await test.step('Submit leader group where non-lead worker-a retries in-place', async () => {
                wf = await submitCpuAndTrack('wf-nonlead-retry', {
                    groups: [
                        {
                            name: 'g1',
                            leader: 'lead',
                            tasks: [
                                workflowUtils.buildShellTask('lead', 'sleep 25; echo LEAD_DONE'),
                                workflowUtils.buildShellTask('worker-a', `echo ${retryMarker}; exit 7`, {
                                    retry: { limit: 1, onExitCodes: [{ from: 7, to: 7 }] }
                                }),
                                workflowUtils.buildShellTask('worker-b', 'sleep 25; echo WB_DONE')
                            ]
                        }
                    ]
                });
            });

            await test.step('Verify worker-a retried in-place (1 attempt/Pod UID) and logs show rerun', async () => {
                await workflowUtils.waitForWorkflowProgress(
                    wf.workloadId,
                    (list) =>
                        list.find((e) => e.path === 'g1(1).worker-a')?.status ===
                        WorkflowProgressEntryStatus.Failed,
                    'Wait for non-lead worker-a to exhaust in-place retry while lead is running',
                    90
                );

                const entries = await workflowUtils.getAllWorkflowProgressEntries(wf.workloadId);
                const workerAAttempts = entries.filter(
                    (e) => e.type === WorkflowProgressEntryType.Task && e.name === 'worker-a'
                );
                const workerBAttempts = entries.filter(
                    (e) => e.type === WorkflowProgressEntryType.Task && e.name === 'worker-b'
                );
                expect(workerAAttempts).toHaveLength(1);
                expect(workerBAttempts).toHaveLength(1);

                const workerAPodId = workerAAttempts[0]?.podId as string;
                expect(workerAPodId).toBeTruthy();

                const wfPods = await workflowUtils.listWorkflowPods(projectNs, wf.name);
                const workerAPod = wfPods.find((p) => p.metadata?.uid === workerAPodId);
                expect(workerAPod?.metadata?.name).toBeDefined();

                const logText = await kubeCli.CoreV1Api.readNamespacedPodLog({
                    name: workerAPod?.metadata?.name as string,
                    namespace: projectNs,
                    container: 'main'
                });

                expect(logText.split(retryMarker).length - 1).toBe(2);

                await workloadsUtilsV2.waitForWorkloadsPhase(
                    [wf.workloadId],
                    Phase.Completed,
                    PHASE_TIMEOUT_SEC
                );

                const finalEntries = await workflowUtils.getAllWorkflowProgressEntries(wf.workloadId);

                for (const peer of ['lead', 'worker-b']) {
                    const peerAttempts = finalEntries.filter(
                        (e) => e.type === WorkflowProgressEntryType.Task && e.name === peer
                    );

                    expect(peerAttempts).toHaveLength(1);
                }
            });
        });
    });
});
