/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package distributed

import (
	"context"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/extensions"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type Client struct {
	k8sClient client.Client
}

func NewClient(k8sClient client.Client) *Client {
	return &Client{
		k8sClient: k8sClient,
	}
}

func (c *Client) Get(ctx context.Context, extension extensions.Type) (*extensions.Extension, error) {
	runaiPublic, err := readRunaiPublic(ctx, c.k8sClient)
	if err != nil {
		return nil, fmt.Errorf("invalid workload: %w", err)
	}
	enabled, suspendable, err := c.get(runaiPublic, extension)
	if err != nil {
		return nil, err
	}
	return createExtensionStatus(extension, enabled, suspendable), nil
}

func (c *Client) get(runaiPublic *runv1.RunaiPublic, extension extensions.Type) (bool, bool, error) {
	enabled, _, suspendable, err := distributedJobAvailable(runaiPublic, extension.String())
	if err != nil {
		return false, false, err
	}
	return enabled, suspendable, nil
}

func (c *Client) List(ctx context.Context, extensionsGroup []extensions.Type) (extensions.Group, error) {
	group := make(extensions.Group, len(extensionsGroup))
	runaiPublic, err := readRunaiPublic(ctx, c.k8sClient)
	if err != nil {
		return nil, fmt.Errorf("invalid workload: %w", err)
	}
	for _, extension := range extensionsGroup {
		enabled, suspension, err := c.get(runaiPublic, extension)
		if err != nil {
			return nil, err
		}
		group[extension] = *createExtensionStatus(extension, enabled, suspension)
	}
	return group, nil
}

func createExtensionStatus(extension extensions.Type, enabled, suspendable bool) *extensions.Extension {
	capabilities := make(map[extensions.CapabilityType]bool, 1)
	capabilities[Suspension] = suspendable

	return &extensions.Extension{
		Type: extension,
		Status: extensions.Status{
			Enabled:      enabled,
			Capabilities: capabilities,
		},
	}
}
