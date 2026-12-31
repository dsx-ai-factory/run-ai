/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources_test

import (
	"context"
	"os"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"

	cpclusterclient "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	remotewritedefinitions "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/prometheus/definitions/remote-write-relabel-configs"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/prometheus/definitions/remote-write-relabel-configs/mocks"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/consts"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/prometheus/resources"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1_internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/openshift/cluster-monitoring-operator/pkg/manifests"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func newTestInternalSpec() *runv1_internal.Internal {
	tenantId := int32(1)
	environment := "test"
	releaseName := "release.name"
	return &runv1_internal.Internal{
		Global: &runv1_internal.Global{
			ControlPlane: &runv1_internal.ControlPlane{
				Config: &runv1_internal.ClusterControlPlaneConfig{
					ClusterControlPlaneConfig: cpclusterclient.ClusterControlPlaneConfig{
						MetricsRemoteWrites: []cpclusterclient.ClusterControlPlaneConfigMetricsRemoteWrite{
							{
								Label: ptr.To("runai"),
								Url:   ptr.To("http://example.com"),
								OrgID: ptr.To("my-org"),
								Credentials: &cpclusterclient.ClusterControlPlaneConfigMetricsRemoteWriteCredentials{
									Username: ptr.To("my-username"),
									Password: ptr.To("my-password"),
								},
							},
							{
								Label: ptr.To("applicative_runai"),
								Url:   ptr.To("http://app.com"),
								Credentials: &cpclusterclient.ClusterControlPlaneConfigMetricsRemoteWriteCredentials{
									Username: ptr.To("my-app"),
									Password: ptr.To("my-password-app"),
								},
							},
						},
						TenantId:    &tenantId,
						Environment: &environment,
						ReleaseName: &releaseName,
					},
				},
			},
		},
	}
}

// TestMain primes the process-wide remote write relabel handler (a sync.Once singleton that
// keeps the first internal spec it is given) with an OpenShift platform. Without this, the
// "check runai_replica" test depends on which test happens to build the handler first.
func TestMain(m *testing.M) {
	spec := newTestInternalSpec()
	spec.Global.Platform = &runv1_internal.Platform{KubernetesFlavor: runv1_internal.KubernetesFlavorOpenShift}
	remotewritedefinitions.GetHandler(spec)
	os.Exit(m.Run())
}

func TestConfigMaps(t *testing.T) {
	t.Run("ConfigMapForRunaiConfig", func(t *testing.T) {
		var (
			operandName    string
			fakeKubeClient client.Client
			runaiConfig    *runaiv1.RunaiConfig
			internalSpec   *runv1_internal.Internal
		)

		beforeEach1 := func(t *testing.T) {
			operandName = "prometheus"
			fakeKubeClient = fake.NewClientBuilder().WithObjects(&v1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "cluster-monitoring-config",
					Namespace: consts.OpenshiftMonitoringNamespace,
				},
			}).Build()

			runaiConfig = &runaiv1.RunaiConfig{}
			internalSpec = newTestInternalSpec()
			runaiConfig.Spec.Internal = internalSpec
			runaiConfig.SetDefaultsWhereNeeded()
		}

		t.Run("when Openshift is enabled", func(t *testing.T) {
			beforeEach2 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1_internal.KubernetesFlavorOpenShift
			}
			t.Run("preserves configuration outside RunAI remote writes", func(t *testing.T) {
				beforeEach1(t)
				beforeEach2(t)
				originalConfig := `
futureTopLevel:
  setting: preserved
nodeExporter:
  collectors:
    netdev:
      enabled: true
prometheusK8s:
  futureSetting:
    enabled: true
  logLevel: debug
  remoteWrite:
    - name: customer
      url: https://customer.example.com
      futureOption:
        enabled: true
`
				fakeKubeClient = fake.NewClientBuilder().WithObjects(&v1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "cluster-monitoring-config",
						Namespace: consts.OpenshiftMonitoringNamespace,
					},
					Data: map[string]string{"config.yaml": originalConfig},
				}).Build()

				result, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
				require.NoError(t, err)

				configMap, ok := result.(*v1.ConfigMap)
				assert.True(t, ok)
				clusterMonitoringConfig := getUnstructuredClusterMonitoringConfig(t, configMap)
				originalClusterMonitoringConfig := getUnstructuredClusterMonitoringConfig(t, &v1.ConfigMap{
					Data: map[string]string{"config.yaml": originalConfig},
				})

				assert.Equal(t, originalClusterMonitoringConfig["futureTopLevel"], clusterMonitoringConfig["futureTopLevel"])
				assert.Equal(t, originalClusterMonitoringConfig["nodeExporter"], clusterMonitoringConfig["nodeExporter"])

				nodeExporter := clusterMonitoringConfig["nodeExporter"].(map[string]interface{})
				collectors := nodeExporter["collectors"].(map[string]interface{})
				assert.NotContains(t, collectors, "softirqs")

				prometheusK8s := clusterMonitoringConfig["prometheusK8s"].(map[string]interface{})
				originalPrometheusK8s := originalClusterMonitoringConfig["prometheusK8s"].(map[string]interface{})
				assert.Equal(t, originalPrometheusK8s["futureSetting"], prometheusK8s["futureSetting"])
				assert.Equal(t, originalPrometheusK8s["logLevel"], prometheusK8s["logLevel"])

				remoteWrites := prometheusK8s["remoteWrite"].([]interface{})
				require.Len(t, remoteWrites, 3)
				assert.Equal(t, originalPrometheusK8s["remoteWrite"].([]interface{})[0], remoteWrites[0])
			})

			t.Run("removes only RunAI remote writes when built-in Prometheus is disabled", func(t *testing.T) {
				beforeEach1(t)
				beforeEach2(t)
				runaiConfig.Spec.Prometheus.Openshift.UseBuiltInPrometheus = ptr.To(false)
				originalConfig := `
prometheusK8s:
  futureSetting: preserved
  remoteWrite:
    - name: customer
      url: https://customer.example.com
      futureOption: preserved
    - name: runai
      url: https://runai.example.com
    - name: applicative_runai
      url: https://applicative-runai.example.com
`
				fakeKubeClient = fake.NewClientBuilder().WithObjects(&v1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "cluster-monitoring-config",
						Namespace: consts.OpenshiftMonitoringNamespace,
					},
					Data: map[string]string{"config.yaml": originalConfig},
				}).Build()

				result, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
				require.NoError(t, err)

				configMap, ok := result.(*v1.ConfigMap)
				assert.True(t, ok)
				clusterMonitoringConfig := getUnstructuredClusterMonitoringConfig(t, configMap)
				prometheusK8s := clusterMonitoringConfig["prometheusK8s"].(map[string]interface{})
				assert.Equal(t, "preserved", prometheusK8s["futureSetting"])

				remoteWrites := prometheusK8s["remoteWrite"].([]interface{})
				require.Len(t, remoteWrites, 1)
				assert.Equal(t, map[string]interface{}{
					"name":         "customer",
					"url":          "https://customer.example.com",
					"futureOption": "preserved",
				}, remoteWrites[0])
			})

			t.Run("rejects malformed monitoring configuration", func(t *testing.T) {
				cases := []struct {
					name   string
					config string
				}{
					{"non-object prometheusK8s", "prometheusK8s: invalid"},
					{"non-array remoteWrite", "prometheusK8s:\n  remoteWrite: invalid"},
					{"non-object remoteWrite entry", "prometheusK8s:\n  remoteWrite:\n    - invalid"},
				}
				for _, tc := range cases {
					t.Run(tc.name, func(t *testing.T) {
						beforeEach1(t)
						beforeEach2(t)
						fakeKubeClient = fake.NewClientBuilder().WithObjects(&v1.ConfigMap{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "cluster-monitoring-config",
								Namespace: consts.OpenshiftMonitoringNamespace,
							},
							Data: map[string]string{"config.yaml": tc.config},
						}).Build()

						_, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
						require.Error(t, err)
					})
				}
			})

			t.Run("when labels are set", func(t *testing.T) {
				t.Run("check runai_replica", func(t *testing.T) {
					beforeEach1(t)
					beforeEach2(t)
					runaiConfig.SetDefaultsWhereNeeded()
					result, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
					require.NoError(t, err)
					require.NotNil(t, result)

					configMap, ok := result.(*v1.ConfigMap)
					assert.True(t, ok)

					clusterMonitoringConfig := getClusterMonitoringConfig(t, configMap)

					require.Len(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite, 2)
					for _, rw := range clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite {
						found := false
						for _, rls := range rw.WriteRelabelConfigs {
							if rls.TargetLabel == "runai_replica" && utils.Deref(rls.Replacement) == "A" {
								found = true
								break
							}
						}
						assert.True(t, found)
					}
				})
			})
			t.Run("when CustomCA is enabled", func(t *testing.T) {
				beforeEach3 := func(t *testing.T) {
					runaiConfig.Spec.Internal.Global.CustomCA = &common.CustomCA{
						Enabled: ptr.To(true),
						Secret: &v1.SecretKeySelector{
							LocalObjectReference: v1.LocalObjectReference{
								Name: "my-secret",
							},
							Key: "ca.crt",
						},
					}
				}

				t.Run("should set TLSConfig CA configuration for the first remoteWrite spec", func(t *testing.T) {
					beforeEach1(t)
					beforeEach2(t)
					beforeEach3(t)
					runaiConfig.SetDefaultsWhereNeeded()

					result, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
					require.NoError(t, err)
					require.NotNil(t, result)

					configMap, ok := result.(*v1.ConfigMap)
					assert.True(t, ok)

					clusterMonitoringConfig := getClusterMonitoringConfig(t, configMap)

					require.Len(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite, 2)

					require.NotNil(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig)
					require.NotNil(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig.CA)
					require.NotNil(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig.CA.Secret)
					assert.Equal(t, "my-secret", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig.CA.Secret.Name)
					assert.Equal(t, "ca.crt", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig.CA.Secret.Key)
				})
			})
			t.Run("when CustomCA is disabled", func(t *testing.T) {
				t.Run("should not set TLSConfig CA configuration", func(t *testing.T) {
					beforeEach1(t)
					beforeEach2(t)
					runaiConfig.SetDefaultsWhereNeeded()

					result, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
					require.NoError(t, err)
					require.NotNil(t, result)

					configMap, ok := result.(*v1.ConfigMap)
					assert.True(t, ok)

					clusterMonitoringConfig := getClusterMonitoringConfig(t, configMap)

					require.Len(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite, 2)
					assert.Equal(t, &monitoringv1.SafeTLSConfig{}, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig)
				})
				t.Run("should not set TLSConfig CA configuration with multiple remote writes", func(t *testing.T) {
					beforeEach1(t)
					beforeEach2(t)
					runaiConfig.SetDefaultsWhereNeeded()
					regExpHandlerMock := mocks.NewRemoteWriteRelabelConfigsHandler(t)
					regExpHandlerMock.On("GetRemoteWriteRelabelConfigs", "runai").Return(
						[]monitoringv1.RelabelConfig{{Regex: ".*"}})
					regExpHandlerMock.On("GetRemoteWriteRelabelConfigs", "applicative_runai").Return(
						[]monitoringv1.RelabelConfig{{Regex: "app.*"}})
					runaiConfig.Spec.Prometheus.Spec.SetDefaultsWhereNeeded(internalSpec, regExpHandlerMock, nil)
					result, err := resources.NewConfigMap(operandName, fakeKubeClient, runaiConfig).Object(context.Background())
					require.NoError(t, err)
					require.NotNil(t, result)

					configMap, ok := result.(*v1.ConfigMap)
					assert.True(t, ok)

					clusterMonitoringConfig := getClusterMonitoringConfig(t, configMap)

					require.Len(t, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite, 2)
					assert.Equal(t, &monitoringv1.SafeTLSConfig{}, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].TLSConfig)
					assert.Equal(t, "runai", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].Name)
					assert.Equal(t, "remoteWriteUsername-runai", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].BasicAuth.Username.Key)
					assert.Equal(t, "remoteWritePassword-runai", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[0].BasicAuth.Password.Key)

					assert.Equal(t, &monitoringv1.SafeTLSConfig{}, clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[1].TLSConfig)
					assert.Equal(t, "applicative_runai", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[1].Name)
					assert.Equal(t, "remoteWriteUsername-applicative_runai", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[1].BasicAuth.Username.Key)
					assert.Equal(t, "remoteWritePassword-applicative_runai", clusterMonitoringConfig.PrometheusK8sConfig.RemoteWrite[1].BasicAuth.Password.Key)
				})

			})
		})
	})
}

func getClusterMonitoringConfig(t *testing.T, configMap *v1.ConfigMap) *manifests.ClusterMonitoringConfiguration {
	t.Helper()

	assert.NotEmpty(t, configMap.Data)
	assert.NotEmpty(t, configMap.Data["config.yaml"])

	clusterMonitoringConfig := &manifests.ClusterMonitoringConfiguration{}
	err := yaml.Unmarshal([]byte(configMap.Data["config.yaml"]), clusterMonitoringConfig)
	require.NoError(t, err)

	return clusterMonitoringConfig
}

func getUnstructuredClusterMonitoringConfig(t *testing.T, configMap *v1.ConfigMap) map[string]interface{} {
	t.Helper()

	clusterMonitoringConfig := map[string]interface{}{}
	err := yaml.Unmarshal([]byte(configMap.Data["config.yaml"]), &clusterMonitoringConfig)
	require.NoError(t, err)

	return clusterMonitoringConfig
}
