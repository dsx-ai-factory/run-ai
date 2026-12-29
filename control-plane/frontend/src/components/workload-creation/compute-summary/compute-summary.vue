<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section ref="panel" class="compute-summary text-b-body1" aid="compute-summary" aria-label="Compute summary">
    <h2 class="text-b-subtitle1">Compute summary</h2>
    <div class="block-section workload" :class="{ distributed: first.role }">
      <h3 v-if="!asset">This workload</h3>
      <template v-for="group in estimate.groups" :key="group.role ?? 'single'">
        <compute-group :group="group" :precision="precision" />
        <div v-if="group.elastic" class="separated">
          <div class="text-b-body1-md elasticity">Workers elasticity</div>
          <scaling-rows :group="group" :precision="precision" />
        </div>
      </template>
      <div v-if="first.role === 'leader'" class="separated summary-row replicas">
        <span class="text-b-body1-md">Replicas</span><span>{{ first.count }}</span>
      </div>
      <div class="separated">
        <div class="summary-row" aria-live="polite">
          <span class="text-b-body1-md">{{ perReplica ? "GPU per replica" : "Total requested GPU" }}</span>
          <span aid="compute-summary-total">{{ formatRange(demand, 1, precision) }}</span>
        </div>
        <div v-if="formula && demand?.high" class="formula">{{ formula }}</div>
      </div>
    </div>

    <div v-if="perReplica" class="block-section">
      <h3>Replica autoscaling</h3>
      <scaling-rows :group="first" :precision="precision" />
    </div>

    <div v-if="!asset" class="block-section" aid="project-quota">
      <h3 class="quota-title">
        Project Quota
        <runai-tooltip
          v-if="breakdown"
          aid="project-quota-help"
          class="quota-help runai-icon-btn--small"
          popup-class="project-quota-tooltip"
          interactive
          tooltip-text="Guaranteed project quota in the selected node pools only"
          :tooltip-position="helpPosition"
          :offset="helpOffset"
          :width="helpWidth + 'px'"
          @mouseenter="positionHelp"
          @focusin="positionHelp"
          @click="positionHelp"
        />
      </h3>
      <div v-if="loading" role="status">Loading quota…</div>
      <div v-else-if="error" role="status">Project quota could not be loaded.</div>
      <template v-else-if="quota">
        <div class="summary-row">
          <span>GPU memory</span>
          <span>
            <span v-if="projected != null" :class="{ exceeded: exceedsGpu(projected, quota.guaranteed) }">{{
              formatGpu(projected, precision)
            }}</span>
            <span v-else>—</span>
            / {{ formatGpu(quota.guaranteed, precision) }}
          </span>
        </div>
        <quota-breakdown v-if="breakdown" v-bind="breakdown" />
        <div v-if="estimate.max && estimate.max.low !== estimate.max.high" class="formula">
          Quota shows the highest estimate across matching GPUs.
        </div>
      </template>
      <div v-else class="summary-row"><span>GPU memory</span><span>—</span></div>
      <div v-if="warning" class="quota-warning" role="status">
        <notification-alert-bar aid="quota-warning" :variant="ENotificationBarVariant.Warning">
          {{ warning }}
        </notification-alert-bar>
      </div>
    </div>
    <div v-if="gpuLimit || cpuLimit" class="memory-warning" role="status">
      <notification-alert-bar aid="memory-limit-warning" :variant="ENotificationBarVariant.Warning">
        {{ limitMessage }} The workload may be preempted. A larger gap raises this risk. For more information, see the
        <a
          v-if="gpuLimit"
          aid="gpu-memory-fractions-guide"
          :href="DOCS.PLATFORM_MANAGEMENT.DYNAMIC_FRACTION"
          target="_blank"
          rel="noopener"
          >{{ gpuGuideLabel }}</a
        >
        <span v-if="gpuLimit && cpuLimit"> and </span>
        <a
          v-if="cpuLimit"
          aid="resource-requests-limits-guide"
          href="https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/#requests-and-limits"
          target="_blank"
          rel="noopener"
          >Requests and limits guide</a
        >.
      </notification-alert-bar>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { ENotificationBarVariant, NotificationAlertBar } from "@/components/common/notification-alert-bar";
import { RunaiTooltip } from "@/components/common/runai-tooltip";
import DOCS from "@/constants/docs";
import { exceedsGpu, formatGpu, formatRange, quotaPrecision, type TComputeEstimate } from "./compute-estimate";
import { quotaWarning } from "./quota-warning";
import ComputeGroup from "./compute-group.vue";
import ScalingRows from "./scaling-rows.vue";
import QuotaBreakdown from "./quota-breakdown.vue";

const props = defineProps<{
  estimate: TComputeEstimate;
  asset?: boolean;
  loading?: boolean;
  error?: boolean;
}>();

const first = computed(() => props.estimate.groups[0]);
const perReplica = computed(() => props.estimate.scaling === "replicas");
const demand = computed(() => (perReplica.value ? first.value.perPod : props.estimate.requested));
const quota = computed(() => props.estimate.quota);
const projected = computed(() => {
  return quota.value?.inUse != null && props.estimate.max ? quota.value.inUse + props.estimate.max.high : undefined;
});
const precision = computed(() => quotaPrecision(projected.value, quota.value?.guaranteed));
const breakdown = computed(() => {
  const { max, min } = props.estimate;
  if (props.loading || props.error || !quota.value?.guaranteed || quota.value.inUse == null || !max) return;
  return {
    guaranteed: quota.value.guaranteed,
    inUse: quota.value.inUse,
    precision: precision.value,
    request: max.high,
    minimum: perReplica.value ? min?.high : undefined,
  };
});
const warning = computed(() => (props.loading || props.error ? undefined : quotaWarning(props.estimate)));
const panel = ref<HTMLElement>();
const helpWidth = 324;
const helpPosition = ref("top");
const helpOffset = ref([0, 8]);

function positionHelp(event: Event) {
  if (!panel.value || !(event.currentTarget instanceof HTMLElement)) return;
  const bounds = panel.value.getBoundingClientRect();
  const icon = event.currentTarget.getBoundingClientRect();
  const gap = 8;
  const spaceForTwoLines = 64;
  // Keep the popup outside the sidebar, or above/below the panel in a stacked form.
  if (bounds.left >= helpWidth + gap) {
    helpPosition.value = "left";
    helpOffset.value = [icon.left - bounds.left + gap, 0];
  } else if (window.innerHeight - bounds.bottom >= spaceForTwoLines) {
    helpPosition.value = "bottom";
    helpOffset.value = [0, bounds.bottom - icon.bottom + gap];
  } else {
    helpPosition.value = "top";
    // When the panel fills the viewport, keep the help visible next to its trigger.
    helpOffset.value = [0, bounds.top >= spaceForTwoLines ? icon.top - bounds.top + gap : gap];
  }
}

const gpuLimit = computed(() => props.estimate.groups.some((group) => group.higherGpuLimit));
const cpuLimit = computed(() => props.estimate.groups.some((group) => group.higherCpuLimit));
const gpuGuideLabel = computed(() => {
  // Training and Workspace share the final “guide” suffix when both links are present.
  const sharedSuffix = cpuLimit.value && !props.asset && !first.value.role && first.value.unit !== "replica";
  return sharedSuffix ? "Dynamic GPU Memory Fractions" : "Dynamic GPU Memory Fractions guide";
});
const limitMessage = computed(() => {
  if (gpuLimit.value && cpuLimit.value) return "GPU and CPU memory limits exceed the requests.";
  return `${gpuLimit.value ? "GPU" : "CPU"} memory limit exceeds the request.`;
});

const formula = computed(() => {
  const [primary, secondary] = props.estimate.groups;
  const gpu = formatRange(primary.perPod, 1, precision.value);
  const secondaryGpu = formatRange(secondary?.perPod, 1, precision.value);
  const workersLabel = (count: number) => `${count} ${count === 1 ? "worker" : "workers"}`;
  if (primary.role === "leader") {
    const workers = secondary
      ? ` + ${workersLabel(secondary.workersPerReplica ?? secondary.count)} × ${secondaryGpu} GPU`
      : "";
    return `${primary.count} rep × (leader × ${gpu} GPU${workers})`;
  }
  if (primary.role === "worker") {
    const master = secondary ? ` + master × ${secondaryGpu} GPU` : "";
    return `(${workersLabel(primary.count)} × ${gpu} GPU${master})`;
  }
  if (primary.unit === "pod") return `(${primary.count} pods × ${gpu} GPU)`;
  return undefined;
});
</script>

<style lang="scss" scoped>
.compute-summary {
  overflow-wrap: anywhere;
  border-radius: inherit;
}
h2,
h3 {
  display: flex;
  align-items: center;
  margin: 0;
}
h2 {
  height: 48px;
  padding-inline: var(--space-m);
  border-bottom: 1px solid var(--border-subtle);
}
h3 {
  height: 32px;
  margin-bottom: var(--space-2xs);
  color: var(--b-text-sub);
  font: inherit;
  font-weight: 500;
  letter-spacing: 0.6px;
  text-transform: uppercase;
}
.block-section {
  padding: var(--space-s) var(--space-m);
  & + & {
    box-shadow: inset 0 2px var(--bg-primary-hover);
  }
}
.workload h3 {
  margin-bottom: 0;
}
.block-section:last-child {
  padding-bottom: var(--space-m);
}
.separated,
.compute-group + .compute-group,
.separated + .compute-group {
  margin-top: var(--space-s);
  padding-top: var(--space-s);
  box-shadow: inset 0 2px var(--bg-primary-hover);
}
.compute-summary :deep(.summary-row) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-s);
  min-height: 20px;
  > span:first-child:not(.text-b-body1-md) {
    color: var(--b-text-sub);
  }
  > span:last-child {
    text-align: right;
  }
}
.compute-summary :deep(.exceeded) {
  color: var(--text-warning);
  font-weight: 700;
}
.elasticity {
  display: flex;
  align-items: center;
  min-height: 28px;
  margin-bottom: var(--space-2xs);
}
.replicas {
  padding-bottom: var(--space-3xs);
}
.distributed .formula {
  line-height: 18px;
  padding-bottom: var(--space-s);
}
.formula {
  color: var(--b-text-sub);
  margin-top: var(--space-2xs);
}
.memory-warning {
  padding: 0 var(--space-m) var(--space-m);
}
.quota-title {
  gap: var(--space-xs);
  letter-spacing: 0.06em;
}
.quota-help {
  min-width: var(--button-size-small);
  min-height: var(--button-size-small);

  // The 16px Phosphor glyph draws a 13.5px circle inside the design's 20px icon box.
  :deep(.q-icon) {
    width: var(--icon-size-default);
    height: var(--icon-size-default);
  }
}
.quota-warning {
  margin-top: var(--space-l);
  margin-inline: calc(var(--space-s) - var(--space-m));
}
:global(.q-tooltip.project-quota-tooltip) {
  padding: var(--space-s);
  line-height: 1.4;
  border-radius: var(--b-border-radius-radius-xs);
  box-shadow: var(--shadow-s);
}
</style>
