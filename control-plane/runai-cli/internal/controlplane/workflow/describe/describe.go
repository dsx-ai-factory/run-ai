/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	workflowservice "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workflow"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	clierrors "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/errors"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

func Describe(instance *config.Instance, workflowName, projectName string) (*Details, error) {
	match, workloads, err := workflowservice.GetByName(instance, workflowName, projectName, workflowservice.SlimWorkloads)
	if err != nil {
		return nil, err
	}
	ctx := instance.GetTxn().GetCtx()
	workloadID := match.Id

	workflow, err := workloads.GetWorkflow(ctx, workloadID)
	if err != nil {
		return nil, workflowDetailsError(ctx, workloads, match, err)
	}
	if workflow.GetWorkloadId() != workloadID {
		return nil, fmt.Errorf("workflow %q response does not match workload ID %q", workflowName, workloadID)
	}
	entries, err := workloads.GetWorkflowProgress(ctx, workloadID)
	if err != nil {
		return nil, err
	}
	return newDetails(workflow, match.ProjectName, entries, time.Now()), nil
}

func workflowDetailsError(ctx context.Context, workloads *client.BackendWorkloadServiceClient, match *openapi.WorkloadSlim, detailsErr error) error {
	var httpErr *clierrors.HttpError
	if !errors.As(detailsErr, &httpErr) || !strings.HasPrefix(httpErr.Status, "404 ") {
		return detailsErr
	}

	// The slim lookup has no submission origin. Check it only when workflow details are missing.
	workload, err := workloads.GetWorkload(ctx, match.Id)
	if err != nil || workload.GetAdditionalFields()["nativeWorkflow"] != false {
		return detailsErr
	}
	if workload.GetSourceApi() == openapi.SOURCEAPI_WORKLOADS_V2 {
		return fmt.Errorf("workflow %q has no saved Run:ai workflow spec. For workload details, run 'runai workload describe %s -p %s'", match.Name, match.Name, match.ProjectName)
	}
	return fmt.Errorf("workflow %q has no saved Run:ai workflow spec. Create a Run:ai workflow with 'runai workflow submit'", match.Name)
}
