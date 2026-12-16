/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"testing"

	cluster_service "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"k8s.io/utils/ptr"
)

func TestValidateMinClusterVersionForMetricsRequiresEveryMinimum(t *testing.T) {
	// GPU utilization stands in for a second gated metric whose minimum is higher than the
	// minimum of GPU memory utilization.
	metricsOnlySupportedFromVersion[api.ORGUNITMETRICTYPE_GPU_UTILIZATION] = "3.1.0"
	t.Cleanup(func() { delete(metricsOnlySupportedFromVersion, api.ORGUNITMETRICTYPE_GPU_UTILIZATION) })

	for _, tc := range []struct {
		name           string
		clusterVersion string
		metricTypes    []api.OrgUnitMetricType
		wantErr        bool
	}{
		{
			name:           "lower minimum requested first",
			clusterVersion: "3.0.0",
			metricTypes:    []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION, api.ORGUNITMETRICTYPE_GPU_UTILIZATION},
			wantErr:        true,
		},
		{
			name:           "lower minimum requested last",
			clusterVersion: "3.0.0",
			metricTypes:    []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_UTILIZATION, api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION},
			wantErr:        true,
		},
		{
			name:           "cluster meets both minimums",
			clusterVersion: "3.1.0",
			metricTypes:    []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION, api.ORGUNITMETRICTYPE_GPU_UTILIZATION},
			wantErr:        false,
		},
		{
			name:           "cluster below the only requested minimum",
			clusterVersion: "2.20.0",
			metricTypes:    []api.OrgUnitMetricType{api.ORGUNITMETRICTYPE_GPU_MEMORY_UTILIZATION},
			wantErr:        true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clusterClient := mocks.NewIClusterExternalClient(t)
			clusterClient.On("GetClusterMinimalDataById", mock.Anything, mock.Anything).Return(&cluster_service.ClustersMinimalData{
				Version: *cluster_service.NewNullableString(ptr.To(tc.clusterVersion)),
			}, nil)

			err := ValidateMinClusterVersionForMetrics(context.Background(), uuid.New(), tc.metricTypes, clusterClient)
			if gotErr := err != nil; gotErr != tc.wantErr {
				t.Errorf("ValidateMinClusterVersionForMetrics() error = %v, want error: %t", err, tc.wantErr)
			}
		})
	}
}
