/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package nodepool

import (
	"context"
	"errors"
	"slices"
	"testing"

	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	orgapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	cpmocks "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/autogenerate/mocks/controlplane"
	"github.com/golang/mock/gomock"
	"k8s.io/utils/ptr"
)

type projectLookup func(context.Context, string) (*orgapi.Project, error)

func (lookup projectLookup) GetProject(ctx context.Context, id string) (*orgapi.Project, error) {
	return lookup(ctx, id)
}

func TestGPUModels(t *testing.T) {
	resources := []orgapi.Resources{{}, {}, {}}
	resources[0].SetNodePool(orgapi.ResourcesNodePool{Id: "p1", Name: ptr.To("first")})
	resources[0].Gpu.SetLimit(0)
	resources[1].SetNodePool(orgapi.ResourcesNodePool{Id: "p2", Name: ptr.To("second")})
	resources[2].SetNodePool(orgapi.ResourcesNodePool{Id: "fallback", Name: ptr.To("default")})

	inventory := &clusterapi.GetNodepoolsMinimal200Response{Nodepools: []clusterapi.NodepoolMinimal{
		{Id: "p1", GpuTypes: []clusterapi.NodepoolGpuTypeDetails{{Type: "H100"}, {Type: "A100"}, {Type: "MI300X"}, {Type: "h100"}, {Type: ""}}},
		{Id: "p2", GpuTypes: []clusterapi.NodepoolGpuTypeDetails{{Type: "A100"}, {Type: "Tesla-V100"}}},
		{Id: "foreign", GpuTypes: []clusterapi.NodepoolGpuTypeDetails{{Type: "V100"}}},
		{Id: "fallback", GpuTypes: []clusterapi.NodepoolGpuTypeDetails{{Type: "L4"}}},
	}}
	for _, tc := range []struct {
		name          string
		options       GPUModelOptions
		defaults      []string
		wantProjectID string
		want          []string
	}{
		{
			name:          "project defaults include zero-limit pools and all reported models",
			defaults:      []string{"first", "second"},
			wantProjectID: "current",
			want:          []string{"A100", "H100", "MI300X", "Tesla-V100", "h100"},
		},
		{
			name:          "explicit project and pools",
			options:       GPUModelOptions{ProjectName: ptr.To("other"), NodePools: []string{"second", "foreign"}},
			defaults:      []string{"first"},
			wantProjectID: "other-id",
			want:          []string{"A100", "Tesla-V100"},
		},
		{
			name:          "explicit default accelerator and label",
			options:       GPUModelOptions{Accelerator: "nvidia.com/gpu", DeviceLabelKey: "nvidia.com/gpu.product"},
			defaults:      []string{"second"},
			wantProjectID: "current",
			want:          []string{"A100", "Tesla-V100"},
		},
		{name: "fallback pool", wantProjectID: "current", want: []string{"L4"}},
		{name: "foreign pool skips inventory", options: GPUModelOptions{NodePools: []string{"foreign"}}, wantProjectID: "current"},
		{name: "custom resource", options: GPUModelOptions{Accelerator: "vendor.example/device"}},
		{
			name:    "custom resource with default label",
			options: GPUModelOptions{Accelerator: "vendor.example/device", DeviceLabelKey: "nvidia.com/gpu.product"},
		},
		{name: "custom label", options: GPUModelOptions{DeviceLabelKey: "vendor.example/model"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inventoryClient := cpmocks.NewMockNodepoolClient(gomock.NewController(t))
			if len(tc.want) > 0 {
				inventoryClient.EXPECT().GetNodepoolMinimalList(gomock.Any(), filter.NewBuilder().WithClusterID("cluster").StringList()).Return(inventory, nil)
			}
			service := gpuModelService{
				pools: inventoryClient,
				projects: projectLookup(func(_ context.Context, id string) (*orgapi.Project, error) {
					if tc.wantProjectID == "" || id != tc.wantProjectID {
						t.Fatalf("unexpected project lookup for %q", id)
					}
					return &orgapi.Project{DefaultNodePools: tc.defaults, Resources: resources}, nil
				}),
				resolveProjectID: func(name string) (string, error) {
					if name != "other" || tc.wantProjectID != "other-id" {
						t.Fatalf("unexpected project override %q", name)
					}
					return "other-id", nil
				},
			}
			got, err := service.list(context.Background(), "cluster", "current", tc.options)
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestGPUModelLookupFailures(t *testing.T) {
	denied := errors.New("access denied")
	for _, failure := range []string{"project resolution", "project details", "pool inventory"} {
		t.Run(failure, func(t *testing.T) {
			pools := cpmocks.NewMockNodepoolClient(gomock.NewController(t))
			service := gpuModelService{pools: pools}
			options := GPUModelOptions{}
			switch failure {
			case "project resolution":
				options.ProjectName = ptr.To("other")
				service.resolveProjectID = func(string) (string, error) { return "", denied }
			case "project details":
				service.projects = projectLookup(func(context.Context, string) (*orgapi.Project, error) { return nil, denied })
			case "pool inventory":
				resource := orgapi.Resources{}
				resource.SetNodePool(orgapi.ResourcesNodePool{Id: "p1", Name: ptr.To("default")})
				service.projects = projectLookup(func(context.Context, string) (*orgapi.Project, error) {
					return &orgapi.Project{Resources: []orgapi.Resources{resource}}, nil
				})
				pools.EXPECT().GetNodepoolMinimalList(gomock.Any(), filter.NewBuilder().WithClusterID("cluster").StringList()).Return(nil, denied)
			}

			models, err := service.list(context.Background(), "cluster", "current", options)
			if !errors.Is(err, denied) || len(models) != 0 {
				t.Fatalf("got models %v and error %v, want no models and access denied", models, err)
			}
		})
	}
}
