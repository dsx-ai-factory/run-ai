/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_mutators

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"

	"k8s.io/api/admission/v1beta1"
	v1 "k8s.io/api/core/v1"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
)

func mutateWorkflowWrapper(pod *v1.Pod, request *v1beta1.AdmissionRequest) error {
	if request.Operation != v1beta1.Create || pod.Labels[constants.WorkflowTaskWrapperLabel] != "true" {
		return nil
	}
	for i := range pod.Spec.Containers {
		container := &pod.Spec.Containers[i]
		if container.Name != "main" {
			continue
		}
		if err := validateWorkflowWrapperOptions(container.Env); err != nil {
			return err
		}
		if err := injectWorkflowWrapper(container); err != nil {
			return err
		}
		if pod.Annotations == nil {
			pod.Annotations = map[string]string{}
		}
		pod.Annotations[constants.WorkflowWrapperInjectedAnnotation] = "true"
		return nil
	}
	return errors.New("workflow task has no main container")
}

func validateWorkflowWrapperOptions(env []v1.EnvVar) error {
	var options []string
	for _, variable := range env {
		if variable.Name != constants.WorkflowWrapperOptionsEnv {
			continue
		}
		if options != nil || variable.ValueFrom != nil {
			return errors.New("workflow wrapper settings must be a single literal environment value")
		}
		if err := json.Unmarshal([]byte(variable.Value), &options); err != nil {
			return fmt.Errorf("parse workflow wrapper settings: %w", err)
		}
		if len(options) == 0 {
			return errors.New("workflow wrapper settings are empty")
		}
	}
	if options == nil {
		return errors.New("workflow wrapper settings are missing")
	}
	return nil
}

func injectWorkflowWrapper(container *v1.Container) error {
	command := container.Command
	if len(command) < 3 || path.Base(command[0]) != "argoexec" || command[1] != "emissary" {
		return errors.New("workflow task main command does not use the supported argoexec emissary layout")
	}
	separator := slices.Index(command, "--")
	if separator < 0 {
		return errors.New("workflow task main command has no Argo separator")
	}

	// Argo puts ENTRYPOINT after the separator. Without an ENTRYPOINT the executable
	// comes from the image CMD or the task's override, both in Args.
	application := command[separator+1:]
	wrapped := len(application) > 0 && application[0] == constants.WorkflowWrapperPath
	if wrapped {
		application = application[1:]
	}
	if len(application) == 0 {
		application = container.Args
	}
	if len(application) == 0 || application[0] == "" {
		return errors.New("workflow task has no resolved application command")
	}
	if !wrapped {
		container.Command = slices.Insert(command, separator+1, constants.WorkflowWrapperPath)
	}
	return nil
}
