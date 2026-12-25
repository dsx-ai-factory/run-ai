/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect } from 'chai';
import { test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { V1Pod } from '@kubernetes/client-node';
import {
    crds,
    flowRootState,
    inferenceUtils,
    logger,
    objectGenerator,
    orgUnitUtils,
    tags,
    waitUtils,
    workloadsManagerUtils,
    workloadsUtilsV2
} from '../../../../../../../modules/helpers';
import { Project } from '../../../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { isSnapshotInstalled } from '../../../../../../../modules/helpers/utils/IsInstalledUtils';
import {
    eventReasonsOf,
    isConditionTrue,
    podsOf,
    replicasOf,
    RESTORE_FROM_ANNOTATION,
    RESTORED_CONDITION,
    SNAPSHOT_KEY_LABEL,
    SNAPSHOT_OPT_IN,
    snapshotManifest,
    snapshotObjectsIn,
    snapshotObjectsOf,
    uncapturableInferenceSpec,
    waitForCapture,
    WithConditions
} from '../../../../../../../modules/helpers/utils/SnapshotUtils';
import {
    shouldRunTests,
    supportedFrom,
    SupportedVersions
} from '../../../../../../../modules/helpers/utils/SupporetedEnvsUtils';

shouldRunTests(process.env.GPU_TYPE === 'real')(function () {
    supportedFrom(SupportedVersions.V3_1)(function () {
        test.describe(`inference workload snapshot tests: ${tags.resource.inferenceWorkload} ${tags.resource.workloadsV2} ${tags.tool.api} ${tags.teams.viper} ${tags.runOn.k8sFlavWorkloadsKit}`, function () {
            let project: Project;
            let namespace: string;
            let workloadName: string;
            let workloadId: string;

            test.beforeAll(async function () {
                if (!(await isSnapshotInstalled())) {
                    logger.warn('NVIDIA Snapshot is not installed on the cluster, skipping test');
                    test.skip();
                }

                // Two GPUs: the capture pod holds one beside the replica, and so does the second replica.
                project = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateShortNameByPrefix('proj'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [{ gpu: { deserved: 2, limit: 2 } }]
                });
                namespace = project.status.namespace;
            });

            test.beforeEach(function () {
                workloadName = objectGenerator.generateShortNameByPrefix('snap');
            });

            test.afterEach(async function () {
                if (project === undefined) {
                    return;
                }

                try {
                    // A workload's SnapshotJobs and PodSnapshots are deleted with it.
                    await workloadsUtilsV2.deleteWorkloadsByProjectId(project.id.toString(), 120);
                } catch (error) {
                    logger.error(`Failed to delete the workloads of project ${project.name}: ${error}`);
                }
            });

            test.afterAll(async function () {
                if (project === undefined) {
                    return;
                }

                try {
                    await orgUnitUtils.deleteProjectAndNamespace(project.id, project.name);
                } catch (error) {
                    logger.error(`Failed to delete project ${project.name}: ${error}`);
                }
            });

            test('captures a snapshot of a YAML inference workload and restores new replicas from it', async function () {
                test.setTimeout(20 * 60 * 1000);

                let firstReplica: string;
                let snapshotName: string;

                await test.step('create a YAML inference workload with the snapshot opt-in', async () => {
                    const result = await workloadsManagerUtils.createWorkloadV2(
                        workloadName,
                        String(project.id),
                        snapshotManifest(workloadName, 1),
                        { category: 'Deploy' }
                    );
                    expect(result.response.statusCode).to.equal(StatusCodes.ACCEPTED);
                    workloadId = result.body.metadata.id;

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 5 * 60, 1);

                    const replicas = await replicasOf(namespace, workloadName);
                    expect(replicas).to.have.lengthOf(1);
                    // Nothing was captured yet, so the first replica starts cold.
                    expect(replicas[0].metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.be.undefined;
                    firstReplica = replicas[0].metadata.name;
                });

                await test.step('a snapshot of the workload is created', async () => {
                    snapshotName = await waitForCapture(namespace, workloadName);
                    logger.info(`workload ${workloadName} was captured into snapshot ${snapshotName}`);
                });

                await test.step('GET workloads reports the snapshot as Completed and the workload as Running', async () => {
                    // The capture is a workload of its own, named after its SnapshotJob.
                    await waitUtils.waitForCondition(
                        async () => {
                            const { workloads } = (
                                await workloadsUtilsV2.getWorkloadByName(snapshotName, project.id)
                            ).body;
                            return workloads.length === 1 && workloads[0].phase === Phase.Completed;
                        },
                        `snapshot ${snapshotName} to be Completed in GET workloads`,
                        true,
                        3 * 60,
                        3
                    );
                    const snapshots = (await workloadsUtilsV2.getWorkloadByName(snapshotName, project.id))
                        .body.workloads;
                    expect(snapshots[0].type).to.equal('SnapshotJob');

                    const { workloads } = (await workloadsUtilsV2.getWorkloadByName(workloadName, project.id))
                        .body;
                    expect(workloads).to.have.lengthOf(1);
                    expect(workloads[0].phase).to.equal(Phase.Running);
                });

                await test.step('GET workload events show the capture started and ended', async () => {
                    // Run:ai emits each once, on the workload.
                    const expected = ['SnapshotCaptureStarted', 'SnapshotCaptured'];
                    let reasons: string[] = [];
                    await waitUtils.waitForCondition(
                        async () => {
                            reasons = await eventReasonsOf(workloadId);
                            return expected.every((reason) => reasons.includes(reason));
                        },
                        `capture events of workload ${workloadName} in GET workload events`,
                        true,
                        2 * 60,
                        3
                    );
                    expect(reasons, 'a capture that succeeded reports no failure').to.not.include(
                        'SnapshotCaptureFailed'
                    );
                });

                await test.step('scale up and the new replica is restored from the snapshot', async () => {
                    await workloadsManagerUtils.updateWorkloadV2WhenApplied(
                        workloadId,
                        snapshotManifest(workloadName, 2)
                    );

                    let newReplica: V1Pod;
                    await waitUtils.waitForCondition(
                        async () => {
                            const replicas = await replicasOf(namespace, workloadName);
                            newReplica = replicas.find((replica) => replica.metadata.name !== firstReplica);
                            return (
                                isConditionTrue(newReplica, RESTORED_CONDITION) &&
                                isConditionTrue(newReplica, 'Ready')
                            );
                        },
                        `the new replica of workload ${workloadName} to be restored and Ready`,
                        true,
                        5 * 60,
                        2
                    );
                    expect(newReplica.metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.equal(snapshotName);
                    logger.info(
                        `replica ${newReplica.metadata.name} was restored from snapshot ${snapshotName}`
                    );

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 2 * 60, 2);
                });

                await test.step('scale to zero and the snapshot is kept', async () => {
                    await workloadsManagerUtils.updateWorkloadV2WhenApplied(
                        workloadId,
                        snapshotManifest(workloadName, 0)
                    );

                    await waitUtils.waitForCondition(
                        async () => (await replicasOf(namespace, workloadName)).length === 0,
                        `the replicas of workload ${workloadName} to be gone`,
                        true,
                        3 * 60,
                        2
                    );

                    // Run:ai keeps the newest snapshot while no replica runs.
                    const podSnapshots = await snapshotObjectsOf(
                        crds.podSnapshotCrd,
                        namespace,
                        workloadName
                    );
                    const kept = podSnapshots.find(
                        (podSnapshot) => podSnapshot.metadata.name === snapshotName
                    );
                    expect(isConditionTrue(kept, 'Ready'), `snapshot ${snapshotName} is kept and Ready`).to.be
                        .true;
                });

                await test.step('scale back to one and the replica is restored from the snapshot', async () => {
                    await workloadsManagerUtils.updateWorkloadV2WhenApplied(
                        workloadId,
                        snapshotManifest(workloadName, 1)
                    );

                    let replica: V1Pod;
                    await waitUtils.waitForCondition(
                        async () => {
                            [replica] = await replicasOf(namespace, workloadName);
                            return (
                                isConditionTrue(replica, RESTORED_CONDITION) &&
                                isConditionTrue(replica, 'Ready')
                            );
                        },
                        `the replica of workload ${workloadName} to be restored and Ready`,
                        true,
                        5 * 60,
                        2
                    );
                    expect(replica.metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.equal(snapshotName);
                    logger.info(
                        `replica ${replica.metadata.name} was restored from snapshot ${snapshotName}`
                    );

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 2 * 60, 1);
                });
            });

            test('captures a new snapshot when the pod spec changes, and deletes snapshots with the workload', async function () {
                test.setTimeout(20 * 60 * 1000);

                let snapshotName: string;
                let newSnapshotName: string;
                let newVersionReplica: string;

                await test.step('create a YAML inference workload and wait for its snapshot', async () => {
                    const result = await workloadsManagerUtils.createWorkloadV2(
                        workloadName,
                        String(project.id),
                        snapshotManifest(workloadName, 1),
                        { category: 'Deploy' }
                    );
                    expect(result.response.statusCode).to.equal(StatusCodes.ACCEPTED);
                    workloadId = result.body.metadata.id;

                    snapshotName = await waitForCapture(namespace, workloadName);
                });

                await test.step('change the pod spec: a new snapshot is captured and the old one is deleted', async () => {
                    await workloadsManagerUtils.updateWorkloadV2WhenApplied(
                        workloadId,
                        snapshotManifest(workloadName, 1, { version: 'v2' })
                    );

                    // The new pod spec has a new key, so its first replica starts cold and is captured.
                    newSnapshotName = await waitForCapture(namespace, workloadName, snapshotName);
                    expect(newSnapshotName).to.not.equal(snapshotName);
                    logger.info(
                        `workload ${workloadName} was captured again into snapshot ${newSnapshotName}`
                    );

                    // No replica has the old key any more, so Run:ai deletes its snapshot.
                    await waitUtils.waitForCondition(
                        async () => {
                            const left = [
                                ...(await snapshotObjectsOf(crds.snapshotJobCrd, namespace, workloadName)),
                                ...(await snapshotObjectsOf(crds.podSnapshotCrd, namespace, workloadName))
                            ];
                            return left.every((object) => object.metadata.name !== snapshotName);
                        },
                        `old snapshot ${snapshotName} to be deleted`,
                        true,
                        3 * 60,
                        3
                    );

                    let replicas: V1Pod[] = [];
                    await waitUtils.waitForCondition(
                        async () => {
                            replicas = await replicasOf(namespace, workloadName);
                            return replicas.length === 1 && isConditionTrue(replicas[0], 'Ready');
                        },
                        `workload ${workloadName} to roll to one replica of the new pod spec`,
                        true,
                        3 * 60,
                        2
                    );
                    expect(replicas[0].metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.be.undefined;
                    newVersionReplica = replicas[0].metadata.name;
                });

                await test.step('scale up and the new replica is restored from the new snapshot', async () => {
                    await workloadsManagerUtils.updateWorkloadV2WhenApplied(
                        workloadId,
                        snapshotManifest(workloadName, 2, { version: 'v2' })
                    );

                    let newReplica: V1Pod;
                    await waitUtils.waitForCondition(
                        async () => {
                            const replicas = await replicasOf(namespace, workloadName);
                            newReplica = replicas.find(
                                (replica) => replica.metadata.name !== newVersionReplica
                            );
                            return (
                                isConditionTrue(newReplica, RESTORED_CONDITION) &&
                                isConditionTrue(newReplica, 'Ready')
                            );
                        },
                        `the new replica of workload ${workloadName} to be restored and Ready`,
                        true,
                        5 * 60,
                        2
                    );
                    expect(newReplica.metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.equal(
                        newSnapshotName
                    );
                    logger.info(
                        `replica ${newReplica.metadata.name} was restored from snapshot ${newSnapshotName}`
                    );

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 2 * 60, 2);
                });

                await test.step('delete the workload: its snapshot workload and snapshot objects are deleted', async () => {
                    await workloadsManagerUtils.deleteWorkloadV2(workloadId);

                    await waitUtils.waitForCondition(
                        async () => {
                            const workloads = [
                                ...(await workloadsUtilsV2.getWorkloadByName(workloadName, project.id)).body
                                    .workloads,
                                ...(await workloadsUtilsV2.getWorkloadByName(newSnapshotName, project.id))
                                    .body.workloads
                            ];
                            return workloads.length === 0;
                        },
                        `workload ${workloadName} and snapshot ${newSnapshotName} to be gone from GET workloads`,
                        true,
                        5 * 60,
                        3
                    );

                    let left: string[] = [];
                    await waitUtils.waitForCondition(
                        async () => {
                            left = await snapshotObjectsIn(namespace);
                            return (
                                left.length === 0 && (await replicasOf(namespace, workloadName)).length === 0
                            );
                        },
                        `the snapshot objects and replicas of workload ${workloadName} to be deleted`,
                        true,
                        5 * 60,
                        3
                    );
                    expect(left, 'no SnapshotJob, PodSnapshot or PodSnapshotContent is left').to.be.empty;
                });
            });

            test('shows an inference workload whose capture failed as Degraded', async function () {
                test.setTimeout(15 * 60 * 1000);

                await test.step('create an inference workload that opts in but cannot be captured', async () => {
                    [workloadId, workloadName] = await inferenceUtils.createInference(
                        workloadName,
                        uncapturableInferenceSpec(),
                        String(project.id)
                    );
                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 5 * 60, 1);
                });

                await test.step('the capture fails', async () => {
                    let snapshotJob: WithConditions;
                    await waitUtils.waitForCondition(
                        async () => {
                            [snapshotJob] = await snapshotObjectsOf(
                                crds.snapshotJobCrd,
                                namespace,
                                workloadName
                            );
                            return (
                                isConditionTrue(snapshotJob, 'Failed') ||
                                isConditionTrue(snapshotJob, 'Completed')
                            );
                        },
                        `SnapshotJob of workload ${workloadName} to end`,
                        true,
                        5 * 60,
                        5
                    );
                    expect(
                        isConditionTrue(snapshotJob, 'Failed'),
                        `the capture should fail: ${JSON.stringify(snapshotJob.status)}`
                    ).to.be.true;
                });

                await test.step('the workload is Degraded and reports the failed capture', async () => {
                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Degraded, 3 * 60);

                    // The event reaches GET workload events a little after the phase changes.
                    await waitUtils.waitForCondition(
                        async () => (await eventReasonsOf(workloadId)).includes('SnapshotCaptureFailed'),
                        `SnapshotCaptureFailed event of workload ${workloadName} in GET workload events`,
                        true,
                        2 * 60,
                        3
                    );
                });
            });

            test('does not capture a workload without the snapshot opt-in', async function () {
                test.setTimeout(10 * 60 * 1000);

                await test.step('create a YAML inference workload without the opt-in', async () => {
                    const result = await workloadsManagerUtils.createWorkloadV2(
                        workloadName,
                        String(project.id),
                        snapshotManifest(workloadName, 1, { optIn: false }),
                        { category: 'Deploy' }
                    );
                    expect(result.response.statusCode).to.equal(StatusCodes.ACCEPTED);
                    workloadId = result.body.metadata.id;

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 5 * 60, 1);
                });

                await test.step('its pod is not marked for snapshots', async () => {
                    const pods = await podsOf(namespace, workloadName);
                    expect(pods).to.have.lengthOf(1);
                    // Without the opt-in label the restore webhook never sees the pod, so it has no key.
                    expect(pods[0].metadata.labels).to.not.have.any.keys(SNAPSHOT_OPT_IN, SNAPSHOT_KEY_LABEL);
                });

                await test.step('no capture starts', async () => {
                    // An opted-in workload is captured as soon as its replica is Ready.
                    await new Promise((resolve) => setTimeout(resolve, 30 * 1000));

                    expect(await snapshotObjectsIn(namespace), 'no SnapshotJob or PodSnapshot').to.be.empty;
                    expect(await eventReasonsOf(workloadId)).to.not.include('SnapshotCaptureStarted');
                });
            });

            test('ends a capture at the deadline of the capture timeout annotation', async function () {
                test.setTimeout(12 * 60 * 1000);
                const captureTimeoutSeconds = 45;

                await test.step('create a workload with a short capture timeout that never gets ready to capture', async () => {
                    const result = await workloadsManagerUtils.createWorkloadV2(
                        workloadName,
                        String(project.id),
                        snapshotManifest(workloadName, 1, { captureTimeoutSeconds, signalsReady: false }),
                        { category: 'Deploy' }
                    );
                    expect(result.response.statusCode).to.equal(StatusCodes.ACCEPTED);
                    workloadId = result.body.metadata.id;

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 5 * 60, 1);
                });

                await test.step('the capture gets the timeout as its deadline and fails when it passes', async () => {
                    let snapshotJob: WithConditions;
                    await waitUtils.waitForCondition(
                        async () => {
                            [snapshotJob] = await snapshotObjectsOf(
                                crds.snapshotJobCrd,
                                namespace,
                                workloadName
                            );
                            return (
                                isConditionTrue(snapshotJob, 'Failed') ||
                                isConditionTrue(snapshotJob, 'Completed')
                            );
                        },
                        `SnapshotJob of workload ${workloadName} to end`,
                        true,
                        5 * 60,
                        5
                    );
                    expect(snapshotJob.spec?.activeDeadlineSeconds).to.equal(captureTimeoutSeconds);

                    const failed = snapshotJob.status.conditions.find(
                        (condition) => condition.type === 'Failed'
                    );
                    expect(
                        failed?.status,
                        `the capture should fail: ${JSON.stringify(snapshotJob.status)}`
                    ).to.equal('True');
                    expect(failed.reason).to.equal('DeadlineExceeded');
                });
            });

            test('captures and restores a workload of the custom profile through its own signal files and capture args', async function () {
                test.setTimeout(20 * 60 * 1000);

                let firstReplica: string;
                let snapshotName: string;

                await test.step('create a YAML inference workload with the custom profile', async () => {
                    const result = await workloadsManagerUtils.createWorkloadV2(
                        workloadName,
                        String(project.id),
                        snapshotManifest(workloadName, 1, { profile: 'custom' }),
                        { category: 'Deploy' }
                    );
                    expect(result.response.statusCode).to.equal(StatusCodes.ACCEPTED);
                    workloadId = result.body.metadata.id;

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 5 * 60, 1);

                    const replicas = await replicasOf(namespace, workloadName);
                    expect(replicas).to.have.lengthOf(1);
                    expect(replicas[0].metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.be.undefined;
                    firstReplica = replicas[0].metadata.name;
                });

                await test.step('only the capture pod gets the capture args, and it is captured on its ready file', async () => {
                    // A capture starts once the replica is Ready, which this server is only without
                    // the capture args. It completes only if the capture pod got them, and so wrote
                    // its ready file, and Snapshot was told to look for that file.
                    snapshotName = await waitForCapture(namespace, workloadName);
                    logger.info(`workload ${workloadName} was captured into snapshot ${snapshotName}`);
                });

                await test.step('scale up and the new replica resumes on its resume file', async () => {
                    await workloadsManagerUtils.updateWorkloadV2WhenApplied(
                        workloadId,
                        snapshotManifest(workloadName, 2, { profile: 'custom' })
                    );

                    // A restored server listens, and so is Ready, only once Snapshot created its
                    // resume file.
                    let newReplica: V1Pod;
                    await waitUtils.waitForCondition(
                        async () => {
                            const replicas = await replicasOf(namespace, workloadName);
                            newReplica = replicas.find((replica) => replica.metadata.name !== firstReplica);
                            return (
                                isConditionTrue(newReplica, RESTORED_CONDITION) &&
                                isConditionTrue(newReplica, 'Ready')
                            );
                        },
                        `the new replica of workload ${workloadName} to be restored and Ready`,
                        true,
                        5 * 60,
                        2
                    );
                    expect(newReplica.metadata.annotations?.[RESTORE_FROM_ANNOTATION]).to.equal(snapshotName);
                    logger.info(
                        `replica ${newReplica.metadata.name} was restored from snapshot ${snapshotName}`
                    );

                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 2 * 60, 2);
                });
            });
        });
    });
});
