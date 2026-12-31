/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package task_test

import (
	"strings"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow/task"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

func attemptRecord(workflow, group, taskName string, attempt int, phase openapi.Phase, externalName string) openapi.Workload {
	return openapi.Workload{
		Name:                 workflow + "." + taskName,
		Type:                 "Task",
		Phase:                phase,
		ExternalWorkloadName: &externalName,
		AdditionalFields: map[string]interface{}{
			"workflowTask": map[string]interface{}{
				"workflow": workflow,
				"group":    group,
				"task":     taskName,
				"attempt":  float64(attempt),
			},
		},
	}
}

func TestSelectLatestRunning(t *testing.T) {
	records := []openapi.Workload{
		attemptRecord("train-v1", "training", "train", 1, openapi.PHASE_FAILED, "ew-train-1"),
		attemptRecord("train-v1", "training", "train", 2, openapi.PHASE_RUNNING, "ew-train-2"),
		attemptRecord("train-v1", "training", "train", 3, openapi.PHASE_PENDING, "ew-train-3"),
		attemptRecord("train-v1", "prepare", "prepare", 1, openapi.PHASE_COMPLETED, "ew-prepare-1"),
		// Another workflow whose name shares the queried prefix.
		attemptRecord("train-v1-copy", "training", "train", 9, openapi.PHASE_RUNNING, "ew-copy-9"),
		// A record that is not a workflow task attempt.
		{Name: "train-v1.other", Type: "Task", Phase: openapi.PHASE_RUNNING},
	}

	selected, err := task.SelectLatestRunning(task.Attempts(records), "train-v1", "train", "")
	if err != nil {
		t.Fatalf("SelectLatestRunning: %v", err)
	}
	if selected.Attempt != 2 || selected.ExternalWorkloadName() != "ew-train-2" {
		t.Fatalf("selected attempt %d (%q), want attempt 2 (ew-train-2)", selected.Attempt, selected.ExternalWorkloadName())
	}
}

func TestSelectLatestRunningPrefersLaterTaskAttemptAndCreation(t *testing.T) {
	older := attemptRecord("train-v1", "training", "train", 2, openapi.PHASE_RUNNING, "ew-older")
	older.CreatedAt = time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	newer := attemptRecord("train-v1", "training", "train", 2, openapi.PHASE_RUNNING, "ew-newer")
	newer.CreatedAt = older.CreatedAt.Add(time.Minute)

	selected, err := task.SelectLatestRunning(task.Attempts([]openapi.Workload{newer, older}), "train-v1", "train", "")
	if err != nil {
		t.Fatalf("SelectLatestRunning: %v", err)
	}
	if selected.ExternalWorkloadName() != "ew-newer" {
		t.Fatalf("selected %q, want ew-newer", selected.ExternalWorkloadName())
	}
}

func withTaskAttempt(record openapi.Workload, taskAttempt int) openapi.Workload {
	record.AdditionalFields["workflowTask"].(map[string]interface{})["taskAttempt"] = float64(taskAttempt)
	return record
}

// The attempt counters outrank creation time: a higher Attempt wins over a
// newer record, and at the same Attempt a higher TaskAttempt wins over a
// newer record. Both cases list the winner last, so selection cannot be an
// artifact of record order.
func TestSelectLatestRunningPrefersAttemptCountersOverCreation(t *testing.T) {
	created := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	newerLowerAttempt := attemptRecord("train-v1", "training", "train", 2, openapi.PHASE_RUNNING, "ew-attempt-2")
	newerLowerAttempt.CreatedAt = created.Add(time.Minute)
	olderHigherAttempt := attemptRecord("train-v1", "training", "train", 3, openapi.PHASE_RUNNING, "ew-attempt-3")
	olderHigherAttempt.CreatedAt = created

	selected, err := task.SelectLatestRunning(
		task.Attempts([]openapi.Workload{newerLowerAttempt, olderHigherAttempt}), "train-v1", "train", "")
	if err != nil {
		t.Fatalf("SelectLatestRunning: %v", err)
	}
	if selected.ExternalWorkloadName() != "ew-attempt-3" {
		t.Fatalf("selected %q, want ew-attempt-3", selected.ExternalWorkloadName())
	}

	newerLowerTaskAttempt := withTaskAttempt(
		attemptRecord("train-v1", "training", "train", 2, openapi.PHASE_RUNNING, "ew-task-attempt-1"), 1)
	newerLowerTaskAttempt.CreatedAt = created.Add(time.Minute)
	olderHigherTaskAttempt := withTaskAttempt(
		attemptRecord("train-v1", "training", "train", 2, openapi.PHASE_RUNNING, "ew-task-attempt-2"), 2)
	olderHigherTaskAttempt.CreatedAt = created

	selected, err = task.SelectLatestRunning(
		task.Attempts([]openapi.Workload{newerLowerTaskAttempt, olderHigherTaskAttempt}), "train-v1", "train", "")
	if err != nil {
		t.Fatalf("SelectLatestRunning: %v", err)
	}
	if selected.ExternalWorkloadName() != "ew-task-attempt-2" {
		t.Fatalf("selected %q, want ew-task-attempt-2", selected.ExternalWorkloadName())
	}
}

func TestSelectLatestRunningNoRunningAttempt(t *testing.T) {
	records := []openapi.Workload{
		attemptRecord("train-v1", "prepare", "prepare", 1, openapi.PHASE_COMPLETED, "ew-prepare-1"),
	}

	_, err := task.SelectLatestRunning(task.Attempts(records), "train-v1", "prepare", "")
	want := `task "prepare" in workflow "train-v1" has no running attempt.`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

func TestSelectLatestRunningAmbiguousGroup(t *testing.T) {
	records := []openapi.Workload{
		attemptRecord("train-v1", "training", "train", 1, openapi.PHASE_RUNNING, "ew-training-1"),
		attemptRecord("train-v1", "evaluate", "train", 1, openapi.PHASE_RUNNING, "ew-evaluate-1"),
	}

	_, err := task.SelectLatestRunning(task.Attempts(records), "train-v1", "train", "")
	if err == nil {
		t.Fatal("expected an error naming --group, got nil")
	}
	if got := err.Error(); !strings.Contains(got, "--group GROUP_NAME") {
		t.Fatalf("error = %q, want it to name --group GROUP_NAME", got)
	}

	selected, err := task.SelectLatestRunning(task.Attempts(records), "train-v1", "train", "evaluate")
	if err != nil {
		t.Fatalf("SelectLatestRunning with group: %v", err)
	}
	if selected.ExternalWorkloadName() != "ew-evaluate-1" {
		t.Fatalf("selected %q, want ew-evaluate-1", selected.ExternalWorkloadName())
	}
}
