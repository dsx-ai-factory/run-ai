/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"encoding/json"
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
	It("requires update permission for the workload on every snapshot save", func() {
		workloadID := uuid.NewString()
		const editor = "project-editor"
		projectGrants := map[string]string{editor: "project", "other-project-editor": "other-project"}
		var permissionChecks atomic.Int32
		var client workloadsClient.IWorkloadsClient
		evaluator := httptest.NewServer(contexthttp.ContextMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			Expect(r.URL.Path).To(Equal("/api/v1/authorization/evaluate"))
			Expect(r.Header.Get("X-Runai-Tenant-Id")).To(Equal(workloadsTest.TestTenant))
			var permission authorizationapi.BackendEvaluationRequest
			Expect(json.NewDecoder(r.Body).Decode(&permission)).To(Succeed())
			Expect(string(permission.GetResourceType())).To(Equal("workloads"))
			Expect(string(permission.GetRequestAction())).To(Equal("update"))
			Expect(permission.GetResourceId()).To(Equal(workloadID))
			permissionChecks.Add(1)
			subject := r.Header.Get("X-Runai-Subject-Id")
			Expect(subject).To(BeElementOf(editor, "other-project-editor", "project-reader"))
			ancestors, err := client.GetAncestors(r.Context(), permission.GetResourceId())
			if err != nil || ancestors.GetProjectId() != projectGrants[subject] {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})))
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
		for _, name := range []string{"InternalSaveManifestSnapshot", "GetWorkloadAncestors", "InternalCreateWorkload"} {
			route := routes[name]
			router.Method(route.Method, route.Pattern, route.HandlerFunc)
		}
		server := httptest.NewServer(router)
		DeferCleanup(server.Close)
		client = workloadsClient.NewWorkloadsClient(server.URL)
		DeferCleanup(func() {
			Expect(runaidb.DB().Actual().Exec("DELETE FROM workloads_v2_snapshots WHERE id = ?", workloadID).Error).To(Succeed())
			Expect(runaidb.DB().Actual().Exec("DELETE FROM workloads WHERE id = ?", workloadID).Error).To(Succeed())
		})
		now := time.Now().UTC()
		request := workloadsAPI.ManifestSnapshotRequest{
			ClusterId: uuid.NewString(), ProjectId: "project", DepartmentId: "department", Name: "example",
			WorkloadType: "Deployment", CreatedAt: now, UpdatedAt: now, CreatedBy: editor, UpdatedBy: editor,
			RawManifest: `{"kind":"Deployment"}`, EffectiveManifest: `{"kind":"Deployment"}`,
		}
		ctx := workloadsTest.SetContext(workloadsTest.TestTenant, editor, nil)
		beforeRegistration := client.SaveManifestSnapshot(ctx, workloadID, 120, request)
		Expect(beforeRegistration).NotTo(BeNil())
		Expect(beforeRegistration.Code).To(Equal(int32(http.StatusForbidden)))
		_, createErr := client.CreateWorkload(ctx, workloadsAPI.WorkloadCreationFields{
			Id: workloadID, Type: request.WorkloadType, Name: request.Name, CreatedAt: now, ClusterId: request.ClusterId,
			ProjectId: request.ProjectId, DepartmentId: &request.DepartmentId,
		})
		Expect(createErr).To(BeNil())
		for _, tc := range []struct {
			subject  string
			wantRows int
		}{
			{"project-reader", 0},
			{"other-project-editor", 0},
			{editor, 1},
			{"other-project-editor", 1},
		} {
			ctx := workloadsTest.SetContext(workloadsTest.TestTenant, tc.subject, nil)
			err := client.SaveManifestSnapshot(ctx, workloadID, 120, request)
			if tc.subject == editor {
				Expect(err).To(BeNil())
			} else {
				Expect(err).NotTo(BeNil())
				Expect(err.Code).To(Equal(int32(http.StatusForbidden)))
			}
			var count int
			Expect(runaidb.DB().Actual().Raw("SELECT count(*) FROM workloads_v2_snapshots WHERE id = ?", workloadID).Row().Scan(&count)).To(Succeed())
			Expect(count).To(Equal(tc.wantRows))
		}
		Expect(permissionChecks.Load()).To(Equal(int32(5)))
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
