/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { computed, ref, type Ref } from "vue";
import { useQuasar } from "quasar";
import { usePermissionStore } from "@/stores/permissions.store";
import { isOrgUnitAdministratorRole } from "@/composables/org-unit/use-access-rule-roles.composable";
import {
  AccessRulesSortFilterFields,
  Action,
  ResourceType,
  type AccessRule,
  type AccessRulesBatchCreateResponse,
  type Role,
} from "@/swagger-models/authorization-client";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import { rolesService } from "@/services/control-plane/rbac/roles.service/roles.service";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { ErrorAlert } from "@/utils/error-alert.util";
import { alertUtil } from "@/utils/alert.util/alert.util";
import type {
  IAdministratorsScope,
  OrgUnitAdministratorsFields,
} from "@/components/org-unit/v2/common/org-unit-administrators-fields";

interface IUseOrgUnitAdministratorsOptions {
  scopeType: IAdministratorsScope["scopeType"];
  administratorRole: string;
  administratorsRef: Ref<InstanceType<typeof OrgUnitAdministratorsFields> | null>;
  currentId: () => string | undefined;
  isNew: boolean;
  isReadOnly: () => boolean;
  isSubmitting: () => boolean;
}

export function useOrgUnitAdministrators(options: IUseOrgUnitAdministratorsOptions) {
  const $q = useQuasar();
  const permissionStore = usePermissionStore();
  const { scopeType, administratorRole, administratorsRef } = options;

  const accessRulesCount = ref(0);
  const savedAdministrators = ref<AccessRule[]>([]);
  const pendingAdministratorsCount = ref(0);
  const hasUnsavedAdministrators = ref(false);
  const isAdministratorsCountKnown = ref(options.isNew);
  const administratorsCount = computed(() =>
    isAdministratorsCountKnown.value ? savedAdministrators.value.length + pendingAdministratorsCount.value : undefined,
  );

  const canReadAccessRules = (): boolean => permissionStore.hasPermission(ResourceType.AccessRules, Action.Read);

  const loadAccessRulesCount = async (id: string): Promise<void> => {
    if (!canReadAccessRules()) return;
    try {
      const filterBy = [filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeId, id)];
      accessRulesCount.value = await accessRuleService.getAccessRulesCount(filterBy);
    } catch (error) {
      if (!options.isReadOnly()) {
        $q.notify(new ErrorAlert({ generalMessage: "Failed to fetch access rules count" }).getNotification(error));
      }
      accessRulesCount.value = 0;
    }
  };

  // Loads can overlap (mount, then quick rule changes), so only the latest response is applied.
  let administratorsRequest = 0;
  // Read from the API rather than the role store, which can hold a search-filtered subset from the Roles page.
  let allRolesRequest: Promise<Role[]> | null = null;

  const loadAllRoles = (): Promise<Role[]> => {
    allRolesRequest ??= rolesService.list().catch((error) => {
      allRolesRequest = null;
      throw error;
    });
    return allRolesRequest;
  };

  const loadAdministrators = async (id: string): Promise<void> => {
    const request = ++administratorsRequest;
    if (!canReadAccessRules()) {
      savedAdministrators.value = [];
      isAdministratorsCountKnown.value = false;
      return;
    }
    const filterBy = [
      filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeType, scopeType),
      filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeId, id),
    ];
    const canReadRoles = permissionStore.hasPermission(ResourceType.Roles, Action.Read);
    try {
      const [roles, rules] = await Promise.all([
        canReadRoles ? loadAllRoles().catch(() => null) : null,
        accessRuleService.getAllAccessRules(filterBy),
      ]);
      if (request !== administratorsRequest) return;
      const administratorRoleIds = new Set(
        (roles ?? []).filter((role) => isOrgUnitAdministratorRole(role, administratorRole)).map(({ id }) => id),
      );
      savedAdministrators.value = rules.filter(
        (rule) => rule.roleName === administratorRole || administratorRoleIds.has(rule.roleId),
      );
      // Without the roles, custom administrator roles can't be told apart, so the count isn't reliable.
      isAdministratorsCountKnown.value = roles !== null;
    } catch {
      if (request !== administratorsRequest) return;
      savedAdministrators.value = [];
      isAdministratorsCountKnown.value = false;
    }
  };

  const reloadCounts = async (id: string): Promise<void> => {
    await Promise.all([loadAccessRulesCount(id), loadAdministrators(id)]);
  };

  // Rejects when some administrators couldn't be saved, which keeps the page open on Step 1 for a retry.
  const saveAdministrators = async (
    saved: { id?: string; clusterId: string },
    { refreshCounts }: { refreshCounts: boolean },
  ): Promise<void> => {
    if (!administratorsRef.value?.hasPendingAdministrators) return;
    const scopeId = saved.id as string;
    try {
      await administratorsRef.value.save({ scopeId, scopeType, clusterId: saved.clusterId });
      $q.notify(alertUtil.getSuccess("Administrator saved"));
    } catch (error) {
      $q.notify(alertUtil.getError("Administrator couldn't be saved"));
      await reloadCounts(scopeId);
      throw error;
    }
    if (refreshCounts) await reloadCounts(scopeId);
  };

  const isAdministratorsValid = (): boolean => administratorsRef.value?.validate().valid ?? true;

  const deletingAdministrators = new Set<number>();

  const deleteAdministrator = async (rule: AccessRule): Promise<void> => {
    const id = options.currentId();
    if (!id || options.isSubmitting() || deletingAdministrators.has(rule.id)) return;
    deletingAdministrators.add(rule.id);
    try {
      await accessRuleService.deleteAccessRule(rule.id);
      $q.notify(alertUtil.getSuccess("Access rule deleted"));
      savedAdministrators.value = savedAdministrators.value.filter(({ id: ruleId }) => ruleId !== rule.id);
    } catch (error) {
      $q.notify(new ErrorAlert({ generalMessage: "Failed to delete access rule" }).getNotification(error));
      return;
    } finally {
      deletingAdministrators.delete(rule.id);
    }
    await reloadCounts(id);
  };

  // The Access rules step can add or remove administrator rules too, so the summary reloads them.
  const handleAccessRulesCreated = (createdAccessRules: AccessRulesBatchCreateResponse): void => {
    accessRulesCount.value += createdAccessRules?.succeeded?.length ?? 0;
    const id = options.currentId();
    if (id) loadAdministrators(id);
  };

  const handleAccessRuleDeleted = (): void => {
    accessRulesCount.value = Math.max(0, accessRulesCount.value - 1);
    const id = options.currentId();
    if (id) loadAdministrators(id);
  };

  return {
    accessRulesCount,
    savedAdministrators,
    pendingAdministratorsCount,
    hasUnsavedAdministrators,
    administratorsCount,
    loadAdministrators,
    reloadCounts,
    saveAdministrators,
    isAdministratorsValid,
    deleteAdministrator,
    handleAccessRulesCreated,
    handleAccessRuleDeleted,
  };
}
