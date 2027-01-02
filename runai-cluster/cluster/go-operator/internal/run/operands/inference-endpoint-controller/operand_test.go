/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inference_endpoint_controller

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/inference-endpoint-controller/resources"
	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	monitorv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/discovery"
	discoveryfake "k8s.io/client-go/discovery/fake"
	clienttesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type discoveryClient struct {
	kc.HybridClient
	discovery discovery.DiscoveryInterface
}

func (c discoveryClient) NewDiscoveryClient() (discovery.DiscoveryInterface, error) {
	return c.discovery, nil
}

func newInferenceEndpointFixture(t *testing.T) (*runv1.RunaiConfig, discoveryClient) {
	t.Helper()
	config := &runv1.RunaiConfig{ObjectMeta: metav1.ObjectMeta{Namespace: "runai"}}
	config.SetDefaultsWhereNeeded()
	scheme := runtime.NewScheme()
	require.NoError(t, appsv1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, monitorv1.AddToScheme(scheme))
	client := fake.NewClientBuilder().WithScheme(scheme).Build()
	reader := discoveryClient{HybridClient: kc.New(client, client, nil), discovery: &discoveryfake.FakeDiscovery{Fake: &clienttesting.Fake{}}}
	return config, reader
}

func TestInferenceEndpointOperand(t *testing.T) {
	t.Run("reports missing API prerequisites without returning a discovery error", func(t *testing.T) {
		config, reader := newInferenceEndpointFixture(t)
		status, err := Operand(reader, config).Status(context.Background())
		require.NoError(t, err)
		assert.False(t, status.Ready)
		assert.Condition(t, func() bool {
			for _, r := range status.Reasons {
				if strings.Contains(r, "InferenceEndpoint") {
					return true
				}
			}
			return false
		})
	})

	t.Run("renders an HA controller deployment using configured image and probes", func(t *testing.T) {
		config, reader := newInferenceEndpointFixture(t)
		settings := config.Spec.InferenceEndpointController
		settings.Image.Registry = ptr.To("mirror.example")
		settings.Image.Tag = ptr.To("test")
		settings.Replicas = ptr.To[int32](3)
		object, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		deployment := object.(*appsv1.Deployment)
		assert.Equal(t, int32(3), *deployment.Spec.Replicas)
		assert.Equal(t, "runai", deployment.Namespace)
		assert.Equal(t, Name, deployment.Spec.Template.Spec.ServiceAccountName)
		container := deployment.Spec.Template.Spec.Containers[0]
		assert.Equal(t, "mirror.example/inference-endpoint-controller:test", container.Image)
		assert.Contains(t, container.Args, "--leader-elect")
		assert.Contains(t, container.Args, "--metrics-scrape-namespace=runai", "SDK default reaches the controller")
		assert.Equal(t, "/readyz", container.ReadinessProbe.HTTPGet.Path)
		assert.Equal(t, "/healthz", container.LivenessProbe.HTTPGet.Path)
		assert.Equal(t, corev1.ResourceRequirements(*settings.Resources), container.Resources)
	})

	t.Run("passes a configured metrics scrape namespace to the controller", func(t *testing.T) {
		config, reader := newInferenceEndpointFixture(t)
		config.Spec.InferenceEndpointController.MetricsScrapeNamespace = ptr.To("observability")
		object, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		assert.Contains(t, object.(*appsv1.Deployment).Spec.Template.Spec.Containers[0].Args, "--metrics-scrape-namespace=observability")
	})

	t.Run("hardens the controller without assigning an OpenShift UID", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			openShift bool
		}{{"Kubernetes", false}, {"OpenShift", true}} {
			t.Run(tc.name, func(t *testing.T) {
				config, reader := newInferenceEndpointFixture(t)
				if tc.openShift {
					config.Spec.Internal.Global.Platform.KubernetesFlavor = runv1internal.KubernetesFlavorOpenShift
				}
				object, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
				require.NoError(t, err)
				pod := object.(*appsv1.Deployment).Spec.Template.Spec
				assert.Equal(t, ptr.To(true), pod.AutomountServiceAccountToken)
				security := pod.Containers[0].SecurityContext
				require.NotNil(t, security)
				assert.Equal(t, ptr.To(true), security.RunAsNonRoot)
				assert.Equal(t, ptr.To(true), security.ReadOnlyRootFilesystem)
				assert.Equal(t, ptr.To(false), security.AllowPrivilegeEscalation)
				assert.Contains(t, security.Capabilities.Drop, corev1.Capability("ALL"))
				assert.Equal(t, corev1.SeccompProfileTypeRuntimeDefault, security.SeccompProfile.Type)
				if tc.openShift {
					assert.Nil(t, security.RunAsUser)
				}
			})
		}
	})

	t.Run("preserves explicit global security settings without modifying them", func(t *testing.T) {
		config, reader := newInferenceEndpointFixture(t)
		global := config.Spec.Global.SecurityContext
		global.RunAsUser = ptr.To[int64](12345)
		global.ReadOnlyRootFilesystem = ptr.To(false)
		global.Capabilities.Add = []corev1.Capability{"NET_BIND_SERVICE"}
		before := *global
		object, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		security := object.(*appsv1.Deployment).Spec.Template.Spec.Containers[0].SecurityContext
		assert.Equal(t, ptr.To[int64](12345), security.RunAsUser)
		assert.Equal(t, ptr.To(false), security.ReadOnlyRootFilesystem)
		assert.Equal(t, []corev1.Capability{"NET_BIND_SERVICE"}, security.Capabilities.Add)
		assert.Equal(t, before, *global)
	})

	t.Run("drops ALL capabilities next to a drop list set by the administrator", func(t *testing.T) {
		config, reader := newInferenceEndpointFixture(t)
		config.Spec.Global.SecurityContext.Capabilities.Drop = []corev1.Capability{"NET_RAW"}
		object, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		security := object.(*appsv1.Deployment).Spec.Template.Spec.Containers[0].SecurityContext
		assert.ElementsMatch(t, []corev1.Capability{"NET_RAW", "ALL"}, security.Capabilities.Drop)
		assert.Equal(t, []corev1.Capability{"NET_RAW"}, config.Spec.Global.SecurityContext.Capabilities.Drop)
	})

	t.Run("keeps the health probe listener off the metrics port", func(t *testing.T) {
		for _, tc := range []struct {
			name                    string
			metricsPort, healthPort int32
		}{
			{"metrics on another port", 8080, 8081},
			{"metrics on the default health probe port", 8081, 8082},
		} {
			t.Run(tc.name, func(t *testing.T) {
				config, reader := newInferenceEndpointFixture(t)
				config.Spec.InferenceEndpointController.Metrics.Port = tc.metricsPort
				object, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
				require.NoError(t, err)
				container := object.(*appsv1.Deployment).Spec.Template.Spec.Containers[0]
				assert.Contains(t, container.Args, fmt.Sprintf("--metrics-bind-address=:%d", tc.metricsPort))
				assert.Contains(t, container.Args, fmt.Sprintf("--health-probe-bind-address=:%d", tc.healthPort))
				assert.Equal(t, int(tc.healthPort), container.LivenessProbe.HTTPGet.Port.IntValue())
				assert.Equal(t, int(tc.healthPort), container.ReadinessProbe.HTTPGet.Port.IntValue())
			})
		}
	})

	t.Run("connects the metrics monitor to the controller without sending a service account token", func(t *testing.T) {
		config, reader := newInferenceEndpointFixture(t)
		deploymentObject, err := resources.NewDeploymentResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		serviceObject, err := resources.NewServiceResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		monitorObject, err := resources.NewServiceMonitorResource(Name, reader, config).Object(context.Background())
		require.NoError(t, err)
		deployment := deploymentObject.(*appsv1.Deployment)
		service := serviceObject.(*corev1.Service)
		monitor := monitorObject.(*monitorv1.ServiceMonitor)
		assert.Equal(t, deployment.Spec.Selector.MatchLabels, service.Spec.Selector)
		assert.Equal(t, service.Labels, monitor.Spec.Selector.MatchLabels)
		require.Len(t, monitor.Spec.Endpoints, 1)
		assert.Equal(t, service.Spec.Ports[0].Name, monitor.Spec.Endpoints[0].Port)
		endpointJSON, err := json.Marshal(monitor.Spec.Endpoints[0])
		require.NoError(t, err)
		assert.NotContains(t, string(endpointJSON), "bearerTokenFile")
		assert.Nil(t, monitor.Spec.Endpoints[0].Authorization)
		assert.Contains(t, deployment.Spec.Template.Spec.Containers[0].Args, "--metrics-secure=false")
	})
}
