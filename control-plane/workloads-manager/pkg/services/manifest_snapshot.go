/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	workloadsClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/workloads"
	ourConfig "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/gojsonq"
	middlewares "github.com/dsx-ai-factory/run-ai/runai-application-packages/old-auth-token-middleware"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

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
	snapshotCtx, cancel := manifestSnapshotContext(ctx)
	defer cancel()
	if saveErr := workloadsClient.Get().SaveManifestSnapshot(snapshotCtx, outgoing.ID, outgoing.UpdateCount, request); saveErr != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("Could not confirm manifest snapshot for workload %s at update count %d: %s",
			outgoing.ID, outgoing.UpdateCount, saveErr.Message)
		return api.NewError(http.StatusServiceUnavailable, "could not confirm the outgoing workload snapshot was saved", nil)
	}
	return nil
}

func manifestSnapshotContext(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx = context.WithValue(ctx, workloadsApi.ContextAccessToken, ctx.Value(middlewares.ContextJwtToken))
	return context.WithTimeout(ctx, time.Duration(config.Get[*ourConfig.Server]().RetryMaxElapsedSec)*time.Second)
}

func getManifestSnapshot(ctx context.Context, workloadID, workloadName string, count int64) (*api.WorkloadConfigurationSnapshot, *api.Error) {
	snapshotCtx, cancel := manifestSnapshotContext(ctx)
	defer cancel()
	stored, readErr := workloadsClient.Get().GetManifestSnapshot(snapshotCtx, workloadID, count)
	if readErr != nil {
		return nil, api.NewError(int(readErr.Code), readErr.Message, nil)
	}
	raw, err := gojsonq.LoadJsonBytes([]byte(stored.RawManifest))
	if err != nil || raw == nil {
		return nil, snapshotDecodeError("raw manifest", err)
	}
	effective, err := gojsonq.LoadJsonBytes([]byte(stored.EffectiveManifest))
	if err != nil || effective == nil {
		return nil, snapshotDecodeError("effective manifest", err)
	}
	var configuration *models.WorkloadConfiguration
	if stored.Configuration != nil {
		if err := json.Unmarshal([]byte(*stored.Configuration), &configuration); err != nil {
			return nil, snapshotDecodeError("configuration", err)
		}
	}
	return &api.WorkloadConfigurationSnapshot{
		UpdateCount: count, RawManifest: copyAndRedactSensitiveValues(raw), WorkloadManifest: copyAndRedactSensitiveValues(effective),
		Configuration: configuration.ToPublicAPI(workloadName),
	}, nil
}

func snapshotDecodeError(field string, err error) *api.Error {
	// Decoder errors can contain submitted values. Only log the failure type or position.
	var detail string
	switch e := err.(type) {
	case nil:
		detail = "expected a JSON object, got null"
	case *json.SyntaxError:
		detail = fmt.Sprintf("invalid JSON at byte %d", e.Offset)
	case *json.UnmarshalTypeError:
		detail = fmt.Sprintf("unexpected JSON type at byte %d", e.Offset)
	default:
		detail = fmt.Sprintf("decoder error %T", err)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			detail = err.Error()
		}
	}
	return api.NewError(http.StatusServiceUnavailable, fmt.Sprintf("could not decode %s in snapshot: %s", field, detail), nil)
}
