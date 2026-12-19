/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWriteBackDistributedInferenceSnapshotPropagatesUpsertError(t *testing.T) {
	snapshot := &models_crud.WorkloadV2Snapshot{SnapshotBase: models_crud.SnapshotBase{ID: uuid.New()}}
	expected := api.NewError(http.StatusServiceUnavailable, "snapshot unavailable", nil)

	actual := writeBackDistributedInferenceSnapshot(
		context.Background(),
		snapshot,
		func(context.Context, *models_crud.WorkloadV2Snapshot) *api.Error {
			return expected
		},
	)

	require.NotNil(t, actual)
	require.Equal(t, expected.Code, actual.Code)
	require.Equal(t, expected.Message, actual.Message)
}

func TestCopyDistributedInferenceUpdateSpecIntoFullSpecRolloutStrategy(t *testing.T) {
	for _, tc := range []struct {
		name               string
		storedSpec         string
		updateJSON         string
		wantReplicas       int32
		wantMaxUnavailable *int32
		wantMaxSurge       *int32
	}{
		{
			name:               "sets rollout strategy on a workload that had none",
			storedSpec:         `{"replicas":2}`,
			updateJSON:         `{"rolloutStrategy":{"maxSurge":1,"maxUnavailable":0}}`,
			wantReplicas:       2,
			wantMaxUnavailable: convutils.Ref(int32(0)),
			wantMaxSurge:       convutils.Ref(int32(1)),
		},
		{
			name:               "replaces the stored rollout strategy as a whole",
			storedSpec:         `{"replicas":2,"rolloutStrategy":{"maxSurge":1,"maxUnavailable":0}}`,
			updateJSON:         `{"rolloutStrategy":{"maxUnavailable":2}}`,
			wantReplicas:       2,
			wantMaxUnavailable: convutils.Ref(int32(2)),
			wantMaxSurge:       nil,
		},
		{
			name:               "keeps the stored rollout strategy when only replicas is updated",
			storedSpec:         `{"replicas":2,"rolloutStrategy":{"maxSurge":1,"maxUnavailable":0}}`,
			updateJSON:         `{"replicas":3}`,
			wantReplicas:       3,
			wantMaxUnavailable: convutils.Ref(int32(0)),
			wantMaxSurge:       convutils.Ref(int32(1)),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fullSpec := workloadsApi.SupersetSpec{}
			require.NoError(t, json.Unmarshal([]byte(tc.storedSpec), &fullSpec))
			updateSpec := api.UpdateSpecSpec{}
			require.NoError(t, json.Unmarshal([]byte(tc.updateJSON), &updateSpec))

			require.Nil(t, copyDistributedInferenceUpdateSpecIntoFullSpec(context.Background(), &fullSpec, &updateSpec))

			require.Equal(t, tc.wantReplicas, *fullSpec.Replicas.Get())
			strategy := fullSpec.RolloutStrategy.Get()
			require.NotNil(t, strategy)
			require.Equal(t, tc.wantMaxUnavailable, strategy.MaxUnavailable.Get())
			require.Equal(t, tc.wantMaxSurge, strategy.MaxSurge.Get())
		})
	}
}
