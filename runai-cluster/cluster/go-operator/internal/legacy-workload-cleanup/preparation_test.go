/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	ktesting "k8s.io/client-go/testing"
)

func TestIdempotentPreparation(t *testing.T) {
	t.Run("patches only the allowlisted legacy workload finalizer", func(t *testing.T) {
		descriptor := legacyWorkloadResources[0]
		workload := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		workload.SetResourceVersion("7")
		workload.SetFinalizers([]string{"foreign.example/finalizer", legacyWorkloadFinalizer})
		client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
			map[schema.GroupVersionResource]string{descriptor.GVR: "TrainingWorkloadList"}, workload)

		require.NoError(t, removeObjectFinalizer(context.Background(), client, descriptor.GVR, workload, legacyWorkloadFinalizer))
		updated, err := client.Resource(descriptor.GVR).Namespace(workload.GetNamespace()).Get(
			context.Background(), workload.GetName(), metav1.GetOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{"foreign.example/finalizer"}, updated.GetFinalizers())
		patchAction, ok := client.Actions()[0].(ktesting.PatchAction)
		assert.True(t, ok)
		assert.Contains(t, string(patchAction.GetPatch()), "/metadata/uid")
	})

	t.Run("does not issue a patch when the finalizer is already absent", func(t *testing.T) {
		descriptor := legacyWorkloadResources[0]
		workload := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		workload.SetFinalizers([]string{"foreign.example/finalizer"})
		client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), workload)

		require.NoError(t, removeObjectFinalizer(context.Background(), client, descriptor.GVR, workload, legacyWorkloadFinalizer))
		require.Len(t, client.Actions(), 0)
	})

	t.Run("treats a workload that disappears before the patch as prepared", func(t *testing.T) {
		descriptor := legacyWorkloadResources[0]
		workload := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		workload.SetResourceVersion("7")
		workload.SetFinalizers([]string{legacyWorkloadFinalizer})
		client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())

		require.NoError(t, removeObjectFinalizer(
			context.Background(), client, descriptor.GVR, workload, legacyWorkloadFinalizer,
		))
	})

	t.Run("retries a finalizer patch after an optimistic-concurrency conflict", func(t *testing.T) {
		descriptor := legacyWorkloadResources[0]
		workload := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		workload.SetResourceVersion("7")
		workload.SetFinalizers([]string{legacyWorkloadFinalizer})
		client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), workload)
		patches := 0
		client.PrependReactor("patch", descriptor.GVR.Resource, func(ktesting.Action) (bool, runtime.Object, error) {
			patches++
			if patches == 1 {
				return true, nil, apierrors.NewConflict(
					schema.GroupResource{Group: descriptor.GVR.Group, Resource: descriptor.GVR.Resource},
					workload.GetName(), errors.New("conflict"))
			}
			return false, nil, nil
		})

		require.NoError(t, removeObjectFinalizer(context.Background(), client, descriptor.GVR, workload, legacyWorkloadFinalizer))
		assert.Equal(t, 2, patches)
	})

	t.Run("removes only the allowlisted finalizer from a terminating workload without waiting", func(t *testing.T) {
		descriptor := legacyWorkloadResources[0]
		workload := newObject("run.ai/v2alpha1", "TrainingWorkload", "project-a", "training", "training-uid")
		workload.SetResourceVersion("7")
		now := metav1.Now()
		workload.SetDeletionTimestamp(&now)
		workload.SetFinalizers([]string{"foreign.example/finalizer", legacyWorkloadFinalizer})
		client := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme(), workload)

		require.NoError(t, prepareWorkload(context.Background(), client, descriptor, workload))
		updated, err := client.Resource(descriptor.GVR).Namespace(workload.GetNamespace()).Get(
			context.Background(), workload.GetName(), metav1.GetOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{"foreign.example/finalizer"}, updated.GetFinalizers())
		require.Len(t, client.Actions(), 2)
		assert.Equal(t, "patch", client.Actions()[0].GetVerb())
	})
}
