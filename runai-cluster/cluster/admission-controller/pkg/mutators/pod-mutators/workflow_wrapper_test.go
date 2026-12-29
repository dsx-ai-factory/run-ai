/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_mutators

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/api/admission/v1beta1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

func workflowTaskPod(command, args []string) *v1.Pod {
	return &v1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{constants.WorkflowTaskWrapperLabel: "true"},
		},
		Spec: v1.PodSpec{Containers: []v1.Container{
			{Name: "wait", Command: []string{"argoexec", "wait"}},
			{
				Name:    "main",
				Command: command,
				Args:    args,
				Env: []v1.EnvVar{{
					Name:  constants.WorkflowWrapperOptionsEnv,
					Value: `["--exit-markers-dir","/runai"]`,
				}},
			},
		}},
	}
}

func TestWorkflowWrapperMutation(t *testing.T) {
	const wrapper = "/runai/bin/runai-wrapper"
	for _, tc := range []struct {
		name    string
		command []string
		args    []string
		want    []string
	}{
		{
			name:    "image entrypoint with arguments",
			command: []string{"/var/run/argo/argoexec", "emissary", "--loglevel", "info", "--", "/bin/sh", "-c"},
			args:    []string{"two words", "$(ENV)", "--"},
			want:    []string{"/var/run/argo/argoexec", "emissary", "--loglevel", "info", "--", wrapper, "/bin/sh", "-c"},
		},
		{
			name:    "image CMD without an entrypoint",
			command: []string{"argoexec", "emissary", "--loglevel", "info", "--"},
			args:    []string{"sh", "-c", "echo hello"},
			want:    []string{"argoexec", "emissary", "--loglevel", "info", "--", wrapper},
		},
		{
			name:    "task arguments override CMD without an entrypoint",
			command: []string{"argoexec", "emissary", "--"},
			args:    []string{"echo", "two words"},
			want:    []string{"argoexec", "emissary", "--", wrapper},
		},
		{
			name:    "already wrapped entrypoint",
			command: []string{"argoexec", "emissary", "--", wrapper, "app"},
			want:    []string{"argoexec", "emissary", "--", wrapper, "app"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := workflowTaskPod(tc.command, tc.args)
			want := pod.DeepCopy()
			want.Spec.Containers[1].Command = tc.want
			want.Annotations = map[string]string{constants.WorkflowWrapperInjectedAnnotation: "true"}

			request := &v1beta1.AdmissionRequest{Operation: v1beta1.Create}
			require.NoError(t, mutateWorkflowWrapper(pod, request))
			assert.Equal(t, want, pod)
			require.NoError(t, mutateWorkflowWrapper(pod, request))
			assert.Equal(t, want, pod, "repeated admission must preserve the wrapped command")
		})
	}
}

func TestWorkflowWrapperRejectsInvalidCommands(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command []string
		args    []string
	}{
		{"unknown layout", []string{"app"}, nil},
		{"missing separator", []string{"argoexec", "emissary", "--loglevel", "info"}, nil},
		{"missing entrypoint and CMD", []string{"argoexec", "emissary", "--"}, nil},
		{"empty executable", []string{"argoexec", "emissary", "--"}, []string{"", "arg"}},
		{"wrapper without application", []string{"argoexec", "emissary", "--", "/runai/bin/runai-wrapper"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := workflowTaskPod(tc.command, tc.args)
			err := mutateWorkflowWrapper(pod, &v1beta1.AdmissionRequest{Operation: v1beta1.Create})
			require.Error(t, err)
			assert.NotContains(t, pod.Annotations, constants.WorkflowWrapperInjectedAnnotation)
		})
	}
}

func TestWorkflowWrapperSkipsUnmarkedPodsAndUpdates(t *testing.T) {
	for _, tc := range []struct {
		name      string
		marked    bool
		operation v1beta1.Operation
	}{
		{"unmarked pod", false, v1beta1.Create},
		{"update", true, v1beta1.Update},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := workflowTaskPod([]string{"app"}, nil)
			if !tc.marked {
				pod.Labels = nil
			}
			before := pod.DeepCopy()
			require.NoError(t, mutateWorkflowWrapper(pod, &v1beta1.AdmissionRequest{Operation: tc.operation}))
			assert.Equal(t, before, pod)
		})
	}
}

func TestWorkflowWrapperRejectsInvalidSettings(t *testing.T) {
	settings := v1.EnvVar{Name: constants.WorkflowWrapperOptionsEnv, Value: `["--exit-markers-dir","/runai"]`}
	for _, tc := range []struct {
		name string
		env  []v1.EnvVar
	}{
		{"missing", nil},
		{"duplicate", []v1.EnvVar{settings, settings}},
		{"non-literal", []v1.EnvVar{{Name: settings.Name, ValueFrom: &v1.EnvVarSource{}}}},
		{"invalid JSON", []v1.EnvVar{{Name: settings.Name, Value: "invalid"}}},
		{"empty options", []v1.EnvVar{{Name: settings.Name, Value: "[]"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := workflowTaskPod([]string{"argoexec", "emissary", "--", "app"}, nil)
			pod.Spec.Containers[1].Env = tc.env
			before := pod.DeepCopy()
			require.Error(t, mutateWorkflowWrapper(pod, &v1beta1.AdmissionRequest{Operation: v1beta1.Create}))
			assert.Equal(t, before, pod)
		})
	}
}

func TestWorkflowWrapperRejectsMissingMain(t *testing.T) {
	pod := workflowTaskPod(nil, nil)
	pod.Spec.Containers = pod.Spec.Containers[:1]
	err := mutateWorkflowWrapper(pod, &v1beta1.AdmissionRequest{Operation: v1beta1.Create})
	require.ErrorContains(t, err, "no main container")
}
