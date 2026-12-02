<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <runai-base-dialog
    :model-value="true"
    custom-class="scheduling-new-department scheduling-new-project"
    size="width-lg"
    :is-modal-persistent="saving"
    :hide-x="saving"
    @close="!saving && emit('close')"
  >
    <template #header>New Project</template>
    <template #body>
      <q-form ref="form" class="new-department-form" @submit.prevent="createProject">
        <fieldset :disabled="fieldsDisabled" class="department-fields">
          <p>The project will be created under this department, in the following cluster</p>
          <q-input
            :model-value="clusterName || clusterId"
            label="Cluster"
            readonly
            stack-label
            class="department-cluster"
          />
          <scheduling-department-name-fields
            v-model:department-name="name"
            v-model:description="description"
            :cluster-id="clusterId"
            :entity="EOrgUnitSchedulingEntity.Project"
          />
          <project-namespace-section
            class="project-namespace"
            :project-name="name"
            :namespace="namespace"
            @update:namespace="namespace = $event"
            @is-invalid="namespaceInvalid = $event"
          />
          <org-unit-administrators-fields
            ref="administratorsRef"
            title="Set the project administrator(s)"
            :tooltip="EOrgUnitFormTooltip.ProjectAdministrators"
            :default-role="PROJECT_ADMINISTRATOR_ROLE"
            :disable="fieldsDisabled"
          />
        </fieldset>
      </q-form>
    </template>
    <template #footer-left>
      <p v-if="saveError" class="text-negative department-save-error" role="alert">{{ saveError }}</p>
    </template>
    <template #footer
      ><runai-btn
        aid="cancel-new-project"
        flat
        color="primary"
        label="Cancel"
        :disable="saving"
        @click="emit('close')" /><runai-btn
        color="primary"
        :label="createdProject ? 'Retry role assignments' : 'Create project'"
        aid="create-project"
        :loading="saving"
        :disable="!canCreateProject"
        @click="createProject"
    /></template>
  </runai-base-dialog>
</template>
<script setup lang="ts">
import { computed, ref } from "vue";
import { QForm, useQuasar } from "quasar";
import { alertUtil } from "@/utils/alert.util";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { usePermissionStore } from "@/stores/permissions.store/index";
import { useAuthStore } from "@/stores/auth.store/index";
import { Action, ResourceType, ScopeType } from "@/swagger-models/authorization-client/index";
import type { Project } from "@/swagger-models/org-unit-service-client/index";
import { extractErrorMessages } from "@/utils/error-alert.util/index";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog/index";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { SchedulingDepartmentNameFields } from "@/components/node-pools/scheduling-department-name-fields";
import { ProjectNamespaceSection } from "@/components/project/project-edit-form/project-namespace-section";
import { OrgUnitAdministratorsFields } from "@/components/org-unit/v2/common/org-unit-administrators-fields";
import { EOrgUnitFormTooltip, PROJECT_ADMINISTRATOR_ROLE } from "@/models/org-unit-forms.model";
import { EOrgUnitSchedulingEntity } from "@/models/node-pool-scheduling.model";

const props = defineProps<{ clusterId: string; clusterName?: string; departmentId: string }>();
const emit = defineEmits<{ close: []; created: [project: Project] }>();
const $q = useQuasar();
const authStore = useAuthStore();
const name = ref("");
const description = ref("");
const namespace = ref<string>();
const namespaceInvalid = ref(false);
const saving = ref(false);
const saveError = ref("");
const createdProject = ref<Project>();
const fieldsDisabled = computed(() => saving.value || !!createdProject.value);
const permissionStore = usePermissionStore();
const canCreateProject = computed(() => permissionStore.hasPermission(ResourceType.Project, Action.Create));
const administratorsRef = ref<InstanceType<typeof OrgUnitAdministratorsFields>>();
const form = ref<QForm>();

async function createProject() {
  if (saving.value || !canCreateProject.value) return;
  saving.value = true;
  saveError.value = "";
  try {
    if (!createdProject.value && (!(await form.value?.validate()) || namespaceInvalid.value)) return;
    const administrators = administratorsRef.value?.validate();
    if (administrators && !administrators.valid) return;
    if (!createdProject.value) {
      createdProject.value = await orgUnitService.createProject({
        name: name.value.trim(),
        description: description.value,
        clusterId: props.clusterId,
        parentId: props.departmentId,
        ...(namespace.value ? { requestedNamespace: namespace.value } : {}),
        resources: [],
      });
      emit("created", createdProject.value);
      void authStore.loadUserOrgUnits();
    }
    await administratorsRef.value?.save({
      scopeId: createdProject.value.id,
      scopeType: ScopeType.Project,
      clusterId: props.clusterId,
    });
    emit("close");
  } catch (error) {
    if (createdProject.value) {
      const message = extractErrorMessages(error, "Could not complete project creation.").join(" ");
      saveError.value = `Project created, but role assignments are incomplete. Retry to finish. ${message}`;
    } else {
      $q.notify(alertUtil.getError(`Project ${name.value.trim()} couldn't be created`));
    }
  } finally {
    saving.value = false;
  }
}
</script>
<style lang="scss" src="../node-pool-new-department-dialog/new-org-unit-dialog.scss"></style>
<style lang="scss">
.scheduling-new-project .project-namespace {
  margin-bottom: 26px;
}
</style>
