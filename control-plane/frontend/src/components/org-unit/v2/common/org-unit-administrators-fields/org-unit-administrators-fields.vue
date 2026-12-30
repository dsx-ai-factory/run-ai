<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div class="org-unit-administrators-fields">
    <runai-section-title flat class="administrator-title" :title="title" :tooltip-text="tooltip" />
    <template v-if="existingAdministrators.length">
      <div class="existing-administrators">
        <card-item
          v-for="rule in existingAdministrators"
          :key="rule.id"
          tight-spacing
          delete-button-tooltip="Delete administrator"
          :disabled-delete-button="disable"
          :permission-config="{ resourceType: ResourceType.AccessRules, action: Action.Delete }"
          :aid="`existing-administrator-${rule.id}`"
          @delete="emit('delete-existing', rule)"
        >
          <template #summary>
            <div class="existing-administrator row items-center no-wrap">
              <runai-ellipsis-text-with-tooltip
                class="existing-administrator-col text-b-subtitle2"
                :text="`Role: ${rule.roleName}`"
              />
              <runai-ellipsis-text-with-tooltip
                class="existing-administrator-col text-b-subtitle2"
                :text="`Subject: ${accessRuleUtil.formatSubject(rule)}`"
              />
            </div>
          </template>
        </card-item>
      </div>
      <q-separator />
    </template>
    <div v-if="administrator" class="administrator-rule">
      <runai-btn
        icon-button
        aid="remove-administrator"
        :icon="closeIcon"
        size="sm"
        tooltip="Remove administrator"
        class="remove-administrator"
        aria-label="Remove administrator"
        :disable="disable"
        @click="removeAdministrator"
      />
      <runai-select
        v-model="subject"
        :options="subjectOptions"
        :rules="[requiredSubject]"
        hide-bottom-space
        label="Subject"
        class="subject-select"
        aid="administrator-subject-type"
        :disable="disable"
        @update:model-value="onSubjectTypeChange"
      />
      <subject-addable-multi-select
        v-if="subject && subject.value !== SubjectTypeExtended.AllAuthenticatedUsers"
        :subject-type="subject"
        :disable="disable"
        :selected-subjects-options="subjects"
        @update:selected-subjects="subjects = $event"
        @add-subject="subjects = [...subjects, $event]"
      />
      <runai-select
        v-model="role"
        :options="roleOptions"
        :rules="[validateRole]"
        :loading="rolesLoading"
        :disable="disable || !canAssignRoles || rolesLoading || !!rolesError"
        label="Role"
        class="role-select"
        aid="administrator-role"
      />
      <p v-if="rolesError" role="alert" class="text-negative">
        {{ rolesError }} <runai-btn aid="retry-administrator-roles" flat label="Retry" @click="loadRoleOptions" />
      </p>
      <p v-if="validationMessage" role="alert" class="text-negative administrators-validation">
        {{ validationMessage }}
      </p>
    </div>
    <runai-btn
      v-else
      flat
      color="primary"
      :icon="addIcon"
      label="Administrator"
      class="add-administrator"
      aid="add-administrator"
      :disable="disable || !canAddAdministrator"
      :disabled-tooltip="canAddAdministrator ? undefined : NO_ADMINISTRATOR_ROLE_TOOLTIP"
      @click="administrator = true"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { isOrgUnitAdministratorRole, useAccessRuleRoles } from "@/composables/org-unit/use-access-rule-roles.composable";
import { useAuthStore } from "@/stores/auth.store/index";
import { errorMessages } from "@/common/error-message.constant";
import { extractErrorMessages } from "@/utils/error-alert.util/index";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import type { AccessRule, ScopeType, SubjectType } from "@/swagger-models/authorization-client/index";
import { Action, ResourceType, SubjectTypeExtended } from "@/swagger-models/authorization-client/index";
import { CardItem } from "@/components/common/card-item";
import { RunaiEllipsisTextWithTooltip } from "@/components/common/runai-ellipsis-text-with-tooltip";
import { accessRuleUtil } from "@/utils/rbac.util/access-rule.util/access-rule.util";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { RunaiSectionTitle } from "@/components/common/runai-section-title/index";
import { RunaiSelect } from "@/components/common/runai-select/index";
import { SubjectAddableMultiSelect } from "@/components/rbac/common/subject-addable-multi-select/index";
import { subjectTypeOptions, subjectTypeOptionsWithSSO } from "@/models/access-rule.model/index";
import type { ISelectOption } from "@/models/global.model";
import { runaiIcons, toQuasarIconName } from "@/plugins/runai-icons.catalog";

export interface IAdministratorsScope {
  scopeId: string;
  scopeType: typeof ScopeType.Department | typeof ScopeType.Project;
  clusterId: string;
}

export interface IAdministratorsValidation {
  valid: boolean;
  message?: string;
}

export interface Props {
  title: string;
  tooltip: string;
  defaultRole: string;
  disable?: boolean;
  existingAdministrators?: AccessRule[];
}

const props = withDefaults(defineProps<Props>(), { disable: false, existingAdministrators: () => [] });

const emit = defineEmits<{
  "update:count": [count: number];
  "update:has-unsaved": [hasUnsaved: boolean];
  "delete-existing": [rule: AccessRule];
}>();

const addIcon = toQuasarIconName(runaiIcons.action.add);
const closeIcon = toQuasarIconName(runaiIcons.action.close);
const administrator = ref(false);
const authStore = useAuthStore();
const subjectOptions = computed(() => (authStore.isSSO ? subjectTypeOptionsWithSSO : subjectTypeOptions));
const defaultSubject = () => subjectOptions.value.find((option) => option.value === SubjectTypeExtended.User) ?? null;
const subject = ref<ISelectOption | null>(defaultSubject());
const subjects = ref<ISelectOption[]>([]);
const {
  roleOptions,
  canAssignRoles,
  loadRoles,
  validateRole,
  loading: rolesLoading,
} = useAccessRuleRoles((role) => isOrgUnitAdministratorRole(role, props.defaultRole));
const role = ref<ISelectOption | null>(null);
const rolesError = ref("");
const NO_ADMINISTRATOR_ROLE_TOOLTIP = "You don’t have permission to perform this action";
const canAddAdministrator = computed(
  () => canAssignRoles.value && (rolesLoading.value || !!rolesError.value || roleOptions.value.length > 0),
);
const validationMessage = ref("");

const isAllAuthenticatedUsers = computed(() => subject.value?.value === SubjectTypeExtended.AllAuthenticatedUsers);

// Subjects that already hold the selected role here are listed above, so they aren't added or counted again.
const isAlreadyAdministrator = (subjectId: string): boolean =>
  props.existingAdministrators.some(
    (rule) =>
      rule.subjectType === subject.value?.value &&
      rule.subjectId === subjectId &&
      rule.roleId === Number(role.value?.value),
  );

const pendingSubjects = computed(() =>
  subjects.value.filter((selected) => !isAlreadyAdministrator(String(selected.value))),
);

const unsavedCount = computed(() => {
  if (!administrator.value) return 0;
  if (isAllAuthenticatedUsers.value) return 1;
  return pendingSubjects.value.length;
});

// Counts only what a save would still create, so a parent can add it to the administrators already saved.
// A destroyed card creates nothing, so it reports nothing left on its way out.
const count = computed(() => (role.value ? unsavedCount.value : 0));

watch(count, (value) => emit("update:count", value), { immediate: true });
watch([subject, subjects, role, administrator], () => (validationMessage.value = ""));
watch(
  () => unsavedCount.value > 0,
  (hasUnsaved) => emit("update:has-unsaved", hasUnsaved),
  { immediate: true },
);
onBeforeUnmount(() => {
  emit("update:count", 0);
  emit("update:has-unsaved", false);
});

function onSubjectTypeChange(): void {
  subjects.value = [];
}

const defaultRoleOption = () => roleOptions.value.find((option) => option.label === props.defaultRole) ?? null;
watch(
  roleOptions,
  () => {
    if (!role.value) role.value = defaultRoleOption();
  },
  { immediate: true },
);

const requiredSubject = (value: ISelectOption | null) => !!value || errorMessages.SUBJECT_NOT_EMPTY;

async function loadRoleOptions(): Promise<void> {
  rolesError.value = "";
  try {
    await loadRoles();
  } catch {
    rolesError.value = "Could not load roles.";
  }
}

onMounted(loadRoleOptions);

function checkValidity(): IAdministratorsValidation {
  if (!administrator.value) return { valid: true };
  if (!canAssignRoles.value || rolesLoading.value || rolesError.value || validateRole(role.value) !== true) {
    return { valid: false };
  }
  if (!isAllAuthenticatedUsers.value && !subjects.value.length) {
    return { valid: false, message: "Select at least one subject." };
  }
  return { valid: true };
}

function validate(): IAdministratorsValidation {
  const result = checkValidity();
  validationMessage.value = result.message ?? "";
  return result;
}

async function save(scope: IAdministratorsScope): Promise<void> {
  if (!administrator.value || !role.value || !subject.value) return;
  const rule = { ...scope, roleId: Number(role.value.value) };
  if (isAllAuthenticatedUsers.value) {
    await accessRuleService.createAuthenticatedUsersAccessRule(rule);
    reset();
    return;
  }
  const failures: string[] = [];
  const failedIds = new Set<string>();
  for (const selected of pendingSubjects.value) {
    const subjectId = String(selected.value);
    try {
      await accessRuleService.createAccessRule({ ...rule, subjectId, subjectType: subject.value.value as SubjectType });
    } catch (error) {
      failedIds.add(subjectId);
      failures.push(`${subjectId}: ${extractErrorMessages(error, "unknown error").join(" ")}`);
    }
  }
  if (failures.length) {
    // Saved subjects become existing administrators, so only the failed ones stay selected for a retry.
    subjects.value = subjects.value.filter((selected) => failedIds.has(String(selected.value)));
    throw new Error(`Couldn't add as administrator: ${failures.join("; ")}`);
  }
  reset();
}

// The rule's values outlive its card, so adding it again would otherwise bring back what was removed.
function removeAdministrator(): void {
  administrator.value = false;
  subjects.value = [];
  subject.value = defaultSubject();
  role.value = defaultRoleOption();
}

function reset(): void {
  administrator.value = false;
  subjects.value = [];
}

defineExpose({ validate, save, reset, hasPendingAdministrators: computed(() => unsavedCount.value > 0) });
</script>

<style scoped lang="scss">
.existing-administrators {
  padding: var(--space-m) 0;
}

.existing-administrator {
  padding-right: 32px;
}

.existing-administrator-col {
  flex: 1 1 0;
  min-width: 0;
  margin-top: var(--space-2xs);
  padding-right: 12px;
}

.administrators-validation {
  margin: var(--space-s) 0 0;
}

.administrator-rule {
  position: relative;
  box-shadow: inset 0 0 0 1px var(--border-subtle);
  padding: var(--space-m);
  margin-top: var(--org-unit-field-gap, var(--space-xl));

  .subject-select,
  .role-select {
    width: 250px;
    max-width: 100%;
  }

  .subject-addable-multi-select {
    margin: var(--org-unit-field-gap, var(--space-xl)) 0;
    width: 100%;
  }

  :deep(.q-field:not(.q-field--float) .q-field__label) {
    height: auto;
    min-height: 21px;
    font-size: 14px;
    line-height: 21px;
  }

  :deep(.q-field--float .q-field__label) {
    top: 0;
    height: auto;
    min-height: 17px;
    transform: none;
    font-size: 12px;
    line-height: 16.8px;
  }

  .subject-addable-multi-select :deep(.q-field__label) {
    transition-property: top, font-size, line-height, max-width;
  }

  .subject-select + .role-select {
    margin-block-start: var(--space-2xl);
  }

  // runai-btn renders more than one root node, so scoped classes don't reach its button.
  :deep(.remove-administrator) {
    position: absolute;
    top: var(--space-m);
    right: var(--space-m);
    width: 32px;
    height: 32px;
    min-width: 32px;
    min-height: 32px;
    padding: 0;
  }
}

.org-unit-administrators-fields :deep(.add-administrator) {
  margin-top: var(--org-unit-field-gap, var(--space-xl));
  height: 38px;
  min-height: 38px;
  padding: 0 var(--space-s);

  .q-icon {
    width: var(--icon-size-default);
    height: var(--icon-size-default);
    font-size: var(--icon-size-default);
    margin-right: var(--space-s);
  }
}
</style>
