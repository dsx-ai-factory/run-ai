/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client"
	workloadsAPI "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	workloadsTest "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	contexthttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Manifest snapshot HTTP API", func() {
	It("acknowledges a retry after the connection drops following a committed save", func() {
		router := chi.NewRouter()
		router.Use(contexthttp.ContextMiddleware)
		controller := api.NewWorkloadsAPIController(NewWorkloadsService())
		router.Put("/internal/workloads/{workloadId}/manifest-snapshots/{updateCount}", controller.InternalSaveManifestSnapshot)
		var firstRequest atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if firstRequest.CompareAndSwap(false, true) {
				router.ServeHTTP(httptest.NewRecorder(), r)
				panic(http.ErrAbortHandler) // Close the connection before sending the acknowledgment.
			}
			router.ServeHTTP(w, r)
		}))
		DeferCleanup(server.Close)

		client := workloadsClient.NewWorkloadsClient(server.URL)
		ctx := workloadsTest.SetContext(workloadsTest.TestTenant, workloadsTest.TestUser, nil)
		workloadID := uuid.NewString()
		DeferCleanup(func() {
			Expect(runaidb.DB().Actual().Exec("DELETE FROM workloads_v2_snapshots WHERE id = ?", workloadID).Error).To(Succeed())
		})
		now := time.Now().UTC().Truncate(time.Microsecond)
		request := workloadsAPI.ManifestSnapshotRequest{
			ClusterId: uuid.NewString(), DepartmentId: "department", ProjectId: "project", Name: "example",
			WorkloadType: "Deployment", CreatedAt: now, UpdatedAt: now, CreatedBy: "creator", UpdatedBy: "creator",
			RawManifest: `{"sequence":9007199254740993}`, EffectiveManifest: `{"kind":"Deployment"}`,
		}
		saveErr := client.SaveManifestSnapshot(ctx, workloadID, 120, request)
		Expect(saveErr).NotTo(BeNil())
		Expect(saveErr.Code).To(Equal(int32(http.StatusServiceUnavailable)))

		var archivedNumber string
		Expect(runaidb.DB().Actual().Raw(`SELECT spec #>> '{raw_manifest,sequence}' FROM workloads_v2_snapshots
			WHERE tenant_id = ? AND id = ? AND update_count = 120 AND snapshot_kind = 'manifest'`,
			workloadsTest.TestTenant, workloadID).Row().Scan(&archivedNumber)).To(Succeed())
		Expect(archivedNumber).To(Equal("9007199254740993"))
		Expect(client.SaveManifestSnapshot(ctx, workloadID, 120, request)).To(BeNil())
	})
})
