/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"

	cluster_service "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

var _ = Describe("Metrics minimum cluster version", func() {
	DescribeTable("ValidateMinClusterVersionForMetrics",
		func(clusterVersion string, metricTypes []api.OrgUnitMetricType, wantErr bool) {
			clusterClient := mocks.NewIClusterExternalClient(GinkgoT())
			clusterClient.On("GetClusterMinimalDataById", mock.Anything, mock.Anything).Return(&cluster_service.ClustersMinimalData{
				Version: *cluster_service.NewNullableString(ptr.To(clusterVersion)),
			}, nil).Maybe()

			err := services.ValidateMinClusterVersionForMetrics(context.Background(), uuid.New(), metricTypes, clusterClient)
			if wantErr {
				Expect(err).To(HaveOccurred())
			} else {
				Expect(err).ToNot(HaveOccurred())
			}
		},
		Entry("metrics without a minimum version pass on any cluster",
			"2.20.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_ALLOCATION}, false),
		Entry("GPU memory utilization is rejected before 2.21",
			"2.20.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION}, true),
		Entry("GPU memory utilization is accepted from 2.21",
			"2.21.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION}, false),
		Entry("vLLM input tokens are rejected before 3.1",
			"3.0.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL}, true),
		Entry("vLLM output tokens are rejected before 3.1",
			"3.0.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL}, true),
		Entry("vLLM token totals are accepted from 3.1",
			"3.1.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL, api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL}, false),
		Entry("the strictest minimum applies when a lower one is requested first",
			"3.0.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION, api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL}, true),
		Entry("the strictest minimum applies when a lower one is requested last",
			"3.0.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_VLLM_GENERATION_TOKENS_TOTAL, api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION}, true),
		Entry("metrics with different minimums pass when the cluster meets all of them",
			"3.1.0", []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION, api.ORGUNITMETRICTYPE_VLLM_PROMPT_TOKENS_TOTAL}, false),
	)
})
