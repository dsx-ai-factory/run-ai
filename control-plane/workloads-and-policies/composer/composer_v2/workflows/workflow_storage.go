/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"fmt"
	neturl "net/url"
	"path"
	"slices"
	"strings"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/itemized"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	corev1 "k8s.io/api/core/v1"
)

const (
	defaultS3Endpoint = "s3.amazonaws.com"

	// Storage names may contain any character, so the volumes and the artifacts are named by their indexes.
	s3OutputsPrefix = "s3-out-"
	s3InputsPrefix  = "s3-in-"
)

// composeTaskStorage composes the task's own storage, which only the task uses.
func (wc *WorkflowComposer) composeTaskStorage(src *workloadsApi.WorkflowTaskStorage, template *wfv1.Template) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src == nil {
			return nil
		}

		volumesAndMounts := composer.VolumesAndMounts{}
		var mountPropagation workloadsApi.HostPathMountPropagation
		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.ComposeHostPath(itemized.HostPathPrefix, src.HostPath, &volumesAndMounts, composer.MapHostPathToK8sVol, nil, &mountPropagation),
			wc.fc.ComposeConfigMap(itemized.ConfigMapPrefix, src.ConfigMapVolume, &volumesAndMounts, composer.MapConfigMapToK8sVol, nil),
			wc.fc.ComposeEmptyDir(itemized.EmptyDirPrefix, src.EmptyDirVolume, &volumesAndMounts, composer.MapEmptyDirToK8sVol, nil),
			wc.fc.ComposeSecretVolume(itemized.SecretStoragePrefix, src.SecretVolume, &volumesAndMounts, composer.MapSecretToK8sVol, nil),
		)
		if err := runner.Error(); err != nil {
			return err
		}

		template.Volumes = append(template.Volumes, volumesAndMounts.Volume...)
		template.Container.VolumeMounts = append(template.Container.VolumeMounts, volumesAndMounts.VolumeMount...)
		return nil
	}
}

// composeStorageRefs composes the workflow's storage that the task references, which passes the outputs of tasks to the
// tasks that read them, by copy: Argo uploads the task's output folder to a key of the task's own after the task ends,
// and downloads the outputs of the tasks that it reads before it starts.
func (wc *WorkflowComposer) composeStorageRefs(group *workloadsApi.WorkflowGroupsInner, task *workloadsApi.WorkflowTask,
	profiles *workflowProfiles, template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		inputsVolumes := make(map[string]string)
		for refIndex := range task.StorageRef {
			ref := &task.StorageRef[refIndex]
			var bucket wfv1.S3Bucket
			if err := wc.composeS3Bucket(profiles.s3[ref.GetName()], &bucket)(); err != nil {
				return workloadsApi.NewError(err.Code, fmt.Sprintf("storage '%s': %s", ref.GetName(), err.Message))
			}

			if outputs := ref.Outputs.Get(); outputs != nil {
				name := fmt.Sprintf("%s%d", s3OutputsPrefix, refIndex)
				mountPath := path.Clean(convutils.Deref(outputs.MountPath.Get(), ""))
				if mountsPath(template.Container, mountPath) {
					return badRequest(fmt.Sprintf("storageRef '%s': outputs: mountPath '%s' is already the mount path of another volume "+
						"of the task", ref.GetName(), mountPath))
				}
				addEmptyDirVolume(template, name, mountPath)
				template.Outputs.Artifacts = append(template.Outputs.Artifacts, wfv1.Artifact{
					Name: name,
					Path: mountPath,
					// The files are uploaded as they are, rather than as one archive, so that users can open each of them in
					// the bucket.
					Archive:          &wfv1.ArchiveStrategy{None: &wfv1.NoneStrategy{}},
					ArtifactLocation: wfv1.ArtifactLocation{S3: &wfv1.S3Artifact{S3Bucket: bucket, Key: s3Key(groupName(group), taskName(group, task))}},
				})
			}

			for inputIndex := range ref.Inputs {
				input := &ref.Inputs[inputIndex]
				mountPath := path.Clean(convutils.Deref(input.MountPath.Get(), ""))
				// Argo downloads an input into the main container's volume that contains its path. Argo downloads the
				// files readable only by root, so the Run:ai init container will mount this volume to make them readable
				// by all users.
				folder := path.Dir(mountPath)
				if _, exists := inputsVolumes[folder]; !exists {
					if mountsPath(template.Container, folder) {
						return badRequest(fmt.Sprintf("storageRef '%s': inputs[%d]: mountPath '%s' can't be in folder '%s', because the "+
							"folder gets a volume, and the task already mounts another volume on it", ref.GetName(), inputIndex, mountPath, folder))
					}
					inputsVolumes[folder] = fmt.Sprintf("%s%d", s3InputsPrefix, len(inputsVolumes))
					addEmptyDirVolume(template, inputsVolumes[folder], folder)
				}

				inputGroup := convutils.Deref(input.Group.Get(), "")
				template.Inputs.Artifacts = append(template.Inputs.Artifacts, wfv1.Artifact{
					Name: fmt.Sprintf("%s%d-%d", s3InputsPrefix, refIndex, inputIndex),
					Path: mountPath,
					// A task that wrote nothing uploaded nothing, so its key doesn't exist, and the input is an empty folder.
					Optional:         true,
					ArtifactLocation: wfv1.ArtifactLocation{S3: &wfv1.S3Artifact{S3Bucket: bucket, Key: s3Key(inputGroup, inputTaskName(profiles.groups[inputGroup], input))}},
				})
			}
		}
		return nil
	}
}

// composeS3Bucket composes the storage's bucket, with the credentials in the Secret that the storage names.
func (wc *WorkflowComposer) composeS3Bucket(src *workloadsApi.WorkflowS3Instance, target *wfv1.S3Bucket) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if isBlank(src.Bucket.Get()) {
			return badRequest("value for 'bucket' must be provided")
		}
		// Argo takes a session token only from a Secret.
		if convutils.HasValue(src.AwsSessionToken) {
			return badRequest("awsSessionToken isn't supported in workflows")
		}
		endpoint, insecure, err := s3Endpoint(src.Url.Get())
		if err != nil {
			return err
		}

		target.Bucket = *src.Bucket.Get()
		target.Endpoint = endpoint
		if insecure {
			target.Insecure = convutils.Ref(true)
		}
		if secret := convutils.Deref(src.AccessKeySecret.Get(), ""); secret != "" {
			target.AccessKeySecret = &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: secret},
				Key:                  convutils.Deref(src.SecretKeyOfAccessKeyId.Get(), composer.S3DefaultAccessKeyIdKey),
			}
			target.SecretKeySecret = &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: secret},
				Key:                  convutils.Deref(src.SecretKeyOfSecretKey.Get(), composer.S3DefaultSecretAccessKeyKey),
			}
		}
		return nil
	}
}

// s3Endpoint is the host of the url, which Argo takes as the endpoint, and whether the url is http, which Argo takes as
// insecure.
func s3Endpoint(url *string) (string, bool, *workloadsApi.Error) {
	if url == nil {
		return defaultS3Endpoint, false, nil
	}
	parsed, err := neturl.Parse(*url)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil ||
		strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false, badRequest(fmt.Sprintf("url: '%s' must be an http or https url of a host, without a path, such as "+
			"'https://%s'", *url, defaultS3Endpoint))
	}
	return parsed.Host, parsed.Scheme == "http", nil
}

// s3Key is the folder of the task's outputs in the bucket. It begins with the namespace, because workflows of different
// projects can have the same name and share a bucket. Until tasks have replicas, each task has only replica 0.
func s3Key(group, task string) string {
	return fmt.Sprintf("{{workflow.namespace}}/{{workflow.name}}/%s/%s/0/", group, task)
}

// inputTaskName is the name of the task whose outputs the input reads, which the input can omit when the task is the
// only one of its group.
func inputTaskName(group *workloadsApi.WorkflowGroupsInner, input *workloadsApi.WorkflowStorageRefInput) string {
	if name := convutils.Deref(input.Task.Get(), ""); name != "" {
		return name
	}
	if len(group.Tasks) == 1 {
		return taskName(group, &group.Tasks[0])
	}
	return ""
}

// mountsPath is whether the container already mounts a volume on the path, such as one of the task's own storage, which
// Kubernetes doesn't allow another volume to be mounted on.
func mountsPath(container *corev1.Container, mountPath string) bool {
	return slices.ContainsFunc(container.VolumeMounts, func(mount corev1.VolumeMount) bool {
		return path.Clean(mount.MountPath) == mountPath
	})
}

func addEmptyDirVolume(template *wfv1.Template, name, mountPath string) {
	template.Volumes = append(template.Volumes, corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}})
	template.Container.VolumeMounts = append(template.Container.VolumeMounts, corev1.VolumeMount{Name: name, MountPath: mountPath})
}
