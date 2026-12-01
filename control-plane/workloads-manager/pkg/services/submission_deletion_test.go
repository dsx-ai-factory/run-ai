/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/workloads"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/dbmodels"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	pubsubmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/pevent"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = Describe("Workload submission deletion events", func() {
	var ctx context.Context
	var broker *pubsubmocks.PubSuber
	var clusterID string
	BeforeEach(func() {
		ctx = setContext("42", "user", nil)
		clusterID = uuid.NewString()
		broker = pubsubmocks.NewPubSuber(GinkgoT())
		previous := runaipubsub.GetPubSuber()
		DeferCleanup(func() { runaipubsub.SetMock(previous) })
		runaipubsub.SetMock(broker)
		DeferCleanup(cleanTables)
	})

	submit := func(tenant int32, project, path string, translated bool) *models.WorkloadsQueueRecord {
		GinkgoHelper()
		w := &models.WorkloadsQueueRecord{
			ID: uuid.NewString(), Name: uuid.NewString(), TenantId: tenant, ClusterId: clusterID, ProjectId: project,
			RawManifest: dbmodels.JsonBMap{}, EffectiveManifest: dbmodels.JsonBMap{},
			InputRequestPath: path, TranslatedFromV1: translated, DesiredPhase: string(api.DESIREDPHASE_RUNNING),
		}
		Expect(dao.DbUpsertWorkload(ctx, w)).To(BeNil())
		return w
	}

	expectDeletionEvent := func(ids []string, publishErr error) {
		GinkgoHelper()
		broker.On("Publish", "WorkloadSubmissionsDeleted", mock.Anything).Run(func(args mock.Arguments) {
			var event pevent.Event[events.WorkloadSubmissionsDeleted]
			Expect(json.Unmarshal(args.Get(1).([]byte), &event)).To(Succeed())
			Expect(event.GetPayload().TenantId).To(Equal("42"))
			Expect(runaictx.ParseTenantId(event.ExtractCtx())).To(Equal("42"))
			Expect(event.GetPayload().WorkloadIds).To(ConsistOf(ids))
			var remaining int64
			Expect(runaidb.DB().Table(models.WorkloadsQueueTableName).Where("id IN ?", ids).Count(&remaining)).To(Succeed())
			Expect(remaining).To(BeZero())
		}).Return(publishErr).Once()
	}

	It("publishes committed public YAML removals for a project and finishes cleanup even if publishing fails", func() {
		project := "removed-project"
		first := submit(42, project, PublicWorkloadsAPIPath, false)
		second := submit(42, project, PublicWorkloadsAPIPath+"/", false)
		submit(42, project, PublicWorkloadsAPIPath, true)
		submit(42, project, InternalWorkloadsAPIPath, false)
		otherTenant := submit(43, project, PublicWorkloadsAPIPath, false)
		otherProject := submit(42, "keep-project", PublicWorkloadsAPIPath, false)

		event := &events.ProjectDeleted{ProjectId: project, LeaveOrphans: true}
		Expect(HandleProjectDeletedEvent(ctx, event)).To(Succeed())
		event.LeaveOrphans = false
		expectDeletionEvent([]string{first.ID, second.ID}, errors.New("broker unavailable"))
		Expect(HandleProjectDeletedEvent(ctx, event)).To(Succeed())
		Expect(HandleProjectDeletedEvent(ctx, event)).To(Succeed())
		var remaining []string
		Expect(runaidb.DB().Table(models.WorkloadsQueueTableName).Where("cluster_id = ?", clusterID).Pluck("id", &remaining)).To(Succeed())
		Expect(remaining).To(ConsistOf(otherTenant.ID, otherProject.ID))
	})

	It("publishes once when the agent reports the matching deletion", func() {
		w := submit(42, "p1", PublicWorkloadsAPIPath, false)
		w.DesiredPhase = string(api.DESIREDPHASE_DELETED)
		Expect(dao.DbMarkWorkloadDeleted(ctx, w)).To(BeNil())
		status := models.SyncStatusRecord{WorkloadId: w.ID, TenantId: 42, ClusterId: clusterID, Deleting: true, SentToAgent: w.UpdateCount}
		_, err := runaidb.DB().Create(&status)
		Expect(err).NotTo(HaveOccurred())
		workloads.SetMock(workloads.NewSimpleMock())

		wm := &WorkloadsV2Impl{}
		report := api.ClusterSyncReport{Updates: []api.ClusterSyncReportUpdate{{Id: w.ID, UpdateCount: w.UpdateCount - 1}}}
		_, pollErr := wm.GetWorkloadV2Updates(ctx, clusterID, w.UpdateCount, 1, report)
		Expect(pollErr).To(BeNil())
		expectDeletionEvent([]string{w.ID}, nil)
		report.Updates[0].UpdateCount = w.UpdateCount
		_, pollErr = wm.GetWorkloadV2Updates(ctx, clusterID, w.UpdateCount, 1, report)
		Expect(pollErr).To(BeNil())
		_, pollErr = wm.GetWorkloadV2Updates(ctx, clusterID, w.UpdateCount, 1, report)
		Expect(pollErr).To(BeNil())
	})
})
