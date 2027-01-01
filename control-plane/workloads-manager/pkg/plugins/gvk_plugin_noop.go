/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package plugins

import (
	"context"

	orgUnitApi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
)

// NoOpPlugin is the default plugin that does nothing
type NoOpPlugin struct{}

func (n *NoOpPlugin) ProcessManifest(_ map[string]any, _ *orgUnitApi.Project) error {
	return nil
}

func (n *NoOpPlugin) ApplyScheduling(_ context.Context, _ map[string]any, _ string, _ *PreviousManifest) error {
	return nil
}
