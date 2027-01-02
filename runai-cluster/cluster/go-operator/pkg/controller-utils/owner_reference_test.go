/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"testing"
)

var (
	runaiGvKind = schema.GroupVersionKind{
		Group:   "run.ai",
		Version: "v1",
		Kind:    "RunaiConfig",
	}
	runaiGV = schema.GroupVersion{Group: runaiv1.Group, Version: runaiv1.Version}
)

func TestSetControllerReference(t *testing.T) {
	var (
		testScheme *runtime.Scheme
	)

	beforeEach1 := func(t *testing.T) {
		testScheme = scheme_init.Scheme()
		// Add necessary types to the scheme
		testScheme.AddKnownTypes(runaiGV, &runaiv1.RunaiConfig{})
		testScheme.AddKnownTypes(schema.GroupVersion{Group: "", Version: "v1"},
			&corev1.ConfigMap{}, &corev1.Secret{}, &corev1.Service{})
	}

	t.Run("when owner is cluster-scoped", func(t *testing.T) {
		t.Run("should set controller reference using controllerutil.SetControllerReference", func(t *testing.T) {
			beforeEach1(t)
			// Create a cluster-scoped owner (no namespace)
			owner := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
					UID:  "test-uid",
				},
			}
			owner.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "Node",
			})

			// Create a namespaced resource
			resource := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-configmap",
					Namespace: "test-namespace",
				},
			}
			resource.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "ConfigMap",
			})

			// Call SetControllerReference
			err := SetControllerReference(owner, resource, testScheme)

			// Verify it succeeded and set owner reference correctly
			require.NoError(t, err)
			require.Len(t, resource.GetOwnerReferences(), 1)
			ownerRef := resource.GetOwnerReferences()[0]
			assert.Equal(t, "test-node", ownerRef.Name)
			assert.Equal(t, "Node", ownerRef.Kind)
			assert.Equal(t, types.UID("test-uid"), ownerRef.UID)
			assert.True(t, *ownerRef.Controller)
		})
	})

	t.Run("when owner and resource are in the same namespace", func(t *testing.T) {
		t.Run("should set controller reference using controllerutil.SetControllerReference", func(t *testing.T) {
			beforeEach1(t)
			// Create a namespaced owner
			owner := &runaiv1.RunaiConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-runaiconfig",
					Namespace: "test-namespace",
					UID:       "test-uid",
				},
			}
			owner.SetGroupVersionKind(runaiGvKind)

			// Create a resource in the same namespace
			resource := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-configmap",
					Namespace: "test-namespace",
				},
			}
			resource.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "ConfigMap",
			})

			// Call SetControllerReference
			err := SetControllerReference(owner, resource, testScheme)

			// Verify it succeeded and set owner reference correctly
			require.NoError(t, err)
			require.Len(t, resource.GetOwnerReferences(), 1)
			ownerRef := resource.GetOwnerReferences()[0]
			assert.Equal(t, "test-runaiconfig", ownerRef.Name)
			assert.Equal(t, "RunaiConfig", ownerRef.Kind)
			assert.Equal(t, types.UID("test-uid"), ownerRef.UID)
			assert.True(t, *ownerRef.Controller)
		})
	})

	t.Run("when owner is namespaced and resource is in a different namespace", func(t *testing.T) {
		t.Run("should set owner annotations instead of controller reference", func(t *testing.T) {
			beforeEach1(t)
			// Create a namespaced owner
			owner := &runaiv1.RunaiConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-runaiconfig",
					Namespace: "owner-namespace",
					UID:       "test-uid",
				},
			}
			owner.SetGroupVersionKind(runaiGvKind)

			// Create a resource in a different namespace
			resource := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-configmap",
					Namespace: "resource-namespace",
				},
			}
			resource.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "ConfigMap",
			})

			// Call SetControllerReference
			err := SetControllerReference(owner, resource, testScheme)

			// Verify it succeeded and set annotations instead of owner references
			require.NoError(t, err)
			assert.Empty(t, resource.GetOwnerReferences())

			annotations := resource.GetAnnotations()
			assert.NotNil(t, annotations)
			assert.Equal(t, "owner-namespace/test-runaiconfig", annotations[runaiv1.NamespacedNameAnnotation])
			assert.Equal(t, "RunaiConfig.run.ai", annotations[runaiv1.TypeAnnotation])
		})
	})

	t.Run("when owner is namespaced and resource is cluster-scoped", func(t *testing.T) {
		t.Run("should set owner annotations instead of controller reference", func(t *testing.T) {
			beforeEach1(t)
			// Create a namespaced owner
			owner := &runaiv1.RunaiConfig{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-runaiconfig",
					Namespace: "owner-namespace",
					UID:       "test-uid",
				},
			}
			owner.SetGroupVersionKind(runaiGvKind)

			// Create a cluster-scoped resource (no namespace)
			resource := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "test-node",
				},
			}
			resource.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "Node",
			})

			// Call SetControllerReference
			err := SetControllerReference(owner, resource, testScheme)

			// Verify it succeeded and set annotations instead of owner references
			require.NoError(t, err)
			assert.Empty(t, resource.GetOwnerReferences())

			annotations := resource.GetAnnotations()
			assert.NotNil(t, annotations)
			assert.Equal(t, "owner-namespace/test-runaiconfig", annotations[runaiv1.NamespacedNameAnnotation])
			assert.Equal(t, "RunaiConfig.run.ai", annotations[runaiv1.TypeAnnotation])
		})
	})

	t.Run("when SetOwnerAnnotations fails", func(t *testing.T) {
		t.Run("should return the error from SetOwnerAnnotations", func(t *testing.T) {
			beforeEach1(t)
			// Create an owner without name to cause SetOwnerAnnotations to fail
			owner := &runaiv1.RunaiConfig{
				ObjectMeta: metav1.ObjectMeta{
					// Missing Name which is required by SetOwnerAnnotations
					Namespace: "owner-namespace",
					UID:       "test-uid",
				},
			}
			owner.SetGroupVersionKind(runaiGvKind)

			resource := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-configmap",
					Namespace: "different-namespace",
				},
			}
			resource.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "ConfigMap",
			})

			// Call SetControllerReference
			err := SetControllerReference(owner, resource, testScheme)

			// Should return error from SetOwnerAnnotations
			require.Error(t, err)
			assert.Contains(t, err.Error(), "does not have a name")
		})
	})
	t.Run("IsOwnedByMe", func(t *testing.T) {
		t.Run("when object has controller owner reference matching the criteria", func(t *testing.T) {
			t.Run("should return true", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "run.ai/v1",
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: &controller,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.True(t, result)
			})
		})

		t.Run("when object has multiple owner references with matching controller", func(t *testing.T) {
			t.Run("should return true when one matches", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				notController := false
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "apps/v1",
								Kind:       "Deployment",
								Name:       "test-deployment",
								Controller: &notController,
								UID:        "uid-1",
							},
							{
								APIVersion: "run.ai/v1",
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: &controller,
								UID:        "uid-2",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.True(t, result)
			})
		})

		t.Run("when object has owner reference but controller is false", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				controller := false
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "run.ai/v1",
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: &controller,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object has owner reference but controller is nil", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "run.ai/v1",
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: nil,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object has owner reference with wrong APIVersion", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "run.ai/v2", // Wrong version
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: &controller,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object has owner reference with wrong Kind", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "run.ai/v1",
								Kind:       "DifferentKind", // Wrong kind
								Name:       "test-config",
								Controller: &controller,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object has no owner references", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:            "test-configmap",
						Namespace:       "test-namespace",
						OwnerReferences: []metav1.OwnerReference{},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object has nil owner references", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:            "test-configmap",
						Namespace:       "test-namespace",
						OwnerReferences: nil,
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object is nil", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				result := IsOwnedByMe(nil, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when object has only non-controller owner references", func(t *testing.T) {
			t.Run("should return false", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				notController := false
				obj := &corev1.ConfigMap{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-configmap",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "apps/v1",
								Kind:       "Deployment",
								Name:       "test-deployment",
								Controller: &controller,
								UID:        "uid-1",
							},
							{
								APIVersion: "run.ai/v1",
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: &notController, // Not controller
								UID:        "uid-2",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.False(t, result)
			})
		})

		t.Run("when checking for different resource types", func(t *testing.T) {
			t.Run("should work with Services", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				obj := &corev1.Service{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-service",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "apps/v1",
								Kind:       "Deployment",
								Name:       "test-deployment",
								Controller: &controller,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "apps/v1", "Deployment")
				assert.True(t, result)
			})

			t.Run("should work with Secrets", func(t *testing.T) {
				beforeEach1(t)
				controller := true
				obj := &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-secret",
						Namespace: "test-namespace",
						OwnerReferences: []metav1.OwnerReference{
							{
								APIVersion: "run.ai/v1",
								Kind:       "RunaiConfig",
								Name:       "test-config",
								Controller: &controller,
								UID:        "test-uid",
							},
						},
					},
				}

				result := IsOwnedByMe(obj, "run.ai/v1", "RunaiConfig")
				assert.True(t, result)
			})
		})
	})
}
