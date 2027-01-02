/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	vpav1 "k8s.io/autoscaler/vertical-pod-autoscaler/pkg/apis/autoscaling.k8s.io/v1"
	"k8s.io/utils/ptr"
	"testing"
)

func TestBuildVPA(t *testing.T) {
	var (
		name      = "test-vpa"
		namespace = "test-namespace"
		targetRef = autoscalingv1.CrossVersionObjectReference{
			Kind:       "Deployment",
			Name:       "test-deployment",
			APIVersion: "apps/v1",
		}
	)

	t.Run("when VPA should not be created", func(t *testing.T) {
		t.Run("should return nil when vpaSpec is nil", func(t *testing.T) {
			result := BuildVPA(name, namespace, targetRef, nil)
			assert.Nil(t, result)
		})

		t.Run("should return nil when vpaSpec.Enabled is nil", func(t *testing.T) {
			vpaSpec := &global.VPASpec{}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)
			assert.Nil(t, result)
		})

		t.Run("should return nil when vpaSpec.Enabled is false", func(t *testing.T) {
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(false),
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)
			assert.Nil(t, result)
		})
	})

	t.Run("when VPA should be created", func(t *testing.T) {
		t.Run("should return a VPA with correct name and namespace", func(t *testing.T) {
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.Equal(t, name, result.Name)
			assert.Equal(t, namespace, result.Namespace)
		})

		t.Run("should set the correct targetRef", func(t *testing.T) {
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.NotNil(t, result.Spec.TargetRef)
			assert.Equal(t, "Deployment", result.Spec.TargetRef.Kind)
			assert.Equal(t, "test-deployment", result.Spec.TargetRef.Name)
			assert.Equal(t, "apps/v1", result.Spec.TargetRef.APIVersion)
		})

		t.Run("should use default UpdatePolicy when UpdatePolicy is nil", func(t *testing.T) {
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.NotNil(t, result.Spec.UpdatePolicy)
			assert.Equal(t, vpav1.UpdateModeInPlaceOrRecreate, *result.Spec.UpdatePolicy.UpdateMode)
		})

		t.Run("should use default UpdateMode when UpdatePolicy has nil UpdateMode", func(t *testing.T) {
			minReplicas := int32(2)
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
				UpdatePolicy: &vpav1.PodUpdatePolicy{
					MinReplicas: &minReplicas,
				},
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.NotNil(t, result.Spec.UpdatePolicy)
			assert.Equal(t, vpav1.UpdateModeInPlaceOrRecreate, *result.Spec.UpdatePolicy.UpdateMode)
			assert.Equal(t, int32(2), *result.Spec.UpdatePolicy.MinReplicas)
		})

		t.Run("should set UpdatePolicy when provided", func(t *testing.T) {
			updateMode := vpav1.UpdateMode("Auto")
			minReplicas := int32(3)
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
				UpdatePolicy: &vpav1.PodUpdatePolicy{
					UpdateMode:  &updateMode,
					MinReplicas: &minReplicas,
				},
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.NotNil(t, result.Spec.UpdatePolicy)
			assert.Equal(t, vpav1.UpdateMode("Auto"), *result.Spec.UpdatePolicy.UpdateMode)
			assert.Equal(t, int32(3), *result.Spec.UpdatePolicy.MinReplicas)
		})

		t.Run("should not set ResourcePolicy when it is nil", func(t *testing.T) {
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.Nil(t, result.Spec.ResourcePolicy)
		})

		t.Run("should set ResourcePolicy when provided", func(t *testing.T) {
			containerPolicy := vpav1.ContainerResourcePolicy{
				ContainerName: "test-container",
				MinAllowed: v1.ResourceList{
					v1.ResourceCPU:    resource.MustParse("100m"),
					v1.ResourceMemory: resource.MustParse("128Mi"),
				},
				MaxAllowed: v1.ResourceList{
					v1.ResourceCPU:    resource.MustParse("2"),
					v1.ResourceMemory: resource.MustParse("4Gi"),
				},
			}
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
				ResourcePolicy: &vpav1.PodResourcePolicy{
					ContainerPolicies: []vpav1.ContainerResourcePolicy{containerPolicy},
				},
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.NotNil(t, result.Spec.ResourcePolicy)
			require.Len(t, result.Spec.ResourcePolicy.ContainerPolicies, 1)
			assert.Equal(t, "test-container", result.Spec.ResourcePolicy.ContainerPolicies[0].ContainerName)
			assert.Equal(t, "100m", result.Spec.ResourcePolicy.ContainerPolicies[0].MinAllowed.Cpu().String())
			assert.Equal(t, "4Gi", result.Spec.ResourcePolicy.ContainerPolicies[0].MaxAllowed.Memory().String())
		})

		t.Run("should set all fields when fully configured", func(t *testing.T) {
			updateMode := vpav1.UpdateModeInPlaceOrRecreate
			minReplicas := int32(2)
			containerPolicy := vpav1.ContainerResourcePolicy{
				ContainerName: "main",
				MinAllowed: v1.ResourceList{
					v1.ResourceCPU: resource.MustParse("50m"),
				},
			}
			vpaSpec := &global.VPASpec{
				Enabled: ptr.To(true),
				UpdatePolicy: &vpav1.PodUpdatePolicy{
					UpdateMode:  &updateMode,
					MinReplicas: &minReplicas,
				},
				ResourcePolicy: &vpav1.PodResourcePolicy{
					ContainerPolicies: []vpav1.ContainerResourcePolicy{containerPolicy},
				},
			}
			result := BuildVPA(name, namespace, targetRef, vpaSpec)

			assert.NotNil(t, result)
			assert.Equal(t, name, result.Name)
			assert.Equal(t, namespace, result.Namespace)
			assert.Equal(t, "test-deployment", result.Spec.TargetRef.Name)
			assert.Equal(t, vpav1.UpdateModeInPlaceOrRecreate, *result.Spec.UpdatePolicy.UpdateMode)
			assert.Equal(t, vpav1.UpdateMode("InPlaceOrRecreate"), *result.Spec.UpdatePolicy.UpdateMode)
			assert.Equal(t, int32(2), *result.Spec.UpdatePolicy.MinReplicas)
			assert.Equal(t, "main", result.Spec.ResourcePolicy.ContainerPolicies[0].ContainerName)
		})
	})
}
