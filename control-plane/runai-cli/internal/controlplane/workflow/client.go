/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/httputils"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

type Client struct {
	apiClient *openapi.APIClient
}

func NewClient(urlStr, token string) (*Client, error) {
	conf, err := config.CreateWorkloadServiceConfig(urlStr, token)
	if err != nil {
		return nil, err
	}
	return &Client{apiClient: openapi.NewAPIClient(conf)}, nil
}

func (c *Client) Stop(ctx context.Context, id string) error {
	request := openapi.NewWorkflowRunStateRequest(openapi.WORKFLOWRUNSTATE_STOP)
	result, response, err := c.apiClient.WorkflowsAPI.SetWorkflowRunState(ctx, id).WorkflowRunStateRequest(*request).Execute()
	_, err = httputils.HandleResponse(result, response, err)
	return err
}
