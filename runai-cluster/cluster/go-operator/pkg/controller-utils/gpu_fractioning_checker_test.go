/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func gpuFractioningTestScheme() *runtime.Scheme {
	s := runtime.NewScheme()
	s.AddKnownTypeWithName(gpuFractioningConfigGVK, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(
		gpuFractioningConfigGVK.GroupVersion().WithKind(gpuFractioningConfigGVK.Kind+"List"),
		&unstructured.UnstructuredList{},
	)
	return s
}

func newGpuFractioningConfig(t *testing.T, conditions ...map[string]interface{}) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gpuFractioningConfigGVK)
	obj.SetName(gpuFractioningConfigName)
	if len(conditions) > 0 {
		raw := make([]interface{}, len(conditions))
		for i, c := range conditions {
			raw[i] = c
		}
		require.NoError(t, unstructured.SetNestedSlice(obj.Object, raw, "status", "conditions"))
	}
	return obj
}

func readyCond(status, message string) map[string]interface{} {
	return map[string]interface{}{
		"type":    "Ready",
		"status":  status,
		"message": message,
	}
}

func TestCheckGpuFractioningReadiness(t *testing.T) {
	var k8s rclient.Client

	newClient := func(objs ...rclient.Object) rclient.Client {
		return fake.NewClientBuilder().WithScheme(gpuFractioningTestScheme()).WithObjects(objs...).Build()
	}

	t.Run("reports unavailable when FractiondReady and MpsdReady both report NoTargetNodes even though Ready is True", func(t *testing.T) {
		k8s = newClient(newGpuFractioningConfig(t,
			map[string]interface{}{"type": "FractiondReady", "status": "True", "reason": "NoTargetNodes", "message": "no target nodes found"},
			map[string]interface{}{"type": "MpsdReady", "status": "True", "reason": "NoTargetNodes", "message": "no target nodes found"},
			readyCond("True", "all components are healthy"),
		))

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.Equal(t, "GPU fractions are not deployed on any node: kai-gpu-fractioning has no target nodes", status.Reason)
	})

	t.Run("reports available when only MpsdReady reports NoTargetNodes", func(t *testing.T) {
		k8s = newClient(newGpuFractioningConfig(t,
			map[string]interface{}{"type": "FractiondReady", "status": "True", "reason": "AllComponentsReady"},
			map[string]interface{}{"type": "MpsdReady", "status": "True", "reason": "NoTargetNodes", "message": "no target nodes found"},
			readyCond("True", "all components are healthy"),
		))

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
	})

	t.Run("reports available when only FractiondReady reports NoTargetNodes", func(t *testing.T) {
		k8s = newClient(newGpuFractioningConfig(t,
			map[string]interface{}{"type": "FractiondReady", "status": "True", "reason": "NoTargetNodes", "message": "no target nodes found"},
			map[string]interface{}{"type": "MpsdReady", "status": "True", "reason": "AllComponentsReady"},
			readyCond("True", "all components are healthy"),
		))

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
	})

	t.Run("prefers the Ready=False message over NoTargetNodes", func(t *testing.T) {
		k8s = newClient(newGpuFractioningConfig(t,
			map[string]interface{}{"type": "FractiondReady", "status": "True", "reason": "NoTargetNodes", "message": "no target nodes found"},
			map[string]interface{}{"type": "MpsdReady", "status": "True", "reason": "NoTargetNodes", "message": "no target nodes found"},
			readyCond("False", "operator too old"),
		))

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.Equal(t, "operator too old", status.Reason)
	})

	t.Run("reports available when the Ready condition is True", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			readyCond("True", "all components are healthy"),
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
		assert.Empty(t, status.Reason)
	})

	t.Run("reports unavailable with the condition's message when Ready is False", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			readyCond("False", "NVIDIA GPU Operator version v25.3.0 is below minimum supported version v26.7.1"),
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.Equal(t, "NVIDIA GPU Operator version v25.3.0 is below minimum supported version v26.7.1", status.Reason)
	})

	t.Run("falls back to a non-empty reason when Ready is False with no message", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			readyCond("False", ""),
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.NotEmpty(t, status.Reason)
	})

	t.Run("reports available when Ready is Unknown (not itself blocking)", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			readyCond("Unknown", "one or more components have unknown status"),
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
	})

	t.Run("finds Ready among multiple conditions", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			map[string]interface{}{"type": "FractiondReady", "status": "True"},
			map[string]interface{}{"type": "MpsdReady", "status": "True"},
			map[string]interface{}{"type": "DriverUpgradeInProgress", "status": "False"},
			readyCond("False", "not ready: MpsdReady"),
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.Equal(t, "not ready: MpsdReady", status.Reason)
	})

	t.Run("reports available when the CR has no conditions yet", func(t *testing.T) {
		obj := newGpuFractioningConfig(t)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
	})

	t.Run("reports available when the CR has conditions but no Ready entry", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			map[string]interface{}{"type": "FractiondReady", "status": "False"},
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
	})

	t.Run("reports available when the Ready condition's status is an invalid value", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			readyCond("Degraded", "not a valid condition status"),
		)
		k8s = newClient(obj)

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.True(t, *status.Available)
	})

	t.Run("reports unavailable when the GpuFractioningConfig CR does not exist", func(t *testing.T) {
		k8s = newClient()

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.Equal(t, gpuFractioningConfigMissingReason, status.Reason)
	})

	t.Run("reports unavailable when the GpuFractioningConfig API is not installed", func(t *testing.T) {
		k8s = fake.NewClientBuilder().WithScheme(gpuFractioningTestScheme()).
			WithInterceptorFuncs(interceptor.Funcs{
				Get: func(_ context.Context, _ rclient.WithWatch, _ rclient.ObjectKey, _ rclient.Object, _ ...rclient.GetOption) error {
					return &meta.NoKindMatchError{
						GroupKind:        gpuFractioningConfigGVK.GroupKind(),
						SearchedVersions: []string{gpuFractioningConfigGVK.Version},
					}
				},
			}).Build()

		status := CheckGpuFractioningReadiness(context.Background(), k8s)
		assert.False(t, *status.Available)
		assert.Equal(t, gpuFractioningAPIMissingReason, status.Reason)
	})
}

func TestReadyCondition(t *testing.T) {
	t.Run("skips malformed condition entries instead of failing", func(t *testing.T) {
		obj := &unstructured.Unstructured{}
		obj.SetGroupVersionKind(gpuFractioningConfigGVK)
		require.NoError(t, unstructured.SetNestedSlice(obj.Object, []interface{}{
			"not-a-map",
			readyCond("False", "boom"),
		}, "status", "conditions"))

		status, message, found := readyCondition(obj)
		assert.True(t, found)
		assert.Equal(t, "False", status)
		assert.Equal(t, "boom", message)
	})

	t.Run("reports not found when status.conditions is absent", func(t *testing.T) {
		obj := &unstructured.Unstructured{}
		obj.SetGroupVersionKind(gpuFractioningConfigGVK)

		_, _, found := readyCondition(obj)
		assert.False(t, found)
	})

	t.Run("reports not found when status.conditions is empty", func(t *testing.T) {
		obj := newGpuFractioningConfig(t)

		_, _, found := readyCondition(obj)
		assert.False(t, found)
	})

	t.Run("reports not found when the Ready condition's status is missing", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			map[string]interface{}{"type": "Ready", "message": "no status field"},
		)

		_, _, found := readyCondition(obj)
		assert.False(t, found)
	})

	t.Run("reports not found when the Ready condition's status is an invalid value", func(t *testing.T) {
		obj := newGpuFractioningConfig(t,
			readyCond("Degraded", "not a valid condition status"),
		)

		_, _, found := readyCondition(obj)
		assert.False(t, found)
	})
}
