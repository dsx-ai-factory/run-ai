/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorizationinternal "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/clientinternal"
	authorizationapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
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
	"github.com/stretchr/testify/require"
)

func TestManifestSnapshotClientPreservesUpstreamStatus(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusOK} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "private response body", status)
			}))
			t.Cleanup(server.Close)

			client := workloadsClient.NewWorkloadsClient(server.URL)
			err := client.SaveManifestSnapshot(t.Context(), uuid.NewString(), 1, workloadsAPI.ManifestSnapshotRequest{})
			require.NotNil(t, err)
			require.EqualValues(t, status, err.Code)
			require.Contains(t, err.Message, "saving the manifest snapshot returned HTTP "+strconv.Itoa(status))
			require.NotContains(t, err.Message, "private response body")
		})
	}
}

var _ = Describe("Manifest snapshot HTTP API", func() {
	It("saves snapshot 120 before the workload is registered", func() {
		// The authorization service cannot resolve an unregistered workload.
		evaluator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		DeferCleanup(evaluator.Close)
		previousAuthorization := authorizationclient.NewAuthorizationClient()
		authConfig := authorizationapi.NewConfiguration()
		authConfig.Servers = authorizationapi.ServerConfigurations{{URL: evaluator.URL}}
		authorizationclient.SetMockAuthorizationClient(&authorizationinternal.AuthorizationClient{
			PermissionsAPI: authorizationapi.NewAPIClient(authConfig).PermissionsAPI,
		})
		DeferCleanup(authorizationclient.SetMockAuthorizationClient, previousAuthorization)

		routes := api.NewWorkloadsAPIController(NewWorkloadsService()).Routes()
		router := chi.NewRouter()
		router.Use(contexthttp.ContextMiddleware)
		for _, name := range []string{"InternalSaveManifestSnapshot", "InternalGetManifestSnapshot"} {
			route := routes[name]
			router.Method(route.Method, route.Pattern, route.HandlerFunc)
		}
		server := httptest.NewServer(router)
		DeferCleanup(server.Close)

		workloadID := uuid.NewString()
		DeferCleanup(func() {
			Expect(runaidb.DB().Actual().Exec("DELETE FROM workloads_v2_snapshots WHERE id = ?", workloadID).Error).To(Succeed())
		})
		var registered bool
		Expect(runaidb.DB().Actual().Raw("SELECT EXISTS (SELECT 1 FROM workloads WHERE id = ?)", workloadID).Row().Scan(&registered)).To(Succeed())
		Expect(registered).To(BeFalse())

		now := time.Now().UTC()
		request := workloadsAPI.ManifestSnapshotRequest{
			ClusterId: uuid.NewString(), ProjectId: "project", DepartmentId: "department", Name: "example",
			WorkloadType: "Deployment", CreatedAt: now, UpdatedAt: now, CreatedBy: workloadsTest.TestUser, UpdatedBy: workloadsTest.TestUser,
			RawManifest: `{"kind":"Deployment","spec":{"replicas":1}}`, EffectiveManifest: `{"kind":"Deployment","spec":{"replicas":1}}`,
		}
		client := workloadsClient.NewWorkloadsClient(server.URL)
		ctx := workloadsTest.SetContext(workloadsTest.TestTenant, workloadsTest.TestUser, nil)
		Expect(client.SaveManifestSnapshot(ctx, workloadID, 120, request)).To(BeNil())
		snapshot, readErr := client.GetManifestSnapshot(ctx, workloadID, 120)
		Expect(readErr).To(BeNil())
		Expect(snapshot.RawManifest).To(MatchJSON(request.RawManifest))
		Expect(snapshot.EffectiveManifest).To(MatchJSON(request.EffectiveManifest))
		Expect(snapshot.Configuration).To(BeNil())

		var rawManifest string
		Expect(runaidb.DB().Actual().Raw(`SELECT spec ->> 'raw_manifest' FROM workloads_v2_snapshots
			WHERE tenant_id = ? AND id = ? AND update_count = 120 AND snapshot_kind = 'manifest'`,
			workloadsTest.TestTenant, workloadID).Row().Scan(&rawManifest)).To(Succeed())
		Expect(rawManifest).To(MatchJSON(request.RawManifest))
	})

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
		Expect(saveErr.Message).To(ContainSubstring("no HTTP response"))

		var archivedNumber string
		Expect(runaidb.DB().Actual().Raw(`SELECT spec #>> '{raw_manifest,sequence}' FROM workloads_v2_snapshots
			WHERE tenant_id = ? AND id = ? AND update_count = 120 AND snapshot_kind = 'manifest'`,
			workloadsTest.TestTenant, workloadID).Row().Scan(&archivedNumber)).To(Succeed())
		Expect(archivedNumber).To(Equal("9007199254740993"))
		Expect(client.SaveManifestSnapshot(ctx, workloadID, 120, request)).To(BeNil())
	})
})
