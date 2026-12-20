/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package rollout

import (
	"testing"

	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestWriterReadiness(t *testing.T) {
	pod := func(name string) core.Pod {
		return core.Pod{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{nameLabel: name, "run.ai/scheduling-writer": "v2"}},
			Status: core.PodStatus{
				Phase:      core.PodRunning,
				Conditions: []core.PodCondition{{Type: core.PodReady, Status: core.ConditionTrue}},
			},
		}
	}
	cluster, org := pod("cluster"), pod("org")
	old := pod("org")
	delete(old.Labels, "run.ai/scheduling-writer")
	draining := old
	now := metav1.Now()
	draining.DeletionTimestamp = &now
	done := draining
	done.Status.Phase = core.PodSucceeded
	starting := pod("cluster")
	starting.Status.Conditions = nil
	for _, tc := range []struct {
		name string
		pods []core.Pod
		want bool
	}{
		{"empty", nil, false},
		{"missing service", []core.Pod{cluster}, false},
		{"unready", []core.Pod{starting, org}, false},
		{"mixed", []core.Pod{cluster, org, old}, false},
		{"terminating", []core.Pod{cluster, org, draining}, false},
		{"finished", []core.Pod{cluster, org, done}, true},
		{"upgraded", []core.Pod{cluster, org}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ready(tc.pods, "cluster", "org"); got != tc.want {
				t.Fatalf("got readiness %v, want %v", got, tc.want)
			}
		})
	}
}
