/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

const (
	nodeTestTenantID     = int32(7)
	nodeTestClusterID    = "1b4e28ba-2fa1-11d2-883f-0016d3cca427"
	nodeTestClusterScope = "((false OR cluster_uuid IN ( '" + nodeTestClusterID + "')))"
	nodeTestTenantFilter = "(tenant_id = ? OR tenant_id IS NULL)"
	nodeTestSearch       = "(search_vector @@ to_tsquery('english', ? || ':*'))"
	nodeTestMaxKeyLength = 253

	sqlNodeLabelsFrom = "FROM node CROSS JOIN LATERAL jsonb_each_text(node.labels) AS label WHERE cluster_uuid = ? AND " +
		nodeTestClusterScope + " AND " + nodeTestTenantFilter + " AND length(label.key) <= ?"
	sqlNodeLabelKeys   = "SELECT DISTINCT label.key AS label_key " + sqlNodeLabelsFrom + " AND strpos(label.key, ?) > 0 ORDER BY label_key LIMIT ?"
	sqlNodeLabelValues = "SELECT DISTINCT label.value AS label_value " + sqlNodeLabelsFrom +
		" AND (label.key = ? AND label.value <> '' AND strpos(label.value, ?) > 0) ORDER BY label_value LIMIT ?"

	sqlSelectNodes = "SELECT * FROM node WHERE " + nodeTestTenantFilter + " AND " + nodeTestClusterScope +
		" AND name = ? AND " + nodeTestSearch + " ORDER BY name ASC NULLS FIRST LIMIT ? OFFSET ?"
	sqlSelectClusterNodes = "SELECT * FROM node WHERE cluster_uuid = ? AND " + nodeTestTenantFilter + " AND " + nodeTestClusterScope +
		" AND " + nodeTestSearch + " LIMIT ? OFFSET ?"
	sqlCountNodes = "SELECT count(*) FROM node WHERE " + nodeTestTenantFilter + " AND " + nodeTestClusterScope +
		" AND (status = ? OR status = ?) AND " + nodeTestSearch
	sqlCountClusterNodes = "SELECT count(*) FROM node WHERE " + nodeTestTenantFilter + " AND " + nodeTestClusterScope + " AND cluster_uuid = ?"

	sqlDeleteUnreferencedNodes = "DELETE FROM node WHERE " + nodeTestTenantFilter + " AND cluster_uuid = ?"
	sqlDeleteTenantNodes       = "DELETE FROM node WHERE tenant_id = ?"
	sqlDeleteClusterNodes      = "DELETE FROM node WHERE tenant_id = ? AND cluster_uuid = ?"

	sqlGpuTelemetryWhere = " FROM node WHERE gpu_count > 0 AND " + nodeTestTenantFilter + " AND " + nodeTestClusterScope
)

type nodeLabelKeyRow struct {
	LabelKey string
}

type nodeLabelValueRow struct {
	LabelValue string
}

type nodeRow struct {
	ID          uuid.UUID
	Name        string
	ClusterUuid string
}

type nodeCountRow struct {
	Count int64
}

func TestNodeDaoGetNodeLabelKeys_EmptySearchListsEveryKey(t *testing.T) {
	assertNodeLabelKeysSearch(t, "")
}

func TestNodeDaoGetNodeLabelKeys_SubstringSearch(t *testing.T) {
	assertNodeLabelKeysSearch(t, "ork")
}

func TestNodeDaoGetNodeLabelKeys_TextKeepsTypedCase(t *testing.T) {
	assertNodeLabelKeysSearch(t, "WORK")
}

func TestNodeDaoGetNodeLabelKeys_PercentIsLiteralText(t *testing.T) {
	assertNodeLabelKeysSearch(t, "%")
}

func TestNodeDaoGetNodeLabelKeys_UnderscoreIsLiteralText(t *testing.T) {
	assertNodeLabelKeysSearch(t, "_")
}

func TestNodeDaoGetNodeLabelKeys_SQLTextIsLiteralText(t *testing.T) {
	assertNodeLabelKeysSearch(t, "a' OR true --")
}

func TestNodeDaoGetNodeLabelKeys_PagesWithOffsetAndLimit(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelKeys+" OFFSET ?", nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, "", 1, 1).
		Returns([]nodeLabelKeyRow{{LabelKey: "b"}})

	keys, err := nodeDao.GetNodeLabelKeys(ctx, nodeTestTenantID, nodeTestClusterID, "", nodeTestScopes(), 1, 1)

	require.Nil(t, err)
	require.Equal(t, []string{"b"}, keys)
}

func TestNodeDaoGetNodeLabelKeys_ReturnsEmptyListWhenNothingMatches(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelKeys, nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, "missing", 100).Returns([]nodeLabelKeyRow{})

	keys, err := nodeDao.GetNodeLabelKeys(ctx, nodeTestTenantID, nodeTestClusterID, "missing", nodeTestScopes(), 0, 100)

	require.Nil(t, err)
	require.Equal(t, []string{}, keys)
}

func TestNodeDaoGetNodeLabelKeys_SkipsTenantFilterForManagementTenant(t *testing.T) {
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	query := strings.Replace(sqlNodeLabelKeys, " AND "+nodeTestTenantFilter, "", 1)
	mocker.ExpectQuery(query, nodeTestClusterID, nodeTestMaxKeyLength, "", 100).Returns([]nodeLabelKeyRow{})

	_, err := nodeDao.GetNodeLabelKeys(nodeTestMgmtCtx(), nodeTestTenantID, nodeTestClusterID, "", nodeTestScopes(), 0, 100)

	require.Nil(t, err)
}

func TestNodeDaoGetNodeLabelKeys_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelKeys, nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, "", 100).ReturnsError(errDB)

	keys, err := nodeDao.GetNodeLabelKeys(ctx, nodeTestTenantID, nodeTestClusterID, "", nodeTestScopes(), 0, 100)

	require.Nil(t, keys)
	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoGetNodeLabelValues_AllValuesOfKey(t *testing.T) {
	assertNodeLabelValuesSearch(t, "a", "")
}

func TestNodeDaoGetNodeLabelValues_ValuesContainingText(t *testing.T) {
	assertNodeLabelValuesSearch(t, "a", "b")
}

func TestNodeDaoGetNodeLabelValues_TextKeepsTypedCase(t *testing.T) {
	assertNodeLabelValuesSearch(t, "a", "B")
}

func TestNodeDaoGetNodeLabelValues_PercentIsLiteralText(t *testing.T) {
	assertNodeLabelValuesSearch(t, "a", "%")
}

func TestNodeDaoGetNodeLabelValues_UnderscoreIsLiteralText(t *testing.T) {
	assertNodeLabelValuesSearch(t, "a", "_")
}

func TestNodeDaoGetNodeLabelValues_SQLTextInKeyIsLiteralText(t *testing.T) {
	assertNodeLabelValuesSearch(t, "a' OR true --", "")
}

func TestNodeDaoGetNodeLabelValues_PagesWithOffsetAndLimit(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelValues+" OFFSET ?", nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, "a", "b", 1, 1).
		Returns([]nodeLabelValueRow{{LabelValue: "ba"}})

	values, err := nodeDao.GetNodeLabelValues(ctx, nodeTestTenantID, nodeTestClusterID, "a", "b", nodeTestScopes(), 1, 1)

	require.Nil(t, err)
	require.Equal(t, []string{"ba"}, values)
}

func TestNodeDaoGetNodeLabelValues_ReturnsEmptyListForUnknownKey(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelValues, nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, "missing", "", 100).
		Returns([]nodeLabelValueRow{})

	values, err := nodeDao.GetNodeLabelValues(ctx, nodeTestTenantID, nodeTestClusterID, "missing", "", nodeTestScopes(), 0, 100)

	require.Nil(t, err)
	require.Equal(t, []string{}, values)
}

func TestNodeDaoGetNodeLabelValues_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelValues, nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, "a", "", 100).ReturnsError(errDB)

	values, err := nodeDao.GetNodeLabelValues(ctx, nodeTestTenantID, nodeTestClusterID, "a", "", nodeTestScopes(), 0, 100)

	require.Nil(t, values)
	require.NotNil(t, err)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoGetNodes_AppliesTenantScopeFilterSearchSortAndPaging(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	scopes := nodeTestScopes()
	filters := []queryapi.Filter{{Field: "name", Operator: "=", Values: []string{"node-1"}}}
	mocker.ExpectQuery(sqlSelectNodes, nodeTestTenantID, "node-1", "node", 5, 10).
		Returns([]nodeRow{{ID: uuid.New(), Name: "node-1", ClusterUuid: nodeTestClusterID}})

	nodes, err := nodeDao.GetNodes(ctx, nodeTestTenantID, &scopes, filters, "name", "asc", 10, 5, "node")

	require.Nil(t, err)
	require.Len(t, *nodes, 1)
	require.Equal(t, "node-1", (*nodes)[0].Name)
}

func TestNodeDaoGetNodes_NoScopesFiltersByTenantOnly(t *testing.T) {
	assertNodeTenantAndScopeFilters(t, false, nil, "SELECT * FROM node WHERE tenant_id = ? OR tenant_id IS NULL", nodeTestTenantID)
}

func TestNodeDaoGetNodes_ManagementTenantWithoutScopesIsUnfiltered(t *testing.T) {
	assertNodeTenantAndScopeFilters(t, true, nil, "SELECT * FROM node")
}

func TestNodeDaoGetNodes_SystemScopeIsAlwaysTrue(t *testing.T) {
	assertNodeTenantAndScopeFilters(t, false, &openapi.PermittedScopes{System: ptr.To(true)},
		"SELECT * FROM node WHERE "+nodeTestTenantFilter+" AND true", nodeTestTenantID)
}

func TestNodeDaoGetNodes_EmptyScopesMatchNothing(t *testing.T) {
	assertNodeTenantAndScopeFilters(t, false, &openapi.PermittedScopes{},
		"SELECT * FROM node WHERE "+nodeTestTenantFilter+" AND (false)", nodeTestTenantID)
}

func TestNodeDaoGetNodes_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery("SELECT * FROM node WHERE tenant_id = ? OR tenant_id IS NULL", nodeTestTenantID).ReturnsError(errDB)

	nodes, err := nodeDao.GetNodes(ctx, nodeTestTenantID, nil, nil, "", "", 0, 0, "")

	require.Nil(t, nodes)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoGetNodesByClusterUuid_RestrictsToClusterAndAppliesScopeSearchAndPaging(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlSelectClusterNodes, nodeTestClusterID, nodeTestTenantID, "node", 2, 2).Returns([]nodeRow{{ID: uuid.New(), Name: "node-3"}})

	nodes, err := nodeDao.GetNodesByClusterUuid(ctx, nodeTestTenantID, nodeTestClusterID, nodeTestScopes(), nil, "", "", 2, 2, "node")

	require.Nil(t, err)
	require.Len(t, *nodes, 1)
}

func TestNodeDaoCountNodes_AppliesTenantScopeFilterAndSearch(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	scopes := nodeTestScopes()
	filters := []queryapi.Filter{{Field: "status", Operator: "=", Values: []string{"Ready", "NotReady"}}}
	mocker.ExpectQuery(sqlCountNodes, nodeTestTenantID, "Ready", "NotReady", "node").Returns([]nodeCountRow{{Count: 3}})

	count, err := nodeDao.CountNodes(ctx, nodeTestTenantID, &scopes, filters, "node")

	require.Nil(t, err)
	require.Equal(t, int64(3), count)
}

func TestNodeDaoCountNodes_CountsEveryNodeForManagementTenantWithoutScopes(t *testing.T) {
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery("SELECT count(*) FROM node").Returns([]nodeCountRow{{Count: 9}})

	count, err := nodeDao.CountNodes(nodeTestMgmtCtx(), nodeTestTenantID, nil, nil, "")

	require.Nil(t, err)
	require.Equal(t, int64(9), count)
}

func TestNodeDaoCountNodes_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery("SELECT count(*) FROM node WHERE tenant_id = ? OR tenant_id IS NULL", nodeTestTenantID).ReturnsError(errDB)

	count, err := nodeDao.CountNodes(ctx, nodeTestTenantID, nil, nil, "")

	require.Zero(t, count)
	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoCountNodesByClusterUuid_RestrictsToClusterAndAppliesScopeFilterAndSearch(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	filters := []queryapi.Filter{{Field: "status", Operator: "=", Values: []string{"Ready"}}}
	mocker.ExpectQuery(sqlCountClusterNodes+" AND status = ? AND "+nodeTestSearch, nodeTestTenantID, nodeTestClusterID, "Ready", "node").
		Returns([]nodeCountRow{{Count: 2}})

	count, err := nodeDao.CountNodesByClusterUuid(ctx, nodeTestTenantID, nodeTestClusterID, nodeTestScopes(), filters, "node")

	require.Nil(t, err)
	require.Equal(t, int64(2), count)
}

func TestNodeDaoCountNodesByClusterUuid_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlCountClusterNodes, nodeTestTenantID, nodeTestClusterID).ReturnsError(errDB)

	_, err := nodeDao.CountNodesByClusterUuid(ctx, nodeTestTenantID, nodeTestClusterID, nodeTestScopes(), nil, "")

	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoUpsertNodes_RunsNoQueryForEmptyList(t *testing.T) {
	ctx := context.Background()
	newSQLMock(t)
	nodeDao := NewNodeDao()

	results, err := nodeDao.UpsertNodes(ctx, &[]models.Node{}, nodeTestClusterID)

	require.Nil(t, err)
	require.Empty(t, results)
}

func TestNodeDaoDeleteUnreferencedNodes_NoNodesSentAndNoRange(t *testing.T) {
	assertDeleteUnreferencedNodes(t, []models.Node{}, "", "", sqlDeleteUnreferencedNodes, nodeTestTenantID, nodeTestClusterID)
}

func TestNodeDaoDeleteUnreferencedNodes_NodesSentWithRange(t *testing.T) {
	assertDeleteUnreferencedNodes(t, []models.Node{{Name: "b"}, {Name: "c"}}, "a", "d",
		sqlDeleteUnreferencedNodes+" AND name >= ? AND name <= ? AND name NOT IN (?,?)", nodeTestTenantID, nodeTestClusterID, "a", "d", "b", "c")
}

func TestNodeDaoDeleteUnreferencedNodes_Returns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	expectExecErrorInTx(mocker, sqlDeleteUnreferencedNodes, nodeTestTenantID, nodeTestClusterID)

	err := nodeDao.DeleteUnreferencedNodes(ctx, &[]models.Node{}, nodeTestTenantID, nodeTestClusterID, "", "")

	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoHardDeleteAllTenantNodes_DeletesEveryNodeOfTenant(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	expectExecInTx(mocker, 4, sqlDeleteTenantNodes, nodeTestTenantID)

	require.NoError(t, nodeDao.HardDeleteAllTenantNodes(ctx, nodeTestTenantID))
}

func TestNodeDaoHardDeleteAllTenantNodes_ReturnsDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	expectExecErrorInTx(mocker, sqlDeleteTenantNodes, nodeTestTenantID)

	require.ErrorIs(t, nodeDao.HardDeleteAllTenantNodes(ctx, nodeTestTenantID), errDB)
}

func TestNodeDaoDeleteClusterNodes_DeletesNodesOfOneTenantCluster(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	expectExecInTx(mocker, 2, sqlDeleteClusterNodes, nodeTestTenantID, nodeTestClusterID)

	require.NoError(t, nodeDao.DeleteClusterNodes(ctx, nodeTestTenantID, nodeTestClusterID))
}

func TestNodeDaoDeleteClusterNodes_ReturnsDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	expectExecErrorInTx(mocker, sqlDeleteClusterNodes, nodeTestTenantID, nodeTestClusterID)

	require.ErrorIs(t, nodeDao.DeleteClusterNodes(ctx, nodeTestTenantID, nodeTestClusterID), errDB)
}

func TestNodeDaoGpuTelemetry_GpuNodesCountReadyNoFilterNoGroups(t *testing.T) {
	assertGpuNodesCount(t, false, "", "", nil, true,
		"SELECT COUNT(id) as data"+sqlGpuTelemetryWhere+" AND status = ?", nodeTestTenantID, "Ready")
}

func TestNodeDaoGpuTelemetry_GpuNodesCountReadyClusterFilterNodepoolGroups(t *testing.T) {
	assertGpuNodesCount(t, false, nodeTestClusterID, "", [][]string{{"node_pool"}}, true,
		"SELECT COUNT(id) as data, node_pool as group1_value"+sqlGpuTelemetryWhere+" AND status = ? AND cluster_uuid = ? GROUP BY node_pool",
		nodeTestTenantID, "Ready", nodeTestClusterID)
}

func TestNodeDaoGpuTelemetry_GpuNodesCountTotalNodepoolFilterNodeGroups(t *testing.T) {
	assertGpuNodesCount(t, false, "", "pool-a", [][]string{{"name"}}, false,
		"SELECT COUNT(id) as data, name as group1_value"+sqlGpuTelemetryWhere+" AND node_pool = ? GROUP BY name", nodeTestTenantID, "pool-a")
}

func TestNodeDaoGpuTelemetry_GpuNodesCountTotalClusterFilterNodeAndNodepoolGroups(t *testing.T) {
	assertGpuNodesCount(t, false, nodeTestClusterID, "", [][]string{{"name"}, {"node_pool"}}, false,
		"SELECT COUNT(id) as data, name as group1_value, node_pool as group2_value"+sqlGpuTelemetryWhere+" AND cluster_uuid = ? GROUP BY name,node_pool",
		nodeTestTenantID, nodeTestClusterID)
}

func TestNodeDaoGpuTelemetry_GpuNodesCountManagementTenantSkipsTenantFilter(t *testing.T) {
	assertGpuNodesCount(t, true, "", "", [][]string{{"cluster_uuid"}}, true,
		"SELECT COUNT(id) as data, cluster_uuid as group1_value FROM node WHERE gpu_count > 0 AND "+nodeTestClusterScope+" AND status = ? GROUP BY cluster_uuid",
		"Ready")
}

func TestNodeDaoGpuTelemetry_GpuCountReadyNoFilterNoGroups(t *testing.T) {
	assertGpuCount(t, "", nil, nil, true,
		"SELECT COALESCE(SUM(gpu_count), 0) as data"+sqlGpuTelemetryWhere+" AND status = ?", nodeTestTenantID, "Ready")
}

func TestNodeDaoGpuTelemetry_GpuCountTotalClusterFilterClusterAndNodeGroups(t *testing.T) {
	assertGpuCount(t, nodeTestClusterID, nil, [][]string{{"cluster_uuid"}, {"name"}}, false,
		"SELECT COALESCE(SUM(gpu_count), 0) as data, cluster_uuid as group1_value, name as group2_value"+sqlGpuTelemetryWhere+
			" AND cluster_uuid = ? GROUP BY cluster_uuid,name", nodeTestTenantID, nodeTestClusterID)
}

func TestNodeDaoGpuTelemetry_GpuCountTenantIDsFilter(t *testing.T) {
	assertGpuCount(t, "", []string{"7", "8"}, nil, false,
		"SELECT COALESCE(SUM(gpu_count), 0) as data"+sqlGpuTelemetryWhere+" AND tenant_id IN (?,?)", nodeTestTenantID, "7", "8")
}

func TestNodeDaoGpuTelemetry_GpuNodesCountReturns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	scopes := nodeTestScopes()
	mocker.ExpectQuery("SELECT COUNT(id) as data"+sqlGpuTelemetryWhere+" AND status = ?", nodeTestTenantID, "Ready").ReturnsError(errDB)

	_, err := nodeDao.GetGpuNodesCount(ctx, nodeTestTenantID, nil, "", "", &scopes, nil, true)

	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func TestNodeDaoGpuTelemetry_GpuCountReturns500OnDBError(t *testing.T) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	scopes := nodeTestScopes()
	mocker.ExpectQuery("SELECT COALESCE(SUM(gpu_count), 0) as data"+sqlGpuTelemetryWhere, nodeTestTenantID).ReturnsError(errDB)

	_, err := nodeDao.GetGpuCount(ctx, nodeTestTenantID, nil, "", "", &scopes, nil, false)

	require.Equal(t, http.StatusInternalServerError, int(err.Code))
}

func nodeTestScopes() openapi.PermittedScopes {
	return openapi.PermittedScopes{Clusters: []string{nodeTestClusterID}}
}

func nodeTestMgmtCtx() context.Context {
	return context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
}

func assertNodeLabelKeysSearch(t *testing.T, search string) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelKeys, nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, search, 100).
		Returns([]nodeLabelKeyRow{{LabelKey: "a"}, {LabelKey: "worker"}})

	keys, err := nodeDao.GetNodeLabelKeys(ctx, nodeTestTenantID, nodeTestClusterID, search, nodeTestScopes(), 0, 100)

	require.Nil(t, err)
	require.Equal(t, []string{"a", "worker"}, keys)
}

func assertNodeLabelValuesSearch(t *testing.T, key, search string) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	mocker.ExpectQuery(sqlNodeLabelValues, nodeTestClusterID, nodeTestTenantID, nodeTestMaxKeyLength, key, search, 100).
		Returns([]nodeLabelValueRow{{LabelValue: "b"}, {LabelValue: "ba"}})

	values, err := nodeDao.GetNodeLabelValues(ctx, nodeTestTenantID, nodeTestClusterID, key, search, nodeTestScopes(), 0, 100)

	require.Nil(t, err)
	require.Equal(t, []string{"b", "ba"}, values)
}

func assertNodeTenantAndScopeFilters(t *testing.T, mgmt bool, scopes *openapi.PermittedScopes, query string, args ...any) {
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	callCtx := context.Background()
	if mgmt {
		callCtx = nodeTestMgmtCtx()
	}
	mocker.ExpectQuery(query, args...).Returns([]nodeRow{})

	nodes, err := nodeDao.GetNodes(callCtx, nodeTestTenantID, scopes, nil, "", "", 0, 0, "")

	require.Nil(t, err)
	require.Empty(t, *nodes)
}

func assertDeleteUnreferencedNodes(t *testing.T, nodes []models.Node, from, to, query string, args ...any) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	expectExecInTx(mocker, 1, query, args...)

	require.Nil(t, nodeDao.DeleteUnreferencedNodes(ctx, &nodes, nodeTestTenantID, nodeTestClusterID, from, to))
}

func assertGpuNodesCount(t *testing.T, mgmt bool, clusterID, nodepool string, groupBy [][]string, onlyReady bool, query string, args ...any) {
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	callCtx := context.Background()
	if mgmt {
		callCtx = nodeTestMgmtCtx()
	}
	scopes := nodeTestScopes()
	mocker.ExpectQuery(query, args...).Returns([]models.TelemetryGroupValue{{Data: "2", Group1Value: "g"}})

	values, err := nodeDao.GetGpuNodesCount(callCtx, nodeTestTenantID, nil, clusterID, nodepool, &scopes, groupBy, onlyReady)

	require.Nil(t, err)
	require.Len(t, *values, 1)
	require.Equal(t, "2", (*values)[0].Data)
}

func assertGpuCount(t *testing.T, clusterID string, tenantIDs []string, groupBy [][]string, onlyReady bool, query string, args ...any) {
	ctx := context.Background()
	mocker := newSQLMock(t)
	nodeDao := NewNodeDao()
	scopes := nodeTestScopes()
	mocker.ExpectQuery(query, args...).Returns([]models.TelemetryGroupValue{{Data: "16"}})

	values, err := nodeDao.GetGpuCount(ctx, nodeTestTenantID, tenantIDs, clusterID, "", &scopes, groupBy, onlyReady)

	require.Nil(t, err)
	require.Equal(t, "16", (*values)[0].Data)
}
