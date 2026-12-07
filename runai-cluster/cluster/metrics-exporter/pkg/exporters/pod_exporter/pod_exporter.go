/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pod_exporter

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"

	clustercommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/metrics_exporter/pkg/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"

	kaiconstants "github.com/kai-scheduler/KAI-scheduler/pkg/common/constants"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	podAllocatedGPUsAnnotationName    = "runai-allocated-gpus"
	podAllocatedMigGPUsAnnotationName = "runai-allocated-mig-gpus"
	runaiOpportunisticAnnotationName  = "runai-opportunistic"
	podStatusAnnotationName           = "runai-calculated-status"
	allocatedMigDeviceAnnotationName  = "runai-mig-device"
	numberOfDevicesAnnotationName     = "gpu-fraction-num-devices"

	receivedResourceTypeAnnotationName = "received-resource-type"

	cdiContainerAnnotationPrefix = "nvidia.cdi.k8s.io/container."
	runaiGpuVisibleDevicesPrefix = "run.ai/gpu-visible-devices-"

	unknownDevice                 = "unknown"
	nodeSchedulerControlledDevice = "all"
	opportunisticPodGpuIndex      = "opportunistic"
)

type PodExporter struct {
	ctx              context.Context
	client           client.Client
	pod              *v1.Pod
	gpuCountResolver *GpuCountResolver
}

func NewPodExporter(ctx context.Context, k8sClient client.Client, pod *v1.Pod, gpuResolver GPUResolver) *PodExporter {
	return &PodExporter{
		ctx:              ctx,
		client:           k8sClient,
		pod:              pod,
		gpuCountResolver: NewGpuCountResolver(gpuResolver),
	}
}

func (pe *PodExporter) GetName() string {
	return pe.pod.Name
}

func (pe *PodExporter) GetNamespace() string {
	return pe.pod.Namespace
}

func (pe *PodExporter) GetUUID() string {
	return string(pe.pod.UID)
}

func (pe *PodExporter) GetNodeName() string {
	return pe.pod.Spec.NodeName
}

func (pe *PodExporter) GetMigDeviceName() (string, error) {
	device, err := pe.getMIGDeviceInfo()
	if err != nil {
		return "", err
	}
	return device.Name, nil
}

func (pe *PodExporter) GetGpuIndex() (string, error) {
	if !pe.IsBound() {
		return "", nil
	}

	if pe.isMIG() {
		device, err := pe.getMIGDeviceInfo()
		if err != nil {
			return "", err
		}
		return device.GPUIndex, nil
	}

	if pe.isOpportunisticAllocation() {
		return opportunisticPodGpuIndex, nil
	}

	gpuIndex, err := pe.extractGPUIndex()
	if err != nil {
		return "", err
	}

	gpuIndex = stripCDIDevicePrefix(gpuIndex)

	if gpuIndex == nodeSchedulerControlledDevice {
		gpuIndex = unknownDevice
	}

	return gpuIndex, nil
}

// stripCDIDevicePrefix extracts GPU identifiers from CDI (Container Device Interface) device names.
// CDI format: "k8s.device-plugin.nvidia.com/gpu=GPU-<uuid>" → "GPU-<uuid>"
// Non-CDI values like "3" or "GPU-<uuid>" pass through unchanged.
// Handles comma-separated multi-device strings.
func stripCDIDevicePrefix(gpuIndex string) string {
	parts := strings.Split(gpuIndex, ",")
	for i, part := range parts {
		if idx := strings.LastIndex(part, "="); idx != -1 {
			parts[i] = part[idx+1:]
		}
	}
	return strings.Join(parts, ",")
}

func (pe *PodExporter) GetGpuInstanceId() (string, error) {
	if !pe.isMIG() {
		return "", nil
	}
	device, err := pe.getMIGDeviceInfo()
	if err != nil {
		return "", err
	}
	return strconv.Itoa(device.GpuInstanceId), nil
}

func (pe *PodExporter) GetAllocatedGpus() float64 {
	if !pe.isActive() {
		return float64(0)
	}

	gpus, err := utils.ParseFloatFromAnnotation(pe.pod.Annotations, podAllocatedGPUsAnnotationName)
	if err != nil {
		log.Printf("failed to get allocated gpus for pod %s/%s, error: %s",
			pe.GetNamespace(), pe.GetName(), err.Error())
		return float64(0)
	}
	migDevices, err := utils.ParseFloatFromAnnotation(pe.pod.Annotations, podAllocatedMigGPUsAnnotationName)
	if err != nil {
		log.Printf("failed to get allocated MIG devices for pod %s/%s, error: %s",
			pe.GetNamespace(), pe.GetName(), err.Error())
		return float64(0)
	}
	return gpus + migDevices
}

func (pe *PodExporter) GetAllocatedCpus() float64 {
	if !pe.isActive() {
		return float64(0)
	}

	cpus := float64(0)
	for _, container := range pe.pod.Spec.Containers {
		cpuRequest := container.Resources.Requests[v1.ResourceCPU]
		cpus += float64(cpuRequest.MilliValue())
	}
	return cpus
}

func (pe *PodExporter) GetAllocatedMemory() float64 {
	if !pe.isActive() {
		return float64(0)
	}
	memory := float64(0)
	for _, container := range pe.pod.Spec.Containers {
		memoryRequest := container.Resources.Requests[v1.ResourceMemory]
		memory += float64(memoryRequest.Value())
	}
	return memory
}

func (pe *PodExporter) GetPhase() (string, error) {
	podCalculatedStatus, found := pe.pod.Annotations[podStatusAnnotationName]
	if !found {
		return "", fmt.Errorf("could not find %s annotation", podStatusAnnotationName)
	}
	return podCalculatedStatus, nil
}

func (pe *PodExporter) IsBound() bool {
	podStatus := getPodStatus(pe.pod)
	for _, status := range boundStatuses {
		if podStatus == status {
			return true
		}
	}
	return false
}

func (pe *PodExporter) GetGpusFromResourceRequest() float64 {
	return float64(specRequestedGpus(pe.pod))
}

func (pe *PodExporter) GetTopOwnerWorkloadId() (string, error) {
	topOwnerUid, found := pe.pod.Labels[constants.TopOwnerWorkloadIdLabel]
	if found && topOwnerUid != "" {
		return topOwnerUid, nil
	}

	topOwnerUid, found = pe.pod.Labels[constants.TopOwnerUidLabel]
	if found && topOwnerUid != "" {
		return topOwnerUid, nil
	}

	return "", fmt.Errorf("could not find %s or %s labels", constants.TopOwnerWorkloadIdLabel, constants.TopOwnerUidLabel)
}

func (pe *PodExporter) GetTopOwnerWorkloadName() string {
	return pe.pod.Labels[constants.ControlPlaneWorkloadNameLabelForWorkload]
}

func (pe *PodExporter) GetGpuNumDevices() (string, error) {
	gpus, err := pe.gpuCountResolver.Resolve(pe.ctx, pe.pod)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(gpus, 10), nil
}

func (pe *PodExporter) isActive() bool {
	return isActivePod(pe.pod)
}

func (pe *PodExporter) getMIGDeviceInfo() (*utils.MigDeviceInfo, error) {
	if !pe.isMIG() {
		return nil, fmt.Errorf("asked for MIG Device info for non-mig pod")
	}
	migData, found := pe.pod.Annotations[allocatedMigDeviceAnnotationName]
	if !found {
		return nil, fmt.Errorf("could not find %s annotation", allocatedMigDeviceAnnotationName)
	}
	var migDeviceInfo utils.MigDeviceInfo
	err := json.Unmarshal([]byte(migData), &migDeviceInfo)
	if err != nil {
		return nil, fmt.Errorf("could not unmarshal %s annotation value, error: %w",
			allocatedMigDeviceAnnotationName, err)
	}
	return &migDeviceInfo, nil
}

func (pe *PodExporter) getGpuGroup() string {
	gpuGroupValue, found := pe.pod.Labels[clustercommonconstants.GPUGroup]
	if !found {
		return ""
	}
	return gpuGroupValue
}

func (pe *PodExporter) isMIG() bool {
	return pe.getResourceReceivedType() == clustercommonconstants.ReceivedTypeMigInstance
}

func (pe *PodExporter) getResourceReceivedType() string {
	receivedType, found := pe.pod.Annotations[receivedResourceTypeAnnotationName]
	if !found {
		return ""
	}
	return receivedType
}

func (pe *PodExporter) isOpportunisticAllocation() bool {
	_, found := pe.pod.Annotations[runaiOpportunisticAnnotationName]
	return found
}

// extractGPUIndex reads the pod's GPU device identifiers for per-GPU metrics.
// It checks assignment annotations before environment variables and ConfigMaps.
// Returns "", nil when no assignment is found.
func (pe *PodExporter) extractGPUIndex() (string, error) {
	if gpuDeviceIDs := pe.extractGPUIndexFromAnnotations(); gpuDeviceIDs != "" {
		return gpuDeviceIDs, nil
	}

	gpuDeviceIDs, err := pe.extractGPUIndexFromEnv()
	if err != nil {
		return "", err
	}
	if gpuDeviceIDs != "" {
		return gpuDeviceIDs, nil
	}

	gpuDeviceIDs, err = pe.extractGpuIndexFromDirectEnvConfigMap()
	if err != nil {
		return "", err
	}
	if gpuDeviceIDs != "" {
		return gpuDeviceIDs, nil
	}

	return pe.extractGPUIndexFromFallbackAnnotations(), nil
}

// extractGPUIndexFromAnnotations reads assigned GPU IDs from pod annotations.
// Reading these assignments prevents allocated GPUs from appearing free.
// Returns sorted, comma-separated GPU IDs without duplicates.
func (pe *PodExporter) extractGPUIndexFromAnnotations() string {
	devices := sets.New[string]()
	for _, container := range pe.pod.Spec.Containers {
		// KAI records the GPU IDs assigned to a fractional GPU workload in this annotation
		key := kaiconstants.NvFractionsAnnotationPrefix + container.Name + kaiconstants.NvFractionsVisibleDevicesSuffix
		insertNormalizedGPUDevices(devices, pe.pod.Annotations[key])
	}
	return strings.Join(sets.List(devices), ",")
}

// extractGPUIndexFromFallbackAnnotations reads GPU device IDs from CDI or
// Run:ai visible-devices container annotations when KAI fraction annotations,
// container environment variables, and ConfigMaps all return empty. When the
// pod declares named containers, only annotations for those container names
// are read.
func (pe *PodExporter) extractGPUIndexFromFallbackAnnotations() string {
	if len(pe.pod.Annotations) == 0 {
		return ""
	}

	devices := sets.New[string]()
	containers := make([]v1.Container, 0, len(pe.pod.Spec.Containers)+len(pe.pod.Spec.InitContainers))
	containers = append(containers, pe.pod.Spec.Containers...)
	containers = append(containers, pe.pod.Spec.InitContainers...)

	hasNamedContainer := false
	for _, container := range containers {
		if container.Name == "" {
			continue
		}
		hasNamedContainer = true
		for _, prefix := range []string{cdiContainerAnnotationPrefix, runaiGpuVisibleDevicesPrefix} {
			insertNormalizedGPUDevices(devices, pe.pod.Annotations[prefix+container.Name])
		}
	}
	if hasNamedContainer || devices.Len() > 0 {
		return strings.Join(sets.List(devices), ",")
	}

	for key, val := range pe.pod.Annotations {
		if strings.HasPrefix(key, cdiContainerAnnotationPrefix) || strings.HasPrefix(key, runaiGpuVisibleDevicesPrefix) {
			insertNormalizedGPUDevices(devices, val)
		}
	}
	return strings.Join(sets.List(devices), ",")
}

// insertNormalizedGPUDevices strips CDI prefixes, splits comma-separated GPU
// identifiers, trims whitespace, and inserts non-empty values into devices.
func insertNormalizedGPUDevices(devices sets.Set[string], raw string) {
	if raw == "" {
		return
	}
	for _, device := range strings.Split(stripCDIDevicePrefix(raw), ",") {
		device = strings.TrimSpace(device)
		if device != "" {
			devices.Insert(device)
		}
	}
}

func (pe *PodExporter) extractGPUIndexFromEnv() (string, error) {
	if len(pe.pod.Spec.Containers) == 0 {
		return "", nil
	}

	for _, envVar := range pe.pod.Spec.Containers[0].Env {
		if envVar.Name != clustercommonconstants.NvidiaVisibleDevices {
			continue
		}
		if envVar.Value != "" {
			return unknownDevice, nil
		}

		if envVar.ValueFrom == nil {
			return "", fmt.Errorf("failed to read value from %s env var", clustercommonconstants.NvidiaVisibleDevices)
		}

		if envVar.ValueFrom.ConfigMapKeyRef == nil {
			return "", fmt.Errorf("failed to read config map reference from %s env var", clustercommonconstants.NvidiaVisibleDevices)
		}

		var configMap v1.ConfigMap
		err := pe.client.Get(pe.ctx, client.ObjectKey{
			Namespace: pe.pod.Namespace,
			Name:      envVar.ValueFrom.ConfigMapKeyRef.Name,
		}, &configMap)

		if err != nil {
			return "", fmt.Errorf("failed to get config map %s. error: %w",
				envVar.ValueFrom.ConfigMapKeyRef.Name, err)
		} else {
			if cmGPUIndex, found := configMap.Data[envVar.ValueFrom.ConfigMapKeyRef.Key]; found {
				return cmGPUIndex, nil
			} else {
				return "", fmt.Errorf("failed to get VALUE from config map.configMap data: %v, error: %w",
					configMap.Data, err)
			}
		}
	}
	return "", nil
}

func (pe *PodExporter) extractGpuIndexFromDirectEnvConfigMap() (string, error) {
	configMapEnvVarSource := map[string]bool{}
	for _, container := range append(pe.pod.Spec.InitContainers, pe.pod.Spec.Containers...) {
		for _, envFrom := range container.EnvFrom {
			if envFrom.ConfigMapRef != nil {
				configMapEnvVarSource[envFrom.ConfigMapRef.Name] = true
			}
		}
	}

	for configMapEnvVarName := range configMapEnvVarSource {
		var configMap v1.ConfigMap
		err := pe.client.Get(pe.ctx, client.ObjectKey{
			Namespace: pe.pod.Namespace,
			Name:      configMapEnvVarName,
		}, &configMap)

		if err != nil {
			return "", fmt.Errorf("extract NVIDIA_VISIBLE_DEVICES from configmap envFrom error: "+
				"failed to get config map %s. error: %w", configMapEnvVarName, err)
		}

		for envKey, envValue := range configMap.Data {
			if envKey == clustercommonconstants.NvidiaVisibleDevices {
				return envValue, nil
			}
		}
	}
	return "", nil
}
