/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

func (p *imagePullPlugin) Watchers(b *builder.Builder) (*builder.Builder, error) {
	return b.Owns(&rbacv1.Role{}).Owns(&rbacv1.RoleBinding{}).
		Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(p.imagePullRunners)).
		Watches(&corev1.Namespace{}, handler.EnqueueRequestsFromMapFunc(p.imagePullRunners)), nil
}

func (p *imagePullPlugin) imagePullRunners(ctx context.Context, object client.Object) []ctrl.Request {
	options := []client.ListOption{}
	if _, namespace := object.(*corev1.Namespace); namespace {
		// Changing the trusted controller affects grants in every project. Project
		// namespace changes only need to reconsider their own runners.
		if object.GetName() != constants.NamespaceRunAi {
			options = append(options, client.InNamespace(object.GetName()))
		}
	} else {
		options = append(options, client.InNamespace(object.GetNamespace()))
	}
	runners := &dromosv1.WorkloadRunnerList{}
	if err := p.reader.List(ctx, runners, options...); err != nil {
		log.FromContext(ctx).Error(err, "list WorkloadRunners for Argo pull-secret access")
		return nil
	}
	var requests []ctrl.Request
	for i := range runners.Items {
		runner := &runners.Items[i]
		resource := &unstructured.Unstructured{}
		if err := json.Unmarshal(runner.Spec.Template.Raw, &resource.Object); err != nil {
			continue
		}
		names, err := imagePullSecretNames(runner, resource)
		if err != nil || len(names) == 0 {
			continue
		}
		if _, secret := object.(*corev1.Secret); secret && !slices.Contains(names, object.GetName()) {
			continue
		}
		requests = append(requests, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(runner)})
	}
	return requests
}

var _ framework.WatcherPlugin = &imagePullPlugin{}
