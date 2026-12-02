/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package async

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	clusterdelete "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	pubsub "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	pubsubmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/mocks"
)

const (
	sqlSelectClusterMetadata    = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL ORDER BY clusters.id LIMIT ?`
	sqlSoftDeleteCluster        = `UPDATE clusters SET deleted_at=? WHERE id = ? AND tenant_id = ? AND clusters.deleted_at IS NULL`
	sqlSoftDeleteNodepools      = `UPDATE nodepools SET deleted_at=?,deleted_by=?,phase=?,phase_message=? WHERE tenant_id = ? AND cluster_id = ? AND deleted_at IS NULL`
	sqlSoftDeleteClusterConfig  = `UPDATE cluster_configs SET deleted_at=? WHERE (cluster_configs.cluster_id = ? AND cluster_configs.tenant_id = ?) AND cluster_configs.deleted_at IS NULL`
	sqlDeleteClusterNodes       = `DELETE FROM node WHERE tenant_id = ? AND cluster_uuid = ?`
	sqlSelectTenantClusters     = `SELECT id,name,tenant_id,created_at,version,delete_requested_at FROM clusters WHERE tenant_id = ? AND ((false OR tenant_id IN ( '1'))) AND clusters.deleted_at IS NULL`
	sqlHardDeleteTenantClusters = `DELETE FROM clusters WHERE tenant_id = ?`
	sqlHardDeleteTenantNodes    = `DELETE FROM node WHERE tenant_id = ?`

	tenantId = int32(1)
)

func TestAsync(t *testing.T) {
	RegisterFailHandler(Fail)
	defer runai_config.FlushAll()

	_ = runai_config.Register[*config.Service]()

	RunSpecs(t, "Async subscribers Suite")
}

var _ = Describe("Subscribers", func() {
	var (
		ctx                     context.Context
		mocker                  dbtesting.Mocker
		pubsubMock              *pubsubmocks.PubSuber
		clusterDeleteSubscriber *ClusterDeleteSubscriber
		tenantDeleteSubscriber  *TenantDeleteSubscriber
	)

	BeforeEach(func() {
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, strconv.Itoa(int(tenantId)))
		mocker = dbtesting.SetSQLMock(GinkgoT())

		pubsubMock = pubsubmocks.NewPubSuber(GinkgoT())
		pubsub.SetMock(pubsubMock)
		DeferCleanup(func() { pubsub.SetMock(nil) })

		deleter := clusterdelete.NewClusterDeleter(nil, nil, nil)
		clusterDeleteSubscriber = NewClusterDeleteSubscriber(deleter)
		tenantDeleteSubscriber = NewTenantDeleteSubscriber(deleter)
	})

	Describe("cluster delete", func() {
		var clusterId string

		BeforeEach(func() {
			clusterId = uuid.NewString()
		})

		expectClusterFound := func() {
			mocker.ExpectQuery(sqlSelectClusterMetadata, clusterId, tenantId, 1).
				Returns([]models.Cluster{{ID: uuid.MustParse(clusterId), Name: "cluster", TenantId: tenantId}})
		}

		It("soft deletes the cluster, its nodepools and config, and deletes its nodes", func() {
			expectClusterFound()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlSoftDeleteCluster, dbtesting.AnyTime(), clusterId, tenantId).Returns(1)
			mocker.ExpectTransaction().Commit()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlSoftDeleteNodepools, dbtesting.AnyArg(), "", "Deleted", "", tenantId, clusterId).Returns(2)
			mocker.ExpectTransaction().Commit()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlSoftDeleteClusterConfig, dbtesting.AnyTime(), clusterId, tenantId).Returns(1)
			mocker.ExpectTransaction().Commit()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlDeleteClusterNodes, tenantId, clusterId).Returns(3)
			mocker.ExpectTransaction().Commit()

			Expect(clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, events.NewClusterDelete(clusterId))).To(Succeed())
		})

		It("ignores a cluster that does not exist", func() {
			mocker.ExpectQuery(sqlSelectClusterMetadata, clusterId, tenantId, 1).Returns([]models.Cluster{})

			Expect(clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, events.NewClusterDelete(clusterId))).To(Succeed())
		})

		It("fails when the cluster lookup fails", func() {
			mocker.ExpectQuery(sqlSelectClusterMetadata, clusterId, tenantId, 1).ReturnsError(errors.New("db down"))

			Expect(clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, events.NewClusterDelete(clusterId))).NotTo(Succeed())
		})

		It("rolls back and stops when the cluster delete fails", func() {
			expectClusterFound()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlSoftDeleteCluster, dbtesting.AnyTime(), clusterId, tenantId).ReturnsError(errors.New("db down"))
			mocker.ExpectTransaction().Rollback()

			Expect(clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, events.NewClusterDelete(clusterId))).NotTo(Succeed())
		})

		It("stops when the nodepools delete fails", func() {
			expectClusterFound()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlSoftDeleteCluster, dbtesting.AnyTime(), clusterId, tenantId).Returns(1)
			mocker.ExpectTransaction().Commit()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlSoftDeleteNodepools, dbtesting.AnyArg(), "", "Deleted", "", tenantId, clusterId).
				ReturnsError(errors.New("db down"))
			mocker.ExpectTransaction().Rollback()

			Expect(clusterDeleteSubscriber.clusterDeleteSubscribeHandler(ctx, events.NewClusterDelete(clusterId))).NotTo(Succeed())
		})

		It("fails without a tenant in the context", func() {
			Expect(clusterDeleteSubscriber.clusterDeleteSubscribeHandler(context.Background(), events.NewClusterDelete(clusterId))).NotTo(Succeed())
		})
	})

	Describe("tenant delete", func() {
		It("hard deletes all tenant clusters and nodes", func() {
			mocker.ExpectQuery(sqlSelectTenantClusters, tenantId).
				Returns([]models.Cluster{{ID: uuid.New(), Name: "cluster-1", TenantId: tenantId}})
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlHardDeleteTenantClusters, tenantId).Returns(1)
			mocker.ExpectTransaction().Commit()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlHardDeleteTenantNodes, tenantId).Returns(2)
			mocker.ExpectTransaction().Commit()

			Expect(tenantDeleteSubscriber.TenantDeleteSubscribeHandler(ctx, events.NewTenantDelete(strconv.Itoa(int(tenantId))))).To(Succeed())
		})

		It("still deletes the nodes when the clusters delete fails", func() {
			mocker.ExpectQuery(sqlSelectTenantClusters, tenantId).Returns([]models.Cluster{})
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlHardDeleteTenantClusters, tenantId).ReturnsError(errors.New("db down"))
			mocker.ExpectTransaction().Rollback()
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlHardDeleteTenantNodes, tenantId).Returns(0)
			mocker.ExpectTransaction().Commit()

			Expect(tenantDeleteSubscriber.TenantDeleteSubscribeHandler(ctx, events.NewTenantDelete(strconv.Itoa(int(tenantId))))).NotTo(Succeed())
		})

		It("fails when loading the tenant clusters fails", func() {
			mocker.ExpectQuery(sqlSelectTenantClusters, tenantId).ReturnsError(errors.New("db down"))
			mocker.ExpectTransaction().Begin()
			mocker.ExpectExec(sqlHardDeleteTenantNodes, tenantId).Returns(0)
			mocker.ExpectTransaction().Commit()

			Expect(tenantDeleteSubscriber.TenantDeleteSubscribeHandler(ctx, events.NewTenantDelete(strconv.Itoa(int(tenantId))))).NotTo(Succeed())
		})

		DescribeTable("rejects a tenant id that is not a number",
			func(id string) {
				err := tenantDeleteSubscriber.TenantDeleteSubscribeHandler(ctx, events.NewTenantDelete(id))
				Expect(err).To(MatchError(ContainSubstring("failed to convert tenant id to int")))
			},
			Entry("invalid format", "invalid-tenant-id"),
			Entry("empty", ""),
			Entry("alphanumeric", "abc123"),
		)

		It("subscribes to tenant delete events", func() {
			pubsubMock.On("SubscribeAsync", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()

			Expect(tenantDeleteSubscriber.SubscribeTenantDelete()).NotTo(BeNil())
		})
	})
})
