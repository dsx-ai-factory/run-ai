/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package project

import (
	"errors"
	"io/fs"
	"slices"

	orgapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	apiconfig "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/httputils"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/completion"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/clients"
	projectservice "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/util/sets"
)

func GetProjectNamesForArg(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	fn := completion.GetArgCompletionFn(completion.Project, initProjectInstance, getProjectNames)
	return fn(cmd, args, toComplete)
}

func GetProjectNamesForFlag(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	fn := completion.GetFlagCompletionFn(completion.Project, initProjectInstance, getProjectNames)
	return fn(cmd, args, toComplete)
}

func getProjectNames(_ *cobra.Command) ([]string, error) {
	projectBriefs, err := getList(list.NewFilterPageOption())
	if err != nil {
		return nil, err
	}

	names := make([]string, 0)
	for _, brief := range projectBriefs.GetList() {
		names = append(names, brief.Name)
	}
	return names, nil
}

// GPUTypeCompletion suggests the model names advertised by the selected project’s pools.
func GPUTypeCompletion() completion.CompletionFn {
	return completion.GetFlagCompletionFn(completion.Project, initProjectInstance, func(cmd *cobra.Command) ([]string, error) {
		// Custom labels require an exact value from the caller.
		key := cmd.Flag("device-label-key").Value.String()
		resource := cmd.Flag("accelerator").Value.String()
		if key == "" && (resource == "" || resource == clusterconstants.NvidiaGpuResourceName) {
			key = clusterconstants.NvidiaGPUProduct
		}
		if key != clusterconstants.NvidiaGPUProduct {
			return nil, nil
		}
		cpURL := instance.GetConfigValue(config.ControlPlaneUrl)
		token := instance.GetToken()
		clusterID := instance.GetConfigValue(config.ClusterUUID)
		projectID := instance.GetConfigValue(config.ClusterProjectID)
		if f := cmd.Flags().Lookup("project"); f != nil && f.Changed {
			var err error
			projectID, err = projectservice.GetProjectId(txn, cpURL, token, clusterID, f.Value.String())
			if err != nil {
				return nil, err
			}
		}
		if projectID == "" {
			return nil, nil
		}
		conf, err := apiconfig.CreateProjectConfig(cpURL, token)
		if err != nil {
			return nil, err
		}
		project, err := httputils.HandleResponse(orgapi.NewAPIClient(conf).ProjectsAPI.GetProject(txn.GetCtx(), projectID).Execute())
		if err != nil {
			return nil, err
		}
		pools, err := cmd.Flags().GetStringArray(consts.AttributeNameNodePools)
		if err != nil {
			return nil, err
		}
		if len(pools) == 0 {
			pools = project.DefaultNodePools
		}
		if len(pools) == 0 {
			pools = []string{"default"}
		}
		eligible := sets.New[string]()
		for _, entry := range project.Resources {
			if pool := entry.NodePool.Get(); pool != nil && pool.Id != "" && slices.Contains(pools, pool.GetName()) {
				eligible.Insert(pool.Id)
			}
		}
		if eligible.Len() == 0 {
			return nil, nil
		}
		cluster, err := clients.NewClusterService(cpURL, token)
		if err != nil {
			return nil, err
		}
		inventory, err := cluster.GetNodepoolMinimalList(txn.GetCtx(), filter.NewBuilder().WithClusterID(clusterID).StringList())
		if err != nil {
			return nil, err
		}
		models := sets.New[string]()
		for _, pool := range inventory.Nodepools {
			if !eligible.Has(pool.Id) {
				continue
			}
			for _, gpu := range pool.GpuTypes {
				if gpu.Type != "" {
					models.Insert(gpu.Type)
				}
			}
		}
		if models.Len() == 0 {
			return nil, nil
		}
		values, err := cluster.GetNodeLabelValues(txn.GetCtx(), clusterID, key)
		if errors.Is(err, fs.ErrPermission) {
			// Reading node labels is optional for users submitting an exact model.
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return sets.List(models.Intersection(sets.New(values...))), nil
	})
}
