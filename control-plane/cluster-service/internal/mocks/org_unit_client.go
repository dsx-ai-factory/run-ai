/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mocks

import (
	"context"

	org_unit_client "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/structs"
)

// The integration stack has no org-unit-service to initialize the default department.
type OrgUnitClient struct {
	org_unit_client.IOrgUnitClient
}

func (OrgUnitClient) DefaultNodePoolCreated(context.Context, string, string, structs.NodePoolCapabilities) error {
	return nil
}
