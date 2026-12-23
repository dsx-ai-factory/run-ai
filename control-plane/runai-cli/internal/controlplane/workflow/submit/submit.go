/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package submit

import (
	"errors"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
)

func Submit(instance *config.Instance, workflowName, projectName, manifestPath string) (*client.WorkflowSubmission, error) {
	workflowSpec, err := readSpec(manifestPath)
	if err != nil {
		return nil, err
	}

	clusterID := instance.GetConfigValue(config.ClusterUUID)
	if clusterID == "" {
		return nil, errors.New("cluster ID is missing. Set the cluster with 'runai cluster set <CLUSTER_NAME>'")
	}
	controlPlaneURL := instance.GetConfigValue(config.ControlPlaneUrl)
	token := instance.GetToken()
	txn := instance.GetTxn()

	projectID, err := project.GetProjectId(txn, controlPlaneURL, token, clusterID, projectName)
	if err != nil {
		return nil, err
	}
	if projectID == "" {
		return nil, fmt.Errorf("project %q response is missing its ID", projectName)
	}

	workloadsClient, err := client.NewWorkloadServiceClient(controlPlaneURL, token)
	if err != nil {
		return nil, err
	}
	return workloadsClient.CreateWorkflow(txn.GetCtx(), client.WorkflowCreationRequest{
		Name:                 workflowName,
		ProjectID:            projectID,
		ClusterID:            clusterID,
		UseGivenNameAsPrefix: false,
		Spec:                 workflowSpec,
	})
}
