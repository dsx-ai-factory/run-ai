/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	// UseKaiNodePools selects which NodePool CRD the consumers read. When true they read the
	// KAI NodePool CRD (kai.resources/v1alpha1) instead of the legacy run.ai one.
	// Temporary dev-process toggle for the resource-management migration; flipped by the cutover release.
	UseKaiNodePools = true
)
