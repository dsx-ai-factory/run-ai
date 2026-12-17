/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"context"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
)

// failingReader fails every List, and records the deadline of the context it was given.
type failingReader struct {
	client.Reader
	err         error
	hadDeadline bool
	deadline    time.Time
	lists       int
}

func (reader *failingReader) List(ctx context.Context, _ client.ObjectList, _ ...client.ListOption) error {
	reader.lists++
	reader.deadline, reader.hadDeadline = ctx.Deadline()
	return reader.err
}

func nvidiaGpuNode(name string) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{
		Name:   name,
		Labels: map[string]string{config.Config().NvidiaGPULabel: "true"},
	}}
}

func TestGpuInfoBoundsTheResourceSliceRead(t *testing.T) {
	reader := &failingReader{err: errors.New("informer cannot sync: forbidden")}
	before := time.Now()

	info := NewNodeGpuInfoReader(reader).GpuInfo(nvidiaGpuNode("gpu-node"))

	if info != nil {
		t.Fatalf("a read that fails must report no GPU info, got %+v", info)
	}
	if reader.lists == 0 {
		t.Fatal("the ResourceSlices were never read")
	}
	if !reader.hadDeadline {
		t.Fatal("the ResourceSlice read has no deadline, so it can wait forever on an informer that cannot sync")
	}
	if remaining := reader.deadline.Sub(before); remaining <= 0 || remaining > 5*time.Minute {
		t.Fatalf("want a bounded read of a few minutes at most, got a deadline %v ahead", remaining)
	}
}

func TestGpuInfoDoesNotReadResourceSlicesOfOtherNodes(t *testing.T) {
	reader := &failingReader{err: errors.New("must not be called")}
	cpuNode := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cpu-node"}}

	if info := NewNodeGpuInfoReader(reader).GpuInfo(cpuNode); info != nil {
		t.Fatalf("want no GPU info for a node that cannot have NVIDIA GPUs, got %+v", info)
	}
	if reader.lists != 0 {
		t.Fatalf("a node that cannot have NVIDIA GPUs must not read ResourceSlices, got %d reads", reader.lists)
	}
}
