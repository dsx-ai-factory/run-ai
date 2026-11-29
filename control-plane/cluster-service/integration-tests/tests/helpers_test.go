/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// nextTenantID hands every test its own tenant, so tests run in parallel without
// seeing each other's clusters.
var nextTenantID atomic.Int32

func init() { nextTenantID.Store(1000) }

// tenantClient returns a client whose requests carry the identity headers that the
// gateway sets in production, for a fresh tenant.
func tenantClient(t *testing.T) (*openapi.APIClient, int32) {
	t.Helper()
	tenantID := nextTenantID.Add(1)
	cfg := &openapi.Configuration{
		Servers:       openapi.ServerConfigurations{{URL: hostURL}},
		DefaultHeader: map[string]string{},
	}
	cfg.AddDefaultHeader("X-Runai-Tenant-Id", fmt.Sprintf("%d", tenantID))
	cfg.AddDefaultHeader("X-Runai-Subject-Id", "integration-test-user")
	cfg.AddDefaultHeader("X-Runai-Subject-Type", "user")
	return openapi.NewAPIClient(cfg), tenantID
}

func uniqueName(prefix string) string {
	return fmt.Sprintf("%s-%s", prefix, uuid.NewString()[:8])
}

// createCluster creates a cluster and deletes it when the test ends.
func createCluster(t *testing.T, client *openapi.APIClient, name, version string) *openapi.DisplayedCluster {
	t.Helper()
	req := openapi.ClusterCreationRequest{Name: name, Version: &version}
	cluster, resp, err := client.ClustersAPI.CreateCluster(context.Background()).ClusterCreationRequest(req).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	t.Cleanup(func() {
		_, _, _ = client.ClustersAPI.DeleteCluster(context.Background(), cluster.Uuid).Execute()
	})
	return cluster
}
