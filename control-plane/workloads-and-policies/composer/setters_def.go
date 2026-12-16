/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	corev1 "k8s.io/api/core/v1"
)

type FnStringSetter func(*string, any, any) *workloadsApi.Error
type FnArraySetter func([]string, any, any) *workloadsApi.Error
type FnBooleanSetter func(*bool, any, any) *workloadsApi.Error

type IntType interface {
	int | int32 | int64
}
type FnIntSetter[T IntType] func(*T, any, any) *workloadsApi.Error

type MinMaxPair[T IntType] struct {
	Min *T
	Max *T
}

type FnMinMaxIntSetter[T IntType] func(*MinMaxPair[T], any, any) *workloadsApi.Error

type FloatType interface {
	float32 | float64
}

type FnFloatSetter[T FloatType] func(*T, any, any) *workloadsApi.Error

type FnMapToMapSetter[T mapValue] func(map[string]*T, any, any) *workloadsApi.Error

type FnMapToHostPathSetter func(map[string]*workloadsApi.HostPathInstance, any, any) *workloadsApi.Error
type FnMapToNfsSetter func(map[string]*workloadsApi.NfsInstance, any, any) *workloadsApi.Error
type FnGitSyncSetter func(*GitSyncInfo, any, any) *workloadsApi.Error
type FnMapToPvcSetter func(map[string]*workloadsApi.PvcInstance, any, any) *workloadsApi.Error
type FnS3Setter func(*S3Info, any, any) *workloadsApi.Error
type FnMapToConfigMapSetter func(map[string]*workloadsApi.ConfigMapInstance, any, any) *workloadsApi.Error
type FnMapToEmptyDirSetter func(map[string]*workloadsApi.EmptyDirInstance, any, any) *workloadsApi.Error
type FnMapToDataVolumeSetter func(map[string]*workloadsApi.DataVolumeInstance, any, any) *workloadsApi.Error
type FnMapToSecretVolumeSetter func(map[string]*workloadsApi.SecretInstance, any, any) *workloadsApi.Error
type FnMapToTolerationSetter func(map[string]*workloadsApi.Toleration, any, any) *workloadsApi.Error
type FnExposedUrlSetter func(*ExposedUrlInfo, any, any) *workloadsApi.Error
type FnMapToPortSetter func(*PortsInfo, any, any) *workloadsApi.Error

type PortAuthInfo struct {
	AuthorizationType *string
	AuthorizedUsers   []string
	AuthorizedGroups  []string
}

type ServingPortInfo struct {
	ItemId      string
	ServiceType *string
	AuthInfo    PortAuthInfo
	PortInfo    *workloadsApi.SupersetServingPort
	ReplicaType *workloadsApi.ReplicaType

	// for distributed inference
	ExposedExternally *bool
	ExposedUrl        *string
}

type FnServingPortSetter func(*ServingPortInfo, any, any) *workloadsApi.Error

type FnAutoScalingSetter func(*workloadsApi.AutoScaling, any, any) *workloadsApi.Error

type FnProbeSetter func(*workloadsApi.Probe, any, any) *workloadsApi.Error

const (
	EnvValueText            = "text"
	EnvValueConfigMap       = "configmap"
	EnvValueSecret          = "secret"
	EnvValueUserCredentials = "user-credentials"
	EnvValuePodFieldRef     = "pod-field-ref"
)

type EnvVarInfo struct {
	Name      string
	ValueType string
	ValueFrom string
	Key       string // for configmap, secrets, etc...
	Deleted   bool
}

type FnEnvVarSetter func([]EnvVarInfo, any, any) *workloadsApi.Error

type GpuSizingInfo struct {
	ResourceName        string
	NumDevices          *int32
	MemoryRequest       *string
	MemoryLimit         *string
	PortionRequest      *float64
	PortionLimit        *float64
	explicitAccelerator bool
}

func (gsi *GpuSizingInfo) IsGpuRequested() bool {
	return gsi.NumDevices != nil || gsi.PortionRequest != nil || gsi.PortionLimit != nil || gsi.MemoryRequest != nil || gsi.MemoryLimit != nil
}

// IsFractionalPortion reports whether the GPU portion request denotes a fractional
// (sub-1) GPU allocation. A portion of 1 (or greater) is a whole-GPU allocation and
// must not be treated as fractional, matching the native workload controller behavior.
func (gsi *GpuSizingInfo) IsFractionalPortion() bool {
	return gsi.PortionRequest != nil && *gsi.PortionRequest > 0 && *gsi.PortionRequest < 1
}

type FnGpuSizingInfo func(*GpuSizingInfo, any, any) *workloadsApi.Error

type FnRequestedPodsSetter func(*workloadsApi.RequestedPods, any, any) *workloadsApi.Error

////////////////////////////////////////////////////////////////
//  k8s setters
////////////////////////////////////////////////////////////////

type FnNodeAffinitySetter func([][]corev1.NodeSelectorRequirement, any, any) *workloadsApi.Error

type GPUPlacementInfo struct {
	ModelRequirement *corev1.NodeSelectorRequirement
	NodePools        []string
}

type FnGPUPlacementSetter func(*GPUPlacementInfo, any, any) *workloadsApi.Error

type FnPodAffinitySetter func(*workloadsApi.PodAffinity, any, any) *workloadsApi.Error

// NodePoolsInfo contains the requested node pools and the actual node pools from the cluster
type NodePoolsInfo struct {
	// EnforcePoolAndAffinityConstraints keeps existing required node affinity when adding
	// pool constraints for GPU selection, even when both use the same label key.
	// It also enforces a lone default pool and rejects the request if all selected pools are deleting.
	EnforcePoolAndAffinityConstraints bool
	RequestedNodePools                []string
	ActualNodePools                   []clusterApi.Nodepool
}

type FnNodePoolsSetter func(*NodePoolsInfo, any, any) *workloadsApi.Error

// WorkflowWrapperInfo is what the workflow wrapper runs a task's command with: its image, which the cluster reports, and
// its options for the task's exit codes, which come before the command.
type WorkflowWrapperInfo struct {
	Image           string
	ExitCodeOptions []string
}

type FnWorkflowWrapperSetter func(*WorkflowWrapperInfo, any, any) *workloadsApi.Error
