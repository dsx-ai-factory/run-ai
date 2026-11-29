/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// The installer reads the control plane config of its own cluster with its bootstrap
// token. Token validation happens upstream, so here the service must return the config
// of the requested cluster.
func TestGetClusterControlPlaneConfig(t *testing.T) {
	t.Parallel()
	client, tenantID := tenantClient(t)
	cluster := createCluster(t, client, uniqueName("cp-config"), "1.0.0")

	config, resp, err := client.ControlPlaneConfigAPI.GetClusterControlPlaneConfig(context.Background(), cluster.Uuid).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, cluster.Name, config.GetClusterName())
	require.Equal(t, tenantID, config.GetTenantId())
	require.NotEmpty(t, config.GetAgent().Client.GetSecret())
	require.NotEmpty(t, config.GetWorkloads().Client.GetSecret())
}
