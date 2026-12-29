/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import fs from 'fs';
import { SchedulingCapabilities } from '../../../../../../modules/api/apis/clusterApi';
import { Resources } from '../../../../../../modules/api/apis/orgUnitApi';

export const SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH =
    process.env.SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH || '/tmp/schedulingFormsUpgradeSnapshot.json';

export type LegacyPoolRole =
    | 'finite-cpu-auto-weights'
    | 'unlimited-limits-custom-weights'
    | 'zero-quota-non-default-rank'
    | 'zero-quota-custom-weights';

export interface LegacyPoolSnapshot {
    role: LegacyPoolRole;
    id: string;
    name: string;
    labelKey: string;
    labelValue: string;
    description: string;
    capabilities: Partial<SchedulingCapabilities>;
}

export interface LegacyOrgUnitSnapshot {
    kind: 'department' | 'project';
    id: string;
    name: string;
    parentId?: string;
    poolRole: LegacyPoolRole;
    poolId: string;
    poolOrder: string[];
    poolResources: Resources | undefined;
}

export interface SchedulingFormsUpgradeSnapshot {
    createdAt: string;
    preUpgradeControlPlaneVersion: string;
    clusterId: string;
    clusterName: string;
    pools: LegacyPoolSnapshot[];
    departments: LegacyOrgUnitSnapshot[];
    projects: LegacyOrgUnitSnapshot[];
}

export function saveUpgradeSnapshot(snapshot: SchedulingFormsUpgradeSnapshot): void {
    fs.writeFileSync(SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH, JSON.stringify(snapshot, null, 2), 'utf-8');
}

export function loadUpgradeSnapshot(): SchedulingFormsUpgradeSnapshot {
    if (!fs.existsSync(SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH)) {
        throw new Error(
            `Upgrade snapshot not found at ${SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH}. Run schedulingFormsPreUpgrade.test.ts before upgrading.`
        );
    }
    return JSON.parse(
        fs.readFileSync(SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH, 'utf-8')
    ) as SchedulingFormsUpgradeSnapshot;
}
