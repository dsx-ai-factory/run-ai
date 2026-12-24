/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { ref, type InjectionKey } from "vue";
import type { INodePoolSummaryResources } from "@/models/node-pool.model";
import type { Nodepool } from "@/swagger-models/cluster-service-client";

export function createNodePoolWizardState() {
  return { pool: ref<Nodepool>(), resources: ref<INodePoolSummaryResources>() };
}

export const nodePoolWizardStateKey: InjectionKey<ReturnType<typeof createNodePoolWizardState>> =
  Symbol("nodePoolWizardState");
