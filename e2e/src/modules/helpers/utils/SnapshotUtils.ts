/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { KubernetesObject, V1Pod } from '@kubernetes/client-node';
import { kubeCli } from '../../cli';
import { crds, waitUtils, workloadsUtilsV2 } from '..';
import { CustomResourceDefinition } from '../models/customResourceDefinition';

// The opt-in: an annotation on the workload, which Run:ai copies to its pods as a label.
export const SNAPSHOT_OPT_IN = 'run.ai/snapshot';
// Mandatory with the opt-in. Files: the server signals through Snapshot's sentinel files.
const SNAPSHOT_PROFILE_ANNOTATION = 'run.ai/snapshot-profile';
const SNAPSHOT_PROFILE_FILES = 'files';
// Custom: the workload names its two signals, and args for its capture pod only.
const SNAPSHOT_PROFILE_CUSTOM = 'custom';
const CAPTURE_ARGS_ANNOTATION = 'run.ai/snapshot-capture-args';
const READY_ANNOTATION = 'run.ai/snapshot-ready';
const RESUME_ANNOTATION = 'run.ai/snapshot-resume';
const CAPTURE_ARG = '--capture';
const READY_FILE = '/tmp/ready-to-checkpoint';
const RESUME_FILE = '/tmp/resume';
export const SNAPSHOT_KEY_LABEL = 'run.ai/snapshot-key';
const CAPTURE_TIMEOUT_ANNOTATION = 'run.ai/snapshot-capture-timeout-seconds';
// On the workload's replicas, and on its SnapshotJobs and PodSnapshots.
const WORKLOAD_RUNNER_NAME_LABEL = 'run.ai/workload-runner-name';
// What marks a replica as restored from a snapshot instead of started cold.
export const RESTORE_FROM_ANNOTATION = 'nvidia.com/restore-from';
export const RESTORED_CONDITION = 'nvidia.com/Restored';

const IMAGE = 'python:3.12-slim';
const PORT = 8080;

// A small server in place of a model server. It follows Snapshot's workload
// contract (docs/reference/workload-contract.md), as Run:ai runs it: a replica
// started cold has no control directory and just serves. In a restore pod Snapshot
// (0.3.0 and later) replaces the command, so this script does not run there.
const SERVER = `
import http.server, os, time

def serve():
    http.server.HTTPServer(("", ${PORT}), http.server.SimpleHTTPRequestHandler).serve_forever()

control = os.environ.get("SNAPSHOT_CONTROL_DIR")
if not control:
    serve()

# Capture pod: clear a stale signal, then say it is safe to capture.
ready = os.path.join(control, "ready-for-snapshot")
if os.path.exists(ready):
    os.remove(ready)
while os.environ.get("SIGNALS_READY") == "false":
    time.sleep(3600)
open(ready, "w").close()

# Captured here. A restored replica continues once the agent says so.
while not os.path.exists(os.path.join(control, "restore-complete")):
    time.sleep(0.2)
open(os.path.join(control, "server-restore-ready"), "w").close()
serve()
`;

// The same server for the custom profile. It serves unless it starts with the
// capture arg, so it is captured only if Run:ai gives that arg to the capture pod
// and to no replica, and it signals through the two files the workload names.
const CUSTOM_SERVER = `
import http.server, os, sys, time

def serve():
    http.server.HTTPServer(("", ${PORT}), http.server.SimpleHTTPRequestHandler).serve_forever()

if "${CAPTURE_ARG}" not in sys.argv:
    serve()

# Capture pod: say it is safe to capture.
open("${READY_FILE}", "w").close()

# Captured here. A restored replica continues once Snapshot creates the file.
while not os.path.exists("${RESUME_FILE}"):
    time.sleep(0.2)
serve()
`;

const PROFILES = {
    files: {
        annotations: { [SNAPSHOT_PROFILE_ANNOTATION]: SNAPSHOT_PROFILE_FILES },
        server: SERVER
    },
    custom: {
        annotations: {
            [SNAPSHOT_PROFILE_ANNOTATION]: SNAPSHOT_PROFILE_CUSTOM,
            [CAPTURE_ARGS_ANNOTATION]: CAPTURE_ARG,
            [READY_ANNOTATION]: `file:${READY_FILE}`,
            [RESUME_ANNOTATION]: `file:${RESUME_FILE}`
        },
        server: CUSTOM_SERVER
    }
};

export type WithConditions = KubernetesObject & {
    spec?: { activeDeadlineSeconds?: number };
    status?: { conditions?: { type: string; status: string; reason?: string }[] };
};

export interface SnapshotManifestOptions {
    // Changes the pod spec, and with it the snapshot key.
    version?: string;
    // False for a workload that does not ask for snapshots.
    optIn?: boolean;
    // The capture's deadline. The default is shorter than the tests' own wait, so a
    // stuck capture ends as Failed with a reason.
    captureTimeoutSeconds?: number;
    // False for a server that never says it can be captured, so its capture times out.
    // The files profile only.
    signalsReady?: boolean;
    // Custom for a server that signals through two files of its own, and that only
    // the capture arg makes wait to be captured.
    profile?: keyof typeof PROFILES;
}

export function snapshotManifest(
    name: string,
    replicas: number,
    {
        version = 'v1',
        optIn = true,
        captureTimeoutSeconds = 420,
        signalsReady = true,
        profile = 'files'
    }: SnapshotManifestOptions = {}
): { [key: string]: any } {
    return {
        apiVersion: 'apps/v1',
        kind: 'Deployment',
        metadata: {
            name,
            annotations: optIn
                ? {
                      [SNAPSHOT_OPT_IN]: 'true',
                      ...PROFILES[profile].annotations,
                      [CAPTURE_TIMEOUT_ANNOTATION]: String(captureTimeoutSeconds)
                  }
                : {}
        },
        spec: {
            replicas,
            selector: { matchLabels: { app: name } },
            template: {
                metadata: { labels: { app: name } },
                spec: {
                    terminationGracePeriodSeconds: 1,
                    containers: [
                        {
                            name: 'server',
                            image: IMAGE,
                            command: ['python3', '-u', '-c', PROFILES[profile].server],
                            env: [
                                { name: 'APP_VERSION', value: version },
                                { name: 'SIGNALS_READY', value: String(signalsReady) }
                            ],
                            ports: [{ containerPort: PORT }],
                            // For replicas: only a cold or a restored server listens. Snapshot gives the
                            // files profile's capture pod its own probe, on ready-for-snapshot. The
                            // custom profile's keeps this one, and is captured without being Ready.
                            readinessProbe: { tcpSocket: { port: PORT }, periodSeconds: 2 },
                            // Snapshot captures the container that requests a GPU.
                            resources: { limits: { 'nvidia.com/gpu': '1' } }
                        }
                    ]
                }
            }
        }
    };
}

// A native inference workload that opts in but can't be captured: its server never
// writes ready-for-snapshot, so the capture runs into its timeout and fails.
// Native, because only an inference workload shows a failed capture as Degraded.
export function uncapturableInferenceSpec(): { [key: string]: any } {
    return {
        image: IMAGE,
        command: `python3 -m http.server ${PORT}`,
        annotations: [
            { name: SNAPSHOT_OPT_IN, value: 'true' },
            { name: SNAPSHOT_PROFILE_ANNOTATION, value: SNAPSHOT_PROFILE_FILES },
            { name: CAPTURE_TIMEOUT_ANNOTATION, value: '60' }
        ],
        compute: { gpuDevicesRequest: 1 },
        servingPort: { container: PORT },
        // One replica that stays, so the workload is Running while its capture fails.
        autoscaling: { minReplicas: 1, maxReplicas: 1 }
    };
}

export function isConditionTrue(object: WithConditions | V1Pod | undefined, type: string): boolean {
    return !!object?.status?.conditions?.some(
        (condition) => condition.type === type && condition.status === 'True'
    );
}

// The workload's SnapshotJobs or PodSnapshots.
export async function snapshotObjectsOf(
    crd: CustomResourceDefinition,
    namespace: string,
    workloadName: string
): Promise<WithConditions[]> {
    const objects: WithConditions[] = await kubeCli.getCrds(crd, namespace);
    return objects.filter((object) => object.metadata?.labels?.[WORKLOAD_RUNNER_NAME_LABEL] === workloadName);
}

// Everything Snapshot keeps in the namespace: SnapshotJobs, PodSnapshots, and the
// cluster-scoped PodSnapshotContents behind them.
export async function snapshotObjectsIn(namespace: string): Promise<string[]> {
    const contents: (KubernetesObject & { spec?: { snapshotRef?: { namespace?: string } } })[] =
        await kubeCli.getCrds(crds.podSnapshotContentCrd);
    const objects = [
        ...(await kubeCli.getCrds(crds.snapshotJobCrd, namespace)),
        ...(await kubeCli.getCrds(crds.podSnapshotCrd, namespace)),
        ...contents.filter((content) => content.spec?.snapshotRef?.namespace === namespace)
    ];
    return objects.map((object) => `${object.kind}/${object.metadata.name}`);
}

// The pods of a snapshotManifest workload, opted in or not.
export async function podsOf(namespace: string, workloadName: string): Promise<V1Pod[]> {
    const pods = await kubeCli.CoreV1Api.listNamespacedPod({
        namespace,
        labelSelector: `app=${workloadName}`
    });
    return pods.items;
}

// The workload's replicas. Its capture pod carries neither label, so it is not one of them.
export async function replicasOf(namespace: string, workloadName: string): Promise<V1Pod[]> {
    const pods = await kubeCli.CoreV1Api.listNamespacedPod({
        namespace,
        labelSelector: `${SNAPSHOT_OPT_IN}=true,${WORKLOAD_RUNNER_NAME_LABEL}=${workloadName}`
    });
    return pods.items;
}

/** Reasons of all the workload's events. GET workload events returns one page at a time. */
export async function eventReasonsOf(workloadId: string): Promise<string[]> {
    const pageSize = 100;
    const reasons: string[] = [];
    for (let page = 0; page < 20; page++) {
        const events =
            (await workloadsUtilsV2.getWorkloadEvents(workloadId, undefined, reasons.length, pageSize)).body
                ?.events ?? [];
        reasons.push(...events.map((event) => event.reason));
        if (events.length === 0) {
            break;
        }
    }
    return reasons;
}

// Waits for the workload's capture, other than previous, to end and leave a
// Ready PodSnapshot of the same name, which new replicas restore from. Returns that name.
export async function waitForCapture(
    namespace: string,
    workloadName: string,
    previous?: string
): Promise<string> {
    let snapshotJob: WithConditions;
    await waitUtils.waitForCondition(
        async () => {
            const snapshotJobs = await snapshotObjectsOf(crds.snapshotJobCrd, namespace, workloadName);
            snapshotJob = snapshotJobs.find((job) => job.metadata.name !== previous);
            return isConditionTrue(snapshotJob, 'Completed') || isConditionTrue(snapshotJob, 'Failed');
        },
        `SnapshotJob of workload ${workloadName} to end`,
        true,
        8 * 60,
        5
    );
    if (isConditionTrue(snapshotJob, 'Failed')) {
        throw new Error(`the capture failed: ${JSON.stringify(snapshotJob.status)}`);
    }
    const name = snapshotJob.metadata.name;

    await waitUtils.waitForCondition(
        async () => {
            const podSnapshots = await snapshotObjectsOf(crds.podSnapshotCrd, namespace, workloadName);
            return podSnapshots.some(
                (podSnapshot) => podSnapshot.metadata.name === name && isConditionTrue(podSnapshot, 'Ready')
            );
        },
        `PodSnapshot ${name} to be Ready`,
        true,
        60,
        2
    );
    return name;
}
