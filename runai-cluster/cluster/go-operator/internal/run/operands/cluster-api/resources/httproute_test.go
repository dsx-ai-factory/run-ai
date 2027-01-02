/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"
	gwv1 "sigs.k8s.io/gateway-api/apis/v1"
)

const testClusterURL = "https://cluster.example.com"

func TestClusterApiHTTPRoute(t *testing.T) {
	t.Run("Enabled", func(t *testing.T) {
		t.Run("should be disabled when gatewayAPI is nil", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = nil
			r := NewHTTPRouteResource("cluster-api", nil, runaiConfig)
			assert.False(t, r.Enabled())
		})

		t.Run("should be disabled when gatewayAPI.name is empty", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "",
				Namespace: "gw-ns",
			}
			runaiConfig.Spec.Internal.Global.ClusterURL = testClusterURL
			r := NewHTTPRouteResource("cluster-api", nil, runaiConfig)
			assert.False(t, r.Enabled())
		})

		t.Run("should be enabled when gatewayAPI.enabled is true and clusterURL is set", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gw",
				Namespace: "gw-ns",
			}
			runaiConfig.Spec.Internal.Global.ClusterURL = testClusterURL
			r := NewHTTPRouteResource("cluster-api", nil, runaiConfig)
			assert.True(t, r.Enabled())
		})
	})

	t.Run("initClusterApiHTTPRoute", func(t *testing.T) {
		t.Run("should create HTTPRoute with /cluster-api path", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "test-gateway",
				Namespace: "gateway-system",
			}
			runaiConfig.Spec.Internal.Global.ClusterURL = testClusterURL
			route := &gwv1.HTTPRoute{}
			require.NoError(t, initClusterApiHTTPRoute(runaiConfig, route))

			assert.Equal(t, clusterApiHTTPRouteName, route.Name)
			require.Len(t, route.Spec.Hostnames, 1)
			assert.Equal(t, "cluster.example.com", string(route.Spec.Hostnames[0]))
			require.Len(t, route.Spec.ParentRefs, 1)
			assert.Equal(t, "test-gateway", string(route.Spec.ParentRefs[0].Name))

			require.Len(t, route.Spec.Rules, 1)
			require.Len(t, route.Spec.Rules[0].Matches, 1)
			assert.Equal(t, "/cluster-api", *route.Spec.Rules[0].Matches[0].Path.Value)
		})

		t.Run("should route to cluster-api backend on correct port", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "test-gateway",
				Namespace: "gateway-system",
			}
			runaiConfig.Spec.Internal.Global.ClusterURL = testClusterURL
			route := &gwv1.HTTPRoute{}
			require.NoError(t, initClusterApiHTTPRoute(runaiConfig, route))

			backendRefs := route.Spec.Rules[0].BackendRefs
			require.Len(t, backendRefs, 1)
			assert.Equal(t, name, string(backendRefs[0].Name))
			assert.Equal(t, int(serviceInPort), int(*backendRefs[0].Port))
		})

		t.Run("should include security header filter", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "test-gateway",
				Namespace: "gateway-system",
			}
			runaiConfig.Spec.Internal.Global.ClusterURL = testClusterURL
			route := &gwv1.HTTPRoute{}
			require.NoError(t, initClusterApiHTTPRoute(runaiConfig, route))

			require.Len(t, route.Spec.Rules[0].Filters, 1)
			assert.Equal(t, gwv1.HTTPRouteFilterResponseHeaderModifier, route.Spec.Rules[0].Filters[0].Type)
		})

		t.Run("should use per-operand gateway override when set", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "global-gateway",
				Namespace: "global-ns",
			}
			runaiConfig.Spec.ClusterApi.GatewayAPI = &common.GatewayRef{
				Name:      "override-gateway",
				Namespace: "override-ns",
			}
			runaiConfig.Spec.Internal.Global.ClusterURL = testClusterURL
			route := &gwv1.HTTPRoute{}
			require.NoError(t, initClusterApiHTTPRoute(runaiConfig, route))

			require.Len(t, route.Spec.ParentRefs, 1)
			assert.Equal(t, "override-gateway", string(route.Spec.ParentRefs[0].Name))
			require.NotNil(t, route.Spec.ParentRefs[0].Namespace)
			assert.Equal(t, "override-ns", string(*route.Spec.ParentRefs[0].Namespace))
		})
	})
}
