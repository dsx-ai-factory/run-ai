/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/config"
	clierrors "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/errors"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

// revisionsUnsupportedMessagePrefix is the start of the message the workloads service returns with
// HTTP 400 when the cluster is older than the first version that supports revisions
// (validateRevisionSupported in control-plane/workloads/pkg/services/utils.go).
const revisionsUnsupportedMessagePrefix = "Revisions APIs not supported in the cluster"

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
// A cluster that does not support revisions yields no revisions and no error; every other
// failure, including other HTTP 400 responses, is returned.
func (c *BackendWorkloadRevisionsClient) ListByLimit(ctx context.Context, workloadID string, limit int32) ([]openapi.Revision, error) {
	result, response, err := c.apiClient.RevisionsAPI.GetInferenceWorkloadRevisions(ctx, workloadID).Execute()
	if response != nil && response.Body != nil {
		defer func() { _ = response.Body.Close() }()
	}
	if err != nil {
		if isRevisionsUnsupported(response, err) {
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

// isRevisionsUnsupported reports whether the error is the backend's answer for a cluster that
// does not support revisions. A body that cannot be parsed is not treated as that answer.
func isRevisionsUnsupported(response *http.Response, err error) bool {
	if response == nil || response.StatusCode != http.StatusBadRequest {
		return false
	}
	var apiErr *openapi.GenericOpenAPIError
	if !errors.As(err, &apiErr) {
		return false
	}
	var body struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(apiErr.Body(), &body) != nil {
		return false
	}
	return strings.HasPrefix(body.Message, revisionsUnsupportedMessagePrefix)
}
