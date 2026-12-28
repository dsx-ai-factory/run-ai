/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
)

// tritonReadyPath answers 200 once Triton has loaded its models.
const tritonReadyPath = "/v2/health/ready"

// Triton is Triton Inference Server's readiness route. Triton has no call
// that prepares it for a checkpoint, and none that resumes it.
type Triton struct{}

// Validate refuses a Snapshot from before it called HTTP routes: its capture
// would wait for a sentinel file, which Triton never writes.
func (Triton) Validate(_ map[string]string, installedSnapshot string) error {
	return checkSnapshotVersion("Triton", installedSnapshot, release030)
}

// EnrichCapture has Snapshot capture the capture pod once Triton is ready.
// That is safe with no prepare call, because the capture pod gets no requests.
// A restored Triton serves as it is, so Snapshot calls nothing to resume it.
func (Triton) EnrichCapture(snapshotJob *snapshotv1alpha1.SnapshotJob, annotations map[string]string) error {
	container := &snapshotJob.Spec.PodTemplate.Spec.Containers[0]
	port, err := signalPort(container, annotations[SignalPortAnnotation])
	if err != nil {
		return err
	}
	enrich(snapshotJob, nil, signal{route: &route{port: port, path: tritonReadyPath}}, signal{})
	return nil
}

// EnrichRestore adds nothing: a restored Triton serves as it is.
func (Triton) EnrichRestore(*corev1.Pod, string, map[string]string) error {
	return nil
}
