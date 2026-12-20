/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import type { IRunaiWizardLayoutStep } from "./runai-wizard-layout.model";

/**
 * Tooltip texts for org unit forms (Projects & Departments)
 */
export enum EOrgUnitFormTooltip {
  ProjectCannotBeModified = "This can't be modified once a project has been created.",
  DepartmentScopeLockedV3 = "This can't be modified once a department has been created.",
  StepsDisabledUntilScopeComplete = "Complete the first step to enable the steps that follow",
  GpuQuotaAvailabilityProject = "Unassigned: The number of GPUs not assigned as quota to subordinate projects. Total: The total GPU quota assigned to the department in this node pool.",
  GpuQuotaAvailabilityDepartment = "Unassigned: The number of GPUs not assigned to subordinate projects. Total: The total number of GPUs assigned to the department in this node pool.",
  NodePoolsPriorityOrder = "Use the arrows to set the default order by which workloads are scheduled onto node pools. Workloads try the first (top) pool and then move to the next available one. Workload submitters can override this order.",
  NodePoolCpuQuotaDisabled = "To enable CPU quota, go to the node pool's form.",
  ProjectNodePoolCpuQuotaDisabled = "To enable CPU quota, go to the department's form.",
  NodePoolCpuQuotaDisabledNoPermission = "To enable CPU quota, contact your administrator.",
  NodePoolsPriorityOrderReadOnly = "The default order by which workloads are scheduled onto node pools. Workloads try the first (top) pool and then move to the next available one. Workload submitters can override this order.",
  NodePoolsReorderOnGpuStep = "To reorder node pools, go to the GPU allocation step",
  DepartmentAdministrators = "Department administrators can manage the department and its projects. Adding them here enables an access rule scoped to the department.",
  ProjectAdministrators = "Project administrators can manage the project. Adding them here enables an access rule scoped to the project.",
}

export const DEPARTMENT_ADMINISTRATOR_ROLE = "Department administrator";
export const PROJECT_ADMINISTRATOR_ROLE = "Project administrator";

/**
 * Save action types for form submission
 */
export enum ESaveOrgUnitAction {
  Close = "Close",
  Continue = "Continue",
  Save = "Save",
}
/**
 * Interface for save event payload
 */
export interface ISaveOrgUnitPayload<T> {
  project?: T;
  department?: T;
  action: ESaveOrgUnitAction;
  onComplete?: () => void;
  onError?: () => void;
  // Runs once a save succeeds and before the page moves on, so follow-up requests finish first.
  // Rejecting keeps the page open (no navigation) so the form can offer a retry.
  onSaved?: (saved: T) => Promise<void>;
}

export enum EStepNames {
  ScopeName = "scope-name",
  GpuQuota = "gpu-quota",
  OverQuota = "over-quota",
  CPUQuota = "cpu-quota",
  SchedulingRules = "scheduling-rules",
  AccessRules = "access-rules",
  Projects = "projects",
}

export const DEPARTMENT_FORM_WIZARD_STEPS: IRunaiWizardLayoutStep[] = [
  { name: EStepNames.ScopeName, title: "Cluster & name", done: false, disabled: false, editTitle: "Description" },
  { name: EStepNames.GpuQuota, title: "GPU quota", done: false, disabled: true, editTitle: "GPU quota" },
  { name: EStepNames.OverQuota, title: "GPU over quota", done: false, disabled: true, editTitle: "GPU over quota" },
  { name: EStepNames.CPUQuota, title: "CPU quota", done: false, disabled: true, editTitle: "CPU quota" },
  {
    name: EStepNames.SchedulingRules,
    title: "Scheduling rules",
    done: false,
    disabled: true,
    editTitle: "Scheduling rules",
  },
  { name: EStepNames.AccessRules, title: "Access rules", done: false, disabled: true, editTitle: "Access rules" },
];

export const DEPARTMENT_FORM_V3_WIZARD_STEPS: IRunaiWizardLayoutStep[] = [
  { name: EStepNames.ScopeName, title: "Cluster & name", done: false, disabled: false, editTitle: "Description" },
  { name: EStepNames.GpuQuota, title: "GPU allocation", done: false, disabled: true, editTitle: "GPU allocation" },
  { name: EStepNames.CPUQuota, title: "CPU allocation", done: false, disabled: true, editTitle: "CPU allocation" },
  { name: EStepNames.Projects, title: "Projects", done: false, disabled: true, editTitle: "Projects" },
  {
    name: EStepNames.SchedulingRules,
    title: "Scheduling rules",
    done: false,
    disabled: true,
    editTitle: "Scheduling rules",
  },
  { name: EStepNames.AccessRules, title: "Access rules", done: false, disabled: true, editTitle: "Access rules" },
];

export const PROJECT_FORM_V3_WIZARD_STEPS: IRunaiWizardLayoutStep[] = [
  { name: EStepNames.ScopeName, title: "Department & name", done: false, disabled: false, editTitle: "Description" },
  { name: EStepNames.GpuQuota, title: "GPU allocation", done: false, disabled: true, editTitle: "GPU allocation" },
  { name: EStepNames.CPUQuota, title: "CPU allocation", done: false, disabled: true, editTitle: "CPU allocation" },
  {
    name: EStepNames.SchedulingRules,
    title: "Scheduling rules",
    done: false,
    disabled: true,
    editTitle: "Scheduling rules",
  },
  { name: EStepNames.AccessRules, title: "Access rules", done: false, disabled: true, editTitle: "Access rules" },
];

export const ORG_UNIT_STACKED_BAR_CHART_COLORS = {
  blue9: "#1565C0",
  blue5: "#42A5F5",
  blue2: "#BBDEFB",
};

/**
 * Node pool total resources from cluster telemetry.
 * Used for department quota validation against node pool totals.
 */
export interface INodePoolTotals {
  [nodePoolName: string]: {
    cpuCores: number;
    memoryBytes: number;
    totalGpus: number;
  };
}
