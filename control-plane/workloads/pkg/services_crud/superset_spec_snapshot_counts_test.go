/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SupersetSpec snapshot update counts", func() {
	ctx := context.Background()
	var snapshot models_crud.WorkloadV2Snapshot

	BeforeEach(func() {
		snapshot = models_crud.WorkloadV2Snapshot{
			SnapshotBase: models_crud.SnapshotBase{
				ID:           uuid.New(),
				TenantId:     1,
				ClusterId:    uuid.NewString(),
				WorkloadType: "inference",
			},
			Spec: workloadsApi.NewSupersetSpec(),
		}
		DeferCleanup(func() {
			Expect(dao_crud.DbDeleteWorkloadV2Snapshot(ctx, 1, snapshot.ID.String(), nil)).To(BeNil())
		})
	})

	write := func(count int64, image string) {
		snapshot.UpdateCount = count
		snapshot.Spec.SetImage(image)
		Expect(dao_crud.DbUpsertWorkloadV2Snapshot(ctx, &snapshot)).To(BeNil())
	}
	expectStored := func(count int64, image string) {
		stored, err := dao_crud.DbGetWorkloadV2Snapshot(ctx, 1, "inference", snapshot.ID.String(), nil)
		Expect(err).To(BeNil())
		Expect(stored.UpdateCount).To(Equal(count))
		Expect(stored.Spec.GetImage()).To(Equal(image))
	}

	It("keeps the newer spec when older or duplicate responses arrive", func() {
		write(120, "first")
		write(130, "second")
		write(120, "late")
		expectStored(130, "second")
		write(130, "duplicate")
		expectStored(130, "second")
	})

	It("keeps the SupersetSpec when a Workflow snapshot is written for the same workload ID", func() {
		snapshot.WorkloadType = DistributedInference
		masterSameAsWorker := true
		snapshot.MasterSameAsWorker = &masterSameAsWorker
		write(120, "inference-image")

		workflow := models_crud.WorkflowSnapshot{
			SnapshotBase: snapshot.SnapshotBase,
			Spec:         &workloadsApi.WorkflowSpecSpec{},
		}
		workflow.WorkloadType = Workflow
		workflow.UpdateCount = 130
		workflow.Spec.SetCategory("Deploy")
		Expect(dao_crud.DbUpsertWorkflowSnapshot(ctx, &workflow)).To(BeNil())

		stored, err := dao_crud.DbGetWorkloadV2Snapshot(ctx, 1, DistributedInference, snapshot.ID.String(), nil)
		Expect(err).To(BeNil())
		Expect(stored.UpdateCount).To(Equal(int64(120)))
		Expect(stored.Spec.GetImage()).To(Equal("inference-image"))
		Expect(stored.MasterSameAsWorker).To(HaveValue(BeTrue()))
	})

	It("uses zero when the manager omits the count and resumes tracking on the next counted response", func() {
		write(0, "legacy-create")
		expectStored(0, "legacy-create")
		write(120, "counted")
		expectStored(120, "counted")
		write(0, "legacy-update")
		expectStored(0, "legacy-update")
		write(140, "counted-again")
		expectStored(140, "counted-again")
	})

	It("clears the count when an old workloads-service writes the spec and preserves it on metadata-only writes", func() {
		write(130, "counted")
		db := runaidb.DB().Actual()
		Expect(db.Exec("UPDATE workloads_v2_snapshots SET updated_by = ? WHERE id = ?", "someone", snapshot.ID).Error).To(Succeed())
		expectStored(130, "counted")

		Expect(db.Exec("UPDATE workloads_v2_snapshots SET spec = ?::jsonb WHERE id = ?", `{"image":"legacy"}`, snapshot.ID).Error).To(Succeed())
		expectStored(0, "legacy")
	})
})
