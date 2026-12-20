/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package run

import (
	"context"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	resourcev1 "k8s.io/api/resource/v1"
	resourcev1ac "k8s.io/client-go/applyconfigurations/resource/v1"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

const (
	NvidiaGpuDeviceClassName = "gpu.nvidia.com"
	deviceClassFieldManager  = "runai-operator-dra-extended-resource"
)

// DeviceClassExtendedResourceReconciler maps the nvidia.com/gpu extended resource onto the
// NVIDIA DRA DeviceClass, so a pod that requests nvidia.com/gpu is satisfied from DRA devices.
// The DeviceClass is owned by the NVIDIA DRA driver chart, so only the single field is applied,
// with server-side apply under a dedicated field manager. In device-plugin mode the DeviceClass
// does not exist and the reconciler does nothing. It needs the DRAExtendedResource feature gate;
// without it the API server drops the field.
type DeviceClassExtendedResourceReconciler struct {
	client client.Client
}

func NewDeviceClassExtendedResourceReconciler(c client.Client) *DeviceClassExtendedResourceReconciler {
	return &DeviceClassExtendedResourceReconciler{client: c}
}

// +kubebuilder:rbac:groups=resource.k8s.io,resources=deviceclasses,verbs=get;list;watch;patch
func (r *DeviceClassExtendedResourceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	dc := &resourcev1.DeviceClass{}
	if err := r.client.Get(ctx, req.NamespacedName, dc); err != nil { // Not found means DRA mode is not active: nothing to map.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if current := ptr.Deref(dc.Spec.ExtendedResourceName, ""); current != "" {
		if current != constants.NvidiaGpuResourceName {
			logger.Info("DeviceClass already maps another extended resource, leaving it", "deviceClass", dc.Name, "extendedResourceName", current)
		}
		return ctrl.Result{}, nil
	}

	patch := resourcev1ac.DeviceClass(dc.Name).
		WithSpec(resourcev1ac.DeviceClassSpec().WithExtendedResourceName(constants.NvidiaGpuResourceName))
	err := r.client.Apply(ctx, patch, client.FieldOwner(deviceClassFieldManager), client.ForceOwnership)
	if err != nil {
		logger.Error(err, "Error setting extendedResourceName on DeviceClass", "deviceClass", dc.Name)
		return ctrl.Result{}, fmt.Errorf("set extendedResourceName on DeviceClass %s: %w", dc.Name, err)
	}

	return ctrl.Result{}, nil
}

func (r *DeviceClassExtendedResourceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	onlyNvidia := predicate.NewPredicateFuncs(func(o client.Object) bool {
		return o.GetName() == NvidiaGpuDeviceClassName
	})
	return ctrl.NewControllerManagedBy(mgr).
		Named("deviceclass-extended-resource").
		For(&resourcev1.DeviceClass{}, builder.WithPredicates(onlyNvidia)).
		Complete(r)
}
