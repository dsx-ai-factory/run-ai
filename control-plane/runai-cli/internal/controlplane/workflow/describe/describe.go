/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe

import (
	"errors"
	"fmt"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	apipage "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/page"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
)

const (
	workflowWorkloadType = "Workflow"
	workflowLookupLimit  = 2
)

func Describe(instance *config.Instance, workflowName, projectName string) (*Details, error) {
	if workflowName == "" {
		return nil, errors.New("workflow name is missing")
	}
	if projectName == "" {
		return nil, project.ErrProjectNameMissing
	}
	clusterID := instance.GetConfigValue(config.ClusterUUID)
	if clusterID == "" {
		return nil, errors.New("cluster ID is missing. Set the cluster with 'runai cluster set <CLUSTER_NAME>'")
	}

	workloads, err := client.NewWorkloadServiceClient(instance.GetConfigValue(config.ControlPlaneUrl), instance.GetToken())
	if err != nil {
		return nil, err
	}
	ctx := instance.GetTxn().GetCtx()
	filters := filter.NewBuilder().
		WithClusterID(clusterID).
		WithProject(projectName).
		WithWorkloadType(workflowWorkloadType).
		AppendName(workflowName)

	matches, err := workloads.ListSlim(ctx, workflowLookupLimit, 0, filters.StringList())
	if err != nil {
		return nil, err
	}
	if matches == nil {
		return nil, apipage.ErrNilPage
	}
	if len(matches.Workloads) > 1 {
		return nil, fmt.Errorf("multiple workflows named %q found in project %q", workflowName, projectName)
	}
	if len(matches.Workloads) == 0 || matches.Workloads[0].Name != workflowName {
		return nil, fmt.Errorf("workflow %q not found in project %q", workflowName, projectName)
	}
	workloadID := matches.Workloads[0].Id
	if workloadID == "" {
		return nil, fmt.Errorf("workflow %q lookup response is missing its ID", workflowName)
	}

	workflow, err := workloads.GetWorkflow(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	if workflow.GetWorkloadId() != workloadID {
		return nil, fmt.Errorf("workflow %q response does not match workload ID %q", workflowName, workloadID)
	}
	entries, err := workloads.GetWorkflowProgress(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	return newDetails(workflow, matches.Workloads[0].ProjectName, entries, time.Now()), nil
}
