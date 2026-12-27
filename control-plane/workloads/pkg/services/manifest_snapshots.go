/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_utils"
	"github.com/google/uuid"
)

func (s *WorkloadsService) InternalGetManifestSnapshot(ctx context.Context, workloadID string, updateCount int64) (api.ImplResponse, error) {
	tenantID, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}
	id, err := uuid.Parse(workloadID)
	if err != nil || updateCount < 1 {
		return NewErrorResponse(api.NewValidationError("a valid workload ID and a positive updateCount are required")), nil
	}
	snapshot, readErr := dao_crud.DbGetManifestSnapshot(ctx, tenantID, id, updateCount)
	if readErr != nil {
		return NewErrorResponse(readErr), nil
	}
	return api.Response(http.StatusOK, snapshot), nil
}

func (s *WorkloadsService) InternalSaveManifestSnapshot(ctx context.Context, workloadID string, updateCount int64, request api.ManifestSnapshotRequest) (api.ImplResponse, error) {
	tenantID, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return NewErrorResponse(apiErr), nil
	}
	id, err := uuid.Parse(workloadID)
	if err != nil || updateCount < 1 {
		return NewErrorResponse(api.NewValidationError("a valid workload ID and a positive updateCount are required")), nil
	}
	if _, err := uuid.Parse(request.ClusterId); err != nil {
		return NewErrorResponse(api.NewValidationError("clusterId must be a valid UUID")), nil
	}
	if !validSnapshotObject(request.RawManifest) || !validSnapshotObject(request.EffectiveManifest) ||
		(request.Configuration != "" && !validSnapshotObject(request.Configuration)) {
		return NewErrorResponse(api.NewValidationError("rawManifest, effectiveManifest and any supplied configuration must encode JSON objects")), nil
	}

	if saveErr := dao_crud.DbSaveManifestSnapshot(ctx, tenantID, id, updateCount, request); saveErr != nil {
		return NewErrorResponse(saveErr), nil
	}
	return api.Response(http.StatusNoContent, nil), nil
}

func validSnapshotObject(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), "{") && json.Valid([]byte(value))
}
