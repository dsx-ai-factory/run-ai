<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <runai-sub-expansion-item aid="namespace-section-toggle" label="Namespace">
    <q-item-label class="q-my-md">Set the namespace associated to the project</q-item-label>
    <div>
      <div class="row items-center">
        <q-radio
          :disable="!isNewProject"
          v-model="selectedMethod"
          aid="project-namespace-radio"
          label="Create from the project name"
          :val="ENamespaceCreationMethod.PROJECT_NAME"
        />
        <runai-tooltip
          tooltip-position="right"
          tooltip-text="When a new project is created, a new namespace is created in the Kubernetes
          cluster using the project's name with the run:ai prefix."
        />
      </div>
      <div class="row items-center">
        <q-radio
          :disable="!isNewProject"
          v-model="selectedMethod"
          aid="existing-namespace-radio"
          label="Enter existing namespace from the cluster"
          :val="ENamespaceCreationMethod.EXISTING_NAMESPACE"
        />
        <runai-tooltip
          tooltip-position="right"
          tooltip-text="To use an existing Kubernetes namespace instead of the project name, enter that
        namespace here. The namespace can only be associated with one project and cannot be one of the Kubernetes global
        system default namespaces."
        />
      </div>
      <q-tooltip v-if="!isNewProject" anchor="center middle" self="center right">{{
        EOrgUnitFormTooltip.ProjectCannotBeModified
      }}</q-tooltip>
    </div>
    <div class="row items-center q-mt-lg">
      <div class="col-7">
        <q-input
          ref="existingNamespaceInput"
          stack-label
          no-error-icon
          aid="existing-namespace-input"
          :rules="[namespaceRule]"
          label="Namespace"
          :disable="isProjectNameBased || !isNewProject"
          v-model="assignedNamespace"
        />
        <q-tooltip v-if="isProjectNameBased" anchor="center right"
          >The namespace can only be modified if it is an existing namespace from the cluster.</q-tooltip
        >
        <q-tooltip v-if="!isNewProject" anchor="center middle" self="bottom start">{{
          EOrgUnitFormTooltip.ProjectCannotBeModified
        }}</q-tooltip>
      </div>
    </div>
    <template v-if="!isProjectNameBased">
      <div class="q-pb-md q-pt-lg">
        Use the following to associate the namespace with the new project in the terminal interface
      </div>
      <runai-copyable-code-block :code="labelNamespaceCommand" />
    </template>
  </runai-sub-expansion-item>
</template>

<script lang="ts">
export enum ENamespaceCreationMethod {
  PROJECT_NAME = "projectName",
  EXISTING_NAMESPACE = "existingNamespace",
}
</script>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { QInput } from "quasar";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import { RunaiSubExpansionItem } from "@/components/common/runai-sub-expansion-item";
import RunaiCopyableCodeBlock from "@/components/common/runai-copyable-code-block/runai-copyable-code-block.vue";
import { isValidEntityName, isValidKubernetesNamespaceName } from "@/common/form.validators";
import { errorMessages } from "@/common/error-message.constant";
import { EOrgUnitFormTooltip } from "@/models/org-unit-forms.model";

const props = withDefaults(defineProps<{ projectName: string; namespace?: string; isNewProject?: boolean }>(), {
  namespace: undefined,
  isNewProject: true,
});
// An undefined namespace asks the server to create one from the project name.
const emit = defineEmits<{ "update:namespace": [value: string | undefined]; "is-invalid": [value: boolean] }>();

const selectedMethod = ref<ENamespaceCreationMethod>(ENamespaceCreationMethod.PROJECT_NAME);
const assignedNamespace = ref("");
const existingNamespaceInput = ref<QInput>();

if (props.namespace) {
  assignedNamespace.value = props.namespace;
  selectedMethod.value = ENamespaceCreationMethod.EXISTING_NAMESPACE;
} else if (isValidEntityName(props.projectName)) {
  assignedNamespace.value = `runai-${props.projectName}`;
}

const isProjectNameBased = computed(() => selectedMethod.value === ENamespaceCreationMethod.PROJECT_NAME);
const labelNamespaceCommand = computed(() =>
  props.projectName && props.namespace
    ? `kubectl label ns ${props.namespace} runai/queue=${props.projectName}`
    : "kubectl label ns <NAMESPACE> runai/queue=<PROJECT_NAME>",
);
const isInvalid = computed(() => !isProjectNameBased.value && !props.namespace);

function namespaceRule(name: string): boolean | string {
  return isValidKubernetesNamespaceName(name) || errorMessages.VALID_NAMESPACE;
}

function emitNamespace(): void {
  if (isProjectNameBased.value && isValidEntityName(props.projectName)) {
    assignedNamespace.value = `runai-${props.projectName}`;
    emit("update:namespace", undefined);
  } else {
    emit("update:namespace", assignedNamespace.value);
  }
}

watch(() => props.projectName, emitNamespace);
watch(assignedNamespace, () => {
  if (isProjectNameBased.value && isValidEntityName(props.projectName)) emit("update:namespace", undefined);
  else emit("update:namespace", assignedNamespace.value);
});
watch(selectedMethod, async (method) => {
  if (props.isNewProject) {
    if (method === ENamespaceCreationMethod.PROJECT_NAME && isValidEntityName(props.projectName)) {
      assignedNamespace.value = `runai-${props.projectName}`;
      emit("update:namespace", undefined);
    } else {
      assignedNamespace.value = "";
      emit("update:namespace", "");
    }
  }
  if (method === ENamespaceCreationMethod.EXISTING_NAMESPACE) {
    await nextTick();
    existingNamespaceInput.value?.focus();
  }
});
watch(isInvalid, (value) => emit("is-invalid", value), { immediate: true });
</script>
