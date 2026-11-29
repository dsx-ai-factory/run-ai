/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { V1Pod } from '@kubernetes/client-node';
import { expect, test } from '@playwright/test';
import { kubeCli } from '../../modules/cli';

const exportPath = '/share';
const startServer = `set -eu
mkdir -p /export/share
echo nfs-e2e > /export/share/succeeded.txt
cat >/tmp/ganesha.conf <<'CONF'
NFS_CORE_PARAM { Protocols = 4; Enable_NLM = false; Enable_RQUOTA = false; Allow_Set_Io_Flusher_Fail = true; }
NFSv4 { Graceless = true; }
EXPORT {
    Export_Id = 1; Path = /export/share; Pseudo = ${exportPath};
    Protocols = 4; Transports = TCP; Access_Type = RO; Squash = All_Squash;
    FSAL { Name = VFS; }
}
CONF
exec /usr/local/bin/ganesha.nfsd -F -p /tmp/ganesha.pid -f /tmp/ganesha.conf -L /dev/stderr`;

export const nfsTest = test.extend<{ nfsShare: { server: string; path: string } }>({
    nfsShare: [
        async ({}, use): Promise<void> => {
            const api = kubeCli.CoreV1Api;
            // Keep the server alive while the suite removes workloads from their project namespace.
            const ns = await api.createNamespace({ body: { metadata: { generateName: 'e2e-nfs-' } } });
            const namespace = ns.metadata.name;
            try {
                await expect
                    .poll(
                        async () =>
                            (
                                await api.listNamespacedServiceAccount({
                                    namespace,
                                    fieldSelector: 'metadata.name=default'
                                })
                            ).items.length,
                        { timeout: 30000 }
                    )
                    .toBe(1);
                const name = 'nfs-server';
                await api.createNamespacedPod({
                    namespace,
                    body: {
                        metadata: { name },
                        spec: {
                            automountServiceAccountToken: false,
                            restartPolicy: 'Never',
                            volumes: [{ name: 'export', emptyDir: {} }],
                            containers: [
                                {
                                    name,
                                    image: 'ghcr.io/kubernetes-sigs/nfs-ganesha:V6.5',
                                    command: ['/bin/sh', '-ec', startServer],
                                    volumeMounts: [{ name: 'export', mountPath: '/export' }],
                                    securityContext: {
                                        allowPrivilegeEscalation: false,
                                        // Ganesha uses open_by_handle_at to serve files from the export.
                                        capabilities: { drop: ['ALL'], add: ['DAC_READ_SEARCH'] }
                                    },
                                    readinessProbe: { tcpSocket: { port: 2049 }, periodSeconds: 2 }
                                }
                            ]
                        }
                    }
                });
                const getPod = (): Promise<V1Pod> => api.readNamespacedPod({ namespace, name });
                await expect
                    .poll(
                        async () =>
                            (await getPod()).status?.conditions?.find((c) => c.type === 'Ready')?.status,
                        { timeout: 90000, message: `NFS server in ${namespace} must be ready` }
                    )
                    .toBe('True');
                await use({ server: (await getPod()).status.podIP, path: exportPath });
            } finally {
                await api.deleteNamespace({ name: namespace });
            }
        },
        { timeout: 150000 }
    ]
});
