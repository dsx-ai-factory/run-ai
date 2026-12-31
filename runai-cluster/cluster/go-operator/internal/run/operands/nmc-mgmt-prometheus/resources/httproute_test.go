/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"testing"

	prom_common "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/common/prometheus"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	gwv1 "sigs.k8s.io/gateway-api/apis/v1"
)

func TestNMCPrometheusHTTPRoute(t *testing.T) {

	var runaiConfig *runv1.RunaiConfig

	beforeEach := func(t *testing.T) {
		runaiConfig = &runv1.RunaiConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-config",
				Namespace: "test-namespace",
			},
			Spec: runv1.RunaiConfigSpec{
				Global: &global.Global{},
				Internal: &internal.Internal{
					Global: &internal.Global{},
				},
			},
		}
	}

	t.Run("Enabled", func(t *testing.T) {
		t.Run("should be disabled when gatewayAPI is nil", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = nil
			r := NewHTTPRouteResource("nmc-mgmt-prometheus", nil, runaiConfig)
			assert.False(t, r.Enabled())
		})

		t.Run("should be disabled when gatewayAPI.enabled is false", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled: ptr.To(false),
			}
			r := NewHTTPRouteResource("nmc-mgmt-prometheus", nil, runaiConfig)
			assert.False(t, r.Enabled())
		})

		t.Run("should be enabled when gatewayAPI.enabled is true", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gw",
				Namespace: "gw-ns",
			}
			r := NewHTTPRouteResource("nmc-mgmt-prometheus", nil, runaiConfig)
			assert.True(t, r.Enabled())
		})
	})

	t.Run("initNmcHTTPRoute", func(t *testing.T) {
		t.Run("should create HTTPRoute with prometheus domain and root path", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "test-gateway",
				Namespace: "gateway-system",
			}
			route := &gwv1.HTTPRoute{}
			initNmcHTTPRoute(runaiConfig, route)

			assert.Equal(t, nmcHTTPRouteName, route.Name)
			require.Len(t, route.Spec.Hostnames, 1)
			assert.Equal(t, prom_common.MgmtPrometheusDomain, string(route.Spec.Hostnames[0]))
			require.Len(t, route.Spec.ParentRefs, 1)
			assert.Equal(t, "test-gateway", string(route.Spec.ParentRefs[0].Name))

			require.Len(t, route.Spec.Rules, 1)
			require.Len(t, route.Spec.Rules[0].Matches, 1)
			assert.Equal(t, "/", *route.Spec.Rules[0].Matches[0].Path.Value)
		})

		t.Run("should route to prometheus backend on port 9090", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "test-gateway",
				Namespace: "gateway-system",
			}
			route := &gwv1.HTTPRoute{}
			initNmcHTTPRoute(runaiConfig, route)

			backendRefs := route.Spec.Rules[0].BackendRefs
			require.Len(t, backendRefs, 1)
			assert.Equal(t, prom_common.MgmtPrometheusServiceName, string(backendRefs[0].Name))
			assert.Equal(t, 9090, int(*backendRefs[0].Port))
		})

		t.Run("should include security header filter", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "test-gateway",
				Namespace: "gateway-system",
			}
			route := &gwv1.HTTPRoute{}
			initNmcHTTPRoute(runaiConfig, route)

			require.Len(t, route.Spec.Rules[0].Filters, 1)
			assert.Equal(t, gwv1.HTTPRouteFilterResponseHeaderModifier, route.Spec.Rules[0].Filters[0].Type)
		})

		t.Run("should use per-operand gateway override when set", func(t *testing.T) {
			beforeEach(t)
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "global-gateway",
				Namespace: "global-ns",
			}
			runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusGatewayAPI = &common.GatewayRef{
				Name:      "override-gateway",
				Namespace: "override-ns",
			}
			route := &gwv1.HTTPRoute{}
			initNmcHTTPRoute(runaiConfig, route)

			require.Len(t, route.Spec.ParentRefs, 1)
			assert.Equal(t, "override-gateway", string(route.Spec.ParentRefs[0].Name))
			require.NotNil(t, route.Spec.ParentRefs[0].Namespace)
			assert.Equal(t, "override-ns", string(*route.Spec.ParentRefs[0].Namespace))
		})
	})
}
