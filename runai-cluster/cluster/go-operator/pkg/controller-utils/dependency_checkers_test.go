/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"regexp"
	"testing"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/consts"
	"github.com/jarcoal/httpmock"
	ocpconf "github.com/openshift/api/config/v1"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDependencyCheckers(t *testing.T) {
	var (
		k8s rclient.Client
	)

	beforeEach1 := func(t *testing.T) {
		k8s = fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
	}

	t.Run("Prometheus operator", func(t *testing.T) {
		t.Run("prometheus operator exists", func(t *testing.T) {
			possibleOperatorLocations := []struct {
				deploymentName      string
				deploymentNamespace string
			}{
				{
					deploymentName:      consts.PrometheusOperatorDeploymentName,
					deploymentNamespace: consts.MonitoringNamespace,
				},
				{
					deploymentName:      consts.RancherMonitoringOperatorDeploymentName,
					deploymentNamespace: consts.RancherMonitoringSystemNamespace,
				},
			}

			for _, location := range possibleOperatorLocations {
				t.Run(fmt.Sprintf("should return its namespace(%s) correctly", location.deploymentNamespace), func(t *testing.T) {
					beforeEach1(t)
					require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
						ObjectMeta: metav1.ObjectMeta{
							Name: location.deploymentNamespace,
						},
					}))

					require.NoError(t, k8s.Create(context.Background(), &appsv1.Deployment{
						ObjectMeta: metav1.ObjectMeta{
							Name:      location.deploymentName,
							Namespace: location.deploymentNamespace,
						},
					}))

					ns, err := GetPrometheusOperatorNamespace(context.Background(), k8s)
					require.NoError(t, err)
					assert.Equal(t, location.deploymentNamespace, ns)
				})
			}
		})

		t.Run("should fail if prometheus operator is not found", func(t *testing.T) {
			beforeEach1(t)
			_, err := GetPrometheusOperatorNamespace(context.Background(), k8s)
			require.Error(t, err)
		})

		t.Run("OCP", func(t *testing.T) {
			beforeEach2 := func(t *testing.T) {
				k8s = fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).WithObjects(
					&ocpconf.ClusterVersion{
						ObjectMeta: metav1.ObjectMeta{
							Name: "version",
						},
					},
					&v1.Namespace{
						ObjectMeta: metav1.ObjectMeta{
							Name: consts.OpenshiftMonitoringNamespace,
						},
					},
					&appsv1.Deployment{
						ObjectMeta: metav1.ObjectMeta{
							Name:      consts.PrometheusOperatorDeploymentName,
							Namespace: consts.OpenshiftMonitoringNamespace,
						},
					}).Build()

			}

			t.Run("should return the openshift-monitoring namespace when a single operator is installed", func(t *testing.T) {
				beforeEach1(t)
				beforeEach2(t)
				ns, err := GetPrometheusOperatorNamespace(context.Background(), k8s)
				require.NoError(t, err)
				assert.Equal(t, consts.OpenshiftMonitoringNamespace, ns)
			})

			t.Run("should return the openshift-monitoring namespace when multiple operators are installed", func(t *testing.T) {
				beforeEach1(t)
				beforeEach2(t)
				require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
					ObjectMeta: metav1.ObjectMeta{
						Name: "openshift-user-workload-monitoring",
					},
				}))

				require.NoError(t, k8s.Create(context.Background(), &appsv1.Deployment{
					ObjectMeta: metav1.ObjectMeta{
						Name:      consts.PrometheusOperatorDeploymentName,
						Namespace: "openshift-user-workload-monitoring",
					},
				}))

				ns, err := GetPrometheusOperatorNamespace(context.Background(), k8s)
				require.NoError(t, err)
				assert.Equal(t, consts.OpenshiftMonitoringNamespace, ns)
			})
		})
	})

	t.Run("DCGM exporter", func(t *testing.T) {
		t.Run("should return dcgm-exporter's service if it exists", func(t *testing.T) {
			beforeEach1(t)
			require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: consts.GPUOperatorNamespace,
				},
			}))

			require.NoError(t, k8s.Create(context.Background(), &v1.Service{
				ObjectMeta: metav1.ObjectMeta{
					Name:      consts.DCGMExporterServiceName,
					Namespace: consts.GPUOperatorNamespace,
					Labels: map[string]string{
						"app": "nvidia-dcgm-exporter",
					},
				},
			}))

			svc, err := GetDCGMExporterService(context.Background(), k8s)
			assert.NotNil(t, svc.Name)
			require.NoError(t, err)
		})

		t.Run("should fail if dcgm-exporter's service is not found", func(t *testing.T) {
			beforeEach1(t)
			_, err := GetDCGMExporterService(context.Background(), k8s)
			require.Error(t, err)
		})

		t.Run("should find the GPUCluster (DRA) mode exporter service", func(t *testing.T) {
			beforeEach1(t)
			require.NoError(t, k8s.Create(context.Background(), &v1.Service{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "nvidia-dcgm-exporter-dra",
					Namespace: consts.GPUOperatorNamespace,
					Labels: map[string]string{
						"app":                         "nvidia-dcgm-exporter-dra",
						"app.kubernetes.io/component": "nvidia-dcgm-exporter",
					},
				},
			}))

			svc, err := GetDCGMExporterService(context.Background(), k8s)
			require.NoError(t, err)
			assert.Equal(t, "nvidia-dcgm-exporter-dra", svc.Name)
		})

		t.Run("should not count a service matching several label selectors twice", func(t *testing.T) {
			beforeEach1(t)
			require.NoError(t, k8s.Create(context.Background(), &v1.Service{
				ObjectMeta: metav1.ObjectMeta{
					Name:      consts.DCGMExporterServiceName,
					Namespace: consts.GPUOperatorNamespace,
					Labels: map[string]string{
						"app":                    "nvidia-dcgm-exporter",
						"app.kubernetes.io/name": "nvidia-dcgm-exporter",
					},
				},
			}))

			svc, err := GetDCGMExporterService(context.Background(), k8s)
			require.NoError(t, err)
			assert.Equal(t, consts.DCGMExporterServiceName, svc.Name)
		})

		t.Run("should fail when two distinct exporter services exist", func(t *testing.T) {
			beforeEach1(t)
			for _, name := range []string{"nvidia-dcgm-exporter", "nvidia-dcgm-exporter-dra"} {
				require.NoError(t, k8s.Create(context.Background(), &v1.Service{
					ObjectMeta: metav1.ObjectMeta{
						Name:      name,
						Namespace: consts.GPUOperatorNamespace,
						Labels:    map[string]string{"app": name},
					},
				}))
			}

			_, err := GetDCGMExporterService(context.Background(), k8s)
			require.ErrorContains(t, err, "more than one dcgm-exporter service")
		})

		t.Run("should return an explicit error for a service without ports", func(t *testing.T) {
			beforeEach1(t)
			_, err := DCGMExporterPort(&v1.Service{
				ObjectMeta: metav1.ObjectMeta{Name: "nvidia-dcgm-exporter", Namespace: consts.GPUOperatorNamespace},
			})
			require.ErrorContains(t, err, "has no ports")
		})
	})

	t.Run("DCGM exporter status check", func(t *testing.T) {
		beforeEach3 := func(t *testing.T) {
			httpmock.Activate()
			t.Cleanup(httpmock.DeactivateAndReset)
		}

		bracketedHostCases := []struct {
			name        string
			clusterIP   string
			expectedURL string
		}{
			{name: "IPv4", clusterIP: "100.0.0.127", expectedURL: "http://100.0.0.127:9400/metrics"},
			{name: "IPv6", clusterIP: "fd00:10:96::5", expectedURL: "http://[fd00:10:96::5]:9400/metrics"},
		}
		for _, tc := range bracketedHostCases {
			t.Run("should reach the exporter service with a bracketed host when needed/"+tc.name, func(t *testing.T) {
				beforeEach3(t)
				httpmock.RegisterResponder("GET", tc.expectedURL, httpmock.NewStringResponder(200, "DCGM_FI_DEV_GPU_UTIL 1"))
				svc := &v1.Service{Spec: v1.ServiceSpec{
					ClusterIP: tc.clusterIP,
					Ports:     []v1.ServicePort{{Port: 9400}},
				}}

				body, err := getMetricsFromExporterService(svc)

				require.NoError(t, err)
				assert.Contains(t, body, "DCGM_FI_DEV_GPU_UTIL")
			})
		}

		t.Run("should return dcgm-exporter's service exist and no missing metrics", func(t *testing.T) {
			beforeEach1(t)
			beforeEach3(t)
			require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: consts.GPUOperatorNamespace,
				},
			}))

			require.NoError(t, k8s.Create(context.Background(), &v1.Service{
				ObjectMeta: metav1.ObjectMeta{
					Name:      consts.DCGMExporterServiceName,
					Namespace: consts.GPUOperatorNamespace,
					Labels: map[string]string{
						"app": "nvidia-dcgm-exporter",
					},
				},
				Spec: v1.ServiceSpec{
					ClusterIP: "100.0.0.127",
					Ports: []v1.ServicePort{
						{Port: 12345},
					},
				},
			}))

			svc, err := GetDCGMExporterService(context.Background(), k8s)
			require.NoError(t, err)
			httpmock.RegisterResponder("GET", "http://100.0.0.127:12345/metrics", func(request *http.Request) (*http.Response, error) {
				resp, err := httpmock.NewJsonResponse(200, map[string]interface{}{
					"DCGM_FI_DEV_FB_USED": 1, "DCGM_FI_DEV_FB_FREE": 1, "DCGM_FI_DEV_GPU_UTIL": 1,
				})
				return resp, err
			})

			err, missingMetrics := VerifyNvidiaStackExistsInRightState(svc)
			assert.NoError(t, err)
			assert.Empty(t, missingMetrics)
		})

		t.Run("should return dcgm-exporter's service exist and there missing metric", func(t *testing.T) {
			beforeEach1(t)
			beforeEach3(t)
			require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: consts.GPUOperatorNamespace,
				},
			}))

			require.NoError(t, k8s.Create(context.Background(), &v1.Service{
				ObjectMeta: metav1.ObjectMeta{
					Name:      consts.DCGMExporterServiceName,
					Namespace: consts.GPUOperatorNamespace,
					Labels: map[string]string{
						"app": "nvidia-dcgm-exporter",
					},
				},
				Spec: v1.ServiceSpec{
					ClusterIP: "100.0.0.127",
					Ports: []v1.ServicePort{
						{Port: 12345},
					},
				},
			}))

			require.NoError(t, k8s.Create(context.Background(), &v1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "dcgm-exporter-sdchjk123",
					Namespace: consts.GPUOperatorNamespace,
					Labels: map[string]string{
						"app": "nvidia-dcgm-exporter",
					},
				},
			}))

			httpmock.RegisterResponder("GET", "http://100.0.0.127:12345/metrics", func(request *http.Request) (*http.Response, error) {
				resp, err := httpmock.NewJsonResponse(200, map[string]interface{}{
					"DCGM_FI_DEV_FB_USED": 1, "DCGM_FI_DEV_FB_FREE": 1,
				})
				return resp, err
			})

			svc, err := GetDCGMExporterService(context.Background(), k8s)
			require.NoError(t, err)
			err, missingMetrics := VerifyNvidiaStackExistsInRightState(svc)
			assert.NoError(t, err)
			assert.Contains(t, missingMetrics, "DCGM_FI_DEV_GPU_UTIL")
		})
	})

	t.Run("GetComponentNamespace", func(t *testing.T) {
		const (
			gatewayNamespace = "kourier-system"
			gatewayName      = "3scale-kourier-gateway"
		)

		var componentRegex = regexp.MustCompile("kourier.*gateway")

		beforeEach4 := func(t *testing.T) {
			require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: gatewayNamespace,
				},
			}))
		}

		t.Run("should return the namespace when the gateway is a Deployment", func(t *testing.T) {
			beforeEach1(t)
			beforeEach4(t)
			require.NoError(t, k8s.Create(context.Background(), &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      gatewayName,
					Namespace: gatewayNamespace,
				},
			}))

			ns, err := GetComponentNamespace(context.Background(), k8s, componentRegex, "kourier gateway", "")
			require.NoError(t, err)
			assert.Equal(t, gatewayNamespace, ns)
		})

		t.Run("should return the namespace when the gateway is a DaemonSet", func(t *testing.T) {
			beforeEach1(t)
			beforeEach4(t)
			require.NoError(t, k8s.Create(context.Background(), &appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      gatewayName,
					Namespace: gatewayNamespace,
				},
			}))

			ns, err := GetComponentNamespace(context.Background(), k8s, componentRegex, "kourier gateway", "")
			require.NoError(t, err)
			assert.Equal(t, gatewayNamespace, ns)
		})

		t.Run("should honor the expected namespace when the gateway is a DaemonSet", func(t *testing.T) {
			beforeEach1(t)
			beforeEach4(t)
			require.NoError(t, k8s.Create(context.Background(), &appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      gatewayName,
					Namespace: gatewayNamespace,
				},
			}))

			ns, err := GetComponentNamespace(context.Background(), k8s, componentRegex, "kourier gateway", gatewayNamespace)
			require.NoError(t, err)
			assert.Equal(t, gatewayNamespace, ns)

			_, err = GetComponentNamespace(context.Background(), k8s, componentRegex, "kourier gateway", "other-namespace")
			require.Error(t, err)
		})

		t.Run("should fail when neither a Deployment nor a DaemonSet matches", func(t *testing.T) {
			beforeEach1(t)
			beforeEach4(t)
			_, err := GetComponentNamespace(context.Background(), k8s, componentRegex, "kourier gateway", "")
			require.Error(t, err)
			assert.Contains(t, err.Error(), "not found in the cluster")
		})
	})
}
