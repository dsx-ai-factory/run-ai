/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_utils

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
)

func TestCanCancelWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		kind   string
		group  *string
		source *api.SourceApi
		native bool
		want   bool
	}{
		{"existing managed workflow", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, true},
		{"YAML workflow", "Workflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), false, false},
		{"unmanaged workflow", "Workflow", convutils.Ref("argoproj.io"), nil, true, false},
		{"unrelated group", "Workflow", convutils.Ref("example.com"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
		{"unknown group", "Workflow", nil, convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
		{"scheduled workflow", "ScheduledWorkflow", convutils.Ref("argoproj.io"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
		{"job", "Job", convutils.Ref("batch"), convutils.Ref(api.SOURCEAPI_WORKLOADS_V2), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workload := &models.WorkloadView{Type: tc.kind, K8sObjectGroup: tc.group, SourceApi: tc.source}
			if got := CanCancelWorkflow(workload, tc.native); got != tc.want {
				t.Errorf("CanCancelWorkflow = %v, want %v", got, tc.want)
			}
		})
	}
}
