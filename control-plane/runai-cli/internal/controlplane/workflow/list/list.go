/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package list

import (
	"errors"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	apipage "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/page"
	apilist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	workloadlist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
)

const maxPageSize = 500

type Options struct {
	Project string
	Status  string
	Deleted bool
	Page    apilist.PageOptions
}

func List(instance *config.Instance, options Options) (*Output, error) {
	if options.Page.MaxItems < 0 {
		return nil, fmt.Errorf("--max-items must be a non-negative number, got %d", options.Page.MaxItems)
	}
	if options.Page.PageSize > maxPageSize {
		return nil, fmt.Errorf("page size must not exceed %d", maxPageSize)
	}
	if options.Page.NoPagination {
		options.Page.PageSize = apipage.GetPageSize(options.Page.MaxItems, options.Page.PageSize)
	}

	clusterID := instance.GetConfigValue(config.ClusterUUID)
	if clusterID == "" {
		return nil, errors.New("cluster ID is missing. Set the cluster with 'runai cluster set <CLUSTER_NAME>'")
	}
	controlPlaneURL := instance.GetConfigValue(config.ControlPlaneUrl)
	token := instance.GetToken()
	txn := instance.GetTxn()

	if options.Project != "" {
		if _, err := project.GetProjectId(txn, controlPlaneURL, token, clusterID, options.Project); err != nil {
			return nil, err
		}
	}

	filters := filter.NewBuilder().
		WithClusterID(clusterID).
		WithWorkloadType(workflow.WorkloadType).
		WithProject(options.Project).
		WithWorkloadStatus(options.Status).
		WithCreatedAt(options.Page.NextToken.GetTimestamp())

	workloads, err := client.NewWorkloadServiceClient(controlPlaneURL, token)
	if err != nil {
		return nil, err
	}
	records, next, err := workloadlist.NewPager(workloads).GetWorkloads(txn, &options.Page, filters, options.Deleted)
	if err != nil {
		return nil, err
	}
	return newOutput(records, next, options.Deleted)
}
