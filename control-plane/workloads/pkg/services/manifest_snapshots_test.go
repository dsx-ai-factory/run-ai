/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	testing "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Internal manifest snapshots", func() {
	var id string
	var ctx context.Context
	var request api.ManifestSnapshotRequest
	service := &WorkloadsService{}

	BeforeEach(func() {
		id = uuid.NewString()
		ctx = testing.SetContext(testing.TestTenant, testing.TestUser, nil)
		request = api.ManifestSnapshotRequest{
			ClusterId: uuid.NewString(), ProjectId: "p1", DepartmentId: "d1", Name: "training", WorkloadType: "Job",
			CreatedAt: time.Now().UTC().Truncate(time.Microsecond), UpdatedAt: time.Now().UTC().Truncate(time.Microsecond),
			CreatedBy: "creator", UpdatedBy: "editor", RawManifest: `{"suspend":false,"value":9007199254740993}`,
			EffectiveManifest: `{"spec":{"suspend":false}}`, Configuration: `{"networking":[]}`,
		}
		DeferCleanup(func() {
			_, err := runaidb.DB().Exec("DELETE FROM workloads_v2_snapshots WHERE id = ?", id)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	save := func(ctx context.Context, count int64, req api.ManifestSnapshotRequest) int {
		GinkgoHelper()
		response, err := service.InternalSaveManifestSnapshot(ctx, id, count, req)
		Expect(err).NotTo(HaveOccurred())
		return response.Code
	}

	It("acknowledges identical retries and retains the exact JSON values", func() {
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))
		request.RawManifest = `{ "value": 9007199254740993, "suspend": false }`
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))

		var matches int
		Expect(runaidb.DB().Raw(`SELECT count(*) FROM workloads_v2_snapshots
			WHERE tenant_id = 1 AND id = ? AND update_count = 120 AND snapshot_kind = 'manifest'
			AND spec = '{"raw_manifest":{"value":9007199254740993,"suspend":false},"effective_manifest":{"spec":{"suspend":false}},"configuration":{"networking":[]}}'::jsonb`, id).
			Row().Scan(&matches)).To(Succeed())
		Expect(matches).To(Equal(1))
	})

	It("rejects a conflicting payload or tenant without changing the original snapshot", func() {
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))
		changed := request
		changed.EffectiveManifest = `{"spec":{"suspend":true}}`
		Expect(save(ctx, 120, changed)).To(Equal(http.StatusConflict))
		otherTenant := testing.SetContext(testing.TestTenant2, testing.TestUser, nil)
		Expect(save(otherTenant, 120, request)).To(Equal(http.StatusConflict))
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))
		Expect(save(ctx, 130, changed)).To(Equal(http.StatusNoContent))
	})

	It("reads only the requested tenant, workload and count", func() {
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))
		newer := request
		newer.RawManifest = `{"replicas":3}`
		Expect(save(ctx, 130, newer)).To(Equal(http.StatusNoContent))

		result, err := service.InternalGetManifestSnapshot(ctx, id, 120)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Code).To(Equal(http.StatusOK))
		snapshot := result.Body.(*api.ManifestSnapshotResponse)
		Expect(snapshot.RawManifest).To(ContainSubstring("9007199254740993"))
		Expect(snapshot.RawManifest).To(MatchJSON(request.RawManifest))
		Expect(snapshot.EffectiveManifest).To(MatchJSON(request.EffectiveManifest))
		Expect(snapshot.Configuration).To(MatchJSON(request.Configuration))

		otherTenant := testing.SetContext(testing.TestTenant2, testing.TestUser, nil)
		for _, lookup := range []struct {
			ctx   context.Context
			id    string
			count int64
		}{{otherTenant, id, 120}, {ctx, uuid.NewString(), 120}, {ctx, id, 121}} {
			result, err := service.InternalGetManifestSnapshot(lookup.ctx, lookup.id, lookup.count)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Code).To(Equal(http.StatusNotFound))
		}
	})

	It("distinguishes an absent configuration from an empty object", func() {
		request.Configuration = ""
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))
		request.Configuration = "{}"
		Expect(save(ctx, 120, request)).To(Equal(http.StatusConflict))
		Expect(save(ctx, 130, request)).To(Equal(http.StatusNoContent))
		for count, want := range map[int64]string{120: "", 130: "{}"} {
			result, err := service.InternalGetManifestSnapshot(ctx, id, count)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.Code).To(Equal(http.StatusOK))
			Expect(result.Body.(*api.ManifestSnapshotResponse).Configuration).To(Equal(want))
		}
	})

	It("compares empty metadata when confirming a retry", func() {
		Expect(save(ctx, 120, request)).To(Equal(http.StatusNoContent))
		request.DepartmentId = ""
		Expect(save(ctx, 120, request)).To(Equal(http.StatusConflict))
		Expect(save(ctx, 130, request)).To(Equal(http.StatusNoContent))
		Expect(save(ctx, 130, request)).To(Equal(http.StatusNoContent))
	})

	It("leaves a native snapshot at the same ID and count intact", func() {
		_, err := runaidb.DB().Exec(`INSERT INTO workloads_v2_snapshots
			(id, update_count, snapshot_kind, tenant_id, cluster_id, project_id, workload_type, name, created_by, created_at, updated_by, updated_at, spec)
			VALUES (?, 120, 'workflow_spec', 1, ?, 'p1', 'Workflow', 'pipeline', 'creator', now(), 'editor', now(), '{"groups":[]}')`, id, request.ClusterId)
		Expect(err).NotTo(HaveOccurred())
		Expect(save(ctx, 120, request)).To(Equal(http.StatusConflict))
		response, err := service.InternalGetManifestSnapshot(ctx, id, 120)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNotFound))
		var native bool
		Expect(runaidb.DB().Raw(`SELECT snapshot_kind = 'workflow_spec' AND spec = '{"groups":[]}'::jsonb
			FROM workloads_v2_snapshots WHERE id = ? AND update_count = 120`, id).Row().Scan(&native)).To(Succeed())
		Expect(native).To(BeTrue())
	})

	It("rejects invalid counts and non-object JSON before a snapshot is saved", func() {
		Expect(save(ctx, 0, request)).To(Equal(http.StatusBadRequest))
		request.Configuration = "[]"
		Expect(save(ctx, 120, request)).To(Equal(http.StatusBadRequest))
		request.Configuration = ""
		request.RawManifest = "null"
		Expect(save(ctx, 120, request)).To(Equal(http.StatusBadRequest))
		var rows int
		Expect(runaidb.DB().Raw("SELECT count(*) FROM workloads_v2_snapshots WHERE id = ?", id).Row().Scan(&rows)).To(Succeed())
		Expect(rows).To(BeZero())
	})
})
