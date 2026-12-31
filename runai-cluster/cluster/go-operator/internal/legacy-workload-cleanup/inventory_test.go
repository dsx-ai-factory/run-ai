/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func TestLegacyWorkloadInventory(t *testing.T) {
	t.Run("discovers only workload APIs whose required version is served", func(t *testing.T) {
		client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(),
			servedCRD(t, "trainingworkloads.run.ai", "v2alpha1", true),
			servedCRD(t, "interactiveworkloads.run.ai", "v2alpha1", false),
		)

		served, err := discoverServedWorkloads(context.Background(), client)
		require.NoError(t, err)
		assert.ElementsMatch(t, []resourceDescriptor{legacyWorkloadResources[0]}, served)
	})

	t.Run("lists legacy workloads in every namespace", func(t *testing.T) {
		training := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
			map[schema.GroupVersionResource]string{legacyWorkloadResources[0].GVR: "TrainingWorkloadList"},
			training,
		)

		objects, err := listObjects(context.Background(), client, legacyWorkloadResources[0])
		require.NoError(t, err)
		require.Len(t, objects, 1)
		assert.Equal(t, training.GetUID(), objects[0].GetUID())
	})
}

func servedCRD(t *testing.T, name, version string, served bool) *unstructured.Unstructured {
	crd := &apiextensionsv1.CustomResourceDefinition{
		TypeMeta:   metav1.TypeMeta{APIVersion: apiextensionsv1.SchemeGroupVersion.String(), Kind: "CustomResourceDefinition"},
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group:    "run.ai",
			Names:    apiextensionsv1.CustomResourceDefinitionNames{Plural: "unused", Kind: "Unused"},
			Scope:    apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{Name: version, Served: served, Storage: served}},
		},
	}
	t.Helper()
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(crd)
	require.NoError(t, err)
	return &unstructured.Unstructured{Object: object}
}
