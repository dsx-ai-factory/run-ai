<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <runai-base-dialog
    :model-value="true"
    custom-class="scheduling-new-department"
    size="width-lg"
    :is-modal-persistent="saving"
    :hide-x="saving"
    @close="!saving && emit('close')"
  >
    <template #header>New Department</template>
    <template #body>
      <q-form ref="form" class="new-department-form" @submit.prevent="createDepartment">
        <fieldset :disabled="fieldsDisabled" class="department-fields">
          <p>The department will be created under the following cluster and can use all of its node pools</p>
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
          />
        </fieldset>
        <!-- Outside the fieldset: after the department is created, failed assignments stay editable for Retry. -->
        <org-unit-administrators-fields
          ref="administratorsRef"
          title="Set the department administrator(s)"
          :tooltip="EOrgUnitFormTooltip.DepartmentAdministrators"
          :default-role="DEPARTMENT_ADMINISTRATOR_ROLE"
          :disable="saving"
        />
      </q-form>
    </template>
    <template #footer
      ><runai-btn
        aid="cancel-new-department"
        flat
        color="primary"
        label="Cancel"
        :disable="saving"
        @click="emit('close')" /><runai-btn
        color="primary"
        :label="createdDepartment ? 'Retry role assignments' : 'Create department'"
        aid="create-department"
        :loading="saving"
        :disable="!canCreateDepartment"
        @click="createDepartment"
    /></template>
  </runai-base-dialog>
</template>
<script setup lang="ts">
import { computed, ref } from "vue";
import { QForm, useQuasar } from "quasar";
import { alertUtil } from "@/utils/alert.util";
import { ErrorAlert } from "@/utils/error-alert.util";
import { useNodePoolErrorNotification } from "@/composables/node-pool/use-node-pool-error-notification.composable";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { usePermissionStore } from "@/stores/permissions.store/index";
import { Action, ResourceType, ScopeType } from "@/swagger-models/authorization-client/index";
import type { Department } from "@/swagger-models/org-unit-service-client/index";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog/index";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { SchedulingDepartmentNameFields } from "@/components/node-pools/scheduling-department-name-fields";
import { OrgUnitAdministratorsFields } from "@/components/org-unit/v2/common/org-unit-administrators-fields";
import { DEPARTMENT_ADMINISTRATOR_ROLE, EOrgUnitFormTooltip } from "@/models/org-unit-forms.model";
const props = defineProps<{ clusterId: string; clusterName?: string }>();
const emit = defineEmits<{ close: []; created: [department: Department]; saving: [value: boolean] }>();
const $q = useQuasar();
const name = ref(""),
  description = ref("");
const saving = ref(false);
const roleAssignmentsFailed = ref(false);
useNodePoolErrorNotification(() =>
  roleAssignmentsFailed.value ? ErrorAlert.failedCreateMessage("access rules") : undefined,
);
const createdDepartment = ref<Department>();
const fieldsDisabled = computed(() => saving.value || !!createdDepartment.value);
const permissionStore = usePermissionStore();
const canCreateDepartment = computed(() => permissionStore.hasPermission(ResourceType.Department, Action.Create));
const administratorsRef = ref<InstanceType<typeof OrgUnitAdministratorsFields>>();
const form = ref<QForm>();
async function createDepartment() {
  if (saving.value || !canCreateDepartment.value) return;
  saving.value = true;
  emit("saving", true);
  roleAssignmentsFailed.value = false;
  try {
    if (!createdDepartment.value && !(await form.value?.validate())) return;
    const administrators = administratorsRef.value?.validate();
    if (administrators && !administrators.valid) {
      return;
    }
    if (!createdDepartment.value) {
      createdDepartment.value = await orgUnitService.createDepartment({
        name: name.value.trim(),
        description: description.value,
        clusterId: props.clusterId,
        resources: [],
      });
      emit("created", createdDepartment.value);
    }
    await administratorsRef.value?.save({
      scopeId: createdDepartment.value.id,
      scopeType: ScopeType.Department,
      clusterId: props.clusterId,
    });
    $q.notify(alertUtil.getSuccess(`Department ${createdDepartment.value.name} created`));
    emit("close");
  } catch {
    if (createdDepartment.value) {
      roleAssignmentsFailed.value = true;
    } else {
      $q.notify(alertUtil.getError(`Department ${name.value.trim()} couldn't be created`));
    }
  } finally {
    saving.value = false;
    emit("saving", false);
  }
}
</script>
<style lang="scss" src="./new-org-unit-dialog.scss"></style>
