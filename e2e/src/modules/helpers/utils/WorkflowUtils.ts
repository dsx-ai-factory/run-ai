/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import http from 'http';
import { V1Pod } from '@kubernetes/client-node';
import { workloadsCrudService, workloadsService } from '../../api';
import {
    HttpResponse,
    Phase,
    PhaseReason,
    Workload,
    Workflow,
    WorkflowCreationRequest,
    WorkflowProgressEntry,
    WorkflowProgressResponse,
    WorkflowSpecSpec,
    WorkflowTask
} from '../../api/apis/workloadsApi/generated/api';
import { kubeCli } from '../../cli';
import { flowRootState } from '../config/config';
import { logger, waitUtils } from '..';

export interface MinioSetupResult {
    endpointUrl: string;
    bucket: string;
    secretName: string;
}

export class WorkflowUtils {
    private setToken(accessToken: string): void {
        workloadsCrudService.workflowsApi.accessToken = accessToken;
    }

    async waitForDockerRegistrySecretName(namespace: string, timeoutSec = 30): Promise<string> {
        let secretName = '';
        await waitUtils.waitForCondition(
            async () => {
                const secrets = await kubeCli.CoreV1Api.listNamespacedSecret({ namespace });
                const match = secrets.items.find((s) => s.type === 'kubernetes.io/dockerconfigjson');
                if (match?.metadata?.name) {
                    secretName = match.metadata.name;
                    return true;
                }
                return false;
            },
            `Wait for docker-registry secret in namespace ${namespace}`,
            true,
            timeoutSec,
            2
        );
        return secretName;
    }

    async submitWorkflow(
        request: WorkflowCreationRequest,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<{ response: http.IncomingMessage; body: Workflow }> {
        this.setToken(accessToken);
        return workloadsCrudService.workflowsApi.createWorkflow(request);
    }

    async createWorkflow(
        name: string,
        clusterId: string,
        projectId: string,
        spec: WorkflowSpecSpec,
        accessToken = flowRootState.users.system_administrator.accessToken,
        useGivenNameAsPrefix = false
    ): Promise<Workflow> {
        const request: WorkflowCreationRequest = {
            name,
            useGivenNameAsPrefix,
            clusterId,
            projectId,
            spec
        };
        const { body } = await this.submitWorkflow(request, accessToken);
        logger.info(`Created workflow ${name} (id=${body.workloadId})`);
        return body;
    }

    async listWorkflowPods(namespace: string, workflowName: string): Promise<V1Pod[]> {
        const pods = await kubeCli.CoreV1Api.listNamespacedPod({
            namespace,
            labelSelector: `run.ai/workflow=${workflowName}`
        });
        return pods.items;
    }

    async getTaskAttemptLogs(
        namespace: string,
        workflowName: string,
        podUid: string,
        container = 'main'
    ): Promise<string> {
        const pods = await this.listWorkflowPods(namespace, workflowName);
        const pod = pods.find((p) => p.metadata?.uid === podUid);
        if (!pod?.metadata?.name) {
            throw new Error(`Pod with uid ${podUid} not found in namespace ${namespace}`);
        }
        return kubeCli.CoreV1Api.readNamespacedPodLog({
            name: pod.metadata.name,
            namespace,
            container
        });
    }

    async getWorkflow(
        workloadId: string,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<{ response: http.IncomingMessage; body: Workflow }> {
        this.setToken(accessToken);
        return workloadsCrudService.workflowsApi.getWorkflow(workloadId);
    }

    async deleteWorkflow(
        workloadId: string,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<{ response: http.IncomingMessage; body: HttpResponse }> {
        this.setToken(accessToken);
        return workloadsCrudService.workflowsApi.deleteWorkflow(workloadId);
    }

    async getWorkflowProgress(
        workloadId: string,
        offset?: number,
        limit?: number,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<{ response: http.IncomingMessage; body: WorkflowProgressResponse }> {
        this.setToken(accessToken);
        return workloadsCrudService.workflowsApi.getWorkflowProgress(workloadId, offset, limit);
    }

    async listWorkloads(
        filterBy?: string[],
        search?: string,
        limit = 100,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<Workload[]> {
        workloadsService.workloadsApi.accessToken = accessToken;
        const { body } = await workloadsService.workloadsApi.getWorkloads(
            undefined,
            undefined,
            limit,
            undefined,
            undefined,
            filterBy,
            search
        );
        return body.workloads;
    }

    async getAllWorkflowProgressEntries(
        workloadId: string,
        pageSize = 100,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<WorkflowProgressEntry[]> {
        const allEntries: WorkflowProgressEntry[] = [];
        let offset: number | undefined = 0;

        while (offset !== undefined && offset !== null) {
            const { body } = await this.getWorkflowProgress(workloadId, offset, pageSize, accessToken);
            allEntries.push(...body.entries);
            offset = body.next;
        }
        return allEntries;
    }

    buildShellTask(name: string, script: string, overrides: Partial<WorkflowTask> = {}): WorkflowTask {
        return {
            name,
            image: 'busybox',
            command: 'sh -c',
            args: `'${script}'`,
            computeRef: 'cpu',
            ...overrides
        };
    }

    buildPythonTask(name: string, pythonSource: string, overrides: Partial<WorkflowTask> = {}): WorkflowTask {
        const encoded = Buffer.from(pythonSource, 'utf8').toString('base64');
        return {
            name,
            image: 'python:alpine',
            command: 'python -u -c',
            args: `'import base64;exec(base64.b64decode("${encoded}"))'`,
            computeRef: 'cpu',
            ...overrides
        };
    }

    extractHttpStatus(fn: () => Promise<unknown>): Promise<number | undefined> {
        return fn().then(
            () => undefined,
            (err: unknown) => {
                const httpErr = err as { statusCode?: number; response?: { statusCode?: number } };
                return httpErr?.statusCode ?? httpErr?.response?.statusCode;
            }
        );
    }

    buildCpuCompute(): { name: string; cpuCoreRequest: number; cpuMemoryRequest: string } {
        return { name: 'cpu', cpuCoreRequest: 0.1, cpuMemoryRequest: '128Mi' };
    }

    buildGpuCompute(gpuDevicesRequest = 1): {
        name: string;
        cpuCoreRequest: number;
        cpuMemoryRequest: string;
        gpuDevicesRequest: number;
    } {
        return { name: 'gpu', cpuCoreRequest: 0.1, cpuMemoryRequest: '128Mi', gpuDevicesRequest };
    }

    buildSingleGroupSpec(nodePoolName: string, tasks: WorkflowTask[], useGpu = false): WorkflowSpecSpec {
        return {
            nodePools: [nodePoolName],
            compute: [useGpu ? this.buildGpuCompute() : this.buildCpuCompute()],
            groups: [{ name: 'g1', tasks }]
        };
    }

    buildS3StageScript(stage: string, parent?: string): string {
        return [
            'import json, hashlib, pathlib',
            'data = {}',
            ...(parent
                ? [
                      `p = pathlib.Path("/mnt/in/${parent}/result.json")`,
                      'raw = p.read_bytes()',
                      `assert json.loads(raw)["stage"] == "${parent}"`,
                      `data["${parent}"] = hashlib.sha256(raw).hexdigest()`
                  ]
                : []),
            'out = pathlib.Path("/mnt/out")',
            'out.mkdir(parents=True, exist_ok=True)',
            `(out / "result.json").write_text(json.dumps({"stage": "${stage}", "parents": data}))`,
            `print("STAGE_DONE_${stage}", flush=True)`
        ].join('\n');
    }

    buildPeerHttpScript(selfName: string, port: number, peers: Array<[string, number]>): string {
        return [
            'import os, socket, threading, time, urllib.request, http.server, socketserver',
            'os.makedirs("/tmp/www", exist_ok=True); os.chdir("/tmp/www")',
            `open("id", "w").write("${selfName}")`,
            'hits = 0; lock = threading.Lock()',
            'class H(http.server.SimpleHTTPRequestHandler):',
            '    def do_GET(self):',
            '        global hits',
            '        with lock: hits += 1',
            '        super().do_GET()',
            '    def log_message(self, *a): pass',
            'try:',
            '    class S6(socketserver.ThreadingMixIn, http.server.HTTPServer):',
            '        address_family = socket.AF_INET6',
            '        def server_bind(self):',
            '            self.socket.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)',
            '            super().server_bind()',
            `    srv = S6(("::", ${port}), H)`,
            'except OSError:',
            '    class S4(socketserver.ThreadingMixIn, http.server.HTTPServer): pass',
            `    srv = S4(("0.0.0.0", ${port}), H)`,
            'threading.Thread(target=srv.serve_forever, daemon=True).start()',
            `peers = ${JSON.stringify(peers)}`,
            'for p_env, p_port in peers:',
            '    host = os.environ[p_env]',
            '    if ":" in host and not host.startswith("["): host = f"[{host}]"',
            '    for _ in range(60):',
            '        try:',
            '            urllib.request.urlopen(f"http://{host}:{p_port}/id", timeout=2).read()',
            '            break',
            '        except Exception: time.sleep(1)',
            '    else: raise RuntimeError(f"Failed to reach {p_env}")',
            'for _ in range(30):',
            '    if hits >= len(peers): break',
            '    time.sleep(1)'
        ].join('\n');
    }

    async waitForWorkflowPhase(
        workloadId: string,
        expectedPhases: Phase[],
        timeoutSec = 180,
        intervalSec = 3,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<Workload> {
        let latestWorkload: Workload | undefined;
        workloadsService.workloadsApi.accessToken = accessToken;

        await waitUtils.waitForCondition(
            async () => {
                const { body } = await workloadsService.workloadsApi.getWorkload(workloadId);
                latestWorkload = body;
                return expectedPhases.includes(body.phase);
            },
            `Wait for workflow ${workloadId} to reach phase in [${expectedPhases.join(', ')}]`,
            true,
            timeoutSec,
            intervalSec
        );

        if (!latestWorkload) {
            throw new Error(`Workflow ${workloadId} was not retrieved`);
        }
        return latestWorkload;
    }

    async waitForWorkflowPendingReason(
        workloadId: string,
        expectedReasons: PhaseReason[],
        timeoutSec = 60,
        intervalSec = 3,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<Workload> {
        let latestWorkload: Workload | undefined;
        workloadsService.workloadsApi.accessToken = accessToken;

        await waitUtils.waitForCondition(
            async () => {
                const { body } = await workloadsService.workloadsApi.getWorkload(workloadId);
                latestWorkload = body;
                return (
                    body.phase === Phase.Pending &&
                    Boolean(body.phaseReason && expectedReasons.includes(body.phaseReason))
                );
            },
            `Wait for workflow ${workloadId} to be Pending with reason in [${expectedReasons.join(', ')}]`,
            true,
            timeoutSec,
            intervalSec
        );

        if (!latestWorkload) {
            throw new Error(`Workflow ${workloadId} was not retrieved`);
        }
        return latestWorkload;
    }

    async waitForWorkflowProgress(
        workloadId: string,
        predicate: (entries: WorkflowProgressEntry[]) => boolean,
        description: string,
        timeoutSec = 180,
        intervalSec = 3,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<WorkflowProgressEntry[]> {
        let latestEntries: WorkflowProgressEntry[] = [];

        await waitUtils.waitForCondition(
            async () => {
                latestEntries = await this.getAllWorkflowProgressEntries(workloadId, 200, accessToken);
                return predicate(latestEntries);
            },
            description,
            true,
            timeoutSec,
            intervalSec
        );

        return latestEntries;
    }

    async deleteWorkflowAndWaitCleanup(
        workloadId: string,
        workflowName: string,
        namespace: string,
        timeoutSec = 120,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<void> {
        await this.deleteWorkflow(workloadId, accessToken);

        await waitUtils.waitForCondition(
            async () => {
                const [pods, services] = await Promise.all([
                    kubeCli.CoreV1Api.listNamespacedPod({
                        namespace,
                        labelSelector: `run.ai/workflow=${workflowName}`
                    }),
                    kubeCli.CoreV1Api.listNamespacedService({
                        namespace,
                        labelSelector: `run.ai/workflow=${workflowName}`
                    })
                ]);
                return pods.items.length === 0 && services.items.length === 0;
            },
            `Wait for K8s resources of workflow ${workflowName} (${workloadId}) to be deleted`,
            true,
            timeoutSec,
            3
        );
    }

    async setupMinioForWorkflow(
        namespace: string,
        secretName = 'minio-s3-credentials',
        seedPodName = 'minio-seed-pod'
    ): Promise<MinioSetupResult> {
        await kubeCli.deployMinio(namespace);
        await kubeCli.createMinioService(namespace);
        const serviceIp = await kubeCli.getMinioServiceIP(namespace);
        await kubeCli.createS3Bucket(seedPodName, namespace);

        const base64 = (s: string): string => Buffer.from(s).toString('base64');
        await kubeCli.createSecret(secretName, namespace, {
            AccessKeyId: base64('minioadmin'),
            SecretKey: base64('minioadmin')
        });

        return {
            endpointUrl: `http://${serviceIp}:9000`,
            bucket: 'my-new-bucket',
            secretName
        };
    }

    async cleanupMinioForWorkflow(
        namespace: string,
        secretName = 'minio-s3-credentials',
        seedPodName = 'minio-seed-pod'
    ): Promise<void> {
        const results = await Promise.allSettled([
            kubeCli.deleteSecret(secretName, namespace),
            kubeCli.deletePod(seedPodName, namespace),
            kubeCli.deleteMinioService(namespace),
            kubeCli.deleteMinio(namespace)
        ]);
        for (const result of results) {
            if (result.status === 'rejected') {
                logger.warn(`MinIO cleanup warning in ${namespace}: ${result.reason}`);
            }
        }
    }
}
