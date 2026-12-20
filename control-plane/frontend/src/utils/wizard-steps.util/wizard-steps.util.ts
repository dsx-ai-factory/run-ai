/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import type { ISelectOption } from "@/models/global.model";
import {
  DEPARTMENT_FORM_V3_WIZARD_STEPS,
  EStepNames,
  PROJECT_FORM_V3_WIZARD_STEPS,
} from "@/models/org-unit-forms.model";
import { Action, ResourceType } from "@/swagger-models/authorization-client";

export interface INodepoolCapabilities {
  cpuQuota?: boolean;
  quota?: boolean;
}

export interface IStepFilterContext {
  nodepoolCapabilities?: INodepoolCapabilities;
  hasPermission?: (resourceType: ResourceType, action: Action) => boolean;
}

/**
 * Filters org unit wizard steps based on nodepool capabilities and permissions
 *
 * @param steps - Array of wizard steps to filter
 * @param context - Filtering context containing capabilities and permission checker
 * @returns Filtered array of steps
 *
 * @example
 * ```ts
 * const filtered = filterOrgUnitSteps(DEPARTMENT_FORM_WIZARD_STEPS, {
 *   nodepoolCapabilities: { cpuQuota: true, quota: false },
 *   hasPermission: (r, a) => permissionStore.hasPermission(r, a),
 * });
 * ```
 */
export function filterOrgUnitSteps(
  steps: IRunaiWizardLayoutStep[],
  context: IStepFilterContext,
): IRunaiWizardLayoutStep[] {
  return steps.filter((step) => {
    if (step.name === EStepNames.CPUQuota && !context.nodepoolCapabilities?.cpuQuota) {
      return false;
    }
    if (step.name === EStepNames.GpuQuota && !context.nodepoolCapabilities?.quota) {
      return false;
    }
    if (step.name === EStepNames.AccessRules && context.hasPermission) {
      return context.hasPermission(ResourceType.AccessRules, Action.Read);
    }
    return true;
  });
}

/**
 * The V3 department form shows GPU quota in every scheduling mode, not only when a node pool has quota on.
 */
export function filterDepartmentFormV3Steps(context: IStepFilterContext): IRunaiWizardLayoutStep[] {
  return filterOrgUnitSteps(DEPARTMENT_FORM_V3_WIZARD_STEPS, {
    ...context,
    nodepoolCapabilities: { cpuQuota: !!context.nodepoolCapabilities?.cpuQuota, quota: true },
  });
}

/**
 * The V3 project form shows GPU allocation in every scheduling mode, as the V3 department form does.
 */
export function filterProjectFormV3Steps(context: IStepFilterContext): IRunaiWizardLayoutStep[] {
  return filterOrgUnitSteps(PROJECT_FORM_V3_WIZARD_STEPS, {
    ...context,
    nodepoolCapabilities: { cpuQuota: !!context.nodepoolCapabilities?.cpuQuota, quota: true },
  });
}

/**
 * Converts wizard steps to select options format (label/value)
 *
 * @param steps - Array of wizard steps
 * @returns Array of select options
 */
export function stepsToSelectOptions(steps: IRunaiWizardLayoutStep[]): ISelectOption[] {
  return steps.map((step) => ({
    label: step.editTitle ?? step.title,
    value: step.name,
  }));
}
