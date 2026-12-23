/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	// Deprecated: use TopOwnerWorkloadIdLabel instead
	TopOwnerUidLabel = "run.ai/top-owner-uid"
	// TopOwnerWorkloadIdLabel - The control-plane workload ID of the top owner of the resource
	// if the workload was created in the CP - would be the control-plane workload ID
	// if created in the cluster - would be the k8s UID of the top owner workload object, and will be equal to ClusterTopOwnerUidLabel value
	TopOwnerWorkloadIdLabel = "run.ai/workload-id"
)
