/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	networkingv1 "k8s.io/api/networking/v1"
)

func newIngressFixture() (*runaiv1.RunaiConfig, *networkingv1.Ingress) {
	return utils.GetDefaultRunaiConfig(), &networkingv1.Ingress{}
}

func TestIngress_UseCertManager(t *testing.T) {
	t.Run("parse url path", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.Internal.Global.ClusterURL = "https://automationtenant-35-223-190-115.webredirect.org"
		require.NoError(t, initIngress(runaiConfig, ingress))
		require.Len(t, ingress.Spec.Rules[0].HTTP.Paths, 1)
		assert.Equal(t, "/cluster-api", ingress.Spec.Rules[0].HTTP.Paths[0].Path)
	})

	t.Run("parse url host", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.Internal.Global.ClusterURL = "https://automationtenant-35-223-190-115.webredirect.org"
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.Equal(t, "automationtenant-35-223-190-115.webredirect.org", ingress.Spec.Rules[0].Host)
	})
}

func TestIngress_TlsSecret(t *testing.T) {
	runaiConfig, ingress := newIngressFixture()
	runaiConfig.Spec.Internal.Global.ClusterURL = "https://www.example.com"
	runaiConfig.Spec.ClusterApi.Ingress.TlsSecret = "runai-cluster-tls-secret"
	require.NoError(t, initIngress(runaiConfig, ingress))
	assert.Equal(t, "www.example.com", ingress.Spec.TLS[0].Hosts[0])
	assert.Equal(t, "runai-cluster-tls-secret", ingress.Spec.TLS[0].SecretName)
}

func TestIngress_CustomAnnotations(t *testing.T) {
	t.Run("should have default nginx annotations", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.NotEmpty(t, ingress.Annotations)
	})

	t.Run("should have custom annotations from ClusterApi config", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.ClusterApi.Ingress.Annotations = map[string]string{
			"test": "test",
		}
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.NotEmpty(t, ingress.Annotations)
		assert.Equal(t, "test", ingress.Annotations["test"])
	})

	t.Run("should have custom annotations from Global config", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.Global.Ingress = &global.Ingress{
			Annotations: map[string]string{
				"global-key": "global-value",
			},
		}
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.NotEmpty(t, ingress.Annotations)
		assert.Equal(t, "global-value", ingress.Annotations["global-key"])
	})

	t.Run("should merge annotations from both ClusterApi and Global configs", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.ClusterApi.Ingress.Annotations = map[string]string{
			"cluster-api-key": "cluster-api-value",
		}
		runaiConfig.Spec.Global.Ingress = &global.Ingress{
			Annotations: map[string]string{
				"global-key": "global-value",
			},
		}
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.Equal(t, "cluster-api-value", ingress.Annotations["cluster-api-key"])
		assert.Equal(t, "global-value", ingress.Annotations["global-key"])
	})

	t.Run("should give precedence to ClusterApi annotations over Global annotations", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.ClusterApi.Ingress.Annotations = map[string]string{
			"shared-key": "from-cluster-api",
		}
		runaiConfig.Spec.Global.Ingress = &global.Ingress{
			Annotations: map[string]string{
				"shared-key": "from-global",
			},
		}
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.Equal(t, "from-cluster-api", ingress.Annotations["shared-key"])
	})

	t.Run("should set CORS annotations by default", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.Equal(t, "true", ingress.Annotations["nginx.ingress.kubernetes.io/enable-cors"])
		assert.Contains(t, ingress.Annotations["nginx.ingress.kubernetes.io/cors-allow-headers"], "Authorization")
		assert.Equal(t, "true", ingress.Annotations["nginx.ingress.kubernetes.io/cors-allow-credentials"])
	})

	t.Run("should scope cors-allow-origin to the control-plane origin (scheme+host, no path/port)", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.Internal.Global.ControlPlane.URL = "https://acme.run.ai:443/some/path"
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.Equal(t, "https://acme.run.ai", ingress.Annotations["nginx.ingress.kubernetes.io/cors-allow-origin"])
	})

	t.Run("should omit cors-allow-origin when the control-plane URL is unknown", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.Internal.Global.ControlPlane.URL = ""
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.NotContains(t, ingress.Annotations, "nginx.ingress.kubernetes.io/cors-allow-origin")
	})

	t.Run("should let customer annotations override the CORS defaults", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		runaiConfig.Spec.ClusterApi.Ingress.Annotations = map[string]string{
			"nginx.ingress.kubernetes.io/enable-cors": "false",
		}
		require.NoError(t, initIngress(runaiConfig, ingress))
		assert.Equal(t, "false", ingress.Annotations["nginx.ingress.kubernetes.io/enable-cors"])
	})

	t.Run("should not share the annotations map reference (deep copy verification)", func(t *testing.T) {
		runaiConfig, ingress := newIngressFixture()
		originalAnnotations := map[string]string{
			"original-key": "original-value",
		}
		runaiConfig.Spec.ClusterApi.Ingress.Annotations = originalAnnotations

		require.NoError(t, initIngress(runaiConfig, ingress))

		// Modify the ingress annotations
		ingress.Annotations["new-key"] = "new-value"

		// Original map should not be affected
		assert.Len(t, originalAnnotations, 1)
		assert.NotContains(t, originalAnnotations, "new-key")
		assert.Equal(t, "original-value", originalAnnotations["original-key"])
	})
}
