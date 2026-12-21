/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	swagger "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/dra"
)

type NodeGpuInfoReader interface {
	GpuInfo(node *corev1.Node) *swagger.GpuInfo
}

type nodeGpuInfoReader struct {
	inventoryReader *dra.DRAParser
}

func NewNodeGpuInfoReader(cachedReader client.Reader, kubeClient kubernetes.Interface) NodeGpuInfoReader {
	// Zero wait: node full sync reads every node in sequence, and a node whose pool is still incomplete
	// is resynced by the ResourceSlice watch once the missing slice arrives.
	return &nodeGpuInfoReader{
		inventoryReader: dra.NewDRAParser(cachedReader, kubeClient).WithCompletePoolsWait(0),
	}
}

func (reader *nodeGpuInfoReader) GpuInfo(node *corev1.Node) *swagger.GpuInfo {
	nvidiaGpuInfo := getNvidiaGpuInfo(node.Labels, node.Name)
	if nvidiaGpuInfo != nil {
		return nvidiaGpuInfo
	}

	amdGpuInfo := getAmdGpuInfo(node.Labels, node.Name)
	if amdGpuInfo != nil {
		return amdGpuInfo
	}

	return reader.getDRAGpuInfo(node)
}

func getNvidiaGpuInfo(nodeLabels map[string]string, nodeName string) *swagger.GpuInfo {
	nvidiaGpuType, found := nodeLabels[NvidiaGpuTypeLabelKey]
	if !found {
		return nil
	}

	result := &swagger.GpuInfo{
		GpuType:        nvidiaGpuType,
		GpuMemoryBytes: getNvidiaGpuMemoryBytes(nodeLabels, nodeName),
	}

	nvidiaGpuCountStr, countFound := nodeLabels[NvidiaGpuCountLabelKey]
	if !countFound {
		zap.S().Warnf("Found nvidia gpu type <%s> on node <%s>, but can't find gpu count",
			nvidiaGpuType, nodeName)
		return result
	}

	nvidiaGpuCount, err := strconv.ParseInt(nvidiaGpuCountStr, 10, 32)
	if err != nil {
		zap.S().Errorf("Failed to parse nvidia gpu count label value: <%s> for node <%s>, error: %s",
			nvidiaGpuCountStr, nodeName, err.Error())
		return result
	}

	result.GpuCount = int32(nvidiaGpuCount)
	return result
}

// Returns nil when the label is missing or unusable, so a node still reports its GPU type
// and count when only the memory is unknown.
func getNvidiaGpuMemoryBytes(nodeLabels map[string]string, nodeName string) *int64 {
	gpuMemoryStr, found := nodeLabels[NvidiaGpuMemoryLabelKey]
	if !found {
		return nil
	}

	gpuMemory, err := strconv.Atoi(gpuMemoryStr)
	if err != nil {
		zap.S().Errorf("Failed to parse nvidia gpu memory label value: <%s> for node <%s>, error: %s",
			gpuMemoryStr, nodeName, err.Error())
		return nil
	}

	if gpuMemory <= 0 {
		zap.S().Warnf("Found non-positive nvidia gpu memory <%d> on node <%s>", gpuMemory, nodeName)
		return nil
	}

	if gpuMemory > maxPlausibleGpuMemoryMib {
		return ptr.To(int64(gpuMemory))
	}

	return ptr.To(int64(gpuMemory) * bytesInMib)
}

func getAmdGpuInfo(nodeLabels map[string]string, nodeName string) *swagger.GpuInfo {
	for key, value := range nodeLabels {
		gpuInfo, err := getAmdGpuInfoFromLabel(nodeName, key, value)
		if err != nil {
			return nil
		}

		if gpuInfo != nil {
			return gpuInfo
		}
	}

	return nil
}

func getAmdGpuInfoFromLabel(nodeName, key, value string) (*swagger.GpuInfo, error) {
	if !strings.HasPrefix(key, AmdGpuTypeLabelPrefix) {
		return nil, nil
	}

	parts := strings.Split(key, AmdGpuTypeLabelPrefix)
	if len(parts) != 2 {
		zap.S().Errorf("Failed to parse amd gpu family label key: <%s> for node <%s>", key, nodeName)
		return nil, fmt.Errorf("failed to parse amd gpu family label key: <%s> for node <%s>", key, nodeName)
	}

	amdGpuFamily, familyFound := amdGpuFamilies[parts[1]]
	if !familyFound {
		amdGpuFamily = parts[1]
	}

	amdGpuCount, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		zap.S().Errorf("Failed to parse amd gpu count label value: <%s> for node <%s>, error: %s", value, nodeName, err.Error())
		return &swagger.GpuInfo{
			GpuType: amdGpuFamily,
		}, nil
	}

	return &swagger.GpuInfo{
		GpuCount: int32(amdGpuCount),
		GpuType:  amdGpuFamily,
	}, nil
}

func (reader *nodeGpuInfoReader) getDRAGpuInfo(node *corev1.Node) *swagger.GpuInfo {
	// ResourceSlices are listed per call, so only nodes that can have NVIDIA GPUs pay for it.
	if !shouldNodeHaveNvidiaComponents(node.Labels) {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	inventories, err := reader.inventoryReader.GetNodeGpuInventory(ctx, node.Name)
	if err != nil {
		zap.S().Warnf("Cannot read the GPUs of node <%s> from its ResourceSlices: %v", node.Name, err)
		return nil
	}
	if len(inventories) == 0 {
		return nil
	}

	mostGpus := inventories[0]
	for _, inventory := range inventories[1:] {
		if inventory.Count > mostGpus.Count {
			mostGpus = inventory
		}
	}

	return &swagger.GpuInfo{
		GpuType:        mostGpus.Product,
		GpuCount:       mostGpus.Count,
		GpuMemoryBytes: mostGpus.MemoryBytes,
	}
}
