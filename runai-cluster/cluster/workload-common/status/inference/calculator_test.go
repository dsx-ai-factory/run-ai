/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inference

import (
	"strings"
	"testing"

	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	statuscontract "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/status/contract"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestCalculate(t *testing.T) {
	readyPod := pod(corev1.PodRunning, true, "", "")
	pendingPod := pod(corev1.PodPending, false, "", "")
	containerCreatingPod := pod(corev1.PodPending, false, "ContainerCreating", "")
	imagePullPod := pod(corev1.PodPending, false, "", "ImagePullBackOff")

	tests := []struct {
		name    string
		input   Input
		phase   statuscontract.Phase
		message string
	}{
		{
			name:  "missing service is creating",
			phase: statuscontract.Creating,
		},
		{
			name:  "deletion takes precedence",
			input: Input{MarkedForDeletion: true},
			phase: statuscontract.Deleting,
		},
		{
			name:  "service without a created revision is creating",
			input: Input{Service: &ServiceState{}},
			phase: statuscontract.Creating,
		},
		{
			name:  "created revision without pods is pending",
			input: Input{Service: &ServiceState{LatestCreatedRevision: "rev-1"}},
			phase: statuscontract.Pending,
		},
		{
			name: "pending pod is pending",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1"},
				Pods:    []corev1.Pod{pendingPod},
			},
			phase: statuscontract.Pending,
		},
		{
			name: "container creation is initializing",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1"},
				Pods:    []corev1.Pod{containerCreatingPod},
			},
			phase:   statuscontract.Initializing,
			message: "Workload is pulling container images.",
		},
		{
			name: "image pull retry is initializing",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1"},
				Pods:    []corev1.Pod{imagePullPod},
			},
			phase:   statuscontract.Initializing,
			message: "Failed to pull container image. Retrying...",
		},
		{
			name: "running pod that is not ready is initializing",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1"},
				Pods:    []corev1.Pod{pod(corev1.PodRunning, false, "", "")},
			},
			phase:   statuscontract.Initializing,
			message: "Container images pulled successfully. Workload is initializing.",
		},
		{
			name: "ready revision with ready pod is ready",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1", LatestReadyRevision: "rev-1"},
				Pods:    []corev1.Pod{readyPod},
			},
			phase: statuscontract.Ready,
		},
		{
			name: "ready revision without pods supports scale to zero",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1", LatestReadyRevision: "rev-1"},
			},
			phase: statuscontract.Ready,
		},
		{
			name: "ready revision with pending pod is pending after scale up",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1", LatestReadyRevision: "rev-1"},
				Pods:    []corev1.Pod{pendingPod},
			},
			phase: statuscontract.Pending,
		},
		{
			name: "older ready revision keeps an update ready",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-2", LatestReadyRevision: "rev-1"},
				Pods:    []corev1.Pod{pendingPod},
			},
			phase:   statuscontract.Ready,
			message: "Workload is ready. Update in progress: waiting for resources.",
		},
		{
			name:    "image pull condition fails an initial rollout",
			input:   Input{Service: failedService("rev-1", "", "unable to fetch image")},
			phase:   statuscontract.Failed,
			message: "Failed to pull container image.",
		},
		{
			name:    "name length condition reports actionable failure",
			input:   Input{Service: failedService("rev-1", "", "name part must be no more than 63 characters")},
			phase:   statuscontract.Failed,
			message: "The workload name is too long and causes derived resource names to exceed Kubernetes 63 character limit. Please use a shorter workload name.",
		},
		{
			name:    "unknown false condition reports timeout",
			input:   Input{Service: failedService("rev-1", "", "revision failed")},
			phase:   statuscontract.Failed,
			message: "Timed out waiting for the workload to become ready.",
		},
		{
			name:    "failure on current ready revision is degraded",
			input:   Input{Service: failedService("rev-1", "rev-1", "unable to fetch image")},
			phase:   statuscontract.Degraded,
			message: "Failed to pull container image.",
		},
		{
			name:    "failed update keeps the older revision ready",
			input:   Input{Service: failedService("rev-2", "rev-1", "unable to fetch image")},
			phase:   statuscontract.Ready,
			message: "Workload is ready. Update failed: Failed to pull container image.",
		},
		{
			name: "build error fails initial rollout",
			input: Input{
				Service:    &ServiceState{LatestCreatedRevision: "rev-1"},
				BuildError: stringPointer("admission denied"),
			},
			phase:   statuscontract.Failed,
			message: "Failed to create workload: admission denied",
		},
		{
			name: "knative prerequisite build error is enriched",
			input: Input{
				Service: &ServiceState{LatestCreatedRevision: "rev-1"},
				BuildError: stringPointer("validation.webhook.serving.knative.dev denied the request: " +
					"Persistent volume claim support is disabled"),
			},
			phase: statuscontract.Failed,
			message: "Failed to create workload: validation.webhook.serving.knative.dev denied the request: " +
				"Persistent volume claim support is disabled. Check the inference prerequisites in the Run:ai documentation",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Calculate(tt.input)
			if result.Phase != tt.phase || result.Message != tt.message {
				t.Fatalf("Calculate() = (%q, %q), want (%q, %q)",
					result.Phase, result.Message, tt.phase, tt.message)
			}
		})
	}
}

func TestCalculateMixedPendingAndImagePullIsOrderIndependent(t *testing.T) {
	pending := pod(corev1.PodPending, false, "", "")
	imagePull := pod(corev1.PodPending, false, "", "ImagePullBackOff")
	service := &ServiceState{LatestCreatedRevision: "rev-1"}

	for _, pods := range [][]corev1.Pod{{pending, imagePull}, {imagePull, pending}} {
		result := Calculate(Input{Service: service, Pods: pods})
		if result.Phase != statuscontract.Pending || result.Message != "" {
			t.Fatalf("Calculate() = (%q, %q), want Pending with empty message", result.Phase, result.Message)
		}
	}
}

func TestCalculateRecognizesAllImagePullReasons(t *testing.T) {
	service := &ServiceState{LatestCreatedRevision: "rev-1"}
	for _, reason := range []string{"ImagePullBackOff", "ErrImagePull", "ErrImageNeverPull"} {
		t.Run(reason, func(t *testing.T) {
			result := Calculate(Input{
				Service: service,
				Pods:    []corev1.Pod{pod(corev1.PodPending, false, "", reason)},
			})
			if result.Phase != statuscontract.Initializing || result.Message != "Failed to pull container image. Retrying..." {
				t.Fatalf("Calculate() = (%q, %q), want Initializing with image-pull retry message",
					result.Phase, result.Message)
			}
		})
	}
}

func TestCalculateReportsCurrentRevisionCrashLoop(t *testing.T) {
	const timeout = "Timed out waiting for the workload to become ready."
	exit0 := crashLoopPod("rev-1", &corev1.ContainerStateTerminated{ExitCode: 0, Reason: "Completed"})
	exit1 := crashLoopPod("rev-1", &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"})
	slowStart := pod(corev1.PodRunning, false, "", "")
	slowStart.Labels = map[string]string{"serving.knative.dev/revision": "rev-1"}
	slowStart.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name:  "user-container",
		State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
	}}
	unlabeled := crashLoopPod("rev-1", &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"})
	unlabeled.Labels = nil
	restartedRunning := crashLoopPod("rev-1", &corev1.ContainerStateTerminated{ExitCode: 0, Reason: "Completed"})
	restartedRunning.Status.ContainerStatuses[0].State = corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}

	tests := []struct {
		name    string
		input   Input
		phase   statuscontract.Phase
		message string
	}{
		{
			name:    "crash loop exiting with code 0 reports the container instead of a timeout",
			input:   Input{Service: failedService("rev-1", "", "revision failed"), Pods: []corev1.Pod{exit0}},
			phase:   statuscontract.Failed,
			message: `Container "user-container" keeps crashing: restarted 4 times, last exit code 0 (Completed).`,
		},
		{
			name:    "crash loop exiting with code 1 on the ready revision is degraded with crash details",
			input:   Input{Service: failedService("rev-1", "rev-1", "revision failed"), Pods: []corev1.Pod{exit1}},
			phase:   statuscontract.Degraded,
			message: `Container "user-container" keeps crashing: restarted 4 times, last exit code 1 (Error).`,
		},
		{
			name:    "crash loop without a recorded termination reports restarts only",
			input:   Input{Service: failedService("rev-1", "", "revision failed"), Pods: []corev1.Pod{crashLoopPod("rev-1", nil)}},
			phase:   statuscontract.Failed,
			message: `Container "user-container" keeps crashing: restarted 4 times.`,
		},
		{
			name: "crash loop in a failed update keeps the update prefix",
			input: Input{
				Service: failedService("rev-2", "rev-1", "revision failed"),
				Pods:    []corev1.Pod{crashLoopPod("rev-2", &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"})},
			},
			phase:   statuscontract.Ready,
			message: `Workload is ready. Update failed: Container "user-container" keeps crashing: restarted 4 times, last exit code 1 (Error).`,
		},
		{
			name:    "crashed container running again between back-offs still reports crash details",
			input:   Input{Service: failedService("rev-1", "", "revision failed"), Pods: []corev1.Pod{restartedRunning}},
			phase:   statuscontract.Failed,
			message: `Container "user-container" keeps crashing: restarted 4 times, last exit code 0 (Completed).`,
		},
		{
			name:    "slow start without restarts still reports a timeout",
			input:   Input{Service: failedService("rev-1", "", "revision failed"), Pods: []corev1.Pod{slowStart}},
			phase:   statuscontract.Failed,
			message: timeout,
		},
		{
			name: "crash loop from an older revision is ignored",
			input: Input{
				Service: failedService("rev-2", "", "revision failed"),
				Pods:    []corev1.Pod{crashLoopPod("rev-1", &corev1.ContainerStateTerminated{ExitCode: 1, Reason: "Error"})},
			},
			phase:   statuscontract.Failed,
			message: timeout,
		},
		{
			name:    "crash loop on a pod without a revision label is ignored",
			input:   Input{Service: failedService("rev-1", "", "revision failed"), Pods: []corev1.Pod{unlabeled}},
			phase:   statuscontract.Failed,
			message: timeout,
		},
		{
			name:    "image pull failure keeps priority over crash details",
			input:   Input{Service: failedService("rev-1", "", "unable to fetch image"), Pods: []corev1.Pod{exit1}},
			phase:   statuscontract.Failed,
			message: "Failed to pull container image.",
		},
		{
			name:    "name length failure keeps priority over crash details",
			input:   Input{Service: failedService("rev-1", "", "must be no more than 63 characters"), Pods: []corev1.Pod{exit1}},
			phase:   statuscontract.Failed,
			message: "The workload name is too long and causes derived resource names to exceed Kubernetes 63 character limit. Please use a shorter workload name.",
		},
		{
			name: "build error keeps priority over crash details",
			input: Input{
				Service:    failedService("rev-1", "", "revision failed"),
				Pods:       []corev1.Pod{exit1},
				BuildError: stringPointer("admission denied"),
			},
			phase:   statuscontract.Failed,
			message: "Failed to create workload: admission denied",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Calculate(tt.input)
			if result.Phase != tt.phase || result.Message != tt.message {
				t.Fatalf("Calculate() = (%q, %q), want (%q, %q)",
					result.Phase, result.Message, tt.phase, tt.message)
			}
		})
	}
}

func crashLoopPod(revision string, lastTermination *corev1.ContainerStateTerminated) corev1.Pod {
	pod := pod(corev1.PodRunning, false, "", "")
	pod.Labels = map[string]string{"serving.knative.dev/revision": revision}
	pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name:                 "user-container",
		RestartCount:         4,
		State:                corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
		LastTerminationState: corev1.ContainerState{Terminated: lastTermination},
	}}
	return pod
}

func failedService(created, ready, message string) *ServiceState {
	return &ServiceState{
		LatestCreatedRevision: created,
		LatestReadyRevision:   ready,
		Conditions: []ServiceCondition{{
			Status:  corev1.ConditionFalse,
			Message: message,
		}},
	}
}

func pod(phase corev1.PodPhase, ready bool, calculatedPhase, waitingReason string) corev1.Pod {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}},
		Status:     corev1.PodStatus{Phase: phase},
	}
	if calculatedPhase != "" {
		pod.Annotations[commonconstants.PodStatusAnnotation] = calculatedPhase
	}
	if ready {
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
	}
	if waitingReason != "" {
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: waitingReason}},
		}}
	}
	return pod
}

func stringPointer(value string) *string {
	return &value
}

func TestCalculateWithRevisionFailure(t *testing.T) {
	const diagnostic = "ExitCode0: Container failed with: container exited with no error"
	tests := []struct {
		name       string
		service    *ServiceState
		buildError *string
		want       Result
	}{
		{
			name:       "build error overrides revision failure",
			service:    failedService("rev-1", "", "revision failed"),
			buildError: stringPointer("admission denied"),
			want:       Result{Phase: statuscontract.Failed, Message: "Failed to create workload: admission denied"},
		},
		{
			name:    "image pull error overrides revision failure",
			service: failedService("rev-1", "", "unable to fetch image"),
			want:    Result{Phase: statuscontract.Failed, Message: "Failed to pull container image."},
		},
		{
			name:    "name length error overrides revision failure",
			service: failedService("rev-1", "", "name part must be no more than 63 characters"),
			want:    Result{Phase: statuscontract.Failed, Message: "The workload name is too long and causes derived resource names to exceed Kubernetes 63 character limit. Please use a shorter workload name."},
		},
		{
			name:    "failed update leaves older revision ready",
			service: failedService("rev-1", "rev-0", "revision failed"),
			want:    Result{Phase: statuscontract.Ready, Message: "Workload is ready. Update failed: " + diagnostic},
		},
		{
			name:    "failure degrades the serving revision",
			service: failedService("rev-1", "rev-1", "revision failed"),
			want:    Result{Phase: statuscontract.Degraded, Message: diagnostic},
		},
		{
			name:    "revision failure alone leaves workload pending",
			service: &ServiceState{LatestCreatedRevision: "rev-1"},
			want:    Result{Phase: statuscontract.Pending},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Calculate(Input{Service: tt.service, BuildError: tt.buildError, RevisionFailure: diagnostic})
			if got.Phase != tt.want.Phase || got.Message != tt.want.Message {
				t.Fatalf("Calculate() = (%q, %q), want (%q, %q)", got.Phase, got.Message, tt.want.Phase, tt.want.Message)
			}
		})
	}
}

func TestCalculateCrashWordingRequiresRepeatedExits(t *testing.T) {
	const diagnostic = "ExitCode0: container stopped"
	running := corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}
	restartedPod := func(restarts int32, state corev1.ContainerState, lastTermination *corev1.ContainerStateTerminated) corev1.Pod {
		p := crashLoopPod("rev-1", lastTermination)
		p.Status.ContainerStatuses[0].RestartCount = restarts
		p.Status.ContainerStatuses[0].State = state
		return p
	}
	oomKilled := &corev1.ContainerStateTerminated{ExitCode: 137, Reason: "OOMKilled"}
	backOff := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
	// Kubelet sorts statuses by name, so queue-proxy precedes user-container.
	sidecarRestartedOnce := restartedPod(8, backOff, oomKilled)
	sidecarRestartedOnce.Status.ContainerStatuses = append([]corev1.ContainerStatus{{
		Name: "queue-proxy", RestartCount: 1, State: running,
	}}, sidecarRestartedOnce.Status.ContainerStatuses...)
	currentlyTerminated := restartedPod(2, corev1.ContainerState{Terminated: oomKilled},
		&corev1.ContainerStateTerminated{ExitCode: 0, Reason: "Completed"})

	tests := []struct {
		name            string
		pods            []corev1.Pod
		revisionFailure string
		wantContains    []string
		wantMissing     []string
		wantExact       string
	}{
		{
			name:         "single OOM restart now running but unready is not called a crash loop",
			pods:         []corev1.Pod{restartedPod(1, running, oomKilled)},
			wantContains: []string{"user-container", "137", "OOMKilled"},
			wantMissing:  []string{"keeps crashing"},
		},
		{
			name:         "single restart in CrashLoopBackOff is a crash loop",
			pods:         []corev1.Pod{restartedPod(1, backOff, oomKilled)},
			wantContains: []string{"keeps crashing"},
		},
		{
			name:         "repeated exits while running but unready are a crash loop",
			pods:         []corev1.Pod{restartedPod(2, running, oomKilled)},
			wantContains: []string{"keeps crashing"},
		},
		{
			name:            "no pods falls back to the revision diagnostic",
			revisionFailure: diagnostic,
			wantExact:       diagnostic,
		},
		{
			name:            "pod crash evidence wins over the revision diagnostic",
			pods:            []corev1.Pod{restartedPod(3, running, oomKilled)},
			revisionFailure: diagnostic,
			wantContains:    []string{"keeps crashing"},
		},
		{
			name:            "single restart yields to the revision diagnostic",
			pods:            []corev1.Pod{restartedPod(1, running, oomKilled)},
			revisionFailure: diagnostic,
			wantExact:       diagnostic,
		},
		{
			name:         "crash loop in a later container wins over a single restart in an earlier one",
			pods:         []corev1.Pod{sidecarRestartedOnce},
			wantContains: []string{`"user-container" keeps crashing`},
		},
		{
			name:         "crash loop in a later pod wins over a single restart in an earlier pod",
			pods:         []corev1.Pod{restartedPod(1, running, oomKilled), restartedPod(5, backOff, nil)},
			wantContains: []string{"keeps crashing: restarted 5 times"},
		},
		{
			name:         "current termination is reported instead of the previous one",
			pods:         []corev1.Pod{currentlyTerminated},
			wantContains: []string{"last exit code 137 (OOMKilled)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Calculate(Input{
				Service:         failedService("rev-1", "", "revision failed"),
				Pods:            tt.pods,
				RevisionFailure: tt.revisionFailure,
			})
			if got.Phase != statuscontract.Failed {
				t.Fatalf("Phase = %q, want %q (message %q)", got.Phase, statuscontract.Failed, got.Message)
			}
			if tt.wantExact != "" && got.Message != tt.wantExact {
				t.Fatalf("Message = %q, want %q", got.Message, tt.wantExact)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(got.Message, want) {
					t.Errorf("Message = %q, want it to contain %q", got.Message, want)
				}
			}
			for _, missing := range tt.wantMissing {
				if strings.Contains(got.Message, missing) {
					t.Errorf("Message = %q, want it not to contain %q", got.Message, missing)
				}
			}
		})
	}
}
