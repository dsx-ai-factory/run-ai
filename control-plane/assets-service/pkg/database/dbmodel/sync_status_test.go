/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dbmodel

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	"github.com/stretchr/testify/assert"
)

// quotaError is the text the API server returns when a PVC update exceeds a
// namespace ResourceQuota.
const quotaError = `persistentvolumeclaims "data" is forbidden: exceeded quota: storage-quota, ` +
	`requested: sc-a.storageclass.storage.k8s.io/requests.storage=150Gi, ` +
	`used: sc-a.storageclass.storage.k8s.io/requests.storage=50Gi, ` +
	`limited: sc-a.storageclass.storage.k8s.io/requests.storage=100Gi`

func TestDetermineStatusOfFailedSync(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    api.AssetKind
		message string
		want    string
	}{
		{
			name:    "data source shows the single error the agent reported",
			kind:    api.ASSETKIND_PVC,
			message: "1 error occurred:\n\t* " + quotaError + "\n\n",
			want:    "The data source couldn't be synchronized to the cluster: " + quotaError,
		},
		{
			name:    "data source joins several errors the agent reported",
			kind:    api.ASSETKIND_PVC,
			message: "2 errors occurred:\n\t* first error\n\t* second error\n\n",
			want:    "The data source couldn't be synchronized to the cluster: first error; second error",
		},
		{
			name:    "data source keeps a message that is not a list of errors",
			kind:    api.ASSETKIND_PVC,
			message: quotaError,
			want:    "The data source couldn't be synchronized to the cluster: " + quotaError,
		},
		{
			name:    "data source without error text keeps the generic message",
			kind:    api.ASSETKIND_PVC,
			message: "\n",
			want:    "The data source couldn't be synchronized to the cluster",
		},
		{
			name:    "credential keeps the generic message",
			kind:    api.ASSETKIND_PASSWORD,
			message: "1 error occurred:\n\t* " + quotaError + "\n\n",
			want:    "The credential couldn't be synchronized to the cluster",
		},
		{
			name:    "resource claim template keeps the generic message",
			kind:    api.ASSETKIND_RESOURCE_CLAIM_TEMPLATE,
			message: "1 error occurred:\n\t* some error\n\n",
			want:    "The resource claim template couldn't be synchronized to the cluster",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ssr := &SyncStatusRec{SentToAgentApply: 1, ProcessedByAgent: 1, Message: tc.message}
			meta := &api.AssetMeta{Kind: tc.kind, UpdateCount: 1}
			var status *api.AssetClusterStatusInfo

			ssr.DetermineStatus(context.Background(), meta, &status)

			if assert.NotNil(t, status) {
				assert.Equal(t, api.ASSETSYNCSTATUSENUM_FAILED, status.Status)
				assert.Equal(t, tc.want, status.Message)
			}
		})
	}
}
