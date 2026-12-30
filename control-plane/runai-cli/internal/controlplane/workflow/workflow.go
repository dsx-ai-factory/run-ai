/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"context"
	"errors"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

const (
	WorkloadType           = "Workflow"
	workflowNotFoundFormat = "workflow %q not found in project %q"
	// Upgraded deployments can still have duplicate names from before the unique index.
	lookupLimit = 2
)

type LookupSource int

const (
	SlimWorkloads LookupSource = iota
	FullWorkloads
)

// GetByName requires the calling command to validate the project before lookup.
func GetByName(instance *config.Instance, workflowName, projectName string, source LookupSource) (*openapi.WorkloadSlim, *client.BackendWorkloadServiceClient, error) {
	if workflowName == "" {
		return nil, nil, errors.New("workflow name is missing")
	}
	clusterID := instance.GetConfigValue(config.ClusterUUID)
	if clusterID == "" {
		return nil, nil, errors.New("cluster ID is missing. Set the cluster with 'runai cluster set <CLUSTER_NAME>'")
	}

	workloads, err := client.NewWorkloadServiceClient(instance.GetConfigValue(config.ControlPlaneUrl), instance.GetToken())
	if err != nil {
		return nil, nil, err
	}
	filters := filter.NewBuilder().
		WithClusterID(clusterID).
		WithProject(projectName).
		WithWorkloadType(WorkloadType).
		AppendName(workflowName)

	page, err := listMatches(instance.GetTxn().GetCtx(), workloads, filters.StringList(), source)
	if err != nil {
		return nil, nil, err
	}
	matches := page.GetWorkloads()
	for _, match := range matches {
		inScope := source == SlimWorkloads ||
			match.GetType() == WorkloadType && match.ProjectName == projectName && match.ClusterId == clusterID
		if !inScope || match.Name != workflowName || match.Id == "" {
			return nil, nil, fmt.Errorf(workflowNotFoundFormat, workflowName, projectName)
		}
	}
	switch len(matches) {
	case 0:
		return nil, nil, fmt.Errorf(workflowNotFoundFormat, workflowName, projectName)
	case 1:
		return &matches[0], workloads, nil
	default:
		return nil, nil, fmt.Errorf("multiple workflows named %q found in project %q", workflowName, projectName)
	}
}

func listMatches(ctx context.Context, workloads *client.BackendWorkloadServiceClient, filters []string, source LookupSource) (*openapi.GetWorkloadsSlimResponse, error) {
	if source == SlimWorkloads {
		return workloads.ListSlim(ctx, lookupLimit, 0, filters)
	}
	page, err := workloads.List(ctx, lookupLimit, 0, filters, false)
	if err != nil || page == nil {
		return nil, err
	}
	return client.ToSlimResponse(page), nil
}
