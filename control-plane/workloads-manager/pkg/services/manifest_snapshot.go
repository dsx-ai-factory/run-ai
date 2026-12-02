/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	workloadsClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/workloads"
	ourConfig "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	middlewares "github.com/dsx-ai-factory/run-ai/runai-application-packages/old-auth-token-middleware"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

func isPublicYAMLSubmission(record *models.WorkloadsQueueRecord) bool {
	return !record.TranslatedFromV1 && strings.TrimSuffix(record.InputRequestPath, "/") == PublicWorkloadsAPIPath
}

func archiveWorkloadManifest(ctx context.Context, outgoing *models.WorkloadsQueueRecord) *api.Error {
	content, err := dao.DbGetManifestSnapshotContent(ctx, outgoing)
	if err != nil {
		return err
	}
	request := workloadsApi.ManifestSnapshotRequest{
		ClusterId: outgoing.ClusterId, DepartmentId: outgoing.DepartmentId, ProjectId: outgoing.ProjectId,
		Name: outgoing.Name, WorkloadType: outgoing.ResourceKind,
		CreatedAt: outgoing.CreatedAt, CreatedBy: outgoing.CreatedBy,
		UpdatedAt: outgoing.UpdatedAt, UpdatedBy: outgoing.UpdatedBy,
		RawManifest: content.RawManifest, EffectiveManifest: content.EffectiveManifest, Configuration: content.Configuration,
	}
	// Forward the request context so workloads-service uses the authorized tenant.
	snapshotCtx, cancel := context.WithTimeout(ctx, time.Duration(config.Get[*ourConfig.Server]().RetryMaxElapsedSec)*time.Second)
	defer cancel()
	snapshotCtx = context.WithValue(snapshotCtx, workloadsApi.ContextAccessToken, ctx.Value(middlewares.ContextJwtToken))
	if saveErr := workloadsClient.Get().SaveManifestSnapshot(snapshotCtx, outgoing.ID, outgoing.UpdateCount, request); saveErr != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("Could not confirm manifest snapshot for workload %s at update count %d: %s",
			outgoing.ID, outgoing.UpdateCount, saveErr.Message)
		return api.NewError(http.StatusServiceUnavailable, "could not confirm the outgoing workload snapshot was saved", nil)
	}
	return nil
}
