/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package profiles holds the snapshot profiles a workload can name. Each reads
// its own settings from the workload's annotations.
package profiles

import (
	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
)

// Files is Snapshot's sentinel files, which a wrapper around the engine writes
// and waits for. They are Snapshot's default, so it has no settings and adds
// nothing.
type Files struct{}

func (Files) Validate(map[string]string, string) error {
	return nil
}

func (Files) EnrichCapture(*snapshotv1alpha1.SnapshotJob, map[string]string) error {
	return nil
}

func (Files) EnrichRestore(*corev1.Pod, string, map[string]string) error {
	return nil
}
