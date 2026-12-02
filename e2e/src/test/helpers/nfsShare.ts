/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test } from '@playwright/test';
import { expect } from 'chai';
import { kubeCli, runaiCliV2 } from '../../modules/cli';
import { cliV2WorkloadType, execFlags } from '../../modules/cli/tools/RunaiCliV2.constants';

export const nfsTest = test.extend<{ nfsShare: { server: string; path: string } }>({
    nfsShare: async ({}, use): Promise<void> => {
        // Kubelet mounts the volume from the node, where cluster service DNS may be unavailable.
        const service = await kubeCli.getServiceByName('kube-system', 'nfs-server');
        const server = service?.spec?.clusterIP;
        if (!server || server === 'None') {
            throw new Error('Expected NFS service kube-system/nfs-server with a ClusterIP');
        }
        await use({ server, path: '/' });
    }
});

export function checkNfsMount(
    expectedSource: string,
    project: string,
    pod: string,
    workload: string,
    workloadType: cliV2WorkloadType
): void {
    // A clean export can be empty. Verify it is readable and backed by the expected NFS mount.
    const result = runaiCliV2.exec(
        {
            [execFlags.project]: project,
            [execFlags.pod]: pod,
            [execFlags.command]: 'sh -ec \'ls /volume1path >/dev/null && df -P /volume1path\''
        },
        workload,
        workloadType
    );
    const fields = result.stdout.trim().split('\n').pop().trim().split(/\s+/);
    expect(fields[0]).to.equal(expectedSource);
    expect(fields[fields.length - 1]).to.equal('/volume1path');
}
