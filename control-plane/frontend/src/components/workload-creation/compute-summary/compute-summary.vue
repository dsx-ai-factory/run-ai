<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <section class="compute-summary text-b-body1" aid="compute-summary" aria-label="Compute summary">
    <h2 class="text-b-subtitle1">Compute summary</h2>
    <div class="block-section" :class="{ distributed: first.role }">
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
      <h3>Project Quota</h3>
      <div v-if="loading" role="status">Loading quota…</div>
      <div v-else-if="error" role="status">
        Project quota could not be loaded.
        <runai-btn aid="retry-project-quota" flat dense no-caps label="Reload project quota" @click="$emit('retry')" />
      </div>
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
        <quota-breakdown
          v-if="quota.guaranteed && quota.inUse != null && estimate.max"
          :guaranteed="quota.guaranteed"
          :precision="precision"
          :in-use="quota.inUse"
          :request="estimate.max.high"
          :minimum="perReplica ? estimate.min?.high : undefined"
        />
        <div v-if="estimate.max && estimate.max.low !== estimate.max.high" class="formula">
          Quota shows the highest estimate across matching GPUs.
        </div>
      </template>
      <div v-else>GPU quota estimate unavailable</div>
      <div v-if="warning || poolWarning" class="warnings" role="status">
        <notification-alert-bar v-if="poolWarning" aid="node-pool-warning" :variant="ENotificationBarVariant.Warning">
          {{ poolWarning }} Select another pool or adjust the request.
        </notification-alert-bar>
        <notification-alert-bar v-if="warning" aid="quota-warning" :variant="ENotificationBarVariant.Warning">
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
import { computed } from "vue";
import { ENotificationBarVariant, NotificationAlertBar } from "@/components/common/notification-alert-bar";
import { RunaiBtn } from "@/components/common/runai-btn";
import DOCS from "@/constants/docs";
import { exceedsGpu, formatGpu, formatRange, quotaPrecision, type TComputeEstimate } from "./compute-estimate";
import { quotaWarning } from "./quota-warning";
import ComputeGroup from "./compute-group.vue";
import ScalingRows from "./scaling-rows.vue";
import QuotaBreakdown from "./quota-breakdown.vue";

const props = defineProps<{
  estimate: TComputeEstimate;
  allowPreemptible?: boolean;
  asset?: boolean;
  loading?: boolean;
  error?: boolean;
}>();
defineEmits<{ retry: [] }>();

const first = computed(() => props.estimate.groups[0]);
const perReplica = computed(() => props.estimate.scaling === "replicas");
const demand = computed(() => (perReplica.value ? first.value.perPod : props.estimate.requested));
const quota = computed(() => props.estimate.quota);
const projected = computed(() => {
  return quota.value?.inUse != null && props.estimate.max ? quota.value.inUse + props.estimate.max.high : undefined;
});
const precision = computed(() => quotaPrecision(projected.value, quota.value?.guaranteed));
const warning = computed(() => quotaWarning(props.estimate, props.allowPreemptible));
const poolWarning = computed(() => {
  const { unmatchedRoles, incompatible } = props.estimate;
  if (unmatchedRoles.length) return `No selected node pool can meet the ${unmatchedRoles.join(" or ")} GPU request.`;
  if (!incompatible.length) return undefined;
  const label = incompatible.length === 1 ? "node pool" : "node pools";
  return `The GPU request cannot be met in ${label} ${incompatible.join(", ")}.`;
});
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
  overflow: auto;
  overflow-wrap: anywhere;
  scrollbar-width: thin;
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
  padding: var(--space-m);
  & + & {
    box-shadow: inset 0 2px var(--bg-primary-hover);
  }
}
.distributed {
  padding-block: var(--space-s);
  h3 {
    margin-bottom: var(--space-s);
  }
  & + .block-section {
    padding-top: var(--space-s);
  }
}
.separated,
.compute-group + .compute-group,
.separated + .compute-group {
  margin-top: var(--space-l);
  padding-top: var(--space-l);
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
.exceeded {
  color: var(--text-warning);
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
  margin-top: var(--space-s);
}
.memory-warning {
  padding: 0 var(--space-m) var(--space-m);
}
.warnings {
  margin-top: var(--space-m);
  display: grid;
  gap: var(--space-s);
}
</style>
