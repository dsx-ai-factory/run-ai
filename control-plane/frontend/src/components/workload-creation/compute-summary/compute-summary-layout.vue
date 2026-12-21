<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section class="compute-summary-layout" :class="{ 'summary-in-flow': !summaryFits }" @focusin="revealFocusedField">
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
        <q-resize-observer :debounce="0" @resize="summaryHeight = $event.height" />
        <compute-summary v-bind="panel" />
      </template>
    </runai-wizard-layout>
    <div v-else class="submission-columns">
      <div class="form-content"><slot /></div>
      <runai-panel-container width="100%" class="summary-panel">
        <q-resize-observer :debounce="0" @resize="summaryHeight = $event.height" />
        <compute-summary v-bind="panel" />
      </runai-panel-container>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, provide, ref } from "vue";
import { useQuasar } from "quasar";
import { RunaiPanelContainer } from "@/components/common/runai-panel-container";
import { RunaiWizardLayout } from "@/components/common/runai-wizard-layout";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import type { IUISuperWorkloadSpec } from "@/models/workload.model";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import type { Project } from "@/swagger-models/org-unit-service-client";
import { computeSummaryKey } from "./compute-summary-key";
import { computeSummaryInput } from "./compute-summary-input";
import { estimateCompute } from "./compute-estimate";
import { provideSubmissionQuotaPools } from "./use-submission-quota-pools.composable";
import ComputeSummary from "./compute-summary.vue";

const props = defineProps<{
  spec: IUISuperWorkloadSpec;
  master?: IUISuperWorkloadSpec;
  project?: Project;
  quotaPools?: ReturnType<typeof provideSubmissionQuotaPools>;
  clusterId?: string;
  projectId?: string;
  asset?: boolean;
  assetPools?: NodepoolMinimal[];
  templateMode?: boolean;
  steps?: IRunaiWizardLayoutStep[];
  activeStep?: string;
}>();
defineEmits<{ "step-click": [payload: { step: IRunaiWizardLayoutStep; name: string }] }>();

const { screen } = useQuasar();
const summaryHeight = ref(0);
const summaryFits = computed(() => {
  // Stacked forms need room for the fields below the summary, especially at high browser zoom.
  const available = screen.width <= 1000 ? screen.height * 0.32 : screen.height - 86;
  return summaryHeight.value > 0 && summaryHeight.value <= available;
});

const nearest: ScrollIntoViewOptions = { block: "nearest", inline: "nearest" };

function coveredByHeaderOrSummary(element: Element) {
  const { left, top, width } = element.getBoundingClientRect();
  return document.elementFromPoint(left + width / 2, top + 1)?.closest(".runai-header, .summary-panel, .panel-right");
}

function revealPreviousError(error: Element, target: HTMLElement) {
  // On Tab, show the whole invalid field or just its message if the new focus still fits.
  const roomBelow = window.innerHeight - target.getBoundingClientRect().bottom;
  for (const part of [error, error.querySelector(".q-field__messages")]) {
    if (!part || !coveredByHeaderOrSummary(part)) continue;
    const distance = parseFloat(getComputedStyle(part).scrollMarginTop) - part.getBoundingClientRect().top;
    if (distance > 0 && distance <= roomBelow) {
      part.scrollIntoView(nearest);
      return;
    }
  }
}

function revealFocusedField({ target, relatedTarget }: FocusEvent) {
  if (props.templateMode || !(target instanceof HTMLElement)) return;
  const field = target.closest(".q-field");
  const previousError = relatedTarget instanceof HTMLElement ? relatedTarget.closest(".q-field--error") : null;
  if (!field && !previousError) return;

  requestAnimationFrame(() => {
    if (document.activeElement !== target) return;
    if (field?.classList.contains("q-field--error")) {
      // Quasar focuses invalid controls with preventScroll. Include the inline message.
      field.scrollIntoView(nearest);
    } else if (field && coveredByHeaderOrSummary(target)) {
      target.scrollIntoView(nearest);
    } else if (previousError && target.matches(":focus-visible")) {
      revealPreviousError(previousError, target);
    }
  });
}

provide(
  computeSummaryKey,
  computed(() => !props.templateMode),
);
const input = computed(() => computeSummaryInput(props.spec, props.master));
const { pools, loading, error } =
  props.quotaPools ??
  provideSubmissionQuotaPools({
    getProject: () => (props.templateMode ? undefined : props.project),
    getClusterId: () => (props.templateMode ? undefined : props.clusterId),
    getProjectId: () => (props.templateMode ? undefined : props.projectId),
    getNames: () => input.value.nodePools,
    isAsset: () => props.asset,
    getAssetPools: () => props.assetPools,
  });
const panel = computed(() => ({
  estimate: estimateCompute(input.value, pools.value),
  asset: props.asset,
  loading: loading.value,
  error: error.value,
}));
</script>

<style lang="scss" scoped>
$summary-top: 86px; // App header plus the form's top margin.

.compute-summary-layout {
  width: 100%;
  min-width: 0;

  :deep(.runai-panel-container:not(.runai-panel-container--transparent)) {
    box-shadow: var(--shadow-s);
  }
  .summary-panel,
  :deep(.panel-right > .runai-panel-container) {
    max-height: none;
  }
  &.summary-in-flow {
    .summary-panel,
    :deep(.panel-right) {
      position: static;
    }
  }
  :deep(.q-field--error),
  :deep(.q-field--error .q-field__messages),
  :deep(:is(.form-content, .panel-main) :is(input, textarea, button, select, [tabindex])) {
    scroll-margin-top: var(--summary-scroll-margin, #{$summary-top});
  }
  :deep(.q-field--error) {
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
  }
  .compute-summary-layout:not(.summary-in-flow) {
    // Bound the offset while the screen size updates after a zoom or resize.
    --summary-scroll-margin: calc(#{$summary-top} + 32dvh + var(--space-s));
  }
}
</style>
