<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-base-dialog
    :model-value="open"
    @close="$emit('close')"
    :hide-x="true"
    class="guided-tour-modal"
    custom-class="guided-tour-completion-modal"
  >
    <template #header><span class="text-b-h4-alt">Guide Completed!</span></template>

    <template #body>
      <div>You're ready to go!</div>
      <div>To revisit the guide later on, go to Help &gt; Guided steps</div>
    </template>

    <template #footer>
      <q-btn
        label="Got it"
        color="primary"
        @click="$emit('close')"
        aid="guided-tour-completion-leave-btn"
        class="q-px-lg"
      />
    </template>
  </runai-base-dialog>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";

export default defineComponent({
  name: "GuidedTourCompletionModal",
  components: {
    RunaiBaseDialog,
  },
  emits: ["close"],
  props: {
    open: {
      type: Boolean as PropType<boolean>,
      default: false,
    },
  },
});
</script>

<style lang="scss">
.guided-tour-completion-modal {
  width: 490px;

  .runai-base-dialog-body {
    font-size: 16px;
    line-height: 30px;
  }

  .runai-base-dialog-footer {
    padding: 16px;
  }
}
</style>
