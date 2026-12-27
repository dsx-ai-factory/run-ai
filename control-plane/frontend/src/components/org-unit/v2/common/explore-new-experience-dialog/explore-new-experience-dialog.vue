<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-base-dialog
    :model-value="modelValue"
    :hide-x="true"
    :is-modal-persistent="true"
    custom-class="explore-new-experience-dialog"
    :aid="dialogAid"
    @close="showLeaveConfirmation"
  >
    <template #header>
      <div class="row items-center justify-between full-width">
        <span class="text-b-h4-alt">{{ content.title }}</span>
        <q-btn
          class="explore-dialog-close-btn text-black-54"
          icon="ph-bold ph-x close-icon"
          flat
          round
          :aid="closeBtnAid"
          @click="showLeaveConfirmation"
        >
          <q-tooltip>Leave the guide</q-tooltip>
        </q-btn>
      </div>
    </template>

    <template #body>
      <div>{{ content.body }}</div>
      <div class="explore-dialog-hint">To view the guide later, go to Help > Guided steps</div>
    </template>

    <template #footer>
      <q-btn flat color="primary" label="Skip" :aid="skipBtnAid" @click="showLeaveConfirmation" />
      <q-btn color="primary" label="Start guided tour" :aid="startBtnAid" @click="handleStartTour" />
    </template>
  </runai-base-dialog>

  <!-- Leave Confirmation Modal -->
  <guided-tour-leave-confirm-modal v-model="showConfirmModal" @go-back="hideLeaveConfirmation" @leave="confirmLeave" />
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { RunaiBaseDialog } from "@/components/common/runai-base-dialog";
import { GuidedTourLeaveConfirmModal } from "@/components/common/guided-tour-popup";

export type EntityType = "project" | "project-v3" | "department" | "department-v3" | "node-pool";

interface IDialogContent {
  title: string;
  body: string;
}

const DEPARTMENT_V3_CONTENT: IDialogContent = {
  title: "Department Creation Just Got Better",
  body: "We've refined the experience you already know, with a clearer layout, faster setup, and more control over resource distribution. Take a quick tour to see what's changed.",
};

const PROJECT_V3_CONTENT: IDialogContent = {
  title: "Project Creation Just Got Better",
  body: DEPARTMENT_V3_CONTENT.body,
};

const NODE_POOL_CONTENT: IDialogContent = {
  title: "Node Pool Creation Just Got Better",
  body: "Get to know the new node pool creation experience, which gives you more visibility and control over resource distribution.",
};

const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    entityType?: EntityType;
  }>(),
  {
    entityType: "project",
  },
);

const emit = defineEmits<{
  (e: "update:model-value", value: boolean): void;
  (e: "skip"): void;
  (e: "start-tour"): void;
}>();

const showConfirmModal = ref(false);
const isLeaving = ref(false);

// Stays set while the dialog hides, so a second click can't act again; a later open starts fresh.
watch(
  () => props.modelValue,
  (open) => {
    if (open) isLeaving.value = false;
  },
);

const ENTITY_CONTENT: Partial<Record<EntityType, IDialogContent>> = {
  "node-pool": NODE_POOL_CONTENT,
  "department-v3": DEPARTMENT_V3_CONTENT,
  "project-v3": PROJECT_V3_CONTENT,
};

const content = computed<IDialogContent>(
  () =>
    ENTITY_CONTENT[props.entityType] ?? {
      title: "Explore the New Experience",
      body: `Start a guided tour to explore the new ${props.entityType} creation experience, which gives you more visibility and control over resource distribution.`,
    },
);

const dialogAid = computed(() => `explore-new-experience-dialog-${props.entityType}`);
const skipBtnAid = computed(() => `explore-dialog-skip-btn-${props.entityType}`);
const startBtnAid = computed(() => `explore-dialog-start-btn-${props.entityType}`);
const closeBtnAid = computed(() => `explore-dialog-close-btn-${props.entityType}`);

const closeDialog = (): void => {
  emit("update:model-value", false);
};

const showLeaveConfirmation = (): void => {
  if (isLeaving.value) return;
  showConfirmModal.value = true;
};

const hideLeaveConfirmation = (): void => {
  showConfirmModal.value = false;
};

const confirmLeave = (): void => {
  isLeaving.value = true;
  showConfirmModal.value = false;
  emit("skip");
  closeDialog();
};

const handleStartTour = (): void => {
  isLeaving.value = true;
  emit("start-tour");
  closeDialog();
};
</script>

<style lang="scss">
.explore-new-experience-dialog {
  width: 490px;

  .runai-base-dialog-header {
    overflow: visible;

    h6 {
      width: 100%;
      overflow: visible;
    }
  }

  .explore-dialog-close-btn {
    flex-shrink: 0;
    width: 36px;
    height: 36px;
    min-width: 36px;
    min-height: 36px;
  }

  .close-icon {
    &.q-icon {
      font-size: 20px;
    }
  }
  .runai-base-dialog-body {
    font-size: 16px;
    line-height: 30px;
  }

  .explore-dialog-hint {
    margin-top: 30px;
    font-size: 14px;
  }

  .runai-base-dialog-footer {
    padding: 16px;
  }
}
</style>
