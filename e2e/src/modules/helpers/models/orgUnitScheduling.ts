/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { SchedulingCapabilities } from '../../api/apis/clusterApi';
import { KubernetesObject } from '@kubernetes/client-node';
import { Resources } from '../../api/apis/orgUnitApi';

export type SchedulingOrgUnit = {
    kind: 'department' | 'project';
    id: string;
    name: string;
    parentId?: string;
    namespace?: string;
};
export type SchedulingPool = {
    nodePoolId: string;
    nodePoolName: string;
    readonly labelKey?: string;
    readonly labelValue?: string;
};
export type SchedulingSnapshotTarget = { unit: SchedulingOrgUnit; pool: SchedulingPool };
export type SchedulingHierarchyCreation = {
    department: SchedulingOrgUnit & { statusCode: number };
    project: SchedulingOrgUnit & { statusCode: number };
    units: SchedulingOrgUnit[];
};
export type SchedulingResourceValues = { deserved: number; limit: number; overQuotaWeight: number };
export type SchedulingQueueResourceValues = { quota: number; limit: number; overQuotaWeight: number };
export type SchedulingResources = Record<'gpu' | 'cpu' | 'memory', SchedulingResourceValues>;
export type SchedulingQueueResources = Record<'gpu' | 'cpu' | 'memory', SchedulingQueueResourceValues>;
export type OrgUnitSchedulingState = { resources: SchedulingResources; priority: number };
export type QueueSchedulingState = { resources: SchedulingQueueResources; priority: number };
export type SchedulingSnapshot = {
    orgUnitId: string;
    orgUnitName: string;
    orgUnitKind: SchedulingOrgUnit['kind'];
    nodePoolId: string;
    nodePoolName: string;
    capabilities: SchedulingCapabilities;
    api: Resources;
    entry: OrgUnitSchedulingState;
    queue: QueueSchedulingState;
};

export interface SchedulingOrgUnitCrd extends KubernetesObject {
    spec?: {
        queues?: Array<{ name: string; nodepool: string; resources: SchedulingResources; priority: number }>;
    };
}
export interface SchedulingQueueCrd extends KubernetesObject {
    spec?: QueueSchedulingState;
}
