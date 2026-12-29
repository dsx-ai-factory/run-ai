/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package personalcreds

import (
	"context"
	"encoding/json"
	"fmt"

	pcreds "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/personalcreds"
	dromosv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func isWorkflow(resource *unstructured.Unstructured) bool {
	return resource != nil && resource.GetAPIVersion() == "argoproj.io/v1alpha1" && resource.GetKind() == "Workflow"
}

func workflowStopping(resource *unstructured.Unstructured) bool {
	if !isWorkflow(resource) {
		return false
	}
	shutdown, _, err := unstructured.NestedString(resource.Object, "spec", "shutdown")
	return err == nil && (shutdown == "Terminate" || shutdown == "Stop")
}

// Only an existing workflow's shutdown may bypass source availability. Keep
// validating new references and changes that could run new application code.
func shutdownOnlyUpdate(existing, desired *dromosv1.WorkloadRunner) bool {
	if existing == nil || desired == nil || existing.Spec.ManagedBy != desired.Spec.ManagedBy ||
		!apiequality.Semantic.DeepEqual(existing.Spec.Instructions, desired.Spec.Instructions) ||
		existing.Annotations[pcreds.Annotation] != desired.Annotations[pcreds.Annotation] {
		return false
	}
	before, after := &unstructured.Unstructured{}, &unstructured.Unstructured{}
	if err := json.Unmarshal(existing.Spec.Template.Raw, &before.Object); err != nil {
		return false
	}
	if err := json.Unmarshal(desired.Spec.Template.Raw, &after.Object); err != nil {
		return false
	}
	if !isWorkflow(before) || !workflowStopping(after) {
		return false
	}
	unstructured.RemoveNestedField(before.Object, "spec", "shutdown")
	unstructured.RemoveNestedField(after.Object, "spec", "shutdown")
	return apiequality.Semantic.DeepEqual(before.Object, after.Object)
}

func (p *Plugin) workflowCredentialsUnused(ctx context.Context, runner *dromosv1.WorkloadRunner, resource *unstructured.Unstructured) (bool, error) {
	if !isWorkflow(resource) {
		return false, nil
	}
	if workflowStopping(resource) {
		return true, nil
	}
	current := &unstructured.Unstructured{}
	current.SetGroupVersionKind(resource.GroupVersionKind())
	if err := p.reader.Get(ctx, client.ObjectKey{Namespace: runner.Namespace, Name: resource.GetName()}, current); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("read Workflow before preparing personal credentials: %w", err)
	}
	if !metav1.IsControlledBy(current, runner) {
		return false, nil
	}
	phase, _, err := unstructured.NestedString(current.Object, "status", "phase")
	if err != nil {
		return false, fmt.Errorf("read Workflow phase before preparing personal credentials: %w", err)
	}
	return phase == "Succeeded" || phase == "Failed" || phase == "Error", nil
}
