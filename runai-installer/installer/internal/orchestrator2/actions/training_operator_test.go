/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package actions

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/component-tests/harness"
	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/orchestrator2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type getFailingExecutor struct {
	*harness.FakeK8sExecutor
	err error
}

func (e getFailingExecutor) Get(context.Context, client.ObjectKey, client.Object) error { return e.err }

func patchedArgs(t *testing.T, k8s *harness.FakeK8sExecutor) []string {
	t.Helper()
	patches := k8s.CallsByVerb("patch")
	require.Len(t, patches, 1)
	assert.Equal(t, "kubeflow", patches[0].Namespace)
	assert.Equal(t, "training-operator", patches[0].Name)

	var patch struct {
		Spec struct {
			Template struct {
				Spec struct {
					Containers []struct {
						Name string   `json:"name"`
						Args []string `json:"args"`
					} `json:"containers"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	require.NoError(t, json.Unmarshal(patches[0].PatchData, &patch))
	require.Len(t, patch.Spec.Template.Spec.Containers, 1)
	assert.Equal(t, "training-operator", patch.Spec.Template.Spec.Containers[0].Name)
	return patch.Spec.Template.Spec.Containers[0].Args
}

func TestTrainingOperatorMPICoexistence_Execute(t *testing.T) {
	action := TrainingOperatorMPICoexistence{Namespace: "kubeflow", Name: "training-operator"}
	base := []string{"--enable-scheme=tfjob", "--enable-scheme=pytorchjob", "--enable-scheme=xgboostjob"}

	t.Run("operator that ships the JAXJob CRD keeps jaxjob enabled", func(t *testing.T) {
		k8s := &harness.FakeK8sExecutor{Existing: map[client.ObjectKey]bool{{Name: "jaxjobs.kubeflow.org"}: true}}

		_, err := action.Execute(context.Background(), orchestrator2.Deps{K8sExecutor: k8s})

		require.NoError(t, err)
		assert.Equal(t, append(base, "--enable-scheme=jaxjob"), patchedArgs(t, k8s))
	})

	t.Run("operator without the JAXJob CRD must not be given the scheme", func(t *testing.T) {
		k8s := &harness.FakeK8sExecutor{}

		_, err := action.Execute(context.Background(), orchestrator2.Deps{K8sExecutor: k8s})

		require.NoError(t, err)
		assert.Equal(t, base, patchedArgs(t, k8s))
	})

	t.Run("a lookup failure aborts before patching", func(t *testing.T) {
		fake := &harness.FakeK8sExecutor{}
		deps := orchestrator2.Deps{K8sExecutor: getFailingExecutor{FakeK8sExecutor: fake, err: errors.New("forbidden")}}

		_, err := action.Execute(context.Background(), deps)

		require.ErrorContains(t, err, "forbidden")
		assert.Empty(t, fake.CallsByVerb("patch"), "must not guess the schemes when the cluster can't be read")
	})
}

func TestTrainingOperatorMPICoexistence_Describes(t *testing.T) {
	action := TrainingOperatorMPICoexistence{Namespace: "kubeflow", Name: "training-operator"}

	assert.Equal(t, "k8s.training_operator_mpi", action.Kind())
	assert.Equal(t, map[string]any{"namespace": "kubeflow", "name": "training-operator"}, action.Args())
	assert.Equal(t, "disable MPI in training operator kubeflow/training-operator", action.Describe())
}
