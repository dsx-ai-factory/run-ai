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
    nodeUtils,
    objectGenerator,
    orgUnitUtils,
    tags,
    workflowUtils
} from '../../../../../../modules/helpers';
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
    WorkflowProgressEntryType,
    WorkflowSpecSpec
} from '../../../../../../modules/api/apis/workloadsApi/generated/api';
import { kubeCli } from '../../../../../../modules/cli';

supportedFrom(SupportedVersions.V3_1)(function () {
    test.describe(
        `Native Workflow Governance, Options & Security API Tests, tags: ${tags.tool.api} ${tags.resource.workloads} ${tags.teams.loong}`,
        { tag: [tags.tool.api, tags.resource.workloads, tags.teams.loong] },
        function () {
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
            let createdNodePools: Array<{ id: number; name: string; nodeName: string; labelKey: string }> =
                [];

            const track = (id: string): string => {
                createdWorkflowIds.push(id);
                return id;
            };
            const untrack = (id: string): void => {
                createdWorkflowIds = createdWorkflowIds.filter((item) => item !== id);
            };
            const submitCpu = (
                prefix: string,
                spec: WorkflowSpecSpec,
                targetProject = project
            ): Promise<Workflow> =>
                workflowUtils.createWorkflow(
                    objectGenerator.generateNameByPrefix(prefix),
                    flowRootState.cluster.uuid,
                    String(targetProject.id),
                    { nodePools: [defaultNodePoolName], compute: [workflowUtils.buildCpuCompute()], ...spec }
                );

            test.beforeAll(async () => {
                const defaultNp = await nodePoolUtils.getDefaultNodePoolFromBackend();
                defaultNodePoolId = String(defaultNp.id);
                defaultNodePoolName = defaultNp.name;
                project = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateNameByPrefix('nw-gov'),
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
                createdConfigMaps = [];
                createdSecrets = [];
                createdRegistryAssetIds = [];
                createdProjectIds = [];
                createdNodePools = [];
            });

            test.afterEach(async () => {
                await Promise.allSettled(createdWorkflowIds.map((id) => workflowUtils.deleteWorkflow(id)));
                await Promise.allSettled([
                    ...createdConfigMaps.map((name) =>
                        kubeCli.deleteConfigMap({ name, namespace: projectNs })
                    ),
                    ...createdSecrets.map((name) => kubeCli.deleteSecret(name, projectNs)),
                    ...createdRegistryAssetIds.map((id) => credentialUtils.deleteDockerRegistryAsset(id)),
                    ...createdProjectIds.map((id) => orgUnitUtils.deleteProject(id)),
                    ...createdNodePools.map(async (np) => {
                        await nodePoolUtils.deleteNodePoolByIdWithWait(String(np.id), np.name);
                        await nodeUtils.unlabelNodes(np.nodeName, [np.labelKey]);
                    })
                ]);
                createdWorkflowIds = [];
                createdConfigMaps = [];
                createdSecrets = [];
                createdRegistryAssetIds = [];
                createdProjectIds = [];
                createdNodePools = [];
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
                    [wfOk, wfFail, wfRetry] = await Promise.all([
                        submitCpu('wf-exit-ok', {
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
                        submitCpu('wf-exit-fail', {
                            groups: [
                                {
                                    name: 'g1',
                                    tasks: [
                                        workflowUtils.buildShellTask('t1', 'exit 7', { retry: { limit: 0 } })
                                    ]
                                }
                            ]
                        }),
                        submitCpu('wf-exit-retry', {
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
                    track(wfOk.workloadId);
                    track(wfFail.workloadId);
                    track(wfRetry.workloadId);
                });

                await test.step('Wait for all three workflows to reach expected terminal phases', async () => {
                    await Promise.all([
                        workflowUtils.waitForWorkflowPhase(
                            wfOk.workloadId,
                            [Phase.Completed],
                            PHASE_TIMEOUT_SEC
                        ),
                        workflowUtils.waitForWorkflowPhase(
                            wfFail.workloadId,
                            [Phase.Failed],
                            PHASE_TIMEOUT_SEC
                        ),
                        workflowUtils.waitForWorkflowPhase(
                            wfRetry.workloadId,
                            [Phase.Failed],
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
                        failEntries.filter(
                            (e) => e.type === WorkflowProgressEntryType.Task && e.name === 't1'
                        )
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
                        meta: {
                            name: pullSecretAssetName,
                            scope: Scope.Project,
                            projectId: Number(project.id)
                        },
                        spec: {
                            user: 'reg-user',
                            password: 'reg-secret-password',
                            url: 'https://index.docker.io/v1/'
                        }
                    });
                    createdRegistryAssetIds.push(regAsset.meta.id);
                    pullSecretName = await workflowUtils.waitForDockerRegistrySecretName(projectNs);
                });

                await test.step('Submit workflow referencing imagePullSecrets, secret env, and secretVolume', async () => {
                    wf = await submitCpu('wf-secrets', {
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
                                                {
                                                    name: 'SECRET_ENV',
                                                    secret: { name: secretName, key: 'token' }
                                                }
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
                    track(wf.workloadId);
                    await workflowUtils.waitForWorkflowPhase(
                        wf.workloadId,
                        [Phase.Completed],
                        PHASE_TIMEOUT_SEC
                    );
                });

                await test.step('Verify Secret references exist on Pod and plaintext is not exposed', async () => {
                    const { body: fetched } = await workflowUtils.getWorkflow(wf.workloadId);
                    expect(JSON.stringify(fetched)).not.toContain('super-secret-val');
                    const pods = await workflowUtils.listWorkflowPods(projectNs, wf.name);
                    expect(JSON.stringify(pods)).not.toContain('super-secret-val');
                    expect(JSON.stringify(pods)).not.toContain('reg-secret-password');
                    expect(pods[0]?.spec?.imagePullSecrets?.some((s) => s.name === pullSecretName)).toBe(
                        true
                    );
                });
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
                                {
                                    name: 'prepare',
                                    tasks: [workflowUtils.buildShellTask('prep', 'echo PREP')]
                                },
                                {
                                    name: 'execute',
                                    dependsOn: ['prepare'],
                                    nodePools: [poolBName],
                                    tasks: [workflowUtils.buildShellTask('exec', 'echo EXEC')]
                                }
                            ]
                        }
                    );
                    track(wf.workloadId);
                    await workflowUtils.waitForWorkflowPhase(
                        wf.workloadId,
                        [Phase.Completed],
                        PHASE_TIMEOUT_SEC
                    );
                });

                await test.step('Verify execute task scheduled onto the second node pool node', async () => {
                    const npProjectNs = npProject.requestedNamespace || `runai-${npProject.name}`;
                    const pods = await workflowUtils.listWorkflowPods(npProjectNs, wf.name);
                    const execPod = pods.find((p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'exec');
                    expect(execPod?.spec?.nodeName).toBe(poolBNode);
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
                    const wf = await submitCpu('wf-opts', {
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
                                                {
                                                    name: 'SECRET_ENV',
                                                    secret: { name: secretName, key: 'token' }
                                                }
                                            ],
                                            storage: {
                                                configMapVolume: [
                                                    { configMap: cmName, mountPath: '/mnt/cm' }
                                                ],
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
                    wfId = track(wf.workloadId);
                });

                await test.step('Verify completion, pod metadata isolation, and Secret non-exposure', async () => {
                    await workflowUtils.waitForWorkflowPhase(wfId, [Phase.Completed], PHASE_TIMEOUT_SEC);
                    const { body: fetched } = await workflowUtils.getWorkflow(wfId);
                    expect(JSON.stringify(fetched)).not.toContain('super-secret-val');

                    const pods = await workflowUtils.listWorkflowPods(projectNs, fetched.name);
                    const cfgPod = pods.find(
                        (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'configured'
                    );
                    const sibPod = pods.find(
                        (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'sibling'
                    );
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
                    await workflowUtils.waitForWorkflowPhase(wf1Id, [Phase.Running], PHASE_TIMEOUT_SEC);
                });

                await test.step('Submit second 1-GPU workflow and verify it stays Pending due to quota', async () => {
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
                    const pendingWf = await workflowUtils.waitForWorkflowPendingReason(
                        wf2Id,
                        [PhaseReason.OverLimit, PhaseReason.NonPreemptibleOverQuota],
                        60
                    );
                    expect(pendingWf.phaseReason).toBe(PhaseReason.OverLimit);
                });

                await test.step('Delete first workflow and verify second workflow unblocks and completes', async () => {
                    await workflowUtils.deleteWorkflow(wf1Id);
                    untrack(wf1Id);
                    await workflowUtils.waitForWorkflowPhase(wf2Id, [Phase.Completed], PHASE_TIMEOUT_SEC);
                });
            });

            test('Enforce workflow permissions for Viewer role (T6741006)', async () => {
                const viewerToken = flowRootState.users.viewer.accessToken;
                let wfId = '';

                await test.step('Create workflow as admin', async () => {
                    const wf = await submitCpu('wf-perm', {
                        groups: [{ name: 'g1', tasks: [workflowUtils.buildShellTask('t1', 'sleep 60')] }]
                    });
                    wfId = track(wf.workloadId);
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
                    expect([StatusCodes.FORBIDDEN, StatusCodes.NOT_FOUND]).toContain(
                        await workflowUtils.extractHttpStatus(() =>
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
                        )
                    );
                    expect([StatusCodes.FORBIDDEN, StatusCodes.NOT_FOUND]).toContain(
                        await workflowUtils.extractHttpStatus(() =>
                            workflowUtils.deleteWorkflow(wfId, viewerToken)
                        )
                    );
                });
            });

            test('Run allowed privileged and host-network workflow tasks (T6741009)', async () => {
                let wf: Workflow;

                await test.step('Submit workflow with privileged/hostNetwork/hostIpc task and normal sibling', async () => {
                    wf = await submitCpu('wf-hostnet', {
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
                    track(wf.workloadId);
                    await workflowUtils.waitForWorkflowPhase(
                        wf.workloadId,
                        [Phase.Completed],
                        PHASE_TIMEOUT_SEC
                    );
                });

                await test.step('Verify privileged, hostNetwork, and ClusterFirstWithHostNet apply only to net-task', async () => {
                    const pods = await workflowUtils.listWorkflowPods(projectNs, wf.name);
                    const netPod = pods.find(
                        (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'net-task'
                    );
                    const normalPod = pods.find(
                        (p) => p.metadata?.labels?.['run.ai/workflow-task'] === 'normal-task'
                    );
                    const netMain = netPod?.spec?.containers?.find((c) => c.name === 'main');
                    const normalMain = normalPod?.spec?.containers?.find((c) => c.name === 'main');
                    expect(netMain?.securityContext?.privileged).toBe(true);
                    expect(netPod?.spec?.hostNetwork).toBe(true);
                    expect(netPod?.spec?.dnsPolicy).toBe('ClusterFirstWithHostNet');
                    expect(normalMain?.securityContext?.privileged).toBeFalsy();
                    expect(normalPod?.spec?.hostNetwork).toBeFalsy();
                });
            });
        }
    );
});
