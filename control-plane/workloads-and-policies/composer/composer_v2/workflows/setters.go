/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	openapi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	wrapperconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	pcreds "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/personalcreds"
	"github.com/ghodss/yaml"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

const (
	wrapperVolume      = "runai-wrapper"
	wrapperMountPath   = wrapperconstants.WorkflowWrapperMountPath
	wrapperPath        = wrapperconstants.WorkflowWrapperPath
	exitCodePath       = wrapperMountPath + "/exit-code"
	dontReschedulePath = wrapperMountPath + "/dont-reschedule"

	// The task's outputs read the wrapper's exit markers: the command's exit code with its action, and dont-reschedule,
	// which the wrapper writes for every action but RESCHEDULE.
	exitCodeParameter       = "runai-exit-code"
	dontRescheduleParameter = "runai-dont-reschedule"
)

type fnTaskRetrySetter func(*workloadsApi.TaskRetry, any, any) *workloadsApi.Error
type fnS3BucketSetter func(*s3BucketInfo, any, any) *workloadsApi.Error
type fnS3OutputSetter func(*s3ArtifactInfo, any, any) *workloadsApi.Error
type fnS3InputsSetter func(*s3InputsInfo, any, any) *workloadsApi.Error
type fnPodSpecPatchSetter func(*podSpecPatch, any, any) *workloadsApi.Error

type imagePullSecretsTarget struct {
	spec   *wfv1.WorkflowSpec
	config *openapi.WorkloadV2Configuration
}

// podSpecPatch holds the fields of the task's pod that an Argo template has no field for, which Argo merges into the pod
// from the template's podSpecPatch. Its fields are omitted when empty, because Argo merges every field of the patch into
// the pod: a corev1.PodSpec, for example, would patch the pod's containers with null.
type podSpecPatch struct {
	HostIPC                       bool             `json:"hostIPC,omitempty"`
	HostUsers                     *bool            `json:"hostUsers,omitempty"`
	HostNetwork                   bool             `json:"hostNetwork,omitempty"`
	DNSPolicy                     corev1.DNSPolicy `json:"dnsPolicy,omitempty"`
	Hostname                      string           `json:"hostname,omitempty"`
	Subdomain                     string           `json:"subdomain,omitempty"`
	TerminationGracePeriodSeconds *int64           `json:"terminationGracePeriodSeconds,omitempty"`
}

type s3BucketInfo struct {
	Bucket   string
	Endpoint string
	Insecure bool

	SecretName         string
	AccessKeyIdKey     string
	SecretAccessKeyKey string
}

// s3ArtifactInfo is a folder of the task that Argo copies to the key in the storage, or from it. Argo skips an optional
// input whose key doesn't exist, and fails the task on any other.
type s3ArtifactInfo struct {
	Name     string
	Path     string
	Bucket   wfv1.S3Bucket
	Key      string
	Optional bool
}

// s3InputsInfo are the outputs of other tasks, and the directories in the bucket, that the task reads from a storage,
// with the folders that get a volume for Argo to download them into.
type s3InputsInfo struct {
	Folders   []s3FolderInfo
	Artifacts []s3ArtifactInfo
}

type s3FolderInfo struct {
	VolumeName string
	Path       string
}

// imagePullSecretsToWorkflow adds a task's image pull secrets to the workflow's, since an Argo template can't set its
// own. A user credential is replaced by the copy of its secret that the WorkloadRunner's plugin creates in the
// workflow's namespace.
func imagePullSecretsToWorkflow(src []string, target any, cookie any) *workloadsApi.Error {
	pullSecretsTarget, ok := target.(*imagePullSecretsTarget)
	if !ok || pullSecretsTarget == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("imagePullSecretsToWorkflow: target type %T is not a non-nil *imagePullSecretsTarget", target))
	}
	credsCookie, ok := cookie.(*composer_v2.PersonalCredsCookie)
	if !ok || credsCookie == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("imagePullSecretsToWorkflow: cookie type %T is not a non-nil *PersonalCredsCookie", cookie))
	}

	for _, secretName := range src {
		name := secretName
		if strings.HasPrefix(secretName, composer.UserCredentialsPrefix+":") {
			sourceSecret, _, parseErr := composer.ParseUserCredentialRef(secretName)
			if parseErr != nil {
				return parseErr
			}
			composer.RecordUserCredSource(pullSecretsTarget.config, sourceSecret)
			name = pcreds.DestName(credsCookie.WorkloadName, sourceSecret)
		}
		if !slices.ContainsFunc(pullSecretsTarget.spec.ImagePullSecrets, func(secret corev1.LocalObjectReference) bool { return secret.Name == name }) {
			pullSecretsTarget.spec.ImagePullSecrets = append(pullSecretsTarget.spec.ImagePullSecrets, corev1.LocalObjectReference{Name: name})
		}
	}
	return nil
}

func s3BucketToArgo(src *s3BucketInfo, target any, _ any) *workloadsApi.Error {
	bucket, ok := target.(*wfv1.S3Bucket)
	if !ok || bucket == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("s3BucketToArgo: target type %T is not a non-nil *wfv1.S3Bucket", target))
	}

	bucket.Bucket = src.Bucket
	bucket.Endpoint = src.Endpoint
	if src.Insecure {
		bucket.Insecure = convutils.Ref(true)
	}
	if src.SecretName != "" {
		bucket.AccessKeySecret = &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: src.SecretName},
			Key:                  src.AccessKeyIdKey,
		}
		bucket.SecretKeySecret = &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: src.SecretName},
			Key:                  src.SecretAccessKeyKey,
		}
	}
	return nil
}

func s3OutputToTemplate(src *s3ArtifactInfo, target any, _ any) *workloadsApi.Error {
	template, ok := target.(*wfv1.Template)
	if !ok || template == nil || template.Container == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("s3OutputToTemplate: target type %T is not a non-nil *wfv1.Template with a container", target))
	}

	addEmptyDirVolume(template, corev1.VolumeMount{Name: src.Name, MountPath: src.Path})
	template.Outputs.Artifacts = append(template.Outputs.Artifacts, wfv1.Artifact{
		Name: src.Name,
		Path: src.Path,
		// The files are uploaded as they are, rather than as one archive, so that users can open each of them in the
		// bucket.
		Archive:          &wfv1.ArchiveStrategy{None: &wfv1.NoneStrategy{}},
		ArtifactLocation: wfv1.ArtifactLocation{S3: &wfv1.S3Artifact{S3Bucket: src.Bucket, Key: src.Key}},
	})
	return nil
}

func s3InputsToTemplate(src *s3InputsInfo, target any, _ any) *workloadsApi.Error {
	template, ok := target.(*wfv1.Template)
	if !ok || template == nil || template.Container == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("s3InputsToTemplate: target type %T is not a non-nil *wfv1.Template with a container", target))
	}

	for _, folder := range src.Folders {
		addEmptyDirVolume(template, corev1.VolumeMount{Name: folder.VolumeName, MountPath: folder.Path})
	}
	for _, input := range src.Artifacts {
		template.Inputs.Artifacts = append(template.Inputs.Artifacts, wfv1.Artifact{
			Name:             input.Name,
			Path:             input.Path,
			Optional:         input.Optional,
			ArtifactLocation: wfv1.ArtifactLocation{S3: &wfv1.S3Artifact{S3Bucket: input.Bucket, Key: input.Key}},
		})
	}
	return nil
}

func podSpecPatchToString(src *podSpecPatch, target any, _ any) *workloadsApi.Error {
	patch, ok := target.(*string)
	if !ok || patch == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("podSpecPatchToString: target type %T is not a non-nil *string", target))
	}

	patchJson, err := json.Marshal(src)
	if err != nil {
		return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("podSpecPatchToString: %v", err))
	}
	*patch = string(patchJson)
	return nil
}

// resourceToTemplate makes the template a resource task that creates the object.
func resourceToTemplate(src any, target any, _ any) *workloadsApi.Error {
	template, ok := target.(*wfv1.Template)
	if !ok || template == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("resourceToTemplate: target type %T is not a non-nil *wfv1.Template", target))
	}

	manifest, err := yaml.Marshal(src)
	if err != nil {
		return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("resourceToTemplate: %v", err))
	}
	template.Resource = &wfv1.ResourceTemplate{
		Action:   "create",
		Manifest: string(manifest),
	}
	return nil
}

func addEmptyDirVolume(template *wfv1.Template, mount corev1.VolumeMount) {
	template.Volumes = append(template.Volumes, corev1.Volume{Name: mount.Name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}})
	template.Container.VolumeMounts = append(template.Container.VolumeMounts, mount)
}

// Only an omitted command lets Argo resolve the image defaults. A supplied command
// can still be empty after parsing, for example a backslash followed by a newline.
func taskCommandToContainer(src *string, target any, _ any) *workloadsApi.Error {
	container, ok := target.(*corev1.Container)
	if !ok || container == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("taskCommandToContainer: target type %T is not a non-nil *corev1.Container", target))
	}
	if src == nil {
		return nil
	}
	if err := composer.UnixStrToStringArray(src, &container.Command, nil); err != nil {
		return err
	}
	if len(container.Command) == 0 || isBlank(&container.Command[0]) {
		return badRequest("value for 'command' must start with an executable, or be omitted to use the image's default")
	}
	return nil
}

// workflowWrapperToTemplate installs the wrapper for both explicit commands and
// image defaults so that Argo can collect the same exit markers for every task.
func workflowWrapperToTemplate(src *composer.WorkflowWrapperInfo, target any, _ any) *workloadsApi.Error {
	template, ok := target.(*wfv1.Template)
	if !ok || template == nil || template.Container == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("workflowWrapperToTemplate: target type %T is not a container template", target))
	}
	if src == nil {
		return workloadsApi.NewError(http.StatusInternalServerError, "workflowWrapperToTemplate: wrapper info cannot be nil")
	}
	// A mount on the wrapper's paths, or under them, would hide the wrapper or the exit markers that the task's outputs
	// read, or turn a marker into a directory. Other mounts under the shared directory leave them in place.
	wrapperPaths := []string{path.Dir(wrapperPath), wrapperPath, exitCodePath, dontReschedulePath}
	for _, mount := range template.Container.VolumeMounts {
		mountPath := path.Clean(mount.MountPath)
		underWrapperPath := slices.ContainsFunc(wrapperPaths, func(reserved string) bool {
			return mountPath == reserved || strings.HasPrefix(mountPath, reserved+"/")
		})
		if mountPath == wrapperMountPath || underWrapperPath {
			return badRequest(fmt.Sprintf("mount path '%s' conflicts with the workflow wrapper", mount.MountPath))
		}
	}
	// Writable, since the wrapper writes its exit markers to the volume, for the template's outputs.
	addEmptyDirVolume(template, corev1.VolumeMount{Name: wrapperVolume, MountPath: wrapperMountPath})
	// Argo saves the outputs in order, and stops at the first one that is missing. The exit code comes first, so that
	// it's saved also on a RESCHEDULE, when dont-reschedule is missing, and has a default for when the wrapper was killed
	// before writing it.
	template.Outputs.Parameters = append(template.Outputs.Parameters,
		wfv1.Parameter{
			Name:      exitCodeParameter,
			ValueFrom: &wfv1.ValueFrom{Path: exitCodePath, Default: wfv1.AnyStringPtr("none")},
		},
		wfv1.Parameter{
			Name:      dontRescheduleParameter,
			ValueFrom: &wfv1.ValueFrom{Path: dontReschedulePath},
		},
	)
	initContainer := corev1.Container{
		Name: "runai-init", Image: src.Image,
		Command: []string{"/runai-wrapper"}, Args: []string{"--install", wrapperPath, "--require-command-handover"},
		// The emptyDir is writable by all users, so the image's non-root user installs the wrapper. The user is left
		// unset, so that a cluster that assigns users to pods, such as OpenShift, can assign one.
		SecurityContext: &corev1.SecurityContext{
			RunAsNonRoot:             convutils.Ref(true),
			AllowPrivilegeEscalation: convutils.Ref(false),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
		VolumeMounts: []corev1.VolumeMount{{Name: wrapperVolume, MountPath: wrapperMountPath}},
	}
	if err := configureWrapperCommand(template, &initContainer, src.Options); err != nil {
		return err
	}
	inputsToInitContainer(template, &initContainer)
	template.InitContainers = append(template.InitContainers, wfv1.UserContainer{Container: initContainer})
	return nil
}

func configureWrapperCommand(template *wfv1.Template, initContainer *corev1.Container, options []string) *workloadsApi.Error {
	container := template.Container
	options = append(slices.Clone(options), "--exit-markers-dir", wrapperMountPath)
	if len(container.Command) > 0 {
		args := append(options, "--")
		args = append(args, container.Command...)
		container.Args = append(args, container.Args...)
		container.Command = []string{wrapperPath}
		return nil
	}

	// Argo needs the original args and an empty command to resolve the image defaults.
	// The pod webhook inserts the wrapper after Argo has built the command.
	encoded, err := json.Marshal(options)
	if err != nil {
		return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("encode workflow wrapper options: %v", err))
	}
	if template.Metadata.Labels == nil {
		template.Metadata.Labels = map[string]string{}
	}
	template.Metadata.Labels[wrapperconstants.WorkflowTaskWrapperLabel] = "true"
	container.Env = append(container.Env, corev1.EnvVar{Name: wrapperconstants.WorkflowWrapperOptionsEnv, Value: string(encoded)})

	// An older admission controller would leave the application unwrapped. Fail the init instead.
	initContainer.Args = append(initContainer.Args, "--require-pod-injection")
	initContainer.Env = append(initContainer.Env, corev1.EnvVar{
		Name: "RUNAI_WRAPPER_INJECTED",
		ValueFrom: &corev1.EnvVarSource{
			FieldRef: &corev1.ObjectFieldSelector{
				FieldPath: "metadata.annotations['" + wrapperconstants.WorkflowWrapperInjectedAnnotation + "']",
			},
		},
	})
	return nil
}

// inputsToInitContainer makes the init container also prepare the task's inputs: create the folder of each input, which
// Argo skips when its task wrote nothing, and make the inputs readable by all users, since Argo downloads them readable
// only by root. Argo's own init container, which downloads the inputs, always runs first. The init container mounts the
// volumes of the inputs' folders, which Argo downloads the inputs into.
func inputsToInitContainer(template *wfv1.Template, initContainer *corev1.Container) {
	if len(template.Inputs.Artifacts) == 0 {
		return
	}
	for _, input := range template.Inputs.Artifacts {
		initContainer.Args = append(initContainer.Args, "--input", input.Path)
		folder := path.Dir(input.Path)
		for _, mount := range template.Container.VolumeMounts {
			if path.Clean(mount.MountPath) == folder && !mountsPath(initContainer, folder) {
				initContainer.VolumeMounts = append(initContainer.VolumeMounts, mount)
			}
		}
	}
	// Argo downloads the inputs as root, so the init container runs as root to change them. As the files' owner, root
	// needs none of the dropped capabilities. runAsNonRoot is removed, because the kubelet rejects it with user 0, and
	// the pod's security sets none for the init container to inherit.
	initContainer.SecurityContext.RunAsNonRoot = nil
	initContainer.SecurityContext.RunAsUser = convutils.Ref(int64(0))
}

// taskRetryToTemplate retries the task's attempts that ended as Error: a RESCHEDULE, which the wrapper ends as Error, or
// a pod deleted outside Argo, such as on a preemption. An attempt that ended as Failed isn't retried. The template of a
// group of several tasks gets it as well, so that Argo restarts the group once all its tasks end, when its DAG ended as
// Error.
func taskRetryToTemplate(src *workloadsApi.TaskRetry, target any, _ any) *workloadsApi.Error {
	template, ok := target.(*wfv1.Template)
	if !ok || template == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("taskRetryToTemplate: target type %T is not a non-nil *wfv1.Template", target))
	}

	limit := intstr.FromInt32(src.GetLimit())
	template.RetryStrategy = &wfv1.RetryStrategy{
		Limit:       &limit,
		RetryPolicy: wfv1.RetryPolicyOnError,
	}
	return nil
}
