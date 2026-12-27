/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"time"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/common"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("V2 snapshot cleanup", func() {
	AfterEach(func() {
		_, err := runaidb.DB().Where("1 = 1").Delete(&models_crud.WorkloadV2Snapshot{})
		Expect(err).NotTo(HaveOccurred())
	})

	It("deletes snapshots of the hard-deleted tenant across clusters and projects", func() {
		clusterId, otherClusterId := uuid.NewString(), uuid.NewString()
		snapshots := []models_crud.WorkloadV2Snapshot{
			{TenantId: 1, ClusterId: clusterId, ProjectId: "101"},
			{TenantId: 1, ClusterId: clusterId, ProjectId: "102"},
			{TenantId: 1, ClusterId: otherClusterId, ProjectId: "101"},
			{TenantId: 2, ClusterId: clusterId, ProjectId: "101"},
		}
		for i := range snapshots {
			snapshot := &snapshots[i]
			snapshot.ID = uuid.New()
			snapshot.CreatedAt, snapshot.UpdatedAt = time.Now(), time.Now()
			snapshot.WorkloadType = "workspace"
			snapshot.Name = snapshot.ID.String()
			snapshot.Spec = &workloadsApi.SupersetSpec{}
			_, err := runaidb.DB().Create(snapshot)
			Expect(err).NotTo(HaveOccurred())
		}

		err := common.HandleTenantDeleteRequest(context.Background(), &events.TenantDelete{TenantId: "1"})
		Expect(err).NotTo(HaveOccurred())

		var actual []models_crud.WorkloadV2Snapshot
		Expect(runaidb.DB().Find(&actual)).To(Succeed())
		actualIds := make([]uuid.UUID, 0, len(actual))
		for _, snapshot := range actual {
			actualIds = append(actualIds, snapshot.ID)
		}
		Expect(actualIds).To(Equal([]uuid.UUID{snapshots[3].ID}))
	})
})
