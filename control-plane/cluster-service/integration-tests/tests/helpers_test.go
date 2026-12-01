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

var nextTenantID atomic.Int32

func init() { nextTenantID.Store(1000) }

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

func createCluster(t *testing.T, client *openapi.APIClient, name, version string) *openapi.DisplayedCluster {
	t.Helper()
	req := openapi.ClusterCreationRequest{Name: name, Version: &version}
	cluster, resp, err := client.ClustersAPI.CreateCluster(context.Background()).ClusterCreationRequest(req).Execute()
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	t.Cleanup(func() {
		_, resp, err := client.ClustersAPI.DeleteCluster(context.Background(), cluster.Uuid).Execute()
		if err != nil && (resp == nil || resp.StatusCode != http.StatusNotFound) {
			t.Errorf("delete cluster %s during cleanup: %v", cluster.Uuid, err)
		}
	})
	return cluster
}
