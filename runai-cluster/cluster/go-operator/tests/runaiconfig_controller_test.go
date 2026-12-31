/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/controllers/run"
)

func TestRunaiConfigController(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources to control", func(t *testing.T) {
			f := newFixture(t)
			hybridClient := f.hybridClient()
			managedOperands := controller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, f.runaiConfig)
			resources, err := controller.ResourcesForOperands(f.apiCtx,
				managedOperands.GetRemoteClusterEnabled())
			require.NoError(t, err)
			require.NotEmpty(t, resources.CreateOrUpdate)
		})
	})
}
