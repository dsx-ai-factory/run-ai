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
</template>
<script lang="ts">
import { computed, defineAsyncComponent, defineComponent, ref } from "vue";
import { useRoute, useRouter, onBeforeRouteLeave } from "vue-router";
import { useQuasar } from "quasar";
import { NodePoolEditFormV2, ENodePoolFormDestination } from "@/components/node-pools/node-pool-edit-form-v2";
import { errorMessages } from "@/common/error-message.constant";
import type { INodePoolFormDraft } from "@/models/node-pool.model";
import { useAppStore } from "@/stores/app.store";
import { NODE_POOL_ROUTE_NAMES } from "@/router/node-pool.routes/node-pool.routes.names";
import { alertUtil } from "@/utils/alert.util";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { useClusterStore } from "@/stores/cluster.store";
import { markNodePoolStepComplete } from "@/composables/node-pool/use-node-pool-wizard-navigation.composable";
import type { Nodepool } from "@/swagger-models/cluster-service-client";

export default defineComponent({
  name: "node-pool-edit",
  components: {
    NodePoolEditFormV2,
    NodePoolTopology: defineAsyncComponent(() => import("../node-pool-topology/node-pool-topology.vue")),
    NodePoolIdentity: defineAsyncComponent(() => import("../node-pool-identity/node-pool-identity.vue")),
    NodePoolScheduling: defineAsyncComponent(() => import("../node-pool-scheduling/node-pool-scheduling.vue")),
  },
  setup() {
    const route = useRoute();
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
    async function onCreatedV2(pool: Nodepool, _draft: INodePoolFormDraft, destination: ENodePoolFormDestination) {
      useClusterStore().setSelectedClusterById(pool.clusterId);
      if (destination === ENodePoolFormDestination.Continue) markNodePoolStepComplete(pool.id, "identity");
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
      savingV2,
      leaveApproved,
    };
  },
  created() {
    useAppStore().setPageLoading(false);
  },
  unmounted() {
    useAppStore().setPageTitleOverride(null);
  },
});
</script>
