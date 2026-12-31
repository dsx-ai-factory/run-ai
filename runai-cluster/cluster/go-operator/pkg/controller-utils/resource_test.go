/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	"github.com/stretchr/testify/assert"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

func TestSpecField(t *testing.T) {
	t.Run("returns Spec for types that have one", func(t *testing.T) {
		dep := &appsv1.Deployment{
			Spec: appsv1.DeploymentSpec{
				MinReadySeconds: 5,
			},
		}
		spec, ok := specField(dep)
		assert.True(t, ok)
		assert.Equal(t, dep.Spec, spec)
	})

	t.Run("returns (nil, false) for types without a Spec field", func(t *testing.T) {
		cm := &corev1.ConfigMap{Data: map[string]string{"k": "v"}}
		_, ok := specField(cm)
		assert.False(t, ok)

		sec := &corev1.Secret{Data: map[string][]byte{"k": []byte("v")}}
		_, ok = specField(sec)
		assert.False(t, ok)

		role := &rbacv1.Role{Rules: []rbacv1.PolicyRule{{Verbs: []string{"get"}}}}
		_, ok = specField(role)
		assert.False(t, ok)
	})
}

func TestSpecsDiffer(t *testing.T) {
	t.Run("with types that have a Spec field", func(t *testing.T) {
		t.Run("returns false when Spec is identical even if metadata differs", func(t *testing.T) {
			// This is the engine-config repro scenario: server-side churn on
			// resourceVersion/labels/annotations should not be treated as a
			// reason to issue an Update.
			existing := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:            "x",
					Namespace:       "runai",
					ResourceVersion: "1000",
					Labels:          map[string]string{"app": "x", "extra": "from-server"},
					Annotations:     map[string]string{"deployment.kubernetes.io/revision": "5"},
				},
				Spec:   appsv1.DeploymentSpec{MinReadySeconds: 5},
				Status: appsv1.DeploymentStatus{ReadyReplicas: 3},
			}
			desired := &appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "x",
					Namespace: "runai",
					Labels:    map[string]string{"app": "x"},
				},
				Spec: appsv1.DeploymentSpec{MinReadySeconds: 5},
			}
			assert.False(t, specsDiffer(existing, desired))
		})

		t.Run("returns true when Spec differs", func(t *testing.T) {
			existing := &appsv1.Deployment{
				Spec: appsv1.DeploymentSpec{MinReadySeconds: 5},
			}
			desired := &appsv1.Deployment{
				Spec: appsv1.DeploymentSpec{MinReadySeconds: 10},
			}
			assert.True(t, specsDiffer(existing, desired))
		})

		t.Run("returns false when Quantity values use different equivalent representations", func(t *testing.T) {
			// This is the engine-config root-cause repro: resource.Quantity has
			// multiple internal representations of the same value ("100Mi" via
			// BinarySI vs "104857600" via DecimalSI) that reflect.DeepEqual
			// considers different but Quantity.Cmp() considers equal.
			// equality.Semantic.DeepEqual honors Quantity.Equal(); a regression
			// to bare reflect.DeepEqual in specsDiffer would fail this test.
			existing := &appsv1.Deployment{
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{
								Name: "x",
								Resources: corev1.ResourceRequirements{
									Limits: corev1.ResourceList{
										corev1.ResourceMemory: resource.MustParse("100Mi"),
									},
								},
							}},
						},
					},
				},
			}
			desired := &appsv1.Deployment{
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{{
								Name: "x",
								Resources: corev1.ResourceRequirements{
									Limits: corev1.ResourceList{
										corev1.ResourceMemory: resource.MustParse("104857600"),
									},
								},
							}},
						},
					},
				},
			}
			assert.False(t, specsDiffer(existing, desired))
		})

		t.Run("returns false for two Services with identical Spec but different ClusterIP-derived state", func(t *testing.T) {
			existing := &corev1.Service{
				ObjectMeta: metav1.ObjectMeta{ResourceVersion: "2"},
				Spec: corev1.ServiceSpec{
					Type:  corev1.ServiceTypeClusterIP,
					Ports: []corev1.ServicePort{{Port: 80}},
				},
			}
			desired := &corev1.Service{
				Spec: corev1.ServiceSpec{
					Type:  corev1.ServiceTypeClusterIP,
					Ports: []corev1.ServicePort{{Port: 80}},
				},
			}
			assert.False(t, specsDiffer(existing, desired))
		})
	})

	t.Run("with types that do NOT have a Spec field", func(t *testing.T) {
		t.Run("falls back to whole-object DeepEqual", func(t *testing.T) {
			// ConfigMap has no Spec, so any metadata difference falls through
			// to whole-object comparison. This is the documented fallback for
			// resource kinds without a fast concurrent writer.
			existing := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "c", ResourceVersion: "1"},
				Data:       map[string]string{"k": "v"},
			}
			desired := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "c"},
				Data:       map[string]string{"k": "v"},
			}
			// resourceVersion differs → whole-object compare returns differ=true.
			assert.True(t, specsDiffer(existing, desired))
		})

		t.Run("returns false for identical Data with identical metadata", func(t *testing.T) {
			existing := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "c"},
				Data:       map[string]string{"k": "v"},
			}
			desired := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "c"},
				Data:       map[string]string{"k": "v"},
			}
			assert.False(t, specsDiffer(existing, desired))
		})

		t.Run("returns true for ConfigMaps with different Data", func(t *testing.T) {
			existing := &corev1.ConfigMap{Data: map[string]string{"k": "v1"}}
			desired := &corev1.ConfigMap{Data: map[string]string{"k": "v2"}}
			assert.True(t, specsDiffer(existing, desired))
		})
	})
}

func TestOwnerRefDrift(t *testing.T) {
	runaiConfigOwner := metav1.OwnerReference{
		APIVersion: runaiv1.GroupVersion.String(),
		Kind:       runaiv1.RunaiConfigKind,
		Name:       "runai",
	}
	otherOwner := metav1.OwnerReference{APIVersion: "example.com/v1", Kind: "Other", Name: "other"}

	withOwners := func(owners ...metav1.OwnerReference) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{OwnerReferences: owners}}
	}

	t.Run("returns true when only the existing object has the RunaiConfig owner reference", func(t *testing.T) {
		assert.True(t, ownerRefDrift(withOwners(runaiConfigOwner, otherOwner), withOwners(otherOwner)))
	})

	t.Run("returns false when the desired object still sets it", func(t *testing.T) {
		assert.False(t, ownerRefDrift(withOwners(runaiConfigOwner), withOwners(runaiConfigOwner)))
	})

	t.Run("returns false when the existing object has no RunaiConfig owner reference", func(t *testing.T) {
		assert.False(t, ownerRefDrift(withOwners(otherOwner), withOwners()))
	})

	t.Run("ignores owner references added by other controllers", func(t *testing.T) {
		assert.False(t, ownerRefDrift(withOwners(otherOwner), withOwners(otherOwner, otherOwner)))
	})
}
