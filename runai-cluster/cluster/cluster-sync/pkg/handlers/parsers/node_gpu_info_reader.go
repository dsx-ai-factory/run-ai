/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"context"
	"maps"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	swagger "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/dra"
)

type NodeInfoReader interface {
	GpuInfo(node *corev1.Node) *swagger.GpuInfo
}

type nodeInfoReader struct {
	inventoryReader *dra.NodeGpuInventoryReader
}

func NewNodeInfoReader(k8sClient client.Reader, cachedReader client.Reader) NodeInfoReader {
	return &nodeInfoReader{inventoryReader: dra.NewNodeGpuInventoryReader(cachedReader)}
}

func (reader *nodeInfoReader) GpuInfo(node *corev1.Node) *swagger.GpuInfo {
	nvidiaGpuInfo := getNvidiaGpuInfo(node.Labels, node.Name)
	if nvidiaGpuInfo != nil {
		return nvidiaGpuInfo
	}

	amdGpuInfo := getAmdGpuInfo(node.Labels, node.Name)
	if amdGpuInfo != nil {
		return amdGpuInfo
	}

	inventory, err := reader.inventoryReader.GetNodeGpuInventory(context.Background(), node.Name)
	if err != nil {
		zap.S().Warnf("Cannot read the GPUs of node <%s> from its ResourceSlices: %v", node.Name, err)
		return nil
	}
	
	return &swagger.GpuInfo{
		GpuType:        inventory.Product,
		GpuCount:       inventory.Count,
		GpuMemoryBytes: inventory.MemoryBytes,
	}
}
