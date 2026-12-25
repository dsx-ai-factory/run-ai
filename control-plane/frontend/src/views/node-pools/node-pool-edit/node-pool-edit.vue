<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <node-pool-topology v-if="editStep === 'topology'" />
  <node-pool-scheduling v-else-if="editStep === 'scheduling'" />
  <node-pool-identity v-else-if="editStep === 'identity'" />
  <node-pool-edit-form-v2
    v-else
    :initial-cluster-id="initialClusterId"
    @created="onCreatedV2"
    @leave-approved="leaveApproved = true"
    @busy-change="savingV2 = $event"
  />
  <explore-new-experience-dialog
    v-if="isCreate"
    v-model="showExploreDialog"
    entity-type="node-pool"
    @skip="markTourSeen"
    @start-tour="startTour"
  />
</template>
<script lang="ts">
import { computed, inject, defineComponent, onMounted, ref, watch } from "vue";
import { useRoute, useRouter, onBeforeRouteLeave } from "vue-router";
import { nodePoolWizardStateKey } from "@/composables/node-pool/node-pool-wizard-state";
import NodePoolTopology from "../node-pool-topology/node-pool-topology.vue";
import NodePoolIdentity from "../node-pool-identity/node-pool-identity.vue";
import NodePoolScheduling from "../node-pool-scheduling/node-pool-scheduling.vue";
import { useQuasar } from "quasar";
import { NodePoolEditFormV2, ENodePoolFormDestination } from "@/components/node-pools/node-pool-edit-form-v2";
import { errorMessages } from "@/common/error-message.constant";
import type { INodePoolFormDraft } from "@/models/node-pool.model";
import { useAppStore } from "@/stores/app.store";
import { NODE_POOL_ROUTE_NAMES } from "@/router/node-pool.routes/node-pool.routes.names";
import { alertUtil } from "@/utils/alert.util";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { useClusterStore } from "@/stores/cluster.store";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { usePermissionStore } from "@/stores/permissions.store";
import { Action, ResourceType } from "@/swagger-models/authorization-client";
import { ExploreNewExperienceDialog } from "@/components/org-unit/v2/common/explore-new-experience-dialog";
import { STORAGE_KEYS } from "@/models/storage.model";
import { storageUtil } from "@/utils/storage.util";
import { markNodePoolStepComplete } from "@/composables/node-pool/use-node-pool-wizard-navigation.composable";
import type { Nodepool } from "@/swagger-models/cluster-service-client";

export default defineComponent({
  name: "node-pool-edit",
  components: {
    NodePoolEditFormV2,
    ExploreNewExperienceDialog,
    NodePoolTopology,
    NodePoolIdentity,
    NodePoolScheduling,
  },
  setup() {
    const route = useRoute();
    const wizard = inject(nodePoolWizardStateKey, undefined);
    const router = useRouter();
    const $q = useQuasar();
    const savingV2 = ref(false);
    const leaveApproved = ref(false);
    const isCreate = computed(() => route.name === NODE_POOL_ROUTE_NAMES.NODE_POOL_NEW);
    const editStep = computed(() => {
      if (isCreate.value) return;
      const step = route.query.stepName;
      return step === "scheduling" || step === "topology" ? step : "identity";
    });
    const initialClusterId = typeof route.query.clusterId === "string" ? route.query.clusterId : "";
    onBeforeRouteLeave(() => {
      if (!isCreate.value) return true;
      if (savingV2.value) {
        leaveApproved.value = false;
        $q.notify(alertUtil.getInfo(errorMessages.NODE_POOL_CREATION_IN_PROGRESS));
        return false;
      }
      return leaveApproved.value || requestToLeave();
    });
    const guidedTourStore = useGuidedTourStore();
    const showExploreDialog = ref(false);
    onMounted(() => {
      if (!isCreate.value) return;
      showExploreDialog.value =
        route.query.startTour === "true" || !storageUtil.get<boolean>(STORAGE_KEYS.NODE_POOL_TOUR_SEEN);
    });
    // Help > Guided steps changes only the query when this form is already open.
    watch(
      () => route.query.t,
      () => {
        if (isCreate.value && route.query.startTour === "true" && !guidedTourStore.isNodePoolTourActive) {
          showExploreDialog.value = true;
        }
      },
    );
    function markTourSeen() {
      storageUtil.save(STORAGE_KEYS.NODE_POOL_TOUR_SEEN, true);
    }
    function startTour() {
      markTourSeen();
      guidedTourStore.openNodePoolGuidedTour({
        canViewDepartments: usePermissionStore().hasPermission(ResourceType.Department, Action.Read),
      });
    }
    async function onCreatedV2(pool: Nodepool, _draft: INodePoolFormDraft, destination: ENodePoolFormDestination) {
      useClusterStore().setSelectedClusterById(pool.clusterId);
      if (destination === ENodePoolFormDestination.Continue) {
        if (wizard) wizard.pool.value = pool;
        markNodePoolStepComplete(pool.id, "identity");
      }
      if (guidedTourStore.isNodePoolTourActive) {
        if (destination === ENodePoolFormDestination.Close) guidedTourStore.destroy();
        else guidedTourStore.continueNodePoolTourAfterCreate(pool.id);
      }
      await router.push(
        destination === ENodePoolFormDestination.Close
          ? {
              name: NODE_POOL_ROUTE_NAMES.NODE_POOL_INDEX,
              query: { createdEntityId: pool.id, clusterId: pool.clusterId },
            }
          : { name: NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT, params: { id: pool.id }, query: { stepName: "scheduling" } },
      );
    }
    return {
      editStep,
      initialClusterId,
      onCreatedV2,
      isCreate,
      showExploreDialog,
      markTourSeen,
      startTour,
      savingV2,
      leaveApproved,
    };
  },
  created() {
    useAppStore().setPageLoading(false);
  },
  unmounted() {
    useAppStore().setPageTitleOverride(null);
    // The keyed router view remounts on every route change. The tour carries over only into the pool it just
    // created; Back to the creation form or any other route would leave its overlay on a page it doesn't describe.
    const guidedTourStore = useGuidedTourStore();
    const next = this.$router.currentRoute.value;
    const intoCreatedPool =
      next.name === NODE_POOL_ROUTE_NAMES.NODE_POOL_EDIT &&
      !!guidedTourStore.nodePoolTourPoolId &&
      next.params.id === guidedTourStore.nodePoolTourPoolId;
    if (guidedTourStore.isNodePoolTourActive && !intoCreatedPool) {
      guidedTourStore.destroy();
    }
  },
});
</script>
