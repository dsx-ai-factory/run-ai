/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package async_events

type WorkloadSubmissionsDeleted struct {
	TenantId    string   `json:"tenant_id"`
	WorkloadIds []string `json:"workload_ids"`
}

func NewWorkloadSubmissionsDeleted(tenantId string, workloadIds []string) *WorkloadSubmissionsDeleted {
	return &WorkloadSubmissionsDeleted{TenantId: tenantId, WorkloadIds: workloadIds}
}
