/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package testing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"

	clusters "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/scheduling"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	ctxhttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = It("blocks scheduling writes during migration and serves the migrator's Summary read", func() {
	db := runaidb.DB().Actual()
	// Hold the migrator side of the barrier on a separate database connection.
	tx := db.Begin()
	Expect(tx.Error).NotTo(HaveOccurred())
	defer tx.Rollback()
	cluster, unit, resource := uuid.NewString(), uuid.NewString(), uuid.NewString()
	Expect(db.Exec("INSERT INTO org_unit_data (id) VALUES (?)", unit).Error).To(Succeed())
	DeferCleanup(func() {
		Expect(db.Exec("DELETE FROM resources WHERE id = ?", resource).Error).To(Succeed())
		Expect(db.Exec("DELETE FROM project WHERE org_unit_data_id = ?", unit).Error).To(Succeed())
		Expect(db.Exec("DELETE FROM org_unit_data WHERE id = ?", unit).Error).To(Succeed())
	})
	Expect(db.Exec("INSERT INTO project (tenant_id, cluster_id, name, org_unit_data_id) VALUES ('1', ?, ?, ?)", cluster, unit, unit).Error).To(Succeed())
	Expect(db.Exec("INSERT INTO resources (id, org_unit_data_id, node_pool_id, node_pool_name, gpu_limit) VALUES (?, ?, '101', 'test', 4)", resource, unit).Error).To(Succeed())
	// An in-flight write on a different connection must finish before Summary.
	writer := runaidb.DB().Begin()
	defer writer.Rollback()
	Expect(dao.LockSchedulingWrite(writer, "1")).To(Succeed())
	Expect(writer.Actual().Exec("UPDATE resources SET gpu_limit=5 WHERE id=?", resource).Error).To(Succeed())
	tryLock := func() bool {
		var locked bool
		Expect(tx.Raw("SELECT pg_try_advisory_xact_lock(hashtext(?), hashtext('1'))", scheduling.WriteLock).Scan(&locked).Error).To(Succeed())
		return locked
	}
	Expect(tryLock()).To(BeFalse())
	Expect(writer.Commit()).To(Succeed())
	Expect(tryLock()).To(BeTrue())
	client := mocks.NewIClusterExternalClient(GinkgoT())
	client.On("GetNodePoolsMinimalByCluster", mock.Anything, cluster).Return(&clusters.GetNodepoolsMinimal200Response{Nodepools: []clusters.NodepoolMinimal{{Id: "101"}}}, nil)
	controller := api.NewOrgUnitAPIController(services.NewOrgUnitApiService(nil, nil, nil, client))
	handler := ctxhttp.ContextMiddleware(api.NewRouter(controller))
	request := func(method, path, tenant string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(`{"clusterId":"`+cluster+`","nodePoolId":"101","action":"LIMITS_TO_DEFAULT"}`))
		req.Header.Set("X-Runai-Tenant-Id", tenant)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	_, err := dao.CreateDepartment(context.Background(), &models.Department{TenantId: "1", Name: unit})
	Expect(err).To(MatchError(scheduling.ErrMigrating))
	_, err = dao.CreateProject(context.Background(), &models.Project{TenantId: "1", Name: unit})
	Expect(err).To(MatchError(scheduling.ErrMigrating))
	Expect(dao.DisableCpuQuota(context.Background(), "1", nil)).To(MatchError(scheduling.ErrMigrating))
	const reset = "/internal/org-unit/node-pools/resources/reset"
	Expect(request(http.MethodPost, reset, "1")).To(Equal(http.StatusServiceUnavailable))
	var preserved bool
	Expect(db.Raw("SELECT gpu_limit = 5 FROM resources WHERE id=?", resource).Scan(&preserved).Error).To(Succeed())
	Expect(preserved).To(BeTrue())
	Expect(request(http.MethodGet, "/internal/org-unit/node-pools/101/summary?nodepoolSummaryType=SCHEDULING", "1")).To(Equal(http.StatusOK))
	Expect(request(http.MethodPost, reset, "2")).To(Equal(http.StatusNoContent))
	Expect(tx.Commit().Error).To(Succeed())
	Expect(request(http.MethodPost, reset, "1")).To(Equal(http.StatusNoContent))
})
