/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package snapshotrestore

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/snapshots/profiles"
	corev1 "k8s.io/api/core/v1"
)

func TestEnrichRestoreByProfile(t *testing.T) {
	for _, tc := range []struct {
		name           string
		recorded       map[string]string
		wantContainers int
		wantError      string
	}{
		{
			name: "sglang adds its resume container",
			recorded: map[string]string{
				profiles.Annotation:               "sglang",
				profiles.AdminKeySecretAnnotation: "sglang-admin",
				profiles.SignalPortAnnotation:     "8000",
			},
			wantContainers: 2,
		},
		{
			name:           "sglang refuses a missing admin key reference",
			recorded:       map[string]string{profiles.Annotation: "sglang"},
			wantContainers: 1,
			wantError:      profiles.AdminKeySecretAnnotation,
		},
		{name: "files", recorded: map[string]string{profiles.Annotation: "files"}, wantContainers: 1},
		{name: "vllm", recorded: map[string]string{profiles.Annotation: "vllm"}, wantContainers: 1},
		{name: "custom", recorded: map[string]string{profiles.Annotation: "custom"}, wantContainers: 1},
		{name: "triton", recorded: map[string]string{profiles.Annotation: "triton"}, wantContainers: 1},
		// Captured before a capture recorded its profile.
		{name: "no recorded profile", wantContainers: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := corev1.Container{Name: "main", Image: "lmsysorg/sglang:v1.1.0"}
			pod := &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{engine}}}

			err := enrichRestoreByProfile(pod, "main", tc.recorded)
			if tc.wantError == "" {
				if err != nil {
					t.Fatalf("enrich restore: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.wantError)
			}
			if len(pod.Spec.Containers) != tc.wantContainers {
				t.Fatalf("%d containers, want %d", len(pod.Spec.Containers), tc.wantContainers)
			}
			if !reflect.DeepEqual(pod.Spec.Containers[0], engine) {
				t.Error("the engine container changed")
			}
		})
	}
}
