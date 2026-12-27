/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, type ComputedRef } from "vue";
import { useQuasar } from "quasar";
import { alertUtil } from "@/utils/alert.util";
import { permissionService } from "@/services/authorization/permission.service/permission.service";
import { useAuthStore } from "@/stores/auth.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { Action, ResourceType, type PermittedScopes } from "@/swagger-models/authorization-client/index";

export interface IDepartmentScope {
  id: string;
  clusterId?: string;
}

// Permitted scopes list the scopes of the user's access rules, not every department they reach,
// so a department is covered by a rule on itself or on any of its ancestors.
export function isDepartmentInScopes(
  scopes: PermittedScopes | undefined,
  department: IDepartmentScope,
  tenantId?: number | null,
): boolean {
  if (!scopes) return false;
  return (
    !!scopes.system ||
    (tenantId != null && !!scopes.tenants?.includes(String(tenantId))) ||
    (!!department.clusterId && !!scopes.clusters?.includes(department.clusterId)) ||
    !!scopes.departments?.includes(department.id)
  );
}

export interface IProjectScope {
  id?: string;
  parentId?: string;
  clusterId?: string;
}

// Without an id, asks whether every project of the parent department is covered.
export function isProjectInScopes(
  scopes: PermittedScopes | undefined,
  project: IProjectScope,
  tenantId?: number | null,
): boolean {
  if (!scopes) return false;
  return (
    !!scopes.system ||
    (tenantId != null && !!scopes.tenants?.includes(String(tenantId))) ||
    (!!project.clusterId && !!scopes.clusters?.includes(project.clusterId)) ||
    (!!project.parentId && !!scopes.departments?.includes(project.parentId)) ||
    (!!project.id && !!scopes.projects?.includes(project.id))
  );
}

export interface IUseDepartmentEditAccess {
  loadingEditAccess: ComputedRef<boolean>;
  loadEditAccess: () => Promise<boolean>;
  canEditDepartment: (department: IDepartmentScope) => boolean;
}

export interface IDepartmentEditAccessOptions {
  onRetried?: () => void;
}

export const EDIT_ACCESS_ERROR = "Couldn't check your edit access. Departments are shown in review mode.";

export function useDepartmentEditAccess(options: IDepartmentEditAccessOptions = {}): IUseDepartmentEditAccess {
  const $q = useQuasar();
  const authStore = useAuthStore();
  const permissionStore = usePermissionStore();
  const updateScopes = ref<PermittedScopes>();
  const scopesFailed = ref(false);
  const scopesLoaded = ref(false);

  const hasUpdatePermission = (): boolean => permissionStore.hasPermission(ResourceType.Department, Action.Update);

  const retry = async (): Promise<void> => {
    if (await loadEditAccess()) options.onRetried?.();
  };

  async function loadEditAccess(): Promise<boolean> {
    if (!hasUpdatePermission()) return true;
    try {
      const scopes = await permissionService.getPermittedScopesForAction(ResourceType.Department, Action.Update);
      updateScopes.value = scopes[Action.Update];
      scopesFailed.value = false;
      return true;
    } catch {
      scopesFailed.value = true;
      $q.notify(
        alertUtil.getError(EDIT_ACCESS_ERROR, {
          timeout: 0,
          actions: [
            { label: "Retry", color: "white", handler: retry },
            { icon: "ph-bold ph-x", color: "white", flat: true, round: true, size: "sm" },
          ],
        }),
      );
      return false;
    } finally {
      scopesLoaded.value = true;
    }
  }

  const loadingEditAccess = computed(() => hasUpdatePermission() && !scopesLoaded.value);

  // Before the scopes arrive, callers show a loading state; once known, an unknown scope means review only,
  // so nobody edits a department only to have Save rejected.
  function canEditDepartment(department: IDepartmentScope): boolean {
    if (!hasUpdatePermission() || scopesFailed.value) return false;
    if (!scopesLoaded.value) return true;
    return isDepartmentInScopes(updateScopes.value, department, authStore.currentUser.tenantId);
  }

  return { loadingEditAccess, loadEditAccess, canEditDepartment };
}
