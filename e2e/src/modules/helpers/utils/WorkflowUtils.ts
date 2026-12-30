/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import http from 'http';
import axios from 'axios';
import { StatusCodes } from 'http-status-codes';
import { V1Pod } from '@kubernetes/client-node';
import { workloadsCrudService } from '../../api';
import {
    HttpResponse,
    Workflow,
    WorkflowCreationRequest,
    WorkflowProgressEntry,
    WorkflowProgressResponse,
    WorkflowRunState,
    WorkflowSpecSpec,
    WorkflowTask
} from '../../api/apis/workloadsApi/generated/api';
import { kubeCli } from '../../cli';
import { config, flowRootState } from '../config/config';
import { logger, waitUtils } from '..';

export class WorkflowUtils {
    private setToken(accessToken: string): void {
        workloadsCrudService.workflowsApi.accessToken = accessToken;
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

    async hasArgoWorkflowCrd(version = 'v1alpha1'): Promise<boolean> {
        const argoWorkflowCrd = await kubeCli.ApiextensionsV1Api.readCustomResourceDefinition({
            name: 'workflows.argoproj.io'
        }).catch((error) => {
            if (error.code !== StatusCodes.NOT_FOUND) {
                throw error;
            }

            return undefined;
        });
        return Boolean(argoWorkflowCrd?.spec.versions.some((v) => v.name === version && v.served));
    }

    async getTaskAttemptLogs(
        projectName: string,
        externalWorkloadName: string,
        container = 'main',
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<string> {
        const baseUrl = config.clusterUrl.replace(/\/$/, '');
        const url = `${baseUrl}/cluster-api/api/v1/${projectName}/workloads/external/external/${externalWorkloadName}/logs/download`;
        const resp = await axios.get<string>(url, {
            params: { container },
            headers: { Authorization: `Bearer ${accessToken}` },
            timeout: 30_000,
            responseType: 'text'
        });
        return typeof resp.data === 'string' ? resp.data : JSON.stringify(resp.data);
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

    async cancelWorkflow(
        workloadId: string,
        accessToken = flowRootState.users.system_administrator.accessToken
    ): Promise<{ response: http.IncomingMessage; body: HttpResponse }> {
        this.setToken(accessToken);
        return workloadsCrudService.workflowsApi.setWorkflowRunState(workloadId, {
            value: WorkflowRunState.Cancel
        });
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

    async extractHttpError(fn: () => Promise<unknown>): Promise<{ statusCode?: number; message: string }> {
        try {
            await fn();
            return { statusCode: undefined, message: '' };
        } catch (err: unknown) {
            const httpErr = err as {
                statusCode?: number;
                response?: { statusCode?: number };
                body?: { message?: string };
                message?: string;
            };
            return {
                statusCode: httpErr?.statusCode ?? httpErr?.response?.statusCode,
                message: httpErr?.body?.message ?? httpErr?.message ?? ''
            };
        }
    }

    buildCpuCompute(): { name: string; cpuCoreRequest: number; cpuMemoryRequest: string } {
        return { name: 'cpu', cpuCoreRequest: 0.1, cpuMemoryRequest: '128Mi' };
    }

    buildGpuCompute(
        gpuDevicesRequest = 1,
        name = 'gpu'
    ): {
        name: string;
        cpuCoreRequest: number;
        cpuMemoryRequest: string;
        gpuDevicesRequest: number;
    } {
        return { name, cpuCoreRequest: 0.1, cpuMemoryRequest: '128Mi', gpuDevicesRequest };
    }

    buildSingleGroupSpec(nodePoolName: string, tasks: WorkflowTask[], useGpu = false): WorkflowSpecSpec {
        return {
            nodePools: [nodePoolName],
            compute: [useGpu ? this.buildGpuCompute() : this.buildCpuCompute()],
            groups: [{ name: 'g1', tasks }]
        };
    }

    buildPeerHttpScript(selfName: string, port: number, peers: Array<[string, number]>, holdSec = 0): string {
        const lines = [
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
            '    else: raise RuntimeError(f"Failed to reach {p_env}")'
        ];

        if (holdSec > 0) {
            lines.push(`time.sleep(${holdSec})`);
        } else {
            lines.push('for _ in range(30):', '    if hits >= len(peers): break', '    time.sleep(1)');
        }

        return lines.join('\n');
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

    async listWorkflowServicesAndPodGroups(
        namespace: string,
        workflowName: string
    ): Promise<{ servicesCount: number; podGroupsCount: number }> {
        const [services, podGroups] = await Promise.all([
            kubeCli.CoreV1Api.listNamespacedService({
                namespace,
                labelSelector: `run.ai/workflow=${workflowName}`
            }),
            kubeCli.CustomObjectsApi.listNamespacedCustomObject({
                group: 'scheduling.run.ai',
                version: 'v2alpha2',
                namespace,
                plural: 'podgroups',
                labelSelector: `run.ai/workflow=${workflowName}`
            })
        ]);
        const pgItems = (podGroups as { items?: unknown[] })?.items ?? [];
        return { servicesCount: services.items.length, podGroupsCount: pgItems.length };
    }

    buildS3StageScript(stage: string, parentStage?: string, verifyReadOnly = false): string {
        const lines = ['import json, pathlib, hashlib', 'data = {}'];

        if (parentStage) {
            lines.push(
                `p = pathlib.Path("/mnt/in/${parentStage}/result.json")`,
                'raw = p.read_bytes()',
                'obj = json.loads(raw)',
                `assert obj["stage"] == "${parentStage}"`,
                `data["${parentStage}"] = hashlib.sha256(raw).hexdigest()`
            );

            if (verifyReadOnly) {
                lines.push(
                    `probe = pathlib.Path("/mnt/in/${parentStage}/.qa-write-probe")`,
                    'try:',
                    '    probe.write_text("probe")',
                    '    raise AssertionError("upstream input dir should be read-only")',
                    'except OSError:',
                    '    print("INPUT_READ_ONLY", flush=True)'
                );
            }
        }

        lines.push(
            'out = pathlib.Path("/mnt/out")',
            'out.mkdir(parents=True, exist_ok=True)',
            `(out / "result.json").write_text(json.dumps({"stage": "${stage}", "parents": data}))`,
            `print("STAGE_DONE_${stage}", flush=True)`
        );

        return lines.join('\n');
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
                const [pods, services, podGroups] = await Promise.all([
                    kubeCli.CoreV1Api.listNamespacedPod({
                        namespace,
                        labelSelector: `run.ai/workflow=${workflowName}`
                    }),
                    kubeCli.CoreV1Api.listNamespacedService({
                        namespace,
                        labelSelector: `run.ai/workflow=${workflowName}`
                    }),
                    kubeCli.CustomObjectsApi.listNamespacedCustomObject({
                        group: 'scheduling.run.ai',
                        version: 'v2alpha2',
                        namespace,
                        plural: 'podgroups',
                        labelSelector: `run.ai/workflow=${workflowName}`
                    })
                ]);
                const pgItems = (podGroups as { items?: unknown[] })?.items ?? [];
                return pods.items.length === 0 && services.items.length === 0 && pgItems.length === 0;
            },
            `Wait for K8s resources of workflow ${workflowName} (${workloadId}) to be deleted`,
            true,
            timeoutSec,
            3
        );
    }
}
