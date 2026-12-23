/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"testing"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

func TestProfiles(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Snapshot Profiles Suite")
}

// captureOf is the capture of a replica whose engine is that container.
func captureOf(engine corev1.Container) *snapshotv1alpha1.SnapshotJob {
	job := &snapshotv1alpha1.SnapshotJob{}
	job.Spec.PodTemplate.Spec.Containers = []corev1.Container{engine}
	return job
}
