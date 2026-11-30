/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, type ComputedRef } from "vue";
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

export interface IUseDepartmentEditAccess {
  loadingEditAccess: ComputedRef<boolean>;
  loadEditAccess: () => Promise<void>;
  canEditDepartment: (department: IDepartmentScope) => boolean;
}

export function useDepartmentEditAccess(): IUseDepartmentEditAccess {
  const authStore = useAuthStore();
  const permissionStore = usePermissionStore();
  const updateScopes = ref<PermittedScopes>();
  const scopesUnavailable = ref(false);
  const scopesLoaded = ref(false);

  const hasUpdatePermission = (): boolean => permissionStore.hasPermission(ResourceType.Department, Action.Update);

  async function loadEditAccess(): Promise<void> {
    if (!hasUpdatePermission()) return;
    try {
      const scopes = await permissionService.getPermittedScopesForAction(ResourceType.Department, Action.Update);
      updateScopes.value = scopes[Action.Update];
      scopesUnavailable.value = false;
    } catch {
      scopesUnavailable.value = true;
    } finally {
      scopesLoaded.value = true;
    }
  }

  const loadingEditAccess = computed(() => hasUpdatePermission() && !scopesLoaded.value);

  // Without scopes, fall back to the global permission: the backend still rejects an edit out of scope.
  // Callers that act on the answer before the scopes arrive should wait for loadingEditAccess.
  function canEditDepartment(department: IDepartmentScope): boolean {
    if (!hasUpdatePermission()) return false;
    if (!scopesLoaded.value || scopesUnavailable.value) return true;
    return isDepartmentInScopes(updateScopes.value, department, authStore.currentUser.tenantId);
  }

  return { loadingEditAccess, loadEditAccess, canEditDepartment };
}
