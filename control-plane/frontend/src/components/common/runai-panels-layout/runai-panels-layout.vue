<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <div
    class="runai-panels-layout-wrapper"
    :class="{ 'runai-panels-layout-wrapper--responsive': responsiveLayout }"
    :style="layoutStyle"
  >
    <section
      class="runai-panels-layout"
      :class="{ 'runai-panels-layout--hide-right': hideRight, 'runai-panels-layout--responsive': responsiveLayout }"
    >
      <!-- Track focus from slotted controls so keyboard users can expand the rail too. -->
      <!-- eslint-disable-next-line vuejs-accessibility/no-static-element-interactions -->
      <aside
        v-if="$slots.left"
        class="panel-left panel-sticky"
        :class="{ 'panel-left--collapsed': collapseLeft, 'panel-left--expanded': expandLeft }"
        :tabindex="collapseLeft ? 0 : undefined"
        aria-label="Form summary"
        @mouseenter="leftHovered = true"
        @mouseleave="leftHovered = false"
        @focusin="onLeftFocusIn"
        @focusout="onLeftFocusOut"
      >
        <div class="panel-left-content">
          <slot name="left" :collapsed="collapseLeft && !expandLeft" :expanded="expandLeft"></slot>
        </div>
      </aside>

      <!-- Main Content Slot -->
      <main class="panel-main">
        <slot></slot>
      </main>

      <!-- Right Panel Slot -->
      <aside
        v-if="$slots.right"
        v-show="!hideRight"
        class="panel-right panel-sticky"
        aria-label="Additional information"
      >
        <slot name="right"></slot>
      </aside>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { useQuasar } from "quasar";
import type { IRunaiPanelsLayoutProps } from "@/models/runai-panels-layout.model";

defineOptions({
  name: "runai-panels-layout",
});

const props = withDefaults(defineProps<IRunaiPanelsLayoutProps>(), {
  marginTop: "24px",
  responsive: false,
  width: "820px", // 1300px - 220 * 2( side panels ) - 20 * 2 (gap)  = 820px main panel width
  leftWidth: "220px",
  rightWidth: "220px",
  collapsedLeftWidth: "56px",
  hideRightOnSmallScreen: false,
  collapseLeftOnSmallScreen: false,
  hideRightBreakpoint: 1460,
  collapseLeftBreakpoint: 1230,
});

// using computed instead of calc() scss method due to some caveats:
// when combining v-bind() and calc() in the same expression as it does not always trigger the correct calculation.
const stickyTop = computed(() => {
  const marginValue = parseInt(props.marginTop);
  // 60px is the height of the app header
  const appHeaderValue = 60;
  return `${marginValue + appHeaderValue}px`;
});

const $q = useQuasar();
const hideRight = computed(() => props.hideRightOnSmallScreen && $q.screen.width < props.hideRightBreakpoint);
const collapseLeft = computed(() => props.collapseLeftOnSmallScreen && $q.screen.width < props.collapseLeftBreakpoint);
const leftHovered = ref(false);
const leftFocused = ref(false);
const expandLeft = computed(() => collapseLeft.value && (leftHovered.value || leftFocused.value));

// A click leaves focus on the clicked step, so only keyboard focus keeps the rail open once the pointer leaves.
const onLeftFocusIn = (event: FocusEvent) => {
  leftFocused.value = (event.target as Element).matches(":focus-visible");
};

const onLeftFocusOut = (event: FocusEvent) => {
  leftFocused.value = (event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null);
};

const responsiveLayout = computed(
  () => props.responsive || props.hideRightOnSmallScreen || props.collapseLeftOnSmallScreen,
);
const layoutStyle = computed(() => ({
  "--layout-width": `calc(${collapseLeft.value ? props.collapsedLeftWidth : props.leftWidth} + ${props.width} + ${hideRight.value ? "20px" : `${props.rightWidth} + 40px`})`,
  "--layout-left-width": collapseLeft.value ? props.collapsedLeftWidth : props.leftWidth,
  "--layout-right-width": props.rightWidth,
  "--layout-left-content-width": collapseLeft.value && !expandLeft.value ? props.collapsedLeftWidth : props.leftWidth,
}));
</script>

<style scoped lang="scss">
.runai-panels-layout-wrapper {
  width: 100%;
  display: flex;
  justify-content: center;

  &--responsive {
    // Only opted-in flows give shrink-to-fit parents a preferred width.
    width: var(--layout-width);
    max-width: 100%;
    margin-inline: auto;
    min-width: 0;
  }
}

.runai-panels-layout {
  margin-top: v-bind(marginTop);
  display: grid;
  grid-template-columns: var(--layout-left-width) 1fr var(--layout-right-width);
  gap: 20px;
  align-items: flex-start;
  min-width: 1300px;

  &--responsive {
    grid-template-columns: var(--layout-left-width) minmax(0, 1fr) var(--layout-right-width);
    width: 100%;
    min-width: 0;
    max-width: var(--layout-width);

    .panel-main {
      grid-column: 2;
      min-width: 0;
      width: auto;
    }

    .panel-left {
      grid-column: 1;
      grid-row: 1;
    }

    .panel-right {
      grid-column: 3;
      grid-row: 1;
    }
  }

  &--hide-right {
    grid-template-columns: var(--layout-left-width) minmax(0, 1fr);
  }
}

.panel-main {
  min-width: 600px;
  width: v-bind("props.width");
}

.panel-left-content {
  width: var(--layout-left-content-width);
}

.panel-left--expanded {
  // The grid keeps the mini rail's width while the content overlays its neighbour.
  z-index: 2;
}

.panel-sticky {
  top: v-bind(stickyTop);
  position: sticky;
}
</style>
