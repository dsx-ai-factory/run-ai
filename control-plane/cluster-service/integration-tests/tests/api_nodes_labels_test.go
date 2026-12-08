/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"strings"
	"testing"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

func TestNodeLabelKeySuggestions_ListsEachKeyOnce(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "", []string{"a", "b", "worker"})
}

func TestNodeLabelKeySuggestions_MatchesKeyStart(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "wo", []string{"worker"})
}

func TestNodeLabelKeySuggestions_MatchesKeyMiddle(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "ork", []string{"worker"})
}

func TestNodeLabelKeySuggestions_MatchesKeyEnd(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "ker", []string{"worker"})
}

func TestNodeLabelKeySuggestions_MatchesCaseSensitively(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "WORK", []string{})
}

func TestNodeLabelKeySuggestions_TreatsPercentAsLiteral(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "%", []string{})
}

func TestNodeLabelKeySuggestions_TreatsUnderscoreAsLiteral(t *testing.T) {
	t.Parallel()
	assertNodeLabelKeySuggestions(t, "_", []string{})
}

func TestNodeLabelKeySuggestions_PagesAfterRemovingDuplicateKeys(t *testing.T) {
	t.Parallel()
	client, clusterID := nodeLabelSuggestionsSetup(t)
	got := nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID).Offset(1).Limit(1))
	require.Equal(t, []string{"b"}, got)
}

func TestNodeLabelValueSuggestions_ReturnsEachValueOnce(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a", "", []string{"b", "ba", "c"})
}

func TestNodeLabelValueSuggestions_OffersBAndBaWhenTypingB(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a", "b", []string{"b", "ba"})
}

func TestNodeLabelValueSuggestions_MatchesValueEnd(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a", "a", []string{"ba"})
}

func TestNodeLabelValueSuggestions_ReturnsOnlySelectedKeyValues(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "b", "", []string{"d"})
}

func TestNodeLabelValueSuggestions_OmitsEmptyValues(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "worker", "", []string{})
}

func TestNodeLabelValueSuggestions_ReturnsNothingForUnknownKey(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "missing", "", []string{})
}

func TestNodeLabelValueSuggestions_MatchesCaseSensitively(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a", "B", []string{})
}

func TestNodeLabelValueSuggestions_TreatsPercentAsLiteral(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a", "%", []string{})
}

func TestNodeLabelValueSuggestions_TreatsUnderscoreAsLiteral(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a", "_", []string{})
}

func TestNodeLabelValueSuggestions_TreatsSQLInKeyAsLiteral(t *testing.T) {
	t.Parallel()
	assertNodeLabelValueSuggestions(t, "a' OR true --", "", []string{})
}

func TestNodeLabelValueSuggestions_PagesAfterFilteringAndDeduplicating(t *testing.T) {
	t.Parallel()
	client, clusterID := nodeLabelSuggestionsSetup(t)
	got := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("a").Search("b").Offset(1).Limit(1))
	require.Equal(t, []string{"ba"}, got)
}

func TestNodeLabelValueSuggestions_ReturnsEmptyPagePastLastValue(t *testing.T) {
	t.Parallel()
	client, clusterID := nodeLabelSuggestionsSetup(t)
	got := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("a").Offset(10).Limit(1))
	require.Empty(t, got)
}

func TestNodeLabelSuggestionsUnderscoreIsLiteral(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID,
		nodeForSync("node-1", nodeInfo("default", "Ready", map[string]string{"gpu_type": "b_a"})),
		nodeForSync("node-2", nodeInfo("default", "Ready", map[string]string{"gpu-type": "bxa", "gpu_type": "bxa"})),
	)

	keys := nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID).Search("gpu_"))
	require.Equal(t, []string{"gpu_type"}, keys)

	values := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("gpu_type").Search("_"))
	require.Equal(t, []string{"b_a"}, values)
}

func TestNodeLabelValuesMatchKeyExactly(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID, nodeForSync("node-1", nodeInfo("default", "Ready", map[string]string{"gpu": "a100", "gpu-type": "h100"})))

	values := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("gpu"))
	require.Equal(t, []string{"a100"}, values)
}

func TestNodeLabelValuesPageAfterExcludingEmptyValues(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID,
		nodeForSync("node-1", nodeInfo("default", "Ready", map[string]string{"role": ""})),
		nodeForSync("node-2", nodeInfo("default", "Ready", map[string]string{"role": "compute"})),
		nodeForSync("node-3", nodeInfo("default", "Ready", map[string]string{"role": "worker"})),
	)

	values := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("role").Offset(1).Limit(1))
	require.Equal(t, []string{"worker"}, values)
}

func TestNodeLabelKeysOmitTooLongKeysBeforePaging(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	domain := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 56)
	allowedKey := domain + "/name"
	tooLongKey := domain + "/namex"
	require.Len(t, allowedKey, 253)
	labels := map[string]string{allowedKey: "allowed", tooLongKey: "too-long", "z": "last"}
	nodeSync(t, client, clusterID, nodeForSync("node-1", nodeInfo("default", "Ready", labels)))

	keys := nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID))
	require.Equal(t, []string{allowedKey, "z"}, keys)

	keys = nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID).Offset(1).Limit(1))
	require.Equal(t, []string{"z"}, keys)

	values := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key(tooLongKey))
	require.Empty(t, values)
}

func TestNodeLabelSuggestionsEmpty_ClusterHasNoNodes(t *testing.T) {
	t.Parallel()
	assertNodeLabelSuggestionsEmpty(t)
}

func TestNodeLabelSuggestionsEmpty_NodesHaveNoLabels(t *testing.T) {
	t.Parallel()
	assertNodeLabelSuggestionsEmpty(t, nodeForSync("node-1", nodeInfo("default", "Ready", nil)))
}

func TestNodeLabelSuggestionsFollowLabelChanges(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeLabelSuggestionsCluster(t, client)

	nodeSync(t, client, clusterID, nodeForSync("node-1", nodeInfo("default", "Ready", map[string]string{"a": "new"})))
	require.Equal(t, []string{"new"}, nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("a")))

	nodeUpsert(t, client, clusterID, "node-1", nodeInfo("default", "Ready", map[string]string{}))
	require.Empty(t, nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID)))
	require.Empty(t, nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("a")))
}

func TestNodeLabelSuggestionsClusterIsolation(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeLabelSuggestionsCluster(t, client)
	otherClusterID := nodeCluster(t, client)
	nodeUpsert(t, client, otherClusterID, "other-node", nodeInfo("default", "Ready", map[string]string{"other-cluster": "hidden"}))

	require.Equal(t, []string{"a", "b", "worker"}, nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID)))
	require.Empty(t, nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("other-cluster")))
}

func TestNodeLabelSuggestionsTenantIsolation(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeLabelSuggestionsCluster(t, client)
	otherTenant, _ := tenantClient(t)

	require.Empty(t, nodeLabelKeys(t, otherTenant.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID)))
	require.Empty(t, nodeLabelValues(t, otherTenant.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("a")))
}

func TestNodeLabelsReplacedOnUpdate_UpsertReplacesLabelSet(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeUpsert(t, client, clusterID, "node-1", nodeInfo("default", "Ready", nodeLabelsBeforeUpdate()))
	updated := map[string]string{"gpu-type": "h100", "new-label": "value"}
	nodeUpsert(t, client, clusterID, "node-1", nodeInfo("default", "Ready", updated))
	require.Equal(t, map[string][]string{"gpu-type": {"h100"}, "new-label": {"value"}}, clusterNodeLabels(t, client, clusterID))
}

func TestNodeLabelsReplacedOnUpdate_UpsertWithEmptyLabelSetClearsLabels(t *testing.T) {
	t.Parallel()
	assertUpsertClearsNodeLabels(t, map[string]string{})
}

func TestNodeLabelsReplacedOnUpdate_UpsertWithoutLabelsClearsLabels(t *testing.T) {
	t.Parallel()
	assertUpsertClearsNodeLabels(t, nil)
}

func TestNodeLabelsReplacedOnUpdate_SyncReplacesEachNodesLabels(t *testing.T) {
	t.Parallel()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID,
		nodeForSync("node-1", nodeInfo("default", "Ready", nodeLabelsBeforeUpdate())),
		nodeForSync("node-2", nodeInfo("default", "Ready", map[string]string{"gpu-type": "h100"})),
		nodeForSync("node-3", nodeInfo("default", "Ready", map[string]string{"gpu-type": "l4"})),
	)
	updated := map[string]string{"gpu-type": "l40", "new-label": "value"}
	nodeSync(t, client, clusterID,
		nodeForSync("node-1", nodeInfo("default", "Ready", updated)),
		nodeForSync("node-2", nodeInfo("default", "Ready", map[string]string{})),
		nodeForSync("node-3", nodeInfo("default", "Ready", nil)),
	)
	require.Len(t, nodeClusterNodes(t, client, clusterID), 3)
	require.Equal(t, map[string][]string{"gpu-type": {"l40"}, "new-label": {"value"}}, clusterNodeLabels(t, client, clusterID))
}

func nodeLabelSuggestionsCluster(t *testing.T, client *openapi.APIClient) string {
	t.Helper()
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID,
		nodeForSync("node-1", nodeInfo("default", "Ready", map[string]string{"a": "b", "b": "d", "worker": ""})),
		nodeForSync("node-2", nodeInfo("default", "Ready", map[string]string{"a": "c"})),
		nodeForSync("node-3", nodeInfo("default", "Ready", map[string]string{"a": "ba"})),
		nodeForSync("node-4", nodeInfo("default", "Ready", map[string]string{"a": "b"})),
		nodeForSync("node-5", nodeInfo("default", "Ready", nil)),
	)
	return clusterID
}

func nodeLabelSuggestionsSetup(t *testing.T) (*openapi.APIClient, string) {
	t.Helper()
	client, _ := tenantClient(t)
	return client, nodeLabelSuggestionsCluster(t, client)
}

func assertNodeLabelKeySuggestions(t *testing.T, search string, want []string) {
	t.Helper()
	client, clusterID := nodeLabelSuggestionsSetup(t)
	got := nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID).Search(search))
	require.Equal(t, want, got)
}

func assertNodeLabelValueSuggestions(t *testing.T, key, search string, want []string) {
	t.Helper()
	client, clusterID := nodeLabelSuggestionsSetup(t)
	got := nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key(key).Search(search))
	require.Equal(t, want, got)
}

func assertNodeLabelSuggestionsEmpty(t *testing.T, nodes ...openapi.NodeForSync) {
	t.Helper()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeSync(t, client, clusterID, nodes...)

	require.Empty(t, nodeLabelKeys(t, client.NodesAPI.GetNodeLabelKeys(context.Background(), clusterID)))
	require.Empty(t, nodeLabelValues(t, client.NodesAPI.GetNodeLabelValues(context.Background(), clusterID).Key("a")))
}

func nodeLabelsBeforeUpdate() map[string]string {
	return map[string]string{"gpu-type": "a100", "removed-label": "old"}
}

func assertUpsertClearsNodeLabels(t *testing.T, labels map[string]string) {
	t.Helper()
	client, _ := tenantClient(t)
	clusterID := nodeCluster(t, client)
	nodeUpsert(t, client, clusterID, "node-1", nodeInfo("default", "Ready", nodeLabelsBeforeUpdate()))
	nodeUpsert(t, client, clusterID, "node-1", nodeInfo("default", "Ready", labels))
	require.Empty(t, clusterNodeLabels(t, client, clusterID))
}
