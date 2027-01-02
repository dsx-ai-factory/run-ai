/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package configmaps

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/consts"
	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	kcfake "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client/fake"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	gwv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	fakediscovery "k8s.io/client-go/discovery/fake"
	fakeclientset "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestGetLWSStatus(t *testing.T) {
	var (
		ctx         context.Context
		kbClient    client.Client
		scheme      *runtime.Scheme
		runaiConfig *runv1.RunaiConfig
	)

	beforeEach1 := func(t *testing.T) {
		ctx = context.Background()
		scheme = runtime.NewScheme()
		require.NoError(t, appsv1.AddToScheme(scheme))
		require.NoError(t, corev1.AddToScheme(scheme))
		require.NoError(t, runv1.AddToScheme(scheme))
		kbClient = fake.NewClientBuilder().WithScheme(scheme).Build()

		// Create a default RunaiConfig with default LWS namespace
		runaiConfig = &runv1.RunaiConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "runai",
				Namespace: "runai",
			},
		}
		runaiConfig.SetDefaultsWhereNeeded()
	}

	t.Run("when LWS CRD is not installed", func(t *testing.T) {
		t.Run("should return unavailable status", func(t *testing.T) {
			beforeEach1(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			assert.False(t, *status.Available)
			// The function checks deployment first, so we get deployment error, not CRD error
			assert.Contains(t, status.Reason, "Failed to find LeaderWorkerSet operator deployment")
		})
	})

	t.Run("when LWS operator namespace is not found", func(t *testing.T) {
		beforeEach2 := func(t *testing.T) {
			// Create a mock client that returns error when trying to find the namespace
			kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects().Build()
		}

		t.Run("should return unavailable status", func(t *testing.T) {
			beforeEach1(t)
			beforeEach2(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			assert.False(t, *status.Available)
			assert.Contains(t, status.Reason, "Failed to find LeaderWorkerSet operator deployment")
		})
	})

	t.Run("when LWS operator deployment is not found", func(t *testing.T) {
		beforeEach3 := func(t *testing.T) {
			// Create a mock client with namespace but no deployment
			namespace := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: "lws-system",
				},
			}
			kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace).Build()
		}

		t.Run("should return unavailable status", func(t *testing.T) {
			beforeEach1(t)
			beforeEach3(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			assert.False(t, *status.Available)
			assert.Contains(t, status.Reason, "Failed to find LeaderWorkerSet operator deployment")
		})
	})

	t.Run("when LWS operator has no available replicas", func(t *testing.T) {
		beforeEach4 := func(t *testing.T) {
			// Create a mock client with namespace and deployment but no available replicas
			namespace := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: "lws-system",
				},
			}
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "lws-controller-manager",
					Namespace: "lws-system",
				},
				Status: appsv1.DeploymentStatus{
					AvailableReplicas: 0,
				},
			}
			kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace, deployment).Build()
		}

		t.Run("should return unavailable status", func(t *testing.T) {
			beforeEach1(t)
			beforeEach4(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			assert.False(t, *status.Available)
			assert.Equal(t, "LeaderWorkerSet operator has no available replicas", status.Reason)
		})
	})

	t.Run("when LWS is properly installed", func(t *testing.T) {
		beforeEach5 := func(t *testing.T) {
			// Create a mock client with namespace and deployment with available replicas
			namespace := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: "lws-system",
				},
			}
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "lws-controller-manager",
					Namespace: "lws-system",
				},
				Status: appsv1.DeploymentStatus{
					AvailableReplicas: 1,
				},
			}
			kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace, deployment).Build()
		}

		t.Run("should return available status", func(t *testing.T) {
			beforeEach1(t)
			beforeEach5(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			assert.True(t, *status.Available)
			assert.Empty(t, status.Reason)
		})
	})

	t.Run("when LWS is installed in a custom namespace", func(t *testing.T) {
		beforeEach6 := func(t *testing.T) {
			// Override the runaiConfig to use a custom LWS namespace
			customNamespace := "custom-lws-ns"
			runaiConfig.Spec.LWS.Namespace = ptr.To(customNamespace)

			// Create a mock client with custom namespace and deployment with available replicas
			namespace := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: customNamespace,
				},
			}
			deployment := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "lws-controller-manager",
					Namespace: customNamespace,
				},
				Status: appsv1.DeploymentStatus{
					AvailableReplicas: 1,
				},
			}
			kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace, deployment).Build()
		}

		t.Run("should return available status from custom namespace", func(t *testing.T) {
			beforeEach1(t)
			beforeEach6(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			assert.True(t, *status.Available)
			assert.Empty(t, status.Reason)
		})
	})

	t.Run("when service account lacks permissions to create LWS resources", func(t *testing.T) {
		beforeEach7 := func(t *testing.T) {
			// Create a mock client that returns a forbidden error when trying to create a resource
			// and returns the correct namespace when looking it up
			namespace := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: "lws-system",
				},
			}
			kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace).Build()
			// Mock the dryRunCreate to return a forbidden error
			kbClient = &mockClient{
				Client: kbClient,
				createFunc: func(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
					return &kerrors.StatusError{
						ErrStatus: metav1.Status{
							Status:  metav1.StatusFailure,
							Code:    http.StatusForbidden,
							Reason:  metav1.StatusReasonForbidden,
							Message: "leaderworkersets.leaderworkerset.x-k8s.io is forbidden: User \"system:serviceaccount:runai:runai-operator\" cannot create resource \"leaderworkersets\" in API group \"leaderworkerset.x-k8s.io\" in the namespace \"default\"",
						},
					}
				},
			}
		}

		t.Run("should continue checking operator deployment when CRD exists but no permissions", func(t *testing.T) {
			beforeEach1(t)
			beforeEach7(t)
			status := getLWSStatus(ctx, kbClient, runaiConfig)
			// Since we're mocking a forbidden error for CRD check and have the namespace but no operator deployment,
			// we should get an error about not finding the operator deployment
			assert.False(t, *status.Available)
			assert.Contains(t, status.Reason, "Failed to find LeaderWorkerSet operator deployment")
		})
	})
}

// mockClient is a custom client that allows mocking the Create method
type mockClient struct {
	client.Client
	createFunc func(ctx context.Context, obj client.Object, opts ...client.CreateOption) error
}

func (m *mockClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	return m.createFunc(ctx, obj, opts...)
}

func TestGetGatewayAPIStatus(t *testing.T) {
	var (
		ctx             context.Context
		kbClient        kc.HybridClient
		scheme          *runtime.Scheme
		runaiConfig     *runv1.RunaiConfig
		discoveryClient *fakediscovery.FakeDiscovery
	)

	beforeEach1 := func(t *testing.T) {
		ctx = context.Background()
		scheme = runtime.NewScheme()
		require.NoError(t, corev1.AddToScheme(scheme))
		require.NoError(t, runv1.AddToScheme(scheme))
		require.NoError(t, gwv1.Install(scheme))

		fakeClientSet := fakeclientset.NewSimpleClientset()
		discoveryClient = &fakediscovery.FakeDiscovery{Fake: &fakeClientSet.Fake}

		runaiConfig = &runv1.RunaiConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "runai",
				Namespace: "runai",
			},
		}
		runaiConfig.SetDefaultsWhereNeeded()
	}

	t.Run("when gatewayAPI is disabled", func(t *testing.T) {
		t.Run("should return nil", func(t *testing.T) {
			beforeEach1(t)
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
			kbClient = kcfake.New(fakeClient, fakeClient, discoveryClient)
			result := getGatewayAPIStatus(ctx, kbClient, runaiConfig, discoveryClient)
			assert.Nil(t, result)
		})
	})

	t.Run("when gatewayAPI is enabled but HTTPRoute CRD not installed", func(t *testing.T) {
		beforeEach2 := func(t *testing.T) {
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gateway",
				Namespace: "gateway-system",
			}
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
			kbClient = kcfake.New(fakeClient, fakeClient, discoveryClient)

			// API group exists but HTTPRoute kind is not listed
			discoveryClient.Resources = []*metav1.APIResourceList{{
				GroupVersion: "gateway.networking.k8s.io/v1",
				APIResources: []metav1.APIResource{
					{Kind: "Gateway"},
				},
			}}
		}

		t.Run("should return unavailable with CRD reason", func(t *testing.T) {
			beforeEach1(t)
			beforeEach2(t)
			result := getGatewayAPIStatus(ctx, kbClient, runaiConfig, discoveryClient)
			require.NotNil(t, result)
			assert.False(t, *result.Available)

			crdStatus := result.Components["httproute-crd"]
			assert.False(t, *crdStatus.Available)
			assert.Contains(t, crdStatus.Reason, "Gateway API CRDs not installed")

			gwStatus := result.Components["gateway"]
			assert.False(t, *gwStatus.Available)
			assert.Contains(t, gwStatus.Reason, "Gateway API CRDs not installed")
		})
	})

	t.Run("when CRD is installed but Gateway resource not found", func(t *testing.T) {
		beforeEach3 := func(t *testing.T) {
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gateway",
				Namespace: "gateway-system",
			}
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
			kbClient = kcfake.New(fakeClient, fakeClient, discoveryClient)

			discoveryClient.Resources = []*metav1.APIResourceList{{
				GroupVersion: "gateway.networking.k8s.io/v1",
				APIResources: []metav1.APIResource{
					{Kind: "Gateway"},
					{Kind: "HTTPRoute"},
				},
			}}
		}

		t.Run("should return CRD available but gateway unavailable", func(t *testing.T) {
			beforeEach1(t)
			beforeEach3(t)
			result := getGatewayAPIStatus(ctx, kbClient, runaiConfig, discoveryClient)
			require.NotNil(t, result)
			assert.False(t, *result.Available)

			crdStatus := result.Components["httproute-crd"]
			assert.True(t, *crdStatus.Available)

			gwStatus := result.Components["gateway"]
			assert.False(t, *gwStatus.Available)
			assert.Contains(t, gwStatus.Reason, "Gateway gateway-system/my-gateway not found")
		})
	})

	t.Run("when CRD is installed and Gateway resource exists", func(t *testing.T) {
		beforeEach4 := func(t *testing.T) {
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gateway",
				Namespace: "gateway-system",
			}

			gateway := &gwv1.Gateway{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "my-gateway",
					Namespace: "gateway-system",
				},
			}
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(gateway).Build()
			kbClient = kcfake.New(fakeClient, fakeClient, discoveryClient)

			discoveryClient.Resources = []*metav1.APIResourceList{{
				GroupVersion: "gateway.networking.k8s.io/v1",
				APIResources: []metav1.APIResource{
					{Kind: "Gateway"},
					{Kind: "HTTPRoute"},
				},
			}}
		}

		t.Run("should return fully available", func(t *testing.T) {
			beforeEach1(t)
			beforeEach4(t)
			result := getGatewayAPIStatus(ctx, kbClient, runaiConfig, discoveryClient)
			require.NotNil(t, result)
			assert.True(t, *result.Available)

			crdStatus := result.Components["httproute-crd"]
			assert.True(t, *crdStatus.Available)

			gwStatus := result.Components["gateway"]
			assert.True(t, *gwStatus.Available)
		})
	})

	t.Run("when discovery returns an error", func(t *testing.T) {
		beforeEach5 := func(t *testing.T) {
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gateway",
				Namespace: "gateway-system",
			}
			fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
			kbClient = kcfake.New(fakeClient, fakeClient, discoveryClient)

			// Inject a non-NotFound error via reactor to simulate discovery failure
			discoveryClient.PrependReactor("*", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, fmt.Errorf("discovery unavailable")
			})
		}

		t.Run("should return unavailable with CRD check failure reason", func(t *testing.T) {
			beforeEach1(t)
			beforeEach5(t)
			result := getGatewayAPIStatus(ctx, kbClient, runaiConfig, discoveryClient)
			require.NotNil(t, result)
			assert.False(t, *result.Available)

			crdStatus := result.Components["httproute-crd"]
			assert.False(t, *crdStatus.Available)
			assert.Contains(t, crdStatus.Reason, "Gateway API CRD check failed")
		})
	})

	t.Run("when Gateway Get returns a non-NotFound error", func(t *testing.T) {
		beforeEach6 := func(t *testing.T) {
			runaiConfig.Spec.Global.GatewayAPI = &global.GatewayAPI{
				Enabled:   ptr.To(true),
				Name:      "my-gateway",
				Namespace: "gateway-system",
			}

			fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithInterceptorFuncs(interceptor.Funcs{
				Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
					if _, ok := obj.(*gwv1.Gateway); ok {
						return kerrors.NewForbidden(schema.GroupResource{Group: "gateway.networking.k8s.io", Resource: "gateways"}, key.Name, fmt.Errorf("access denied"))
					}
					return c.Get(ctx, key, obj, opts...)
				},
			}).Build()
			kbClient = kcfake.New(fakeClient, fakeClient, discoveryClient)

			discoveryClient.Resources = []*metav1.APIResourceList{{
				GroupVersion: "gateway.networking.k8s.io/v1",
				APIResources: []metav1.APIResource{
					{Kind: "Gateway"},
					{Kind: "HTTPRoute"},
				},
			}}
		}

		t.Run("should return unavailable with error details", func(t *testing.T) {
			beforeEach1(t)
			beforeEach6(t)
			result := getGatewayAPIStatus(ctx, kbClient, runaiConfig, discoveryClient)
			require.NotNil(t, result)
			assert.False(t, *result.Available)

			crdStatus := result.Components["httproute-crd"]
			assert.True(t, *crdStatus.Available)

			gwStatus := result.Components["gateway"]
			assert.False(t, *gwStatus.Available)
			assert.Contains(t, gwStatus.Reason, "failed to get Gateway")
			assert.Contains(t, gwStatus.Reason, "forbidden")
		})
	})
}

func TestGetCRDStatus(t *testing.T) {
	cases := []struct {
		name              string
		resources         []*metav1.APIResourceList
		discoveryErr      error
		expectedAvailable bool
		expectedReason    string
	}{
		{
			"installed",
			[]*metav1.APIResourceList{{GroupVersion: "argoproj.io/v1alpha1", APIResources: []metav1.APIResource{{Kind: "Workflow"}}}},
			nil, true, "",
		},
		{"not installed", nil, nil, false, ""},
		{
			"the group without the Workflow kind",
			[]*metav1.APIResourceList{{GroupVersion: "argoproj.io/v1alpha1", APIResources: []metav1.APIResource{{Kind: "CronWorkflow"}}}},
			nil, false, "",
		},
		{"discovery fails", nil, fmt.Errorf("discovery unavailable"), false, "CRD check failed"},
	}

	t.Run("reports Argo Workflows by its Workflow CRD", func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				discoveryClient := &fakediscovery.FakeDiscovery{Fake: &fakeclientset.NewSimpleClientset().Fake}
				discoveryClient.Resources = tc.resources
				if tc.discoveryErr != nil {
					discoveryClient.PrependReactor("*", "*", func(k8stesting.Action) (bool, runtime.Object, error) {
						return true, nil, tc.discoveryErr
					})
				}

				status := getCRDStatus(discoveryClient, "Workflow", "argoproj.io/v1alpha1")
				require.NotNil(t, status.Available)
				assert.Equal(t, tc.expectedAvailable, *status.Available)
				assert.Contains(t, status.Reason, tc.expectedReason)
			})
		}
	})
}

var gpuFractioningConfigGVK = schema.GroupVersionKind{
	Group:   "gpu-fractioning.kai.scheduler",
	Version: "v1alpha1",
	Kind:    "GpuFractioningConfig",
}

func newDCGMExporterService() *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      consts.DCGMExporterServiceName,
			Namespace: consts.GPUOperatorNamespace,
			Labels:    map[string]string{"app": "nvidia-dcgm-exporter"},
		},
		Spec: corev1.ServiceSpec{
			ClusterIP: "100.0.0.127",
			Ports:     []corev1.ServicePort{{Port: 12345}},
		},
	}
}

func newGpuFractioningConfigWithReadyCondition(t *testing.T, status, message string) *unstructured.Unstructured {
	t.Helper()
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gpuFractioningConfigGVK)
	obj.SetName("default")
	require.NoError(t, unstructured.SetNestedSlice(obj.Object, []interface{}{
		map[string]interface{}{
			"type":    "Ready",
			"status":  status,
			"message": message,
		},
	}, "status", "conditions"))
	return obj
}

func TestGetGpuStackStatus(t *testing.T) {
	var (
		ctx      context.Context
		kbClient client.Client
		scheme   *runtime.Scheme
	)

	beforeEach := func(t *testing.T) {
		ctx = context.Background()
		scheme = runtime.NewScheme()
		require.NoError(t, corev1.AddToScheme(scheme))
		scheme.AddKnownTypeWithName(gpuFractioningConfigGVK, &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(
			gpuFractioningConfigGVK.GroupVersion().WithKind(gpuFractioningConfigGVK.Kind+"List"),
			&unstructured.UnstructuredList{},
		)
	}

	t.Run("reports available when both the nvidia stack and gpu-fractioning readiness pass", func(t *testing.T) {
		beforeEach(t)
		kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			newDCGMExporterService(),
			newGpuFractioningConfigWithReadyCondition(t, "True", "all components are healthy"),
		).Build()

		status := getGpuStackStatus(ctx, kbClient)
		assert.True(t, *status.Available)
		assert.Empty(t, status.Reason)
	})

	t.Run("keeps the stack available and reports the gpu-fractioning component unavailable when only gpu-fractioning readiness fails", func(t *testing.T) {
		beforeEach(t)
		kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			newDCGMExporterService(),
			newGpuFractioningConfigWithReadyCondition(t, "False", "NVIDIA GPU Operator version v25.3.0 is below minimum supported version v26.7.1"),
		).Build()

		status := getGpuStackStatus(ctx, kbClient)
		assert.True(t, *status.Available)
		assert.Empty(t, status.Reason)

		fractioning := status.Components["gpu-fractioning"]
		assert.False(t, *fractioning.Available)
		assert.Equal(t, "NVIDIA GPU Operator version v25.3.0 is below minimum supported version v26.7.1", fractioning.Reason)
	})

	t.Run("reports the nvidia reason when both sub-checks fail", func(t *testing.T) {
		beforeEach(t)
		kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			newGpuFractioningConfigWithReadyCondition(t, "False", "gpu-fractioning failure reason"),
		).Build()

		status := getGpuStackStatus(ctx, kbClient)
		assert.False(t, *status.Available)
		assert.Contains(t, status.Reason, "dcgm-exporter service not found")

		nvidiaStatus := status.Components["nvidia"]
		assert.False(t, *nvidiaStatus.Available)
	})

	t.Run("reports unavailable with the nvidia reason when only the nvidia stack check fails", func(t *testing.T) {
		beforeEach(t)
		kbClient = fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			newGpuFractioningConfigWithReadyCondition(t, "True", "all components are healthy"),
		).Build()

		status := getGpuStackStatus(ctx, kbClient)
		assert.False(t, *status.Available)
		assert.Contains(t, status.Reason, "dcgm-exporter service not found")
	})
}
