/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package sync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
)

const (
	sqlSelectTenantsWithClusters      = `SELECT DISTINCT tenant_id FROM clusters WHERE deleted_at IS NULL`
	sqlSelectClustersWithoutDefaultNp = `SELECT clusters.created_at,clusters.updated_at,clusters.id,clusters.name,clusters.tenant_id,clusters.domain,clusters.deleted_at,clusters.last_liveness,clusters.status,clusters.version,clusters.delete_requested_at FROM clusters left join nodepools ON clusters.id = nodepools.cluster_id AND nodepools.is_default AND nodepools.deleted_at IS NULL WHERE clusters.tenant_id IN (%s) AND clusters.deleted_at IS NULL AND nodepools.id IS NULL AND clusters.deleted_at IS NULL`
)

type tenantRow struct {
	TenantId string
}

type notification struct {
	tenantId string
	request  api.ClusterNotification
}

type nodePoolsServiceStub struct {
	api.NodePoolsAPIServicer
	notifications []notification
	response      api.ImplResponse
	err           error
}

func (s *nodePoolsServiceStub) ClusterNotification(ctx context.Context, request api.ClusterNotification) (api.ImplResponse, error) {
	tenantId, _ := ctx.Value(runaictx.CfTenantId).(string)
	s.notifications = append(s.notifications, notification{tenantId: tenantId, request: request})
	return s.response, s.err
}

func TestNodepoolSync(t *testing.T) {
	RegisterFailHandler(Fail)
	defer runai_config.FlushAll()

	if err := runai_config.Register[*config.Sync](); err != nil {
		t.Fatalf("Failed to register sync configuration: %v", err)
	}

	RunSpecs(t, "Nodepool sync tests")
}

var _ = Describe("syncClustersDefaultNodepool", func() {
	var (
		ctx    context.Context
		mocker dbtesting.Mocker
		stub   *nodePoolsServiceStub
		sync   *NodePoolsSync
	)

	BeforeEach(func() {
		ctx = context.WithValue(context.Background(), runaictx.CfSubjectID, "internal-NodePoolsSync")
		mocker = dbtesting.SetSQLMock(GinkgoT())
		stub = &nodePoolsServiceStub{response: api.ImplResponse{Code: http.StatusAccepted}}
		sync = NewNodePoolsSync(stub)
		sync.SyncConfig = &config.Sync{TenantsInChunk: 2, TenantsIntervalSeconds: 1}
	})

	It("does nothing when no tenant has a connected cluster", func() {
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{})

		Expect(sync.syncClustersDefaultNodepool(ctx)).To(Succeed())
		Expect(stub.notifications).To(BeEmpty())
	})

	It("does nothing when every cluster has a default nodepool", func() {
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{{TenantId: "1"}, {TenantId: "2"}})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?,?"), "1", "2").Returns([]models.Cluster{})

		Expect(sync.syncClustersDefaultNodepool(ctx)).To(Succeed())
		Expect(stub.notifications).To(BeEmpty())
	})

	It("creates a default nodepool for every cluster missing one", func() {
		cluster1 := models.Cluster{ID: uuid.New(), Name: "cluster-1", TenantId: 1}
		cluster2 := models.Cluster{ID: uuid.New(), Name: "cluster-2", TenantId: 2}
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{{TenantId: "1"}, {TenantId: "2"}})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?,?"), "1", "2").Returns([]models.Cluster{cluster1, cluster2})

		Expect(sync.syncClustersDefaultNodepool(ctx)).To(Succeed())
		Expect(stub.notifications).To(Equal([]notification{
			{tenantId: "1", request: api.ClusterNotification{Operation: api.NOTIFICATIONOPERATION_CREATE, Id: cluster1.ID.String(), Name: "cluster-1"}},
			{tenantId: "2", request: api.ClusterNotification{Operation: api.NOTIFICATIONOPERATION_CREATE, Id: cluster2.ID.String(), Name: "cluster-2"}},
		}))
	})

	It("queries tenants in chunks", func() {
		sync.SyncConfig.TenantsInChunk = 1
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{{TenantId: "1"}, {TenantId: "2"}})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?"), "1").Returns([]models.Cluster{})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?"), "2").Returns([]models.Cluster{})

		Expect(sync.syncClustersDefaultNodepool(ctx)).To(Succeed())
	})

	It("fails when the default nodepool notification returns an error", func() {
		stub.err = errors.New("org unit down")
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{{TenantId: "1"}, {TenantId: "2"}})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?,?"), "1", "2").
			Returns([]models.Cluster{{ID: uuid.New(), Name: "cluster-1", TenantId: 1}})

		Expect(sync.syncClustersDefaultNodepool(ctx)).NotTo(Succeed())
	})

	It("fails when the default nodepool notification is rejected", func() {
		stub.response = api.ImplResponse{Code: http.StatusBadRequest}
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{{TenantId: "1"}, {TenantId: "2"}})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?,?"), "1", "2").
			Returns([]models.Cluster{{ID: uuid.New(), Name: "cluster-1", TenantId: 1}})

		Expect(sync.syncClustersDefaultNodepool(ctx)).NotTo(Succeed())
	})

	It("fails when the tenants query fails", func() {
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).ReturnsError(errors.New("db down"))

		Expect(sync.syncClustersDefaultNodepool(ctx)).NotTo(Succeed())
		Expect(stub.notifications).To(BeEmpty())
	})

	It("fails when the clusters query fails", func() {
		mocker.ExpectQuery(sqlSelectTenantsWithClusters).Returns([]tenantRow{{TenantId: "1"}, {TenantId: "2"}})
		mocker.ExpectQuery(clustersWithoutDefaultNpQuery("?,?"), "1", "2").ReturnsError(errors.New("db down"))

		Expect(sync.syncClustersDefaultNodepool(ctx)).NotTo(Succeed())
		Expect(stub.notifications).To(BeEmpty())
	})
})

func clustersWithoutDefaultNpQuery(tenantPlaceholders string) string {
	return fmt.Sprintf(sqlSelectClustersWithoutDefaultNp, tenantPlaceholders)
}
