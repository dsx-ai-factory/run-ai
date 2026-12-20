/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package run

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	"github.com/stretchr/testify/require"
	resourcev1 "k8s.io/api/resource/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestReconcile_SetsMappingWhenDeviceClassHasNone(t *testing.T) {
	c := reconcileNvidiaDeviceClass(t, &resourcev1.DeviceClass{ObjectMeta: metav1.ObjectMeta{Name: NvidiaGpuDeviceClassName}})

	require.Equal(t, constants.NvidiaGpuResourceName,
		ptr.Deref(getNvidiaDeviceClass(t, c).Spec.ExtendedResourceName, ""))
}

func TestReconcile_DoesNothingWithoutDeviceClass(t *testing.T) {
	c := reconcileNvidiaDeviceClass(t)

	err := c.Get(context.Background(), types.NamespacedName{Name: NvidiaGpuDeviceClassName}, &resourcev1.DeviceClass{})
	require.True(t, apierrors.IsNotFound(err), "expected the DeviceClass to stay absent, got err=%v", err)
}

func TestReconcile_KeepsExistingMappingToAnotherName(t *testing.T) {
	c := reconcileNvidiaDeviceClass(t, &resourcev1.DeviceClass{ObjectMeta: metav1.ObjectMeta{Name: NvidiaGpuDeviceClassName}, Spec: resourcev1.DeviceClassSpec{ExtendedResourceName: ptr.To("example.com/other")}})

	require.Equal(t, "example.com/other",
		ptr.Deref(getNvidiaDeviceClass(t, c).Spec.ExtendedResourceName, ""))
}

func reconcileNvidiaDeviceClass(t *testing.T, objects ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, resourcev1.AddToScheme(scheme))
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()

	_, err := NewDeviceClassExtendedResourceReconciler(c).Reconcile(context.Background(),
		ctrl.Request{NamespacedName: types.NamespacedName{Name: NvidiaGpuDeviceClassName}})
	require.NoError(t, err)
	return c
}

func getNvidiaDeviceClass(t *testing.T, c client.Client) *resourcev1.DeviceClass {
	dc := &resourcev1.DeviceClass{}
	require.NoError(t, c.Get(context.Background(), types.NamespacedName{Name: NvidiaGpuDeviceClassName}, dc))
	return dc
}
