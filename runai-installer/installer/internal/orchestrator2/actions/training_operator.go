/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package actions

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/orchestrator2"
	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/utils/trainingoperator"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type TrainingOperatorMPICoexistence struct {
	Namespace string
	Name      string
}

func (a TrainingOperatorMPICoexistence) Kind() string { return "k8s.training_operator_mpi" }

func (a TrainingOperatorMPICoexistence) Args() map[string]any {
	return (PatchDeployment{Namespace: a.Namespace, Name: a.Name}).Args()
}

func (a TrainingOperatorMPICoexistence) Describe() string {
	return fmt.Sprintf("disable MPI in training operator %s/%s", a.Namespace, a.Name)
}

func (a TrainingOperatorMPICoexistence) Execute(ctx context.Context, deps orchestrator2.Deps) (orchestrator2.ActionResult, error) {
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		_, err := a.executeOnce(ctx, deps)
		return err
	})

	return orchestrator2.ActionResult{}, err
}

func (a TrainingOperatorMPICoexistence) executeOnce(ctx context.Context, deps orchestrator2.Deps) (orchestrator2.ActionResult, error) {
	deployment := &appsv1.Deployment{}
	if err := deps.K8sExecutor.Get(ctx, client.ObjectKey{Namespace: a.Namespace, Name: a.Name}, deployment); err != nil {
		return orchestrator2.ActionResult{}, fmt.Errorf("get training operator deployment: %w", err)
	}

	for _, container := range deployment.Spec.Template.Spec.Containers {
		if container.Name != a.Name {
			continue
		}

		args, err := trainingoperator.NonMPISchemesForImage(container.Image)
		if err != nil {
			return orchestrator2.ActionResult{}, err
		}

		argsJSON, err := json.Marshal(args)
		if err != nil {
			return orchestrator2.ActionResult{}, fmt.Errorf("marshal training operator schemes: %w", err)
		}

		// Reject a concurrent image change instead of applying schemes for a stale image.
		patch := []byte(fmt.Sprintf(`{"metadata":{"resourceVersion":%q},
"spec":{"template":{"spec":{"containers":[{"name":"training-operator","args":%s}]}}}}`, deployment.ResourceVersion, argsJSON))

		return (PatchDeployment{Namespace: a.Namespace, Name: a.Name, StrategicMergePatch: patch}).Execute(ctx, deps)
	}

	return orchestrator2.ActionResult{}, fmt.Errorf("training operator container %q not found", a.Name)
}
