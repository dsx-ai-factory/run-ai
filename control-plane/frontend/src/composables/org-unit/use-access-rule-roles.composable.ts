/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */
import { computed } from "vue";
import { useRoleStore } from "@/stores/role.store";
import { usePermissionStore } from "@/stores/permissions.store/index";
import { rolesService } from "@/services/control-plane/rbac/roles.service/roles.service";
import { Action, PermissionAction, ResourceType, type Role } from "@/swagger-models/authorization-client/index";
import type { ISelectOption } from "@/models/global.model";
import { errorMessages } from "@/common/error-message.constant";

export function isOrgUnitAdministratorRole(role: Role, defaultRole: string): boolean {
  if (role.name === defaultRole) return true;
  return (
    role.custom &&
    role.permissions.some(
      (permission) =>
        permission.resourceType === ResourceType.Project && permission.actions.includes(PermissionAction.Update),
    )
  );
}

// Only the roles the signed-in user is allowed to assign, not every role in the system.
export function useAccessRuleRoles(isOffered: (role: Role) => boolean = () => true) {
  const roleStore = useRoleStore();
  const permissionStore = usePermissionStore();
  const canReadRoles = computed(() => permissionStore.hasPermission(ResourceType.Roles, Action.Read));
  const canAssignRoles = computed(
    () => canReadRoles.value && permissionStore.hasPermission(ResourceType.AccessRules, Action.Create),
  );
  const roleOptions = computed<ISelectOption[]>(() =>
    canReadRoles.value
      ? rolesService.toSelectOptions(
          roleStore.roleList.filter(
            (role) =>
              role.effectiveEnabled !== false &&
              isOffered(role) &&
              rolesService.isPermittedRole(role, permissionStore.permissionsList),
          ),
        )
      : [],
  );
  // The Roles page can leave a search-filtered list in the store, so this always reloads the full list.
  async function loadRoles() {
    if (canReadRoles.value) await roleStore.loadRoles();
  }
  function validateRole(option: ISelectOption | null | undefined): boolean | string {
    if (!option) return errorMessages.ROLE_TYPE_NOT_EMPTY;
    return (
      (canAssignRoles.value && roleOptions.value.some((role) => role.value === option.value)) ||
      "You cannot assign this role."
    );
  }
  return {
    roleOptions,
    canReadRoles,
    canAssignRoles,
    loadRoles,
    validateRole,
    loading: computed(() => roleStore.loading),
  };
}
