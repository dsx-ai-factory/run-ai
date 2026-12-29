/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_utils

import (
	"context"
	"net/http"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	workloadsTesting "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestCanCancelWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   string
		group  *string
		source *api.SourceApi
		native bool
		want   bool
	}{
		{"existing managed workflow", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, true},
		{"YAML workflow", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), false, false},
		{"unmanaged workflow", "Workflow", convutils.Ref("argoproj.io"), nil, true, false},
		{"unrelated group", "Workflow", convutils.Ref("example.com"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
		{"unknown group", "Workflow", nil, convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
		{"scheduled workflow", "ScheduledWorkflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
		{"job", "Job", convutils.Ref("batch"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workload := &models.WorkloadView{Type: tc.kind, K8sObjectGroup: tc.group, SourceApi: tc.source}
			if got := CanCancelWorkflow(workload, tc.native); got != tc.want {
				t.Errorf("CanCancelWorkflow = %v, want %v", got, tc.want)
			}
		})
	}
}

var _ = Describe("ValidateArgoWorkflowsInstalled", func() {
	ctx := context.Background()
	argoCluster := uuid.NewString()
	noArgoCluster := uuid.NewString()

	setClusters := func(noArgoClusterHasArgo bool) {
		checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().
			WithCluster(argoCluster, workloadsTesting.BuildDisplayedClusterWithArgoWorkflows(argoCluster, workloadsTesting.TestClusterVersionWorkflows, true)).
			WithCluster(noArgoCluster, workloadsTesting.BuildDisplayedClusterWithArgoWorkflows(noArgoCluster, workloadsTesting.TestClusterVersionWorkflows, noArgoClusterHasArgo)))
	}

	BeforeEach(func() {
		setClusters(false)
		checker.InitClusterCapabilitiesChecker("", workloadsTesting.GetDefaultClustersCacheConfig(), "")
	})

	It("accepts a cluster with Argo Workflows", func() {
		Expect(ValidateArgoWorkflowsInstalled(ctx, argoCluster)).To(BeNil())
	})

	It("rejects a cluster without Argo Workflows", func() {
		err := ValidateArgoWorkflowsInstalled(ctx, noArgoCluster)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
		Expect(err.Message).To(Equal(ArgoWorkflowsNotInstalledMsg))
	})

	It("accepts a cluster once Argo Workflows is installed on it", func() {
		Expect(ValidateArgoWorkflowsInstalled(ctx, noArgoCluster)).NotTo(BeNil())
		setClusters(true)
		Expect(ValidateArgoWorkflowsInstalled(ctx, noArgoCluster)).To(BeNil())
	})
})
