/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package legacycleanup

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPermissionPreflight(t *testing.T) {
	t.Run("checks every required permission before mutation", func(t *testing.T) {
		reviewer := &fakePermissionReviewer{}
		permissions := []requiredPermission{
			{Verb: "list", Group: "run.ai", Resource: "trainingworkloads"},
			{Verb: "patch", Group: "run.ai", Resource: "trainingworkloads"},
		}
		require.NoError(t, checkPermissions(context.Background(), reviewer, permissions))
		assert.Equal(t, permissions, reviewer.reviewed)
	})

	t.Run("reports the exact denied verb, resource, and scope", func(t *testing.T) {
		reviewer := &fakePermissionReviewer{deny: requiredPermission{
			Verb: "patch", Group: "run.ai", Resource: "trainingworkloads", Namespace: "project-a",
		}}
		err := checkPermissions(context.Background(), reviewer, []requiredPermission{reviewer.deny})
		require.Error(t, err)
		assert.ErrorContains(t, err, "patch")
		assert.ErrorContains(t, err, "run.ai/trainingworkloads")
		assert.ErrorContains(t, err, "project-a")
	})

	t.Run("fails on a SelfSubjectAccessReview error", func(t *testing.T) {
		reviewer := &fakePermissionReviewer{reviewError: fmt.Errorf("review unavailable")}
		err := checkPermissions(context.Background(), reviewer, []requiredPermission{{Verb: "get", Resource: "secrets"}})
		require.ErrorContains(t, err, "review unavailable")
	})

	t.Run("does not require the pre-upgrade backup ConfigMap", func(t *testing.T) {
		management := &fakePermissionReviewer{}
		workload := &fakePermissionReviewer{}
		runner := &Runner{ManagementReviewer: management, WorkloadReviewer: workload}

		require.NoError(t, runner.checkAllPermissions(context.Background(), nil))
		assert.NotContains(t, management.reviewed, requiredPermission{
			Verb: "get", Resource: "configmaps", Namespace: "runai", Name: "runai",
		})
	})

	t.Run("requests only permissions used by the cleanup transaction", func(t *testing.T) {
		management := &fakePermissionReviewer{}
		workload := &fakePermissionReviewer{}
		runner := &Runner{ManagementReviewer: management, WorkloadReviewer: workload}

		require.NoError(t, runner.checkAllPermissions(context.Background(), nil))
		assert.ElementsMatch(t, []requiredPermission{
			{Verb: "create", Group: "authorization.k8s.io", Resource: "selfsubjectaccessreviews"},
			{Verb: "get", Group: "run.ai", Resource: "runaiconfigs", Namespace: "runai", Name: "runai"},
		}, management.reviewed)
		for _, permission := range []requiredPermission{
			{Verb: "create", Group: "authorization.k8s.io", Resource: "selfsubjectaccessreviews"},
			{Verb: "list", Group: "admissionregistration.k8s.io", Resource: "validatingwebhookconfigurations"},
			{Verb: "list", Group: "admissionregistration.k8s.io", Resource: "mutatingwebhookconfigurations"},
			{Verb: "delete", Group: "apps", Resource: "deployments", Namespace: "runai", Name: "workload-controller"},
			{Verb: "list", Resource: "pods", Namespace: "runai"},
			{Verb: "delete", Resource: "services", Namespace: "runai", Name: "workload-controller"},
			{Verb: "list", Group: "rbac.authorization.k8s.io", Resource: "rolebindings"},
			{Verb: "delete", Group: "rbac.authorization.k8s.io", Resource: "rolebindings"},
			{Verb: "get", Group: "admissionregistration.k8s.io", Resource: "mutatingwebhookconfigurations", Name: "runai-pod-controller-mutation"},
			{Verb: "update", Group: "admissionregistration.k8s.io", Resource: "mutatingwebhookconfigurations", Name: "runai-pod-controller-mutation"},
		} {
			assert.Contains(t, workload.reviewed, permission)
		}
		for _, descriptor := range legacyWorkloadResources {
			assert.Contains(t, workload.reviewed, requiredPermission{
				Verb: "get", Group: "apiextensions.k8s.io", Resource: "customresourcedefinitions", Name: descriptor.CRDName,
			})
		}
	})
}

type fakePermissionReviewer struct {
	reviewed    []requiredPermission
	deny        requiredPermission
	reviewError error
}

func (f *fakePermissionReviewer) Review(_ context.Context, permission requiredPermission) (bool, string, error) {
	f.reviewed = append(f.reviewed, permission)
	if f.reviewError != nil {
		return false, "", f.reviewError
	}
	if permission == f.deny && f.deny.Verb != "" {
		return false, "denied by policy", nil
	}
	return true, "", nil
}
