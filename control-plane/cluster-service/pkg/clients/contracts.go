/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package clients

import (
	"context"

	"github.com/google/uuid"
)

type ClusterVersionGetter interface {
	GetClusterVersion(ctx context.Context, tenantId int32, clusterId uuid.UUID) (string, error)
}
