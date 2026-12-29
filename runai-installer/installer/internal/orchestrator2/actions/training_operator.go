/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package actions

import (
	"context"
	"fmt"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/orchestrator2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const jaxJobsCRD = "jaxjobs.kubeflow.org"

type TrainingOperatorMPICoexistence struct {
	Namespace string
	Name      string
}

func (a TrainingOperatorMPICoexistence) Kind() string { return "k8s.training_operator_mpi" }

func (a TrainingOperatorMPICoexistence) Args() map[string]any {
	return map[string]any{"namespace": a.Namespace, "name": a.Name}
}

func (a TrainingOperatorMPICoexistence) Describe() string {
	return fmt.Sprintf("disable MPI in training operator %s/%s", a.Namespace, a.Name)
}

func (a TrainingOperatorMPICoexistence) Execute(ctx context.Context, deps orchestrator2.Deps) (orchestrator2.ActionResult, error) {
	err := deps.K8sExecutor.Get(ctx, client.ObjectKey{Name: jaxJobsCRD}, crdObject(jaxJobsCRD))
	if err != nil && !apierrors.IsNotFound(err) {
		return orchestrator2.ActionResult{}, fmt.Errorf("check whether the training operator supports JAXJob: %w", err)
	}

	patch := trainingOperatorSchemePatch(a.Name, err == nil)
	return PatchDeployment{Namespace: a.Namespace, Name: a.Name, StrategicMergePatch: patch}.Execute(ctx, deps)
}

func trainingOperatorSchemePatch(container string, jaxJob bool) []byte {
	schemes := []string{"tfjob", "pytorchjob", "xgboostjob"}
	if jaxJob {
		schemes = append(schemes, "jaxjob")
	}
	args := make([]string, 0, len(schemes))
	for _, scheme := range schemes {
		args = append(args, `"--enable-scheme=`+scheme+`"`)
	}
	return []byte(fmt.Sprintf(`{"spec":{"template":{"spec":{"containers":[{"name":%q,"args":[%s]}]}}}}`,
		container, strings.Join(args, ",")))
}
