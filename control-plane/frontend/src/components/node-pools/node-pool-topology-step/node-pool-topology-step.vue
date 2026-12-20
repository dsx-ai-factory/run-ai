<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <runai-wizard-layout
    class="node-pool-topology-wizard"
    responsive
    :steps="steps"
    active-step="topology"
    width="1000px"
    margin-top="26px"
    left-width="200px"
    right-width="200px"
    collapse-left-on-small-screen
    hide-right-on-small-screen
    :disable-navigation="busy"
    @step-click="onStepClick"
  >
    <runai-form-wrapper
      ref="form"
      :form-state="draft"
      :prevent-leave="busy"
      full-width
      @leave-page="emit('leave-approved')"
    >
      <runai-expansion-wrapper role="group" no-first-top-padding no-last-bottom-padding>
        <runai-expansion-item label="Network &amp; placement" default-opened disable-closing body-no-padding>
          <fieldset class="topology-fields" :disabled="busy || !canSave">
            <network-topology-selection
              v-if="canReadTopologies || topologyCreating"
              class="topology-selection"
              tooltip-width="300px"
              :cluster-id="pool.clusterId"
              :network-topology-id="draft.networkTopologyId"
              :network-topology-name="selectedTopologyName"
              :disable="busy || !canSave || !canReadTopologies"
              :can-create="canCreateTopology && canSave"
              notify-load-error
              @select="draft.networkTopologyId = $event"
              @loaded="topologies = $event"
              @creating="topologyCreating = $event"
            />
            <p v-else class="text-b-subtitle2" role="status">You do not have permission to view network topologies.</p>
            <section class="mnnvl-section">
              <runai-radio-options
                aid="topology-mnnvl"
                tooltip-width="300px"
                title="Define whether MNNVL is present on this node pool"
                :options="NODE_POOL_NETWORK_DISCOVERY_OPTIONS"
                :model-value="effectiveDetection"
                :disable="busy || !canSave || !supports.mnnvl"
                @update:model-value="draft.gpuNetworkAccelerationDetection = $event"
              >
                <template #title="{ title }">
                  <scheduling-section-title
                    :title="title"
                    :tooltip-text="mnnvlTooltip"
                    interactive-tooltip
                    @keydown.tab.exact="focusGuide($event, mnnvlGuide)"
                  >
                    <template #tooltip-content>
                      {{ mnnvlTooltip }}
                      <span class="topology-guide">
                        For more information, see the
                        <a
                          ref="mnnvlGuide"
                          :href="DOCS.TOPOLOGIES.GB200"
                          target="_blank"
                          rel="noopener noreferrer"
                          @keydown.tab="returnToHelp"
                          @keydown.esc="returnToHelp"
                          >Using GB200 NVL72 and Multi-Node NVLink Domains guide</a
                        >.
                      </span>
                    </template>
                  </scheduling-section-title>
                </template>
              </runai-radio-options>
              <p v-if="!supports.mnnvl" class="text-b-body1" role="status">
                MNNVL detection settings require Run:ai cluster version {{ MIN_CLUSTER_VERSION_FOR_MNNVL_DETECTION }} or
                later.
              </p>
            </section>
            <runai-section
              v-if="showMnnvlLabel"
              class="mnnvl-label-section"
              title="Set the node’s label used to detect and enable MNNVL acceleration"
            >
              <q-input
                aid="topology-mnnvl-label"
                v-model="draft.gpuNetworkAccelerationLabelKey"
                class="mnnvl-label"
                label="Label"
                stack-label
                no-error-icon
                hide-bottom-space
                :maxlength="MAX_K8S_LABEL_KEY_CHARACTERS"
                :placeholder="DEFAULT_GPU_NETWORK_ACCELERATION_LABEL_KEY"
                :readonly="busy || !canSave"
                :error="invalidMnnvlLabel"
                :aria-invalid="invalidMnnvlLabel || undefined"
                :aria-describedby="invalidMnnvlLabel ? 'node-pool-mnnvl-label-error' : undefined"
              >
                <template #error>
                  <span id="node-pool-mnnvl-label-error" class="text-b-body1 text-negative" role="alert">
                    Enter a label / Key must fit the following regular expression
                    (([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9])?/?([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9]
                  </span>
                </template>
              </q-input>
            </runai-section>
            <section v-if="supports.numa" class="numa-section">
              <runai-toggle
                aid="topology-numa"
                v-model="draft.numaAwareScheduling"
                label="NUMA-aware scheduling"
                left-label
                :disable="busy || !canSave"
              />
              <scheduling-help-tooltip
                :tooltip-text="numaTooltip"
                interactive
                @keydown.tab.exact="focusGuide($event, numaGuide)"
              >
                <template #content>
                  <span class="numa-tooltip-content">{{ numaTooltip }}</span>
                  <span class="topology-guide">
                    For more information on the prerequisites and configuration requirements, see the
                    <a
                      ref="numaGuide"
                      :href="DOCS.NODE_POOLS.NUMA_AWARE_SCHEDULING"
                      target="_blank"
                      rel="noopener noreferrer"
                      @keydown.tab="returnToHelp"
                      @keydown.esc="returnToHelp"
                      >Configuring NUMA-Aware Scheduling guide</a
                    >.
                  </span>
                </template>
              </scheduling-help-tooltip>
            </section>
            <runai-folding-sub-section
              label="Placement strategy"
              aid="topology-placement-toggle"
              class="placement-section"
            >
              <section class="placement-group">
                <h3 class="text-b-subtitle1">GPU pods</h3>
                <runai-radio-options
                  aid="topology-gpu-node-placement"
                  title-tooltip-width="300px"
                  tooltip-width="300px"
                  title="Set the node placement strategy"
                  title-tooltip="Specify how GPU pods are placed across nodes."
                  :options="placementOptions.gpu"
                  v-model="draft.gpuNodePlacement"
                  horizontal
                  :disable="busy || !canSave"
                />
                <runai-radio-options
                  v-if="supports.gpuDevice"
                  aid="topology-gpu-device-placement"
                  title-tooltip-width="300px"
                  tooltip-width="300px"
                  title="Set the device placement strategy"
                  title-tooltip="Specify how GPU pods are placed across GPU devices within a node when using GPU fractions."
                  :options="placementOptions.gpuDevice"
                  v-model="draft.gpuDevicePlacement"
                  horizontal
                  :disable="busy || !canSave"
                />
              </section>
              <section class="placement-group">
                <h3 class="text-b-subtitle1">CPU pods</h3>
                <runai-radio-options
                  aid="topology-cpu-node-placement"
                  title-tooltip-width="300px"
                  tooltip-width="300px"
                  title="Set the node placement strategy"
                  title-tooltip="Specify how CPU pods are placed across nodes."
                  :options="placementOptions.cpu"
                  v-model="draft.cpuNodePlacement"
                  horizontal
                  :disable="busy || !canSave"
                />
              </section>
            </runai-folding-sub-section>
          </fieldset>
        </runai-expansion-item>
      </runai-expansion-wrapper>
    </runai-form-wrapper>
    <unsaved-changes-dialog
      v-if="dialogOpen"
      :model-value="true"
      @update:model-value="cancelChanges"
      @save="saveChanges"
      @discard="discardChanges"
    />
    <template #content-footer>
      <div class="topology-footer">
        <runai-btn
          aid="topology-save-close"
          label="Save & close"
          color="primary"
          :loading="saving"
          :disable="busy || !canSave || invalidMnnvlLabel"
          @click="save"
        />
      </div>
    </template>
    <template #right-sidebar
      ><node-pool-wizard-summary :pool="previewPool" :resources="resources" :supports="supports"
    /></template>
  </runai-wizard-layout>
</template>
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useQuasar } from "quasar";
import RunaiWizardLayout from "@/components/common/runai-wizard-layout/runai-wizard-layout.vue";
import RunaiFormWrapper from "@/components/common/runai-form-wrapper/runai-form-wrapper.vue";
import RunaiExpansionWrapper from "@/components/common/runai-expansion-wrapper/runai-expansion-wrapper.vue";
import RunaiExpansionItem from "@/components/common/runai-expansion-item/runai-expansion-item.vue";
import RunaiSection from "@/components/common/runai-section/runai-section.vue";
import RunaiRadioOptions from "@/components/common/runai-radio-options/runai-radio-options.vue";
import RunaiToggle from "@/components/common/runai-toggle/runai-toggle.vue";
import { SchedulingHelpTooltip } from "@/components/node-pools/scheduling-help-tooltip";
import { SchedulingSectionTitle } from "@/components/node-pools/scheduling-section-title";
import RunaiFoldingSubSection from "@/components/common/runai-folding-sub-section/runai-folding-sub-section.vue";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import NetworkTopologySelection from "@/components/node-pools/node-pool-edit-form/node-pool-network-section/network-topology-selection/network-topology-selection.vue";
import NodePoolWizardSummary from "@/components/node-pools/node-pool-wizard-summary/node-pool-wizard-summary.vue";
import {
  completedNodePoolSteps,
  markNodePoolStepComplete,
} from "@/composables/node-pool/use-node-pool-wizard-navigation.composable";
import { useNodePoolStepGuard } from "@/composables/node-pool/use-node-pool-step-guard.composable";
import { UnsavedChangesDialog } from "@/components/org-unit/v2/common/unsaved-changes-dialog";
import {
  DEFAULT_GPU_NETWORK_ACCELERATION_LABEL_KEY,
  getNodePoolWizardSteps,
  NODE_POOL_NETWORK_DISCOVERY_OPTIONS,
  PlacementOptions,
  type INodePoolSummaryResources,
} from "@/models/node-pool.model";
import {
  NodepoolGPUNetworkAccelerationDetection as Detection,
  type NetworkTopology,
  type Nodepool,
} from "@/swagger-models/cluster-service-client";
import { DOCS } from "@/constants/docs";
import { isValidKubernetesLabelKey, MAX_K8S_LABEL_KEY_CHARACTERS } from "@/common/form.validators";
import { MIN_CLUSTER_VERSION_FOR_MNNVL_DETECTION } from "@/common/version.constant";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { alertUtil } from "@/utils/alert.util";
import { useNodePoolStore } from "@/stores/node-pool.store";
import {
  topologyDraftFromPool,
  buildTopologyPatch,
  hasMnnvlChanges,
  type ITopologySupport,
} from "@/models/node-pool-topology.model";
const props = defineProps<{
  pool: Nodepool;
  resources?: INodePoolSummaryResources;
  supports: ITopologySupport;
  canSave: boolean;
  canReadTopologies: boolean;
  canCreateTopology: boolean;
}>();
const emit = defineEmits<{
  saved: [Nodepool];
  "pool-saved": [Nodepool];
  saving: [boolean];
  "leave-approved": [];
  back: [];
  "open-identity": [];
}>();
const initialDraft = topologyDraftFromPool(props.pool);
const draft = ref({ ...initialDraft });
const effectiveDetection = computed(() =>
  props.supports.mnnvl ? draft.value.gpuNetworkAccelerationDetection : Detection.Auto,
);
const showMnnvlLabel = computed(() => props.supports.mnnvl && effectiveDetection.value !== Detection.DontUse);
const invalidMnnvlLabel = computed(() => {
  const key = draft.value.gpuNetworkAccelerationLabelKey;
  return (
    showMnnvlLabel.value && hasMnnvlChanges(initialDraft, draft.value) && !!key.trim() && !isValidKubernetesLabelKey(key)
  );
});
const saving = ref(false);
const topologyCreating = ref(false);
const busy = computed(() => saving.value || topologyCreating.value);
watch(busy, (value) => emit("saving", value), { flush: "sync" });
const $q = useQuasar();
const form = ref<InstanceType<typeof RunaiFormWrapper>>();
const topologies = ref<NetworkTopology[]>([]);
const selectedTopologyName = computed(
  () =>
    topologies.value.find((t) => t.id === draft.value.networkTopologyId)?.name ||
    (draft.value.networkTopologyId === props.pool.networkTopologyId ? props.pool.networkTopologyName : undefined) ||
    "",
);
const previewPool = computed(() => ({
  ...props.pool,
  networkTopologyId: draft.value.networkTopologyId,
  networkTopologyName: selectedTopologyName.value,
  gpuNetworkAccelerationDetection: effectiveDetection.value,
  schedulingConfiguration: {
    ...props.pool.schedulingConfiguration,
    numaAwareScheduling: draft.value.numaAwareScheduling,
    gpuPodsPlacementStrategy: { node: draft.value.gpuNodePlacement, device: draft.value.gpuDevicePlacement },
    cpuPodsPlacementStrategy: { node: draft.value.cpuNodePlacement },
  },
}));
const steps = computed(() => getNodePoolWizardSteps(false, completedNodePoolSteps(props.pool.id)));
// Quasar mounts tooltips outside the form. Keep the links next to their triggers in the tab order.
const mnnvlGuide = ref<HTMLAnchorElement>();
const numaGuide = ref<HTMLAnchorElement>();
let helpTrigger: HTMLElement | undefined;
function focusGuide(event: KeyboardEvent, link?: HTMLAnchorElement) {
  if (!link || !(event.target instanceof HTMLElement)) return;
  event.preventDefault();
  helpTrigger = event.target;
  link.focus();
}
function returnToHelp(event: KeyboardEvent) {
  if (!helpTrigger) return;
  if (event.shiftKey) event.preventDefault();
  helpTrigger.focus();
  helpTrigger = undefined;
}
const mnnvlTooltip =
  "If this node pool is configured as Multi-Node NVLink (MNNVL) capable, NVIDIA Run:ai leverages its high-bandwidth GPU interconnects to accelerate workloads.";
const numaTooltip =
  "When enabled, the Scheduler places workloads so that GPU, CPU, and CPU memory are allocated within the same NUMA node where possible, minimizing cross-NUMA fragmentation and improving performance. There are cluster prerequisites for enabling this feature.\n\nWhen disabled, the Scheduler places workloads using aggregate node capacity only, without considering NUMA topology.";
// Step 3 copy differs from the legacy Scheduling section; keep it scoped here.
const placementOptions = {
  gpu: PlacementOptions.gpu.map((o, i) => ({
    ...o,
    toolTip: i
      ? "Distribute GPU pods across as many nodes as possible to balance the load across nodes."
      : "Place as many GPU pods as possible on each node to use fewer nodes and maximize available capacity.",
  })),
  gpuDevice: PlacementOptions.gpuDevice.map((o, i) => ({
    ...o,
    toolTip: i
      ? "Distribute GPU pods across as many GPU devices as possible to balance the load across devices."
      : "Place as many GPU pods as possible on each GPU device to use fewer devices and maximize available capacity, minimizing GPU fraction fragmentation.",
  })),
  cpu: PlacementOptions.cpu.map((o, i) => ({
    ...o,
    toolTip: i
      ? "Distribute CPU pods across as many nodes as possible to balance the load across nodes."
      : "Place as many CPU pods as possible on each node to use fewer nodes and maximize available capacity.",
  })),
};
const { dialogOpen, requestStep, saveChanges, discardChanges, cancelChanges } = useNodePoolStepGuard("topology", {
  isDirty: () => !!form.value?.isDirty,
  validate: async () => !invalidMnnvlLabel.value && ((await form.value?.validate()) ?? true),
  save: async () => !!(await persist()),
  discard: () => {
    draft.value = { ...initialDraft };
    form.value?.initFirstState();
    form.value?.updateDirtyState();
  },
});
function onStepClick({ name }: { name: string }) {
  if (busy.value || (name !== "identity" && name !== "scheduling")) return;
  void requestStep(() => {
    emit("leave-approved");
    if (name === "identity") emit("open-identity");
    else emit("back");
  });
}
async function persist(): Promise<Nodepool | undefined> {
  if (busy.value || !props.canSave || invalidMnnvlLabel.value) return;
  saving.value = true;
  try {
    if (!(await form.value?.validate()) || !props.canSave) return;
    const patch = buildTopologyPatch(initialDraft, draft.value, props.supports, props.canReadTopologies);
    const saved = Object.keys(patch).length ? await clusterService.patchNodepool(props.pool.id, patch) : props.pool;
    form.value?.initFirstState();
    form.value?.updateDirtyState();
    emit("pool-saved", saved);
    markNodePoolStepComplete(saved.id, "topology");
    useNodePoolStore().removeNodePoolsByClusterId(saved.clusterId);
    $q.notify(alertUtil.getSuccess(`Node pool ${saved.name} saved`));
    return saved;
  } catch {
    $q.notify(alertUtil.getError(`Node pool ${props.pool.name} couldn't be saved`));
  } finally {
    saving.value = false;
  }
}
async function save() {
  const saved = await persist();
  if (saved) emit("saved", saved);
}
</script>
<style scoped lang="scss">
.topology-fields {
  border: 0;
  margin: 0;
  padding: 20px 16px;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 26px;
}
.topology-selection {
  margin-bottom: 0;
}
.topology-selection,
.mnnvl-label-section {
  min-height: 126px;
}
.mnnvl-section {
  min-height: 162px;
}
.topology-selection :deep(.runai-select) {
  width: 250px;
  max-width: 100%;
  flex: none;
}
.mnnvl-label {
  width: 510px;
  max-width: 100%;
}
#node-pool-mnnvl-label-error {
  overflow-wrap: anywhere;
}
.numa-tooltip-content {
  white-space: pre-line;
}
.topology-guide {
  display: block;
  margin-top: var(--space-xs);
  font-style: italic;
}
.numa-section {
  margin-top: 4px;
  display: flex;
  align-items: center;
  gap: 16px;
  min-height: 32px;
}
.numa-section :deep(.q-toggle__inner) {
  margin-block: -4px;
}
.placement-section :deep(.runai-folding-sub-section > .q-expansion-item__container > .q-item) {
  min-height: 24px;
}
.placement-group {
  display: flex;
  flex-direction: column;
  gap: 20px;
  margin-top: 26px;
}
.placement-group :deep(.runai-radio-options > span) {
  width: 100%;
}
.placement-group :deep(.horizontal-options),
.placement-group :deep(.horizontal-options > div) {
  margin-left: 0;
}
.placement-group h3 {
  font-size: 14px;
  line-height: 20px;
  margin: 0;
}
.topology-footer {
  flex-wrap: wrap;
  padding: 30px 0 8px;
  display: flex;
  justify-content: flex-end;
  gap: 20px;
  align-items: center;
}
.topology-footer :deep(.runai-btn) {
  min-width: 113px;
  min-height: 38px;
  padding: 0 10px;
  line-height: 20px;
}
.node-pool-topology-wizard :deep(.wizard-step-title) {
  white-space: nowrap;
  font-weight: 500;
}
.node-pool-topology-wizard :deep(.wizard-step-item) {
  padding-top: 7px;
  padding-bottom: 7px;
}
.node-pool-topology-wizard :deep(.runai-option-group) {
  max-width: 100%;
}
@media (prefers-reduced-motion: reduce) {
  .node-pool-topology-wizard :deep(.folding-icon) {
    transition: none;
  }
}
</style>
