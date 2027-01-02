/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func TestLegacyControllerResources(t *testing.T) {
	t.Run("waits while a legacy controller pod still exists", func(t *testing.T) {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Namespace: "runai",
			Name:      "workload-controller-old",
			Labels:    map[string]string{"app": "workload-controller"},
		}}
		k8sClient := runnerClient(t, pod)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		t.Cleanup(cancel)

		require.ErrorIs(t, waitForLegacyControllerPods(ctx, k8sClient, time.Millisecond), context.DeadlineExceeded)
	})

	t.Run("completes when no legacy controller pods remain", func(t *testing.T) {
		k8sClient := runnerClient(t)

		require.NoError(t, waitForLegacyControllerPods(context.Background(), k8sClient, time.Millisecond))
	})

	t.Run("deletes only allowlisted legacy resources and supports retries", func(t *testing.T) {
		serviceGVR := schema.GroupVersionResource{Version: "v1", Resource: "services"}
		roleBindingGVR := schema.GroupVersionResource{
			Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings",
		}
		legacy := newObject("v1", "Service", "runai", "workload-controller", "legacy-service")
		unrelated := newObject("v1", "Service", "runai", "workload-controller-copy", "unrelated-service")
		dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
			runtime.NewScheme(),
			map[schema.GroupVersionResource]string{roleBindingGVR: "RoleBindingList"},
			legacy,
			unrelated,
		)

		require.NoError(t, deleteRemainingLegacyResources(context.Background(), dynamicClient))
		require.NoError(t, deleteRemainingLegacyResources(context.Background(), dynamicClient))

		_, err := dynamicClient.Resource(serviceGVR).Namespace("runai").Get(
			context.Background(), "workload-controller", metav1.GetOptions{},
		)
		assert.True(t, apierrors.IsNotFound(err))
		_, err = dynamicClient.Resource(serviceGVR).Namespace("runai").Get(
			context.Background(), "workload-controller-copy", metav1.GetOptions{},
		)
		require.NoError(t, err)
	})

	t.Run("preserves a same-named RoleBinding with a different identity", func(t *testing.T) {
		roleBindingGVR := schema.GroupVersionResource{
			Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings",
		}
		lookalike := legacyRoleBinding("team-a", "workload-controller-rw", "unrelated-role", "unrelated-controller")
		dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
			runtime.NewScheme(),
			map[schema.GroupVersionResource]string{roleBindingGVR: "RoleBindingList"},
			lookalike,
		)

		require.NoError(t, deleteProjectLegacyRoleBindings(context.Background(), dynamicClient))
		_, err := dynamicClient.Resource(roleBindingGVR).Namespace("team-a").Get(
			context.Background(), "workload-controller-rw", metav1.GetOptions{},
		)
		require.NoError(t, err)
	})

	t.Run("deletes a RoleBinding only when its full legacy identity matches", func(t *testing.T) {
		roleBindingGVR := schema.GroupVersionResource{
			Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings",
		}
		legacy := legacyRoleBinding("team-a", "workload-controller-rw", "workload-controller-rw", "workload-controller")
		dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(
			runtime.NewScheme(),
			map[schema.GroupVersionResource]string{roleBindingGVR: "RoleBindingList"},
			legacy,
		)

		require.NoError(t, deleteProjectLegacyRoleBindings(context.Background(), dynamicClient))
		_, err := dynamicClient.Resource(roleBindingGVR).Namespace("team-a").Get(
			context.Background(), "workload-controller-rw", metav1.GetOptions{},
		)
		assert.True(t, apierrors.IsNotFound(err))
	})

	t.Run("does not detect a same-named RoleBinding with a different identity", func(t *testing.T) {
		lookalike := &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Namespace: "team-a", Name: "workload-controller-rw"},
			RoleRef: rbacv1.RoleRef{
				APIGroup: rbacv1.GroupName,
				Kind:     "ClusterRole",
				Name:     "unrelated-role",
			},
			Subjects: []rbacv1.Subject{{
				Kind:      "ServiceAccount",
				Name:      "unrelated-controller",
				Namespace: "runai",
			}},
		}

		present, err := LegacyControllerResourcesPresent(context.Background(), runnerClient(t, lookalike))
		require.NoError(t, err)
		assert.False(t, present)
	})
}

func legacyRoleBinding(namespace, name, roleName, subjectName string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "rbac.authorization.k8s.io/v1",
		"kind":       "RoleBinding",
		"metadata": map[string]any{
			"namespace": namespace,
			"name":      name,
		},
		"roleRef": map[string]any{
			"apiGroup": rbacv1.GroupName,
			"kind":     "ClusterRole",
			"name":     roleName,
		},
		"subjects": []any{map[string]any{
			"kind":      "ServiceAccount",
			"name":      subjectName,
			"namespace": "runai",
		}},
	}}
}
