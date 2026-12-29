/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"context"
	"net/http"
	"slices"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/config"
	clierrors "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/errors"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

type BackendWorkloadRevisionsClient struct {
	apiClient *openapi.APIClient
}

func NewBackendWorkloadRevisionsClient(urlStr, token string) (*BackendWorkloadRevisionsClient, error) {
	conf, err := config.CreateWorkloadServiceConfig(urlStr, token)
	if err != nil {
		return nil, err
	}
	return &BackendWorkloadRevisionsClient{apiClient: openapi.NewAPIClient(conf)}, nil
}

// ListByLimit returns the revisions of an inference workload, newest first.
// The revisions API is not paginated, so the limit is applied on the client.
// A limit of NoLimit (or lower) returns all revisions.
// A cluster that does not support revisions (HTTP 400) yields no revisions and no error.
func (c *BackendWorkloadRevisionsClient) ListByLimit(ctx context.Context, workloadID string, limit int32) ([]openapi.Revision, error) {
	result, response, err := c.apiClient.RevisionsAPI.GetInferenceWorkloadRevisions(ctx, workloadID).Execute()
	if response != nil && response.Body != nil {
		defer func() { _ = response.Body.Close() }()
	}
	if err != nil {
		if response != nil && response.StatusCode == http.StatusBadRequest {
			return nil, nil
		}
		return nil, clierrors.HandleResponseError(response, err)
	}
	if result == nil {
		return nil, nil
	}

	revisions := slices.Clone(result.Revisions)
	slices.SortStableFunc(revisions, func(a, b openapi.Revision) int {
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	if limit > NoLimit && int(limit) < len(revisions) {
		revisions = revisions[:limit]
	}
	return revisions, nil
}
