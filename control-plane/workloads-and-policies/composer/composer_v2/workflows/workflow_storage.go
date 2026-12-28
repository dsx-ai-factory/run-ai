/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"fmt"
	"net"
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

// composeTaskStorage composes the task's own storage, which only the task uses, and its home directory.
func (wc *WorkflowComposer) composeTaskStorage(src *workloadsApi.WorkflowTaskStorage, createHomeDir *bool, template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		volumesAndMounts := composer.VolumesAndMounts{}
		var mountPropagation workloadsApi.HostPathMountPropagation
		runner := &composer.StepRunner{}
		if src != nil {
			runner.Batch(
				wc.fc.ComposeHostPath(itemized.HostPathPrefix, src.HostPath, &volumesAndMounts, composer.MapHostPathToK8sVol, nil, &mountPropagation),
				wc.fc.ComposeConfigMap(itemized.ConfigMapPrefix, src.ConfigMapVolume, &volumesAndMounts, composer.MapConfigMapToK8sVol, nil),
				wc.fc.ComposeEmptyDir(itemized.EmptyDirPrefix, src.EmptyDirVolume, &volumesAndMounts, composer.MapEmptyDirToK8sVol, nil),
				wc.fc.ComposeSecretVolume(itemized.SecretStoragePrefix, src.SecretVolume, &volumesAndMounts, composer.MapSecretToK8sVol, nil),
			)
		}
		runner.Run(wc.fc.ComposeHomeDirectory(createHomeDir, &volumesAndMounts, composer.MapEmptyDirToK8sVol, nil))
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
// and downloads the outputs of the tasks that it reads, and the directories of the bucket that it reads, before it
// starts.
func (wc *WorkflowComposer) composeStorageRefs(group *workloadsApi.WorkflowGroupsInner, task *workloadsApi.WorkflowTask,
	profiles *workflowProfiles, template *wfv1.Template,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		key := s3Key(groupName(group), taskName(group, task))
		inputsVolumes := make(map[string]string)
		runner := &composer.StepRunner{}
		for refIndex := range task.StorageRef {
			ref := &task.StorageRef[refIndex]
			bucket := &wfv1.S3Bucket{}
			runner.Run(wc.composeS3Bucket(profiles.s3[ref.GetName()], bucket, s3BucketToArgo, nil))
			if err := runner.Error(); err != nil {
				return workloadsApi.NewError(err.Code, fmt.Sprintf("storage '%s': %s", ref.GetName(), err.Message))
			}

			runner.Batch(
				wc.composeStorageRefOutput(ref, refIndex, bucket, key, template.Container, template, s3OutputToTemplate, nil),
				wc.composeStorageRefInputs(ref, refIndex, bucket, profiles.groups, inputsVolumes, template.Container, template,
					s3InputsToTemplate, nil),
			)
			if err := runner.Error(); err != nil {
				return err
			}
		}
		return nil
	}
}

// composeS3Bucket composes the storage's bucket, with the credentials in the Secret that the storage names.
func (wc *WorkflowComposer) composeS3Bucket(src *workloadsApi.WorkflowS3Instance, target any, setter fnS3BucketSetter, cookie any,
) func() *workloadsApi.Error {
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

		info := &s3BucketInfo{Bucket: *src.Bucket.Get(), Endpoint: endpoint, Insecure: insecure}
		if secret := convutils.Deref(src.AccessKeySecret.Get(), ""); secret != "" {
			info.SecretName = secret
			info.AccessKeyIdKey = convutils.Deref(src.SecretKeyOfAccessKeyId.Get(), composer.S3DefaultAccessKeyIdKey)
			info.SecretAccessKeyKey = convutils.Deref(src.SecretKeyOfSecretKey.Get(), composer.S3DefaultSecretAccessKeyKey)
		}
		return setter(info, target, cookie)
	}
}

// composeStorageRefOutput composes the folder in which the task writes its output, which Argo uploads to the task's key
// in the bucket after the task ends. It takes the target's container to check the folder against the volumes that the
// task already mounts.
func (wc *WorkflowComposer) composeStorageRefOutput(ref *workloadsApi.WorkflowS3StorageRef, refIndex int, bucket *wfv1.S3Bucket,
	key string, container *corev1.Container, target any, setter fnS3OutputSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		output := ref.Output.Get()
		if output == nil {
			return nil
		}

		mountPath := path.Clean(convutils.Deref(output.MountPath.Get(), ""))
		if mountsPath(container, mountPath) {
			return badRequest(fmt.Sprintf("storageRef '%s': output: mountPath '%s' is already the mount path of another volume "+
				"of the task", ref.GetName(), mountPath))
		}
		return setter(&s3ArtifactInfo{Name: fmt.Sprintf("%s%d", s3OutputsPrefix, refIndex), Path: mountPath, Bucket: *bucket, Key: key},
			target, cookie)
	}
}

// composeStorageRefInputs composes the outputs of other tasks, and the directories in the bucket, that the task reads,
// which Argo downloads from the bucket before the task starts. It takes the target's container to check the folders
// against the volumes that the task already mounts. A folder of inputs gets a single volume, also when inputs of the
// task's other storage refs are in it, so inputsVolumes keeps the folders' volumes across the task's storage refs.
func (wc *WorkflowComposer) composeStorageRefInputs(ref *workloadsApi.WorkflowS3StorageRef, refIndex int, bucket *wfv1.S3Bucket,
	groups map[string]*workloadsApi.WorkflowGroupsInner, inputsVolumes map[string]string, container *corev1.Container,
	target any, setter fnS3InputsSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if len(ref.Inputs) == 0 {
			return nil
		}

		info := &s3InputsInfo{}
		for inputIndex := range ref.Inputs {
			input := &ref.Inputs[inputIndex]
			mountPath := path.Clean(convutils.Deref(input.MountPath.Get(), ""))
			// Argo downloads an input into the main container's volume that contains its path. Argo downloads the files
			// readable only by root, so the Run:ai init container mounts this volume to make them readable by all users.
			folder := path.Dir(mountPath)
			if _, exists := inputsVolumes[folder]; !exists {
				if mountsPath(container, folder) {
					return badRequest(fmt.Sprintf("storageRef '%s': inputs[%d]: mountPath '%s' can't be in folder '%s', because the "+
						"folder gets a volume, and the task already mounts another volume on it", ref.GetName(), inputIndex, mountPath, folder))
				}
				inputsVolumes[folder] = fmt.Sprintf("%s%d", s3InputsPrefix, len(inputsVolumes))
				info.Folders = append(info.Folders, s3FolderInfo{VolumeName: inputsVolumes[folder], Path: folder})
			}

			artifact := s3ArtifactInfo{
				Name:   fmt.Sprintf("%s%d-%d", s3InputsPrefix, refIndex, inputIndex),
				Path:   mountPath,
				Bucket: *bucket,
			}
			if directory := convutils.Deref(input.Directory.Get(), ""); directory != "" {
				// The directory is there before the workflow starts, so a missing directory fails the task.
				artifact.Key = s3Directory(directory)
			} else {
				// A task that wrote nothing uploaded nothing, so its key doesn't exist, and Argo skips the input without
				// creating its folder. The Run:ai init container creates the folder (mkdir -p), so that the input is an
				// empty folder.
				inputGroup := convutils.Deref(input.Group.Get(), "")
				artifact.Key = s3Key(inputGroup, inputTaskName(groups[inputGroup], input))
				artifact.Optional = true
			}
			info.Artifacts = append(info.Artifacts, artifact)
		}
		return setter(info, target, cookie)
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

// s3EndpointIdentity is the endpoint in one spelling, so that storages of the same bucket are found to be the same
// however their urls spell the host: in lowercase, and without the port when it is the default port of the scheme.
func s3EndpointIdentity(endpoint string, insecure bool) string {
	host := neturl.URL{Host: strings.ToLower(endpoint)}
	defaultPort := "443"
	if insecure {
		defaultPort = "80"
	}
	if port := host.Port(); port != "" && port != defaultPort {
		return net.JoinHostPort(host.Hostname(), port)
	}
	return host.Hostname()
}

// s3Key is the folder of the task's outputs in the bucket. It begins with the namespace, because workflows of different
// projects can have the same name and share a bucket. Until tasks have replicas, each task has only replica 0.
func s3Key(group, task string) string {
	return fmt.Sprintf("{{workflow.namespace}}/{{workflow.name}}/%s/%s/0/", group, task)
}

// s3Directory is the key of a directory in the bucket, a path from the bucket's root without slashes at its ends. It's
// cleaned of empty, "." and ".." elements, as Argo cleans the prefix that it lists, so that the key is the directory
// that Argo reads. Argo first tries to download the key as a file, and the AWS console creates a folder as an empty
// file named with a slash at its end, which Argo would download instead of the folder. Without the slash, Argo finds no
// file, and downloads the folder without the console's empty file.
func s3Directory(directory string) string {
	return strings.Trim(path.Clean("/"+directory), "/")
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
