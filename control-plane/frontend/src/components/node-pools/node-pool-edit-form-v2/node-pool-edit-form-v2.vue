<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->
<template>
  <div class="node-pool-edit-form-v2">
    <runai-wizard-layout
      :steps="steps"
      :active-step="activeStep"
      @step-click="onStepClick"
      width="1000px"
      margin-top="26px"
      left-width="200px"
      right-width="200px"
      collapse-left-on-small-screen
      hide-right-on-small-screen
    >
      <runai-form-wrapper
        ref="form"
        :form-state="{ draft, labelEdits }"
        :prevent-leave="preventLeave"
        full-width
        greedy
        @leave-page="onLeave"
      >
        <runai-expansion-wrapper no-first-top-padding no-last-bottom-padding>
          <runai-expansion-item label="Cluster" default-opened disable-closing>
            <runai-section-title title="Select the cluster under which to create this node pool" />
            <div class="cluster-field">
              <runai-cluster-dropdown
                :cluster-id="draft.clusterId"
                :disabled="locked"
                @update:cluster-id="draft.clusterId = $event"
              />
            </div>
          </runai-expansion-item>
          <runai-expansion-item label="Node pool name & description" default-opened disable-closing>
            <runai-name-validation
              v-model="draft.name"
              class="name-field"
              aid="node-pool-name"
              :debounce="0"
              dense
              :disable="locked"
              :rules="[nodePoolUtil.validateName, uniqueName, nameConflictRule]"
              :maxlength="40"
            />
            <!-- maxlength is the shared character cap; the rule also enforces the API UTF-8 byte limit. -->
            <runai-description-input
              v-model="draft.description"
              class="description-field q-mt-lg"
              custom-aid="node-pool-description"
              dense
              :disable="locked"
              :debounce="0"
              :rules="[nodePoolUtil.validateDescription]"
              no-error-icon
            />
          </runai-expansion-item>
          <runai-expansion-item label="Label" default-opened disable-closing>
            <runai-section-title title="Set the label for the nodes that belong to this node pool" />
            <q-select
              :key="`key-${draft.clusterId}`"
              ref="labelKeySelect"
              :model-value="labelEdits.labelKey === undefined ? draft.labelKey : null"
              @input="editLabel('labelKey', $event)"
              @update:model-value="selectLabel('labelKey', $event)"
              @blur="restoreLabelInput('labelKey', labelEdits.labelKey)"
              @keyup.esc="discardLabelEdit('labelKey')"
              clearable
              clear-icon="ph-bold ph-x"
              class="label-field node-pool-label-input"
              aid="node-pool-label-key"
              label="Key"
              :options="keyOptions"
              :loading="labels.keys.loading"
              :hint="labels.keys.error"
              @virtual-scroll="
                ({ to }) => {
                  if (to >= keyOptions.length - 2) void labels.moreKeys();
                }
              "
              option-label="value"
              use-input
              fill-input
              hide-selected
              emit-value
              map-options
              input-debounce="250"
              :disable="locked || !draft.clusterId"
              :rules="[
                () => labelEdits.labelKey === undefined || 'Select a key or press Escape to discard your edit.',
                nodePoolUtil.validateLabelKey,
              ]"
              no-error-icon
              @filter="filterKeys"
              @new-value="addKey"
            >
              <template #option="scope">
                <q-item v-bind="scope.itemProps">
                  <q-item-section>{{ scope.opt.label }}</q-item-section>
                </q-item>
              </template>
            </q-select>
            <q-select
              v-if="draft.labelKey"
              :key="`value-${draft.labelKey}`"
              ref="labelValueSelect"
              :model-value="labelEdits.labelValue === undefined ? draft.labelValue : null"
              @input="editLabel('labelValue', $event)"
              @update:model-value="selectLabel('labelValue', $event)"
              @blur="restoreLabelInput('labelValue', labelEdits.labelValue)"
              @keyup.esc="discardLabelEdit('labelValue')"
              clearable
              clear-icon="ph-bold ph-x"
              class="label-field node-pool-label-input"
              aid="node-pool-label-value"
              label="Value"
              :options="valueOptions"
              :loading="labels.values.loading"
              :hint="labels.values.error"
              @virtual-scroll="
                ({ to }) => {
                  if (to >= valueOptions.length - 2) void labels.moreValues();
                }
              "
              option-label="value"
              use-input
              fill-input
              hide-selected
              emit-value
              map-options
              input-debounce="250"
              :disable="locked"
              :rules="[
                () => labelEdits.labelValue === undefined || 'Select a value',
                nodePoolUtil.validateLabelValue,
                uniqueLabel,
              ]"
              reactive-rules
              no-error-icon
              @filter="filterValues"
              @new-value="addValue"
            >
              <template #option="scope">
                <q-item v-bind="scope.itemProps">
                  <q-item-section>{{ scope.opt.label }}</q-item-section>
                  <q-tooltip v-if="scope.opt.disable">{{ errorMessages.NODE_POOL_LABEL_IN_USE }}</q-tooltip>
                </q-item>
              </template>
            </q-select>
          </runai-expansion-item>
        </runai-expansion-wrapper>
      </runai-form-wrapper>
      <template #content-footer>
        <div class="creation-footer row justify-end">
          <runai-btn
            aid="create-node-pool-close"
            flat
            color="primary"
            :aria-busy="closing"
            :disable="busy && !created"
            @click="close"
          >
            <q-spinner v-if="closing" size="18px" class="q-mr-sm" aria-hidden="true" />
            {{ created ? "Close" : "Create node pool & close" }}
          </runai-btn>
          <runai-btn
            aid="create-node-pool-continue"
            color="primary"
            :aria-busy="continuing"
            :disable="busy"
            @click="submit(ENodePoolFormDestination.Continue)"
          >
            <q-spinner v-if="continuing" size="18px" class="q-mr-sm" aria-hidden="true" />
            {{ retryDiscovery ? "Retry" : "Create node pool & continue" }}
          </runai-btn>
        </div>
      </template>
      <template #right-sidebar>
        <node-pool-wizard-summary :pool="created ?? draft" :cluster-name="clusterName" :supports="topologySupport" />
      </template>
    </runai-wizard-layout>
    <unsaved-changes-dialog
      v-if="unsavedGuard.dialog.isOpen.value"
      :model-value="true"
      @update:model-value="unsavedGuard.cancelPending()"
      @save="saveStepChanges"
      @discard="unsavedGuard.confirmAction('discard')"
    />
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onScopeDispose, reactive, ref, toRef, watch } from "vue";
import { type QSelect, useQuasar } from "quasar";
import NodePoolWizardSummary from "@/components/node-pools/node-pool-wizard-summary/node-pool-wizard-summary.vue";
import RunaiWizardLayout from "@/components/common/runai-wizard-layout/runai-wizard-layout.vue";
import RunaiFormWrapper from "@/components/common/runai-form-wrapper/runai-form-wrapper.vue";
import RunaiExpansionWrapper from "@/components/common/runai-expansion-wrapper/runai-expansion-wrapper.vue";
import RunaiExpansionItem from "@/components/common/runai-expansion-item/runai-expansion-item.vue";
import RunaiClusterDropdown from "@/components/common/runai-cluster-selection/runai-cluster-dropdown/runai-cluster-dropdown.vue";
import RunaiDescriptionInput from "@/components/common/runai-description-input/runai-description-input.vue";
import RunaiNameValidation from "@/components/common/runai-name-validation/runai-name-validation.vue";
import RunaiSectionTitle from "@/components/common/runai-section-title/runai-section-title.vue";
import RunaiBtn from "@/components/common/runai-btn/runai-btn.vue";
import { useClusterStore } from "@/stores/cluster.store";
import { useNodePoolStore } from "@/stores/node-pool.store";
import { alertUtil } from "@/utils/alert.util";
import { deepCopy } from "@/utils/common.util";
import type { Nodepool } from "@/swagger-models/cluster-service-client";
import { useNodePoolForm } from "@/composables/node-pool/use-node-pool-form.composable";
import { nodePoolUtil } from "@/utils/node-pool.util/node-pool.util";
import { errorMessages } from "@/common/error-message.constant";
import { getNodePoolWizardSteps, type INodePoolFormDraft } from "@/models/node-pool.model";

import { ENodePoolFormDestination } from "./node-pool-edit-form-v2.model";
import { useNodePoolTopologySupport } from "@/composables/node-pool/use-node-pool-topology-support.composable";
import { useNodeLabelOptions } from "@/composables/node-pool/use-node-label-options.composable";
import { useWizardLayout } from "@/composables/use-wizard-layout.composable";
import { provideUnsavedChangesGuard } from "@/composables/org-unit/use-unsaved-changes-guard.composable";
import { UnsavedChangesDialog } from "@/components/org-unit/v2/common/unsaved-changes-dialog";
const props = withDefaults(defineProps<{ initialClusterId?: string }>(), { initialClusterId: "" });
const emit = defineEmits<{
  "leave-approved": [];
  "busy-change": [busy: boolean];
  created: [pool: Nodepool, draft: INodePoolFormDraft, destination: ENodePoolFormDestination];
}>();
const {
  draft,
  pools,
  loading,
  poolLookupFailed,
  submitError,
  submitting,
  created,
  nameConflict,
  loadPools,
  create,
  cancelDiscovery,
} = useNodePoolForm(props.initialClusterId);
const clusterStore = useClusterStore();
const nodePoolStore = useNodePoolStore();
const $q = useQuasar();
const form = ref<InstanceType<typeof RunaiFormWrapper>>();
const nameConflictRule = computed(() => (nameConflict.value ? () => errorMessages.NAME_ALREADY_EXIST : () => true));
const validating = ref(false);
const retryDiscovery = ref(false);
const destination = ref<ENodePoolFormDestination>();
const closing = computed(() => submitting.value && destination.value === ENodePoolFormDestination.Close);
const continuing = computed(() => submitting.value && destination.value === ENodePoolFormDestination.Continue);
// Disabling a Quasar field clears its validation errors, so lock only once saving starts.
const locked = computed(() => submitting.value || !!created.value);
const busy = computed(() => validating.value || submitting.value || loading.value);
// Discovery can continue after the pool has been saved. Only the save itself blocks leaving.
const preventLeave = computed(() => validating.value || (submitting.value && !created.value));
watch(preventLeave, (value) => emit("busy-change", value), { flush: "sync" });
watch(
  created,
  () => {
    nodePoolStore.removeNodePoolsByClusterId(draft.clusterId);
    form.value?.initFirstState();
    form.value?.updateDirtyState();
  },
  { once: true, flush: "sync" },
);
const topologySupport = useNodePoolTopologySupport(() => (created.value ?? draft).clusterId);
const clusterName = computed(() => clusterStore.clusterList.find((c) => c.uuid === draft.clusterId)?.name);
const { steps, activeStep, handleStepClick, markStepComplete } = useWizardLayout(
  getNodePoolWizardSteps(true),
  "identity",
);
const unsavedGuard = provideUnsavedChangesGuard();
const initialDraft = deepCopy(draft);
const unregisterGuard = unsavedGuard.registerStepGuard("identity", {
  isDirty: () => !!form.value?.isDirty,
  save: async () => {
    // The guard owns navigation. Only an explicit Continue needs to wait for node discovery.
    if (!created.value && !(await submit())) throw new Error(errorMessages.NODE_POOL_SAVE_FAILED);
  },
  discard: () => {
    delete labelEdits.labelKey;
    delete labelEdits.labelValue;
    Object.assign(draft, deepCopy(initialDraft));
    form.value?.initFirstState();
    form.value?.updateDirtyState();
  },
});
onScopeDispose(unregisterGuard);
async function onStepClick(payload: Parameters<typeof handleStepClick>[0]) {
  if (
    payload.name === activeStep.value ||
    busy.value ||
    !steps.value.some((step) => step.name === payload.name && !step.disabled)
  )
    return;
  await unsavedGuard.requestAction({ stepName: activeStep.value, onProceed: () => handleStepClick(payload) });
}
async function saveStepChanges() {
  try {
    await unsavedGuard.confirmAction("save");
  } catch {
    /* Validation keeps the user on the current step. */
  }
}
type LabelField = "labelKey" | "labelValue";
const labelEdits = reactive<Partial<Record<LabelField, string>>>({});
const labelKeySelect = ref<QSelect>();
const labelValueSelect = ref<QSelect>();
watch(
  () => draft.clusterId,
  () => {
    delete labelEdits.labelKey;
    delete labelEdits.labelValue;
  },
);
watch(
  () => draft.labelKey,
  () => delete labelEdits.labelValue,
);

function editLabel(field: LabelField, event: Event) {
  if (!(event.target instanceof HTMLInputElement)) return;
  if (event.target.value === draft[field]) delete labelEdits[field];
  else labelEdits[field] = event.target.value;
}
function selectLabel(field: LabelField, value: string | null) {
  delete labelEdits[field];
  draft[field] = value ?? "";
}
async function restoreLabelInput(field: LabelField, text?: string) {
  if (text === undefined) return;
  // QSelect restores its model after emitting blur, even when the user has only typed a replacement.
  await nextTick();
  const select = field === "labelKey" ? labelKeySelect.value : labelValueSelect.value;
  select?.updateInputValue(text, true);
}
function discardLabelEdit(field: LabelField) {
  if (labelEdits[field] === undefined) return;
  delete labelEdits[field];
  void restoreLabelInput(field, draft[field]);
}
const labels = useNodeLabelOptions(toRef(draft, "clusterId"), toRef(draft, "labelKey"));
const keySearch = ref("");
const valueSearch = ref("");
const unavailableValues = computed(() =>
  pools.value
    .filter((p) => p.labelKey === draft.labelKey)
    .map((p) => p.labelValue)
    .filter((v): v is string => typeof v === "string"),
);
const keyOptions = computed(() => nodePoolUtil.labelOptions(labels.keys.options, keySearch.value, [], "key"));
const valueOptions = computed(() =>
  nodePoolUtil.labelOptions(
    labels.values.options,
    valueSearch.value,
    unavailableValues.value.filter((value) => value.includes(valueSearch.value)),
  ),
);
function filterKeys(value: string, update: (fn: () => void) => void) {
  keySearch.value = value;
  void labels.searchKeys(value).then(() =>
    update(() => {
      /* Options are supplied reactively by the request. */
    }),
  );
}
function filterValues(value: string, update: (fn: () => void) => void) {
  valueSearch.value = value;
  void labels.searchValues(value).then(() =>
    update(() => {
      /* Options are supplied reactively by the request. */
    }),
  );
}
function addKey(value: string, done: (value: string, mode: "add-unique") => void) {
  done(value, "add-unique");
}
function addValue(value: string, done: (value: string, mode: "add-unique") => void) {
  if (!unavailableValues.value.includes(value)) done(value, "add-unique");
}
function uniqueLabel(value: string) {
  return !unavailableValues.value.includes(value) || errorMessages.NODE_POOL_LABEL_IN_USE;
}
function uniqueName(value: string) {
  return !pools.value.some((p) => p.name === value) || errorMessages.NAME_ALREADY_EXIST;
}
let completed = false;
let dismissWarning: (() => void) | undefined;
function clearWarning() {
  dismissWarning?.();
  dismissWarning = undefined;
}
function completeCreation(pool: Nodepool, target?: ENodePoolFormDestination) {
  if (completed) return;
  completed = true;
  cancelDiscovery();
  clearWarning();
  $q.notify(alertUtil.getSuccess(`Node pool ${draft.name} created`));
  markStepComplete("identity");
  if (target) emit("created", pool, deepCopy(draft), target);
}
function onLeave() {
  // The header already handles navigation once the form approves leaving.
  if (created.value) completeCreation(created.value);
  emit("leave-approved");
}
function close() {
  if (created.value) completeCreation(created.value, ENodePoolFormDestination.Close);
  else void submit(ENodePoolFormDestination.Close);
}
async function submit(target?: ENodePoolFormDestination) {
  if (busy.value || completed) return;
  clearWarning();
  destination.value = target;
  if (!created.value) {
    validating.value = true;
    let valid: boolean;
    try {
      if (poolLookupFailed.value && !(await loadPools())) {
        if (poolLookupFailed.value) $q.notify(alertUtil.getError(errorMessages.NODE_POOL_LOOKUP_FAILED));
        return;
      }
      valid = !!(await form.value?.validate());
    } finally {
      validating.value = false;
    }
    if (!valid) return;
  }
  const result = await create({ waitForDiscovery: target === ENodePoolFormDestination.Continue });
  if (!form.value || completed) return;
  if (!result) {
    if (created.value) {
      retryDiscovery.value = true;
      dismissWarning = $q.notify(
        alertUtil.getWarning(
          `Node pool ${draft.name} was created, but its nodes couldn't be confirmed. Retry or close.`,
        ),
      );
    } else if (submitError.value) $q.notify(alertUtil.getError(`Node pool ${draft.name} couldn't be created`));
    return;
  }
  completeCreation(result, target);
  return true;
}
</script>
<style scoped lang="scss">
.node-pool-edit-form-v2 {
  padding-bottom: 26px;
}
.node-pool-edit-form-v2 :deep(.wizard-step-item) {
  padding-block: 7px;
}
.node-pool-edit-form-v2 :deep(.wizard-step-title) {
  white-space: nowrap;
}
.cluster-field {
  max-width: 655px;
  margin-top: 26px;
}
.name-field {
  max-width: 510px;
}
.description-field {
  max-width: 702px;
}
.label-field {
  max-width: 380px;
  margin-top: 26px;
}
.creation-footer :deep(.runai-btn[aria-busy="true"]) {
  // Quasar sets disabled opacity with !important. Keep the active spinner and label at full contrast.
  opacity: 1 !important;
}
.creation-footer {
  gap: 16px;
  width: 100%;
  margin-top: 30px;
}

.label-field + .label-field {
  margin-top: 30px;
  margin-bottom: 10px;
}
.label-field.q-field--error {
  padding-bottom: 0;
}
.label-field.q-field--error :deep(.q-field__bottom) {
  position: static;
  transform: none;
  padding: 7px 0 0;
}
.label-field.q-field--error :deep(.q-field__messages),
.label-field.q-field--error :deep(.q-field__messages > div) {
  font-size: 12px;
  line-height: 16.8px;
}
</style>
