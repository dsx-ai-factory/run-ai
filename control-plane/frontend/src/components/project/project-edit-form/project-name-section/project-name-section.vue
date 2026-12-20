<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-expansion-item
    label="Project name & description"
    default-opened
    :section-invalid="sectionInvalid"
    disable-closing
  >
    <template #subheader> {{ expansionSubHeader }}</template>
    <!-- PROJECT NAME -->
    <div class="row items-center">
      <div class="col-7">
        <runai-name-validation
          aid="project-name-input"
          :rules="[isValidEntityName, isNameUnique]"
          :model-value="projectName"
          @update:model-value="$emit('update:projectName', $event)"
          :disable="!isNewProject"
        />
        <q-tooltip v-if="!isNewProject" anchor="center middle" self="center middle" :delay="300">
          {{ projectCannotBeModifiedTooltip }}
        </q-tooltip>
      </div>
      <div class="col-1">
        <runai-tooltip
          tooltip-position="right"
          width="320px"
          tooltip-text="Each project is associated with a namespace. It can be determine whether it will be automatically created with the
      same name as the project name, or will use an existing one. Each namespace will be associated with only one
      project"
        />
      </div>
    </div>
    <!-- PROJECT DESCRIPTION -->
    <div class="row q-mt-md">
      <div class="col-11">
        <q-input
          aid="project-description-input"
          :model-value="description"
          :disable="readOnly"
          @update:model-value="$emit('update:description', $event)"
          :maxlength="250"
          counter
          label="Description"
          autogrow
        />
      </div>
    </div>
    <project-namespace-section
      :project-name="projectName"
      :namespace="namespace"
      :is-new-project="isNewProject"
      @update:namespace="$emit('update:namespace', $event)"
      @is-invalid="isNamespaceInvalid = $event"
    />
  </runai-expansion-item>
</template>

<script lang="ts">
import { defineComponent } from "vue";
import type { PropType } from "vue";

// cmps
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { RunaiNameValidation } from "@/components/common/runai-name-validation";
import { ProjectNamespaceSection } from "@/components/project/project-edit-form/project-namespace-section";
// services

import { isValidEntityName } from "@/common/form.validators";

// models
import { errorMessages } from "@/common/error-message.constant";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { ErrorAlert } from "@/utils/error-alert.util";
import { EOrgUnitFormTooltip } from "@/models/org-unit-forms.model";
export default defineComponent({
  components: {
    ProjectNamespaceSection,
    RunaiTooltip,
    RunaiNameValidation,
    RunaiExpansionItem,
  },
  emits: ["update:namespace", "update:projectName", "is-section-invalid", "update:description"],
  props: {
    projectName: {
      type: String as PropType<string>,
      required: true,
    },
    description: {
      type: String as PropType<string>,
      required: false,
    },
    namespace: {
      type: [String] as PropType<string>,
      required: true,
    },
    clusterId: {
      type: String as PropType<string>,
      required: true,
    },
    isNewProject: {
      type: Boolean,
      required: true,
    },
    readOnly: {
      type: Boolean,
      default: false,
    },
  },
  data() {
    return {
      isProjectNameUnique: true as boolean,
      isNamespaceInvalid: false as boolean,
    };
  },
  computed: {
    sectionInvalid(): boolean {
      const isProjectNameInvalid = !isValidEntityName(this.projectName);
      return isProjectNameInvalid || this.isNamespaceInvalid || !this.isProjectNameUnique;
    },
    expansionSubHeader(): string {
      if (isValidEntityName(this.projectName)) {
        return this.projectName;
      }
      return "None";
    },
    projectCannotBeModifiedTooltip(): string {
      return EOrgUnitFormTooltip.ProjectCannotBeModified;
    },
  },
  methods: {
    isValidEntityName(name: string): boolean | string {
      return isValidEntityName(name) || errorMessages.VALID_FORMAT;
    },
    async isNameUnique(name: string): Promise<boolean | string> {
      try {
        this.isProjectNameUnique = await orgUnitService.isProjectNameUnique(this.clusterId, name);
        if (!this.isProjectNameUnique) {
          return errorMessages.NAME_ALREADY_EXIST;
        }
        return true;
      } catch (error: unknown) {
        const errorAlert = new ErrorAlert({
          generalMessage: ErrorAlert.failedToValidateMessage("project name"),
        });
        this.$q.notify(errorAlert.getNotification(error));
        return false;
      }
    },
  },
  watch: {
    sectionInvalid: {
      handler(isSectionInvalid: boolean): void {
        this.$emit("is-section-invalid", isSectionInvalid);
      },
      immediate: true,
    },
  },
});
</script>
