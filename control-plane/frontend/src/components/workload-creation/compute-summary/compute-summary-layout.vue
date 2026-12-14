<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section class="compute-summary-layout" @focusin="revealFocusedField">
    <div v-if="templateMode" class="column items-center q-pt-md">
      <slot />
    </div>
    <runai-wizard-layout
      v-else-if="steps && activeStep"
      disable-navigation
      transparent-steps-panel
      responsive
      collapse-left-on-small-screen
      width="800px"
      left-width="200px"
      right-width="350px"
      margin-top="26px"
      :steps="steps"
      :active-step="activeStep"
      @step-click="$emit('step-click', $event)"
    >
      <slot />
      <template #right-sidebar>
        <compute-summary v-bind="panel" @retry="retry" />
      </template>
    </runai-wizard-layout>
    <div v-else class="submission-columns">
      <div class="form-content"><slot /></div>
      <runai-panel-container width="100%" class="summary-panel">
        <compute-summary v-bind="panel" @retry="retry" />
      </runai-panel-container>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, provide } from "vue";
import { RunaiPanelContainer } from "@/components/common/runai-panel-container";
import { RunaiWizardLayout } from "@/components/common/runai-wizard-layout";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import type { PreemptibilityRules } from "@/swagger-models/policy-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { computeSummaryKey } from "./compute-summary-key";
import { computeSummaryInput } from "./compute-summary-input";
import { estimateCompute } from "./compute-estimate";
import { canSetPreemptible } from "./quota-warning";
import { provideSubmissionQuotaPools } from "./use-submission-quota-pools.composable";
import ComputeSummary from "./compute-summary.vue";

const props = defineProps<{
  spec: IUISuperWorkloadSpec;
  master?: IUISuperWorkloadSpec;
  project?: Project;
  supportPreemptibility?: boolean;
  preemptibilityRules?: PreemptibilityRules | null;
  clusterId?: string;
  projectId?: string;
  asset?: boolean;
  templateMode?: boolean;
  steps?: IRunaiWizardLayoutStep[];
  activeStep?: string;
}>();
defineEmits<{ "step-click": [payload: { step: IRunaiWizardLayoutStep; name: string }] }>();

function revealFocusedField({ target }: FocusEvent) {
  if (props.templateMode || !(target instanceof HTMLElement) || !target.closest(".q-field")) return;
  requestAnimationFrame(() => {
    if (document.activeElement !== target) return;
    // Quasar focuses invalid controls with preventScroll. Include the inline message.
    const error = target.closest(".q-field--error");
    if (!error) {
      // Native focus can leave an input inside the viewport but behind the stacked summary.
      const { left, top, width } = target.getBoundingClientRect();
      const covering = document.elementFromPoint(left + width / 2, top + 1);
      if (!covering?.closest(".summary-panel, .panel-right")) return;
    }
    (error ?? target).scrollIntoView({ block: "nearest", inline: "nearest" });
  });
}

provide(
  computeSummaryKey,
  computed(() => !props.templateMode),
);
const input = computed(() => computeSummaryInput(props.spec, props.master));
const { pools, loading, error, retry } = provideSubmissionQuotaPools({
  getProject: () => (props.templateMode ? undefined : props.project),
  getClusterId: () => (props.templateMode ? undefined : props.clusterId),
  getProjectId: () => (props.templateMode ? undefined : props.projectId),
  getNames: () => input.value.nodePools,
  isAsset: () => props.asset,
});
const panel = computed(() => ({
  estimate: estimateCompute(input.value, pools.value),
  asset: props.asset,
  allowPreemptible: canSetPreemptible(props.supportPreemptibility, props.preemptibilityRules),
  loading: loading.value,
  error: error.value,
}));
</script>

<style lang="scss" scoped>
$summary-top: 86px; // App header plus the form's top margin.
$stacked-height: 32dvh;

.compute-summary-layout {
  width: 100%;
  min-width: 0;

  :deep(.runai-panel-container:not(.runai-panel-container--transparent)) {
    box-shadow: var(--shadow-s);
  }
  :deep(.compute-summary) {
    // The version and login footer takes up to 68px at the end of the page.
    max-height: calc(100dvh - $summary-top - 68px);
  }
  :deep(.q-field--error) {
    scroll-margin-top: $summary-top;
    scroll-margin-bottom: var(--space-l);
  }
  :deep(.wizard-content-scroll > section) {
    padding-top: 0;
  }
  :deep(.workload-form-wrapper),
  :deep(.runai-form-wrapper.medium-width) {
    width: 100%;
    max-width: 800px;
  }
}
.form-content {
  min-width: 0;
}
.submission-columns {
  display: grid;
  grid-template-columns: minmax(0, 800px) 350px;
  align-items: start;
  gap: var(--space-l);
  max-width: 1170px;
  margin: var(--space-xl) auto 0;
}
.summary-panel {
  position: sticky;
  top: $summary-top;
}

@media (max-width: 1000px) {
  .submission-columns {
    max-width: 800px;
    grid-template-columns: minmax(0, 1fr);
  }
  .summary-panel {
    grid-row: 1;
    z-index: 1;
  }
  .compute-summary-layout {
    :deep(.runai-panels-layout) {
      grid-template-columns: var(--layout-left-width) minmax(0, 1fr);
    }
    :deep(.runai-panels-layout .panel-right) {
      grid-column: 2;
      z-index: 1;
    }
    :deep(.runai-panels-layout .panel-main) {
      grid-row: 2;
    }
    :deep(.runai-panels-layout .panel-left) {
      grid-row: 1 / 3;
    }
    :deep(.compute-summary) {
      max-height: $stacked-height;
    }
    // Keep scrolled controls below the summary when it sits above the form.
    :deep(.q-field--error),
    :deep(:is(.form-content, .panel-main) :is(input, textarea, button, select, [tabindex])) {
      scroll-margin-top: calc($summary-top + $stacked-height + var(--space-s));
    }
  }
}
</style>
