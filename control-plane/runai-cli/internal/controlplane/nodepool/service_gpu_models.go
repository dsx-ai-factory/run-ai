/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package nodepool

import (
	"context"

	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	orgapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/clients"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	projectclient "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"k8s.io/apimachinery/pkg/util/sets"
)

type GPUModelOptions struct {
	ProjectName    *string
	NodePools      []string
	Accelerator    string
	DeviceLabelKey string
}

type projectGetter interface {
	GetProject(context.Context, string) (*orgapi.Project, error)
}

type minimalPoolLister interface {
	GetNodepoolMinimalList(context.Context, []string) (*clusterapi.GetNodepoolsMinimal200Response, error)
}

type gpuModelService struct {
	projects         projectGetter
	pools            minimalPoolLister
	resolveProjectID func(string) (string, error)
}

// GetGPUModels lists the models advertised by the selected project's pools.
func GetGPUModels(instance *config.Instance, options GPUModelOptions) ([]string, error) {
	txn := instance.GetTxn()
	url := instance.GetConfigValue(config.ControlPlaneUrl)
	token := instance.GetToken()
	clusterID := instance.GetConfigValue(config.ClusterUUID)
	projects, err := projectclient.NewProjectClient(url, token)
	if err != nil {
		return nil, err
	}
	pools, err := clients.NewClusterService(url, token)
	if err != nil {
		return nil, err
	}
	service := gpuModelService{
		projects: projects,
		pools:    pools,
		resolveProjectID: func(name string) (string, error) {
			return project.GetProjectId(txn, url, token, clusterID, name)
		},
	}
	return service.list(txn.GetCtx(), clusterID, instance.GetConfigValue(config.ClusterProjectID), options)
}

func (s gpuModelService) list(ctx context.Context, clusterID, projectID string, options GPUModelOptions) ([]string, error) {
	// Minimal inventory reports model names without resource or label keys.
	if (options.Accelerator != "" && options.Accelerator != clusterconstants.NvidiaGpuResourceName) ||
		(options.DeviceLabelKey != "" && options.DeviceLabelKey != clusterconstants.NvidiaGPUProduct) {
		return nil, nil
	}
	if options.ProjectName != nil {
		var err error
		projectID, err = s.resolveProjectID(*options.ProjectName)
		if err != nil {
			return nil, err
		}
	}
	if projectID == "" {
		return nil, nil
	}
	selectedProject, err := s.projects.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	eligible := projectPoolIDs(selectedProject, options.NodePools)
	if eligible.Len() == 0 {
		return nil, nil
	}
	inventory, err := s.pools.GetNodepoolMinimalList(ctx, filter.NewBuilder().WithClusterID(clusterID).StringList())
	if err != nil {
		return nil, err
	}
	models := sets.New[string]()
	for _, pool := range inventory.Nodepools {
		if eligible.Has(pool.Id) {
			for _, gpu := range pool.GpuTypes {
				if gpu.Type != "" {
					models.Insert(gpu.Type)
				}
			}
		}
	}
	return sets.List(models), nil
}

func projectPoolIDs(project *orgapi.Project, pools []string) sets.Set[string] {
	if len(pools) == 0 {
		pools = project.DefaultNodePools
	}
	if len(pools) == 0 {
		pools = []string{"default"}
	}
	selected := sets.New(pools...)
	ids := sets.New[string]()
	for _, resource := range project.Resources {
		if pool := resource.NodePool.Get(); pool != nil && pool.Id != "" && selected.Has(pool.GetName()) {
			ids.Insert(pool.Id)
		}
	}
	return ids
}
