/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package testing

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/scheduling"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	ctxhttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = It("blocks scheduling writes during migration and serves the migrator's Summary read", func() {
	db := runaidb.DB().Actual()
	// Hold the migrator side of the barrier on a separate database connection.
	tx := db.Begin()
	Expect(tx.Error).NotTo(HaveOccurred())
	defer tx.Rollback()
	Expect(tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?), 1)", scheduling.OrgUnitLock).Error).To(Succeed())
	sqlDB, err := db.DB()
	Expect(err).NotTo(HaveOccurred())
	original := scheduling.Default
	DeferCleanup(func() { scheduling.Default = original })
	scheduling.Default = scheduling.NewOrgUnitGuard(sqlDB)
	controller := api.NewOrgUnitAPIController(services.NewOrgUnitApiService(nil, nil, nil, nil))
	handler := ctxhttp.ContextMiddleware(router.GuardSchedulingWrites(api.NewRouter(controller)))
	request := func(method, path, tenant string) int {
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Header.Set("X-Runai-Tenant-Id", tenant)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, path := range []string{"/api/v1/org-unit/projects", "/api/v1/org-unit/departments/node-pool-resources/batch-patch", "/internal/org-unit/node-pools/resources/reset", "/internal/org-unit/settings"} {
		Expect(request(http.MethodPost, path, "1")).To(Equal(http.StatusServiceUnavailable), path)
	}
	Expect(request(http.MethodGet, "/internal/org-unit/node-pools/101/summary?nodepoolSummaryType=SCHEDULING", "1")).To(Equal(http.StatusOK))
	// An invalid reset reaches normal request validation after completion or for another tenant.
	const reset = "/internal/org-unit/node-pools/resources/reset"
	Expect(request(http.MethodPost, reset, "2")).To(Equal(http.StatusBadRequest))
	Expect(tx.Commit().Error).To(Succeed())
	Expect(request(http.MethodPost, reset, "1")).To(Equal(http.StatusBadRequest))
})
