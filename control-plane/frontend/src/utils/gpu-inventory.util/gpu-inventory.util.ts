/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { NodepoolSortFilterFields, type NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { Resources } from "@/swagger-models/org-unit-service-client";
import { filterUtil } from "@/utils/filter.util/filter.util";

const NODE_POOL_PAGE_SIZE = 500;

export async function loadGpuPools(
  clusterId: string | undefined,
  resources?: Resources[],
  isCurrent: () => boolean = () => true,
): Promise<NodepoolMinimal[]> {
  const poolIds = resources && new Set(resources.map(({ nodePool }) => nodePool?.id));
  if (poolIds?.size === 0) return [];

  const filters = clusterId
    ? [filterUtil.getEqualsFilterString(NodepoolSortFilterFields.ClusterId, clusterId)]
    : undefined;
  const pools: NodepoolMinimal[] = [];
  for (let offset = 0; isCurrent(); offset += NODE_POOL_PAGE_SIZE) {
    const page = await clusterService.getNodepoolsMinimal(filters, undefined, undefined, offset, NODE_POOL_PAGE_SIZE);
    pools.push(...(poolIds ? page.filter((pool) => poolIds.has(pool.id)) : page));
    if (page.length < NODE_POOL_PAGE_SIZE) break;
  }
  return pools;
}

export function gpuTypesForPools(pools: NodepoolMinimal[]): string[] {
  return [...new Set(pools.flatMap((pool) => pool.gpuTypes?.map((gpu) => gpu.type) ?? []))].sort();
}
