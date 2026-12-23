/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	NamespaceRunAi              = "runai"
	WorkloadsConfigMapName      = "workloads-config"
	WorkloadsConfigMapNamespace = NamespaceRunAi
	RunaiQueueLabel             = "runai/queue"
	RunaiScheduler              = "runai-scheduler"
	// NodePoolNameLabel is the label key used to associate a resource with a node pool.
	NodePoolNameLabel = "runai/node-pool"
	// Resource reservation pod attributes used by the binder's resource-reservation config.
	ResourceReservationServiceAccountName = "runai-reservation"
	ResourceReservationAppLabelValue      = "runai-reservation"
)
