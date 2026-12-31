/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	kaiv1 "github.com/kai-scheduler/api/kai/v1"
	kaicommon "github.com/kai-scheduler/api/kai/v1/common"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// gpuAPIs describes which GPU-related APIs the fake cluster serves.
type gpuAPIs struct {
	// gpuClusterAPI and fractioningAPI are whether the CRD is installed. When false, reads of that
	// kind fail with a no-match error, as a real API server does for an unknown resource.
	gpuClusterAPI  bool
	fractioningAPI bool
	// gpuCluster and fractioningConfig are whether an instance exists.
	gpuCluster        bool
	fractioningConfig bool
	// failGPUClusterWith, when set, is returned for every GPUCluster read.
	failGPUClusterWith error
}

func gpuSharingTestClient(t *testing.T, apis gpuAPIs) client.Client {
	s := runtime.NewScheme()
	require.NoError(t, clientgoscheme.AddToScheme(s))
	require.NoError(t, kaiv1.AddToScheme(s))

	gpuClusterGVK := gpuClusterListGVK
	gpuClusterGVK.Kind = "GPUCluster"
	s.AddKnownTypeWithName(gpuClusterGVK, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(gpuClusterListGVK, &unstructured.UnstructuredList{})
	s.AddKnownTypeWithName(gpuFractioningConfigGVK, &unstructured.Unstructured{})

	var objects []client.Object
	if apis.gpuCluster {
		gpuCluster := &unstructured.Unstructured{}
		gpuCluster.SetGroupVersionKind(gpuClusterGVK)
		gpuCluster.SetName("gpu-cluster")
		objects = append(objects, gpuCluster)
	}
	if apis.fractioningConfig {
		config := &unstructured.Unstructured{}
		config.SetGroupVersionKind(gpuFractioningConfigGVK)
		config.SetName(gpuFractioningConfigName)
		objects = append(objects, config)
	}

	noMatch := func(gvk schema.GroupVersionKind) error {
		return &meta.NoKindMatchError{GroupKind: gvk.GroupKind(), SearchedVersions: []string{gvk.Version}}
	}

	return fake.NewClientBuilder().WithScheme(s).WithObjects(objects...).
		WithInterceptorFuncs(interceptor.Funcs{
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				if list.GetObjectKind().GroupVersionKind() == gpuClusterListGVK {
					if apis.failGPUClusterWith != nil {
						return apis.failGPUClusterWith
					}
					if !apis.gpuClusterAPI {
						return noMatch(gpuClusterListGVK)
					}
				}
				return c.List(ctx, list, opts...)
			},
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if obj.GetObjectKind().GroupVersionKind() == gpuFractioningConfigGVK && !apis.fractioningAPI {
					return noMatch(gpuFractioningConfigGVK)
				}
				return c.Get(ctx, key, obj, opts...)
			},
		}).Build()
}

func TestGPUSharingMode(t *testing.T) {
	cases := []struct {
		name         string
		apis         gpuAPIs
		expectedMode kaicommon.GpuSharingMode
	}{
		{
			"ClusterPolicy cluster with the fractioning API and its default config",
			gpuAPIs{gpuClusterAPI: true, fractioningAPI: true, fractioningConfig: true},
			kaicommon.GpuSharingModeNvFractions,
		},
		{
			"ClusterPolicy cluster whose default fractioning config is not created yet",
			gpuAPIs{gpuClusterAPI: true, fractioningAPI: true},
			kaicommon.GpuSharingModeNvFractions,
		},
		{
			"cluster without the GPUCluster API",
			gpuAPIs{fractioningAPI: true, fractioningConfig: true},
			kaicommon.GpuSharingModeNvFractions,
		},
		{
			"GPUCluster (DRA-only) cluster",
			gpuAPIs{gpuClusterAPI: true, gpuCluster: true, fractioningAPI: true, fractioningConfig: true},
			kaicommon.GpuSharingModeDisabled,
		},
		{
			"GPUCluster (DRA-only) cluster without the fractioning API",
			gpuAPIs{gpuClusterAPI: true, gpuCluster: true},
			kaicommon.GpuSharingModeDisabled,
		},
		{
			"cluster without the fractioning API",
			gpuAPIs{gpuClusterAPI: true},
			kaicommon.GpuSharingModeDisabled,
		},
	}

	t.Run("is picked from the GPU Operator mode and the fractioning API", func(t *testing.T) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				kaiConfig := buildKAIConfigWith(t, gpuSharingTestClient(t, tc.apis), defaultRunaiConfig())

				assert.Equal(t, ptr.To(tc.expectedMode), kaiConfig.Spec.Global.GpuSharingMode)
				// KAI derives admission's GPU sharing from the mode, so it must not be pinned.
				assert.Nil(t, kaiConfig.Spec.Admission.GPUSharing)
			})
		}
	})

	t.Run("fails instead of guessing when the GPUCluster read fails for another reason", func(t *testing.T) {
		forbidden := kerrors.NewForbidden(schema.GroupResource{Group: "nvidia.com", Resource: "gpuclusters"}, "", nil)
		k8sClient := gpuSharingTestClient(t, gpuAPIs{gpuClusterAPI: true, fractioningAPI: true, failGPUClusterWith: forbidden})

		resource, err := KAIConfigForRunaiConfig(context.TODO(), k8sClient, defaultRunaiConfig())

		require.Error(t, err)
		assert.True(t, kerrors.IsForbidden(err))
		assert.Nil(t, resource)
	})

	t.Run("does not read a missing fractioning config object as a missing API", func(t *testing.T) {
		mode, err := GpuSharingModeFor(context.TODO(), gpuSharingTestClient(t, gpuAPIs{fractioningAPI: true}))

		require.NoError(t, err)
		assert.Equal(t, kaicommon.GpuSharingModeNvFractions, mode)
	})
}

func buildKAIConfigWith(t *testing.T, k8sClient client.Client, runaiConfig *runaiv1.RunaiConfig) *kaiv1.Config {
	t.Helper()
	resource, err := KAIConfigForRunaiConfig(context.TODO(), k8sClient, runaiConfig)
	require.NoError(t, err)
	return resource.(*kaiv1.Config)
}
