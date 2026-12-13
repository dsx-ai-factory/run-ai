// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package workflows

import (
	"fmt"
	"net/http"
	"path"
	"strings"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	corev1 "k8s.io/api/core/v1"
)

const (
	wrapperVolume    = "runai-wrapper"
	wrapperMountPath = "/runai"
	wrapperPath      = wrapperMountPath + "/bin/runai-wrapper"
)

func (wc *WorkflowComposer) composeWrapper(template *wfv1.Template) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		config := wc.fc.ClusterStorageConfig
		if config == nil || strings.TrimSpace(config.WorkflowWrapperImage()) == "" {
			return workloadsApi.NewError(http.StatusServiceUnavailable, "the cluster has not reported a workflow wrapper image")
		}
		return wrapperToTemplate(config.WorkflowWrapperImage(), template, nil)
	}
}

func wrapperToTemplate(image string, target any, _ any) *workloadsApi.Error {
	template, ok := target.(*wfv1.Template)
	if !ok || template == nil || template.Container == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("wrapperToTemplate: target type %T is not a container template", target))
	}
	for _, mount := range template.Container.VolumeMounts {
		mountPath := path.Clean(mount.MountPath)
		if mountPath == wrapperMountPath || mountPath == path.Dir(wrapperPath) || mountPath == wrapperPath {
			return badRequest(fmt.Sprintf("mount path '%s' conflicts with the workflow wrapper", mount.MountPath))
		}
	}
	container := template.Container
	args := append([]string{"--"}, container.Command...)
	args = append(args, container.Args...)
	container.Command = []string{wrapperPath}
	container.Args = args
	container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
		Name: wrapperVolume, MountPath: wrapperMountPath, ReadOnly: true,
	})
	template.Volumes = append(template.Volumes, corev1.Volume{
		Name: wrapperVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
	})
	template.InitContainers = append(template.InitContainers, wfv1.UserContainer{Container: corev1.Container{
		Name: "runai-init", Image: image,
		Command: []string{"/runai-wrapper"}, Args: []string{"--install", wrapperPath, "--require-command-handover"},
		SecurityContext: &corev1.SecurityContext{
			RunAsUser: convutils.Ref(int64(0)), RunAsGroup: convutils.Ref(int64(0)),
			RunAsNonRoot: convutils.Ref(false), AllowPrivilegeEscalation: convutils.Ref(false),
			Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
		VolumeMounts: []corev1.VolumeMount{{Name: wrapperVolume, MountPath: wrapperMountPath}},
	}})
	return nil
}
