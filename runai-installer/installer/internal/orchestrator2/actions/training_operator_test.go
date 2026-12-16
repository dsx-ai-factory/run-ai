/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package actions

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/component-tests/harness"
	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/orchestrator2"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestTrainingOperatorMPICoexistence_UnknownImageIsNotPatched(t *testing.T) {
	const namespace = "kubeflow"

	const name = "training-operator"

	deployment := &appsv1.Deployment{
		TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: name, Image: "registry.example.test/operator:v1-unknown"}},
		}}},
	}
	object, err := runtime.DefaultUnstructuredConverter.ToUnstructured(deployment)
	require.NoError(t, err)

	k8s := &harness.FakeK8sExecutor{SeededObjects: map[client.ObjectKey]*unstructured.Unstructured{
		{Namespace: namespace, Name: name}: {Object: object},
	}}
	action := TrainingOperatorMPICoexistence{Namespace: namespace, Name: name}

	_, err = action.Execute(context.Background(), orchestrator2.Deps{K8sExecutor: k8s})
	require.Error(t, err)
	require.Empty(t, k8s.CallsByVerb("patch"))
}
