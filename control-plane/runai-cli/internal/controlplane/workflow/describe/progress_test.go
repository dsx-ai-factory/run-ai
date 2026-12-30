/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe

import (
	"testing"
	"time"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/onsi/gomega"
)

func TestNewDetailsOrdersUniqueAttemptsAndUsesSpecDependencies(t *testing.T) {
	g := gomega.NewWithT(t)
	const trainingName, evaluationName = "train", "evaluate"
	var training openapi.WorkflowGroupsInner
	training.SetName(trainingName)
	evaluation := openapi.WorkflowGroupsInner{DependsOn: []*string{openapi.PtrString(trainingName)}}
	evaluation.SetName(evaluationName)
	workflow := &openapi.Workflow{Spec: &openapi.WorkflowSpecSpec{Groups: []openapi.WorkflowGroupsInner{training, evaluation}}}

	tenth := openapi.WorkflowProgressEntry{
		Path: "train(10)", Name: trainingName, Type: openapi.WORKFLOWPROGRESSENTRYTYPE_ATTEMPT,
		Status: openapi.WORKFLOWPROGRESSENTRYSTATUS_RUNNING,
	}
	tenth.SetParentPath(trainingName)
	tenth.SetAttempt(10)
	second := tenth
	second.Path = "train(2)"
	second.Status = openapi.WORKFLOWPROGRESSENTRYSTATUS_FAILED
	second.SetAttempt(2)
	entries := []openapi.WorkflowProgressEntry{
		{Path: evaluationName, Name: evaluationName, Type: openapi.WORKFLOWPROGRESSENTRYTYPE_GROUP, Status: openapi.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED},
		{Path: trainingName, Name: trainingName, Type: openapi.WORKFLOWPROGRESSENTRYTYPE_GROUP, Status: openapi.WORKFLOWPROGRESSENTRYSTATUS_RUNNING},
		tenth,
		second,
		second,
	}

	details := newDetails(workflow, "my-project", entries, time.Time{})
	g.Expect(details.Groups).To(gomega.HaveLen(2))
	attempts := details.Groups[0].Attempts
	g.Expect(attempts).To(gomega.HaveLen(2))
	g.Expect([]int32{attempts[0].Attempt, attempts[1].Attempt}).To(gomega.Equal([]int32{2, 10}))
	g.Expect(details.Groups[1].DependsOn).To(gomega.Equal([]string{trainingName}))
}

func TestNewProgressFieldsDuration(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 3, 0, 0, time.UTC)
	startedAt, finishedAt, future := now.Add(-2*time.Minute), now.Add(-time.Minute), now.Add(time.Minute)
	zero := time.Time{}
	const running = openapi.WORKFLOWPROGRESSENTRYSTATUS_RUNNING
	const failed = openapi.WORKFLOWPROGRESSENTRYSTATUS_FAILED

	for _, tc := range []struct {
		name                  string
		status                openapi.WorkflowProgressEntryStatus
		startedAt, finishedAt *time.Time
		want                  *int64
	}{
		{name: "running uses the current time", status: running, startedAt: &startedAt, want: openapi.PtrInt64(120)},
		{name: "running with zero finish time", status: running, startedAt: &startedAt, finishedAt: &zero, want: openapi.PtrInt64(120)},
		{name: "finished uses the finish time", status: failed, startedAt: &startedAt, finishedAt: &finishedAt, want: openapi.PtrInt64(60)},
		{name: "missing start time", status: running},
		{name: "start time in the future", status: running, startedAt: &future},
		{name: "terminal status without a finish time", status: failed, startedAt: &startedAt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := openapi.WorkflowProgressEntry{
				Status:     tc.status,
				StartedAt:  *openapi.NewNullableTime(tc.startedAt),
				FinishedAt: *openapi.NewNullableTime(tc.finishedAt),
			}
			gomega.NewWithT(t).Expect(newProgressFields(&entry, now).DurationSeconds).To(gomega.Equal(tc.want))
		})
	}
}
