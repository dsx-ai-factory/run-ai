/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package plugins

import (
	"context"

	orgUnitApi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
)

// GVKPlugin defines the interface for GVK-specific processing
type GVKPlugin interface {
	ProcessManifest(manifest map[string]any, project *orgUnitApi.Project) error
	// ApplyScheduling projects the effective workload metadata after policy evaluation.
	ApplyScheduling(ctx context.Context, manifest map[string]any, clusterID string, previous *PreviousManifest) error
}

// PreviousManifest distinguishes user input from immutable values generated at creation.
// It is nil on create.
type PreviousManifest struct {
	Raw, Effective map[string]any
}
