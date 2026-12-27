/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package models

import (
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = DescribeTable("latest public YAML update status", func(record SyncStatusRecord, expected api.WorkloadUpdateStatus) {
	Expect(record.ToUpdateStatus(0)).To(Equal(expected))
	Expect(record.ToUpdateStatus(3 * time.Minute)).To(Equal(expected))
},
	Entry("an older failure does not fail the latest request",
		SyncStatusRecord{LatestRequestedUpdateCount: 130, ProcessedByAgent: 120, SyncMessage: convutils.Ref("old delivery error"),
			ControllerUpdateCount: 120, ControllerUpdateState: api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED},
		api.WorkloadUpdateStatus{UpdateCount: 130, State: api.WORKLOADUPDATESTATE_PENDING}),
	Entry("an agent delivery failure for the current request exposes its message",
		SyncStatusRecord{LatestRequestedUpdateCount: 130, ProcessedByAgent: 130, SyncMessage: convutils.Ref("runner write failed")},
		api.WorkloadUpdateStatus{UpdateCount: 130, State: api.WORKLOADUPDATESTATE_FAILED, Message: convutils.Ref("runner write failed")}),
	Entry("verified delivery is visible even without an attributable reconcile",
		SyncStatusRecord{LatestRequestedUpdateCount: 130, ControllerUpdateCount: 130, ControllerUpdateState: api.WORKLOADUPDATEREPORTSTATE_DELIVERED},
		api.WorkloadUpdateStatus{UpdateCount: 130, State: api.WORKLOADUPDATESTATE_DELIVERED}),
	Entry("a successful reconcile supersedes the agent's earlier error for the same request",
		SyncStatusRecord{LatestRequestedUpdateCount: 130, ProcessedByAgent: 130, SyncMessage: convutils.Ref("earlier delivery error"),
			ControllerUpdateCount: 130, ControllerUpdateState: api.WORKLOADUPDATEREPORTSTATE_ACCEPTED},
		api.WorkloadUpdateStatus{UpdateCount: 130, State: api.WORKLOADUPDATESTATE_ACCEPTED}),
)

var _ = It("waits three minutes for a reconcile result after saving the request, even with an agent acknowledgment", func() {
	record := SyncStatusRecord{LatestRequestedUpdateCount: 130, ProcessedByAgent: 130,
		ControllerUpdateCount: 130, ControllerUpdateState: api.WORKLOADUPDATEREPORTSTATE_PENDING}

	Expect(record.ToUpdateStatus(3*time.Minute - time.Nanosecond).State).To(Equal(api.WORKLOADUPDATESTATE_PENDING))
	Expect(record.ToUpdateStatus(3 * time.Minute).State).To(Equal(api.WORKLOADUPDATESTATE_DELIVERED))

	record.ControllerUpdateState = api.WORKLOADUPDATEREPORTSTATE_ATTEMPT_FAILED
	Expect(record.ToUpdateStatus(4 * time.Minute).State).To(Equal(api.WORKLOADUPDATESTATE_FAILED))
	record.ControllerUpdateState = api.WORKLOADUPDATEREPORTSTATE_ACCEPTED
	Expect(record.ToUpdateStatus(4 * time.Minute).State).To(Equal(api.WORKLOADUPDATESTATE_ACCEPTED))
})
