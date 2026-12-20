/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	testingutils "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/google/uuid"
)

func TestWorkflowCancelCapabilities(t *testing.T) {
	for _, tc := range []struct {
		name       string
		version    string
		config     *checker.ClusterConfiguration
		wantCreate bool
		wantAction bool
	}{
		{"current cluster", "3.0.0", &checker.ClusterConfiguration{}, true, true},
		{"minimum version", "2.26.0", &checker.ClusterConfiguration{}, true, true},
		{"old cluster", "2.25.0", &checker.ClusterConfiguration{}, false, false},
		{"missing cluster configuration", "3.0.0", nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clusterID := uuid.New()
			checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().WithCluster(clusterID.String(),
				testingutils.BuildDisplayedCluster(clusterID.String(), tc.version, nil)))
			checker.InitClusterCapabilitiesChecker("", testingutils.GetDefaultClustersCacheConfig(), "")
			ctx := testingutils.SetContext(testingutils.TestTenant, testingutils.TestUser, []string{})
			service := &WorkloadsService{}
			if got := service.isSuspendSupported(ctx, 1, "Workflow", "argoproj.io", "v1alpha1", clusterID.String()); got != tc.wantCreate {
				t.Errorf("submission suspend support = %v, want %v", got, tc.wantCreate)
			}
			existing := models.WorkloadView{
				ID: uuid.New(), Type: "Workflow", K8sObjectGroup: convutils.Ref("argoproj.io"), K8sObjectVersion: convutils.Ref("v1alpha1"),
				ClusterID: clusterID, SourceApi: convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), SupportSuspend: false,
			}
			response := WorkloadModelToApi(ctx, existing, tc.config)
			if response.ActionsSupport.Suspend != tc.wantAction {
				t.Errorf("existing workflow suspend action = %v, want %v", response.ActionsSupport.Suspend, tc.wantAction)
			}
		})
	}
}
