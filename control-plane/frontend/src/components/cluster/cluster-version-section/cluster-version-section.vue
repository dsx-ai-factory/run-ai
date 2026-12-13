<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-expansion-item
    class="runai-version"
    label="Run:ai version"
    :default-opened="true"
    :section-invalid="sectionInvalid"
  >
    <template #subheader>
      <span>{{ summary }}</span>
    </template>
    <section class="row">
      <div class="col-4">
        <runai-select
          class="cluster-version-select"
          :model-value="selectedClusterVersionText"
          :options="allowedVersions"
          @update:model-value="$emit('update:model-value', $event)"
          placeholder="Select a version"
          :rules="[isSelected]"
        />
      </div>
    </section>
    <section v-if="showInstallationType" class="installation-type q-mt-lg" aid="installation-type-section">
      <div class="q-mb-sm">Installation type</div>
      <runai-radio-options
        class="installation-type-options"
        :model-value="installationType ?? ''"
        :options="installationTypeOptions"
        color="primary"
        @update:model-value="$emit('update:installation-type', $event)"
      />
    </section>
  </runai-expansion-item>
</template>
<script lang="ts">
// enums
import { errorMessages } from "@/common/error-message.constant";
// cmps
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { RunaiSelect } from "@/components/common/runai-select";
import { RunaiRadioOptions } from "@/components/common/runai-radio-options";
// models
import { GUIDED_INSTALLATION_TYPE_OPTIONS, type EClusterInstallationTypes } from "@/models/cluster.model";
// helpers
import { isEmpty, isNotEmpty } from "@/common/form.validators";
// types
import type { PropType } from "vue";
export default {
  components: {
    RunaiExpansionItem,
    RunaiSelect,
    RunaiRadioOptions,
  },
  emits: ["update:model-value", "update:installation-type"],
  props: {
    modelValue: {
      type: String as PropType<string | undefined>,
      required: true,
    },
    allowedVersions: {
      type: Array as PropType<string[]>,
      required: true,
    },
    // Only versions that support the guided installer offer a choice between guided and manual Helm.
    showInstallationType: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
    installationType: {
      type: String as PropType<EClusterInstallationTypes | undefined>,
      default: undefined,
    },
  },
  data() {
    return { installationTypeOptions: GUIDED_INSTALLATION_TYPE_OPTIONS };
  },
  computed: {
    selectedClusterVersionText(): string {
      return this.modelValue || "Select a version";
    },
    sectionInvalid(): boolean {
      return isEmpty(this.modelValue);
    },
    summary(): string {
      return this.modelValue || "None";
    },
  },
  methods: {
    isSelected(val: string): boolean | string {
      return isNotEmpty(val) || errorMessages.SELECT_VERSION;
    },
  },
};
</script>
<style lang="scss"></style>
