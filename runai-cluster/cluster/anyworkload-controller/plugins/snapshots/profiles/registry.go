/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"maps"
	"slices"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
)

// Annotation names the workload's profile and records it on the snapshot so
// restored replicas use the same profile. It has no default.
const Annotation = "run.ai/snapshot-profile"

// Profile reads its settings from the workload's annotations on capture and
// from the snapshot's annotations on restore.
type Profile interface {
	// Validate refuses settings the profile couldn't capture with.
	Validate(annotations map[string]string, installedSnapshot string) error
	// EnrichCapture adds what the profile needs to the capture of a replica.
	EnrichCapture(sj *snapshotv1alpha1.SnapshotJob, annotations map[string]string) error
	// EnrichRestore adds what the profile needs to a replica restored from its
	// capture. recorded is what the capture left on the snapshot: a restore
	// pod carries none of the workload's annotations.
	EnrichRestore(pod *corev1.Pod, target string, recorded map[string]string) error
}

var byName = map[string]Profile{
	"files":  Files{},
	"vllm":   Vllm{},
	"custom": Custom{},
	"triton": Triton{},
	"sglang": Sglang{},
}

// Lookup returns the profile named by a workload or snapshot.
func Lookup(name string) (Profile, bool) {
	named, known := byName[name]
	return named, known
}

// Names returns the supported profile names in sorted order.
func Names() []string {
	return slices.Sorted(maps.Keys(byName))
}
