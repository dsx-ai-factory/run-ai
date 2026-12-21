/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_utils

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	testingutils "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/google/uuid"
)

func TestCanCancelWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    string
		group   *string
		source  *api.SourceApi
		version string
		native  bool
		want    bool
	}{
		{"existing managed workflow", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "3.0.0", true, true},
		{"minimum cluster version", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "2.26.0", true, true},
		{"YAML workflow", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "3.0.0", false, false},
		{"old cluster", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "2.25.0", true, false},
		{"unknown cluster", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "", true, false},
		{"unmanaged workflow", "Workflow", convutils.Ref("argoproj.io"), nil, "3.0.0", true, false},
		{"unrelated group", "Workflow", convutils.Ref("example.com"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "3.0.0", true, false},
		{"unknown group", "Workflow", nil, convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "3.0.0", true, false},
		{"scheduled workflow", "ScheduledWorkflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "3.0.0", true, false},
		{"job", "Job", convutils.Ref("batch"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), "3.0.0", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clusterID := uuid.New()
			mock := checkerClusterClient.NewSimpleMockClient()
			if tc.version != "" {
				mock.WithCluster(clusterID.String(), testingutils.BuildDisplayedCluster(clusterID.String(), tc.version, nil))
			}
			checkerClusterClient.SetMock(mock)
			checker.InitClusterCapabilitiesChecker("", testingutils.GetDefaultClustersCacheConfig(), "")
			workload := &models.WorkloadView{Type: tc.kind, K8sObjectGroup: tc.group, SourceApi: tc.source, ClusterID: clusterID}
			if got := CanCancelWorkflow(context.Background(), workload, tc.native); got != tc.want {
				t.Errorf("CanCancelWorkflow = %v, want %v", got, tc.want)
			}
		})
	}
}
