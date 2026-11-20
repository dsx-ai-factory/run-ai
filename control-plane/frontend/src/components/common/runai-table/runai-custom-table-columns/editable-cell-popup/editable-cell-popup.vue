<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <q-td @click.stop class="editable-cell-popup" :class="cellClass">
    <div
      class="cell-trigger text-b-main"
      role="button"
      tabindex="0"
      :aria-disabled="disabled"
      :aria-label="triggerAriaLabel"
      aria-haspopup="dialog"
      @click.stop="handleTriggerClick"
      @keydown.enter.prevent="handleTriggerClick"
      @keydown.space.prevent="handleTriggerClick"
    >
      <slot name="display">{{ displayValue }}</slot>
      <q-tooltip v-if="disabled && disabledTooltip" max-width="300px">{{ disabledTooltip }}</q-tooltip>
    </div>
    <q-menu
      ref="menuRef"
      v-model="isOpen"
      no-parent-event
      anchor="bottom middle"
      self="top middle"
      class="editable-cell-popup-menu"
      role="dialog"
      :aria-label="title"
      :class="popupClass"
      @before-show="emit('before-show')"
      @show="handleMenuShow"
      @hide="handleMenuHide"
    >
      <q-card ref="cardRef" class="popup-card">
        <q-card-section class="row justify-between items-center q-py-sm">
          <div class="text-weight-medium">
            <slot name="title">{{ title }}</slot>
          </div>
          <q-btn
            flat
            aria-label="Close editor"
            icon="ph-bold ph-x"
            class="q-pa-xs runai-icon-btn--default text-icon-default"
            round
            v-close-popup
          />
        </q-card-section>

        <q-card-section class="q-py-sm q-px-md" @keydown.enter="preventInputEnter" @keyup.enter="handleInputEnter">
          <slot name="input"></slot>
        </q-card-section>

        <q-card-section class="row justify-end q-py-sm">
          <q-btn flat color="primary" label="APPLY" :disable="disabled || isSubmitDisabled" @click="handleApplyClick" />
        </q-card-section>
      </q-card>
    </q-menu>
  </q-td>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { QCard, QMenu } from "quasar";

export type EditableCellState = "default" | "active" | "warning" | "error";

defineOptions({ name: "EditableCellPopup" });

const props = withDefaults(
  defineProps<{
    title: string;
    triggerAriaLabel?: string;
    popupClass?: string;
    canApply?: () => boolean;
    displayValue?: string | number;
    state?: EditableCellState;
    isSubmitDisabled?: boolean; // Disables the Apply/Submit button (e.g., when validation fails)
    disabled?: boolean; // Disables the entire cell (prevents opening the popup)
    disabledTooltip?: string;
  }>(),
  {
    displayValue: "-",
    state: "default",
    isSubmitDisabled: false,
    disabled: false,
    disabledTooltip: "",
  },
);

const emit = defineEmits<{
  apply: [];
  reset: [];
  opened: [];
  "before-show": [];
}>();

const isOpen = ref(false);

const cellClass = computed(() => {
  if (props.disabled) return "cell--disabled";
  if (isOpen.value) return "cell--active";
  return "";
});

watch(
  () => props.disabled,
  (disabled) => {
    if (disabled) isOpen.value = false;
  },
);

const handleTriggerClick = () => {
  if (props.disabled) return;
  isOpen.value = true;
};

const menuRef = ref<QMenu>();
const cardRef = ref<QCard>();

// Help text and validation load after the menu opens and make it taller. Quasar places the menu only when it
// opens, so re-place it as it grows, or the Apply button can end up below the viewport.
let resizeObserver: ResizeObserver | undefined;
const handleMenuShow = () => {
  emit("opened");
  const card = cardRef.value?.$el as HTMLElement | undefined;
  card?.querySelector<HTMLElement>("input:not([disabled]), textarea:not([disabled])")?.focus();
  if (!card || typeof ResizeObserver === "undefined") return;
  resizeObserver?.disconnect();
  resizeObserver = new ResizeObserver(() => menuRef.value?.updatePosition());
  resizeObserver.observe(card);
};

const handleMenuHide = () => {
  resizeObserver?.disconnect();
  resizeObserver = undefined;
  emit("reset");
};

onBeforeUnmount(() => resizeObserver?.disconnect());

const preventInputEnter = (event: KeyboardEvent) => {
  if (event.target instanceof HTMLInputElement) event.preventDefault();
};

// Applies on keyup: closing returns focus to the cell, and an Enter keyup there would reopen the menu.
const handleInputEnter = (event: KeyboardEvent) => {
  if (event.target instanceof HTMLInputElement) handleApplyClick();
};

const handleApplyClick = () => {
  if (props.disabled || props.isSubmitDisabled || props.canApply?.() === false) return;
  emit("apply");
  isOpen.value = false;
};
</script>

<style scoped lang="scss">
.editable-cell-popup {
  cursor: pointer;

  .cell-trigger {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 100px;
    height: 40px;
    border: 1px solid $grey-4;
    border-radius: 4px;
    cursor: pointer;
    transition: all 0.15s ease;

    &:hover {
      border-color: $grey-9;
    }
  }

  &.cell--active .cell-trigger {
    border: 2px solid $light-green-7;
  }

  &.cell--error .cell-trigger {
    border-color: $negative;
    color: $negative;
  }

  &.cell--warning .cell-trigger {
    border-color: $amber-14;
    color: $amber-14;
  }

  &.cell--disabled .cell-trigger {
    color: var(--b-text-main);
    cursor: not-allowed;
    &:hover {
      border-color: $grey-4;
    }
  }
}
</style>

<style lang="scss">
.editable-cell-popup-menu {
  // Override Quasar's inline max-height to allow the popup to grow when validation errors appear
  max-height: none !important;
  .popup-card {
    width: 200px;
  }
}
</style>
