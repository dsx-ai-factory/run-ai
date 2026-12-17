/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	kaiv1 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1"
	kaicommon "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1/common"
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

func gpuSharingTestClient(apis gpuAPIs) client.Client {
	s := runtime.NewScheme()
	Expect(clientgoscheme.AddToScheme(s)).To(Succeed())
	Expect(kaiv1.AddToScheme(s)).To(Succeed())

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

var _ = Describe("GPU sharing mode", func() {
	DescribeTable("is picked from the GPU Operator mode and the fractioning API",
		func(apis gpuAPIs, expectedMode kaicommon.GpuSharingMode) {
			kaiConfig := buildKAIConfigWith(gpuSharingTestClient(apis), defaultRunaiConfig())

			Expect(kaiConfig.Spec.Global.GpuSharingMode).To(Equal(ptr.To(expectedMode)))
			// KAI derives admission's GPU sharing from the mode, so it must not be pinned.
			Expect(kaiConfig.Spec.Admission.GPUSharing).To(BeNil())
		},
		Entry("ClusterPolicy cluster with the fractioning API and its default config",
			gpuAPIs{gpuClusterAPI: true, fractioningAPI: true, fractioningConfig: true},
			kaicommon.GpuSharingModeNvFractions),
		Entry("ClusterPolicy cluster whose default fractioning config is not created yet",
			gpuAPIs{gpuClusterAPI: true, fractioningAPI: true},
			kaicommon.GpuSharingModeNvFractions),
		Entry("cluster without the GPUCluster API",
			gpuAPIs{fractioningAPI: true, fractioningConfig: true},
			kaicommon.GpuSharingModeNvFractions),
		Entry("GPUCluster (DRA-only) cluster",
			gpuAPIs{gpuClusterAPI: true, gpuCluster: true, fractioningAPI: true, fractioningConfig: true},
			kaicommon.GpuSharingModeDisabled),
		Entry("GPUCluster (DRA-only) cluster without the fractioning API",
			gpuAPIs{gpuClusterAPI: true, gpuCluster: true},
			kaicommon.GpuSharingModeDisabled),
		Entry("cluster without the fractioning API",
			gpuAPIs{gpuClusterAPI: true},
			kaicommon.GpuSharingModeDisabled),
	)

	It("fails instead of guessing when the GPUCluster read fails for another reason", func() {
		forbidden := kerrors.NewForbidden(schema.GroupResource{Group: "nvidia.com", Resource: "gpuclusters"}, "", nil)
		k8sClient := gpuSharingTestClient(gpuAPIs{gpuClusterAPI: true, fractioningAPI: true, failGPUClusterWith: forbidden})

		resource, err := KAIConfigForRunaiConfig(context.TODO(), k8sClient, defaultRunaiConfig())

		Expect(err).To(HaveOccurred())
		Expect(kerrors.IsForbidden(err)).To(BeTrue())
		Expect(resource).To(BeNil())
	})

	It("does not read a missing fractioning config object as a missing API", func() {
		mode, err := GpuSharingModeFor(context.TODO(), gpuSharingTestClient(gpuAPIs{fractioningAPI: true}))

		Expect(err).NotTo(HaveOccurred())
		Expect(mode).To(Equal(kaicommon.GpuSharingModeNvFractions))
	})
})

func buildKAIConfigWith(k8sClient client.Client, runaiConfig *runaiv1.RunaiConfig) *kaiv1.Config {
	resource, err := KAIConfigForRunaiConfig(context.TODO(), k8sClient, runaiConfig)
	Expect(err).NotTo(HaveOccurred())
	return resource.(*kaiv1.Config)
}
