/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe

import (
	"bytes"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/onsi/gomega"
)

func TestDescribeOmitsUnavailableMetadata(t *testing.T) {
	details := newDetails(&openapi.Workflow{Name: "train-v1", WorkloadId: "workflow-id"}, "my-project", nil, time.Time{})

	for _, format := range []string{cli.TableOutput, cli.JsonOutput, cli.YamlOutput} {
		t.Run(format, func(t *testing.T) {
			g := gomega.NewWithT(t)
			output, err := NewOutput(format, nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			var rendered bytes.Buffer
			g.Expect(output.Render(&rendered, details)).To(gomega.Succeed())
			g.Expect(rendered.String()).NotTo(gomega.MatchRegexp(`(?i)created ?at|submitted ?by|priority ?class`))
		})
	}
}

func TestCollapsedGroupUsesMostSpecificMessage(t *testing.T) {
	for _, tc := range []struct {
		name, groupMessage, attemptMessage, taskMessage, want string
	}{
		{
			name:           "prefer the task message",
			groupMessage:   "child failed",
			attemptMessage: "pod failed",
			taskMessage:    "Error (exit code 5)",
			want:           "Error (exit code 5)",
		},
		{
			name:           "fall back to the attempt message",
			groupMessage:   "child failed",
			attemptMessage: "pod scheduling timed out",
			want:           "pod scheduling timed out",
		},
		{
			name:         "fall back to the group message",
			groupMessage: "retry limit exceeded",
			want:         "retry limit exceeded",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			task := taskProgress{
				Name:           "setup",
				progressFields: progressFields{Message: tc.taskMessage},
			}
			attempt := attemptProgress{
				progressFields: progressFields{Message: tc.attemptMessage},
				Tasks:          []taskProgress{task},
			}
			group := groupProgress{
				Name:           "prepare",
				progressFields: progressFields{Message: tc.groupMessage},
				Attempts:       []attemptProgress{attempt},
			}

			rows := progressRows(&Details{Groups: []groupProgress{group}})
			g.Expect(rows).To(gomega.HaveLen(1))
			g.Expect(rows[0].Message).To(gomega.Equal(tc.want))
		})
	}
}
