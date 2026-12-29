<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <compute-summary-layout
    class="nim-inference-submit-form"
    :spec="summarySpec"
    :template-mode="uiState.isWorkloadTemplate"
    :quota-pools="quotaPools"
  >
    <workload-form-wrapper
      :form-state="modelValue"
      :submitting="uiState.submitting"
      init-dirty
      :blurred="uiState.isDrawerOpen"
      @unblur="closeDrawer"
      @leave-page="$emit(EEmitName.LeavePage)"
      :ref="workloadFormWrapper"
    >
      <runai-scope-section
        v-if="uiState.isWorkloadTemplate"
        :read-only="false"
        :init-closed="uiState.isValidScopeSelected"
        kind-of-asset="template"
        :scope-model="scopeModel"
        :allowed-scopes="allowedScopes"
        :key="modelValue.clusterId"
        :selected-cluster-id="modelValue.clusterId"
        back-tooltip="Change scope"
        @changed-scope="updateScope"
        @on-back="
          $emit(EEmitName.NavigationAction, {
            action: EInferenceSubmitFormNavigationActionType.ChangeSection,
            section: EInferenceSubmitFormNavigationSection.Scope,
          })
        "
      />

      <q-linear-progress animation-speed="100" indeterminate v-if="uiState.scopeChangeInProgress" />
      <transition-group name="fade">
        <template v-if="isValidScopeSelected && !uiState.scopeChangeInProgress">
          <workload-template-name-section
            v-if="uiState.isWorkloadTemplate"
            aid="template-name-section"
            support-description
            :model-value="modelValue.name"
            @update:model-value="handleNameChanged"
            :default-opened="!!$route.query.fromCopyId"
            :scope-model="scopeModel"
            :description="modelValue.description"
            :original-name="uiState.originalTemplateName"
            @update:description="handleDescriptionUpdate"
          />

          <title-and-back-section
            v-if="!uiState.isWorkloadTemplate"
            label="Cluster"
            :summary="navigation.clusterName || ''"
            back-tooltip="Change cluster"
            @on-back="$emit(EEmitName.Back)"
          />

          <title-and-back-section
            v-if="!uiState.isWorkloadTemplate"
            label="Project"
            :summary="navigation.projectName || ''"
            back-tooltip="Change project"
            aid="project-section"
            @on-back="$emit(EEmitName.Back)"
          />

          <title-and-back-section
            v-if="navigation.showInferenceType"
            label="Inference server"
            :summary="navigation.typeSummary"
            back-tooltip="Change server"
            @on-back="$emit(EEmitName.Back)"
          />

          <workload-name-section
            v-if="!uiState.isWorkloadTemplate"
            :default-open="navigation.defaultOpenNameSection"
            entity-type="inference"
            :name="modelValue.name"
            @update:name="handleNameChanged"
            :project-id="+modelValue.projectId"
            :cluster-id="modelValue.clusterId"
          />

          <hybrid-nim-model-section
            :workload-spec="modelValue.spec"
            :cluster-id="modelValue.clusterId"
            :policy="policy?.policyData"
            :ui-state="uiState.uiState"
            @update="handleWorkloadSpecUpdate"
            @update:ui-state="$emit(EEmitName.UpdateUIState, $event)"
            :scope-model="scopeModel"
            :required-fields="{
              accessModel: !uiState.isWorkloadTemplate,
              port: !uiState.isWorkloadTemplate,
              profile: !uiState.isWorkloadTemplate,
            }"
            :show-create-new-personal-credentials-btn="!uiState.isWorkloadTemplate"
            :show-personal-credentials-option="!uiState.isWorkloadTemplate"
            :supports-docker-registry="features.supportsDockerRegistry"
            :force-hide-info-box="uiState.isWorkloadTemplate"
            support-authenticated-ngc
          />

          <hybrid-compute-resource-section
            v-if="showModelResources"
            :gpu-inventory="gpuInventory"
            :key="`hc-${sectionTemplates.selectedTemplates['compute-resource'].sectionKey}`"
            :render-key="sectionTemplates.selectedTemplates['compute-resource'].renderKey.toString()"
            :selected-name="
              selectedRecommendation
                ? getGpuRecommendationLabel(selectedRecommendation)
                : sectionTemplates.selectedComputeName
            "
            :workload-spec="modelValue.spec"
            :project-node-types="clusterConfig.selectedProjectNodeTypes"
            :node-pools-resources="clusterConfig.projectNodePoolsResources"
            :policy="policy?.policyData"
            :support-multi-fraction-gpu="features.supportMultiFractionGpu"
            :cluster-id="modelValue.clusterId"
            :project-id="gpuInventoryProjectId"
            :auto-scale-options="clusterConfig.autoScaleOptions"
            :support-tolerations="features.supportTolerations"
            :support-linking="uiState.isWorkloadTemplate"
            :is-linked="!!sectionTemplates.selectedTemplates['compute-resource'].isLinked"
            :linked-gpu-type="sectionTemplates.selectedTemplates['compute-resource'].defaultData?.gpuType"
            section-sub-title="Set the resources for each replica"
            @load-section-templates="$emit(EEmitName.DisplayComputesList)"
            @update="handleWorkloadSpecUpdate"
            @reset="resetCompute"
            @clear="clearCompute"
            :hide-specific-sections="{
              nodes: uiState.isWorkloadTemplate,
              affinity: uiState.isWorkloadTemplate,
            }"
            @toggle-linked="$emit(EEmitName.ToggleLinked)"
          >
            <template #load-action>
              <q-badge
                v-if="showRecommendationHint"
                class="recommendations-hint text-b-body1-md"
                aid="gpu-recommendations-hint"
              >
                <q-icon name="ph-bold ph-sparkle" size="16px" />
                Recommendations
              </q-badge>
            </template>
          </hybrid-compute-resource-section>

          <hybrid-data-source-section
            v-if="showModelResources"
            :default-opened="dataSources.shouldOpenModelStoreSection"
            :workload-storage="modelValue.spec.storage"
            :policy-rules="policy?.policyData?.rules?.storage"
            :policy-defaults="policy?.policyData?.defaults?.storage"
            @load-section-templates="$emit(EEmitName.DisplayModelStorageList)"
            @update="handleModelStorageUpdate"
            :secrets="dataSources.secrets"
            :allowed-data-source-types="dataSources.inferenceSupportedDataSources"
            :cluster-id="modelValue.clusterId"
            :show-volume-persistency-section="false"
            :is-volumes-enabled="false"
            custom-section-label="Model store"
            :required="uiState.uiState.accessFromStorage"
            :key="`${uiState.uiState.accessFromStorage}`"
            :can-add-new="false"
          >
            <template #datasource-title>
              <runai-section-title
                title="Select the data source that will serve as a model store"
                tooltip-text="If the model is already stored on the selected data source, it will be loaded from there automatically. Otherwise, it will be stored on the selected data source during the first workload deployment."
                width="350px"
              />
            </template>

            <template #empty-state-title>
              <div class="text-black-54">No data and storage yet.</div>
              <div class="text-black-54">Click the button above to load an existing setup</div>
            </template>
          </hybrid-data-source-section>
        </template>
      </transition-group>
      <template #actions>
        <runai-btn
          flat
          color="primary"
          label="Cancel"
          class="q-mr-sm"
          @click="$emit(EEmitName.Cancel)"
          aid="cancel-btn"
        />
        <runai-dropdown-btn-select
          :options="submitOptions"
          @on-select="onSubmit"
          aid="submit-btn"
          :selected-value="''"
          size="md"
          :flat="false"
          split
          :label="submitOptions[0].label"
          color="primary"
          :no-icon-animation="false"
          :loading="uiState.submitting"
          tooltip-position="right"
        />
      </template>
    </workload-form-wrapper>
    <workload-creation-drawer
      :allowed-data-source-options="dataSources.inferenceSupportedDataSources"
      :is-open="uiState.isDrawerOpen"
      :comply-to="uiState.drawerFilters"
      :entity="uiState.drawerDataEntity"
      :policy-details="policy?.policyViewDetails"
      :created-entity-id="uiState.recentlyCreatedEntityId"
      :cluster-id="modelValue.clusterId"
      @close="handleDrawerAction({ action: ENimInferenceSubmitFormDrawerActionType.Close })"
      @select="handleDrawerAction({ action: ENimInferenceSubmitFormDrawerActionType.Select, selectData: $event })"
      @select-multiple="
        handleDrawerAction({
          action: ENimInferenceSubmitFormDrawerActionType.SelectMultiple,
          selectMultipleData: $event,
        })
      "
      @create-new="
        handleDrawerAction({ action: ENimInferenceSubmitFormDrawerActionType.CreateNew, createNewData: $event })
      "
      :apply-item-modifications-after-loaded="applyItemModificationsAfterLoaded"
      :recommendations="gpuRecommendationItems"
      @recommendations-revealed="recommendationsRevealed = true"
      :recommendations-loading="recommendationsLoading"
    />
  </compute-summary-layout>
</template>

<script lang="ts">
import { useInferenceSummarySpec } from "../use-inference-summary-spec.composable";
import { ComputeSummaryLayout } from "@/components/workload-creation/compute-summary";
import { provideSubmissionQuotaPools } from "@/components/workload-creation/compute-summary/use-submission-quota-pools.composable";
import { computed, defineComponent, type PropType } from "vue";

// components
import { WorkloadFormWrapper } from "@/components/workload/workload-form-wrapper";
import { TitleAndBackSection } from "@/components/section/title-and-back-section";
import { WorkloadNameSection } from "@/components/section/workload-name-section";
import { HybridComputeResourceSection } from "@/components/workload-creation/hybrid-compute-resource-section";
import { WorkloadCreationDrawer } from "@/components/workload-creation/workload-creation-drawer";
import { HybridDataSourceSection } from "@/components/workload-creation/hybrid-data-source-section";
import { HybridNimModelSection } from "@/components/workload-creation/hybrid-nim-model-section";
import { RunaiSectionTitle } from "@/components/common/runai-section-title";
import { RunaiBtn } from "@/components/common/runai-btn";
import { RunaiDropdownBtnSelect } from "@/components/common/runai-dropdown-btn-select";
import { RunaiScopeSection } from "@/components/common/runai-scope-section";
import { WorkloadTemplateNameSection } from "@/components/workload-template/workload-template-name-section";

// types
import type { IScopeModel } from "@/models/global.model";
import type {
  INimInferenceSubmitFormNavigation,
  INimInferenceSubmitFormPolicy,
  INimInferenceSubmitFormSectionTemplates,
  INimInferenceSubmitFormClusterConfig,
  INimInferenceSubmitFormDataSources,
  INimInferenceSubmitFormFeatures,
  INimInferenceSubmitFormUIState,
  INimInferenceSubmitFormDrawerAction,
  INimInferenceSubmitFormNavigationAction,
} from "./nim-inference-submit-form.types";
import { ENimInferenceSubmitFormDrawerActionType } from "./nim-inference-submit-form.types";
import type { IUISuperWorkloadCreationRequest } from "@/models/workload.model";
import type { IInferenceFormUIState } from "@/stores/inference.store";
import { ScopeType } from "@/swagger-models/assets-service-client";
import { Action, type PermittedScopes } from "@/swagger-models/authorization-client";
import {
  EInferenceSubmitFormNavigationActionType,
  EInferenceSubmitFormNavigationSection,
} from "@/components/workload-creation/inference/inference-submit-form/inference-submit-form.types";
import { SUBMIT_OPTIONS } from "./nim-inference-submit-form.types";

// stores
import { useAppStore } from "@/stores/app.store";
import { useInferenceStore } from "@/stores/inference.store";
import { useClusterStore } from "@/stores/cluster.store";
import { useAuthStore } from "@/stores/auth.store";
import { useDataSourceStore } from "@/stores/data-source.store";
import { useWorkloadStore } from "@/stores/workload.store";
import { useWorkloadTemplateStore } from "@/stores/workload-template.store";

// utils
import { inferenceWorkloadUtil } from "@/utils/inference-workload.util/inference-workload.util";
import { scopeUtil } from "@/utils/scope.util";

// validators
import { WorkloadCreationDrawerEntities, type IDrawerListItem } from "@/models/workload-creation-drawer-model";
import { inferenceDataSourceRestrictionsUtil } from "@/utils/inference-data-source-restrictions.util/inference-data-source-restrictions.util";
import { ENimEnvVariableNames, NIM_IMAGE_FOR_HF_MODELS } from "@/models/inference.model";
import { EModelSource } from "@/components/workload-creation/hybrid-nim-model-section/model-source-selector/model-source-selector.model";
import type { RecommendationRequest } from "@/swagger-models/catalog-service-client";
import { alertUtil } from "@/utils/alert.util";
import {
  applyGpuRecommendation,
  applyGpuSettings,
  getGpuSettings,
  getGpuRecommendationId,
  getGpuRecommendationLabel,
  getNimRecommendationRequest,
  gpuRecommendationToDrawerItem,
  type IGpuRecommendation,
  GPU_RECOMMENDATION_ID_PREFIX,
} from "./nim-gpu-recommendations";
import {
  allowedGpuPoolNames,
  useProjectGpuInventory,
} from "@/components/workload-creation/hybrid-compute-resource-section/use-project-gpu-inventory";
import { useNimGpuRecommendations } from "./use-nim-gpu-recommendations";

export enum EEmitName {
  UpdateModelValue = "update:model-value",
  UpdateUIState = "update:ui-state",
  DisplayComputesList = "display-computes-list",
  ResetCompute = "reset-compute",
  ClearComputeTemplate = "clear-compute-template",
  DetachComputeAsset = "detach-compute-asset",
  DisplayModelStorageList = "display-model-storage-list",
  Cancel = "cancel",
  Submit = "submit",
  Back = "back",
  LeavePage = "leave-page",
  DrawerAction = "drawer-action",
  NavigationAction = "navigation-action",
  ToggleLinked = "toggle-linked",
  ScopeChanged = "scope-changed",
}

function applyItemModificationsAfterLoaded(
  entity: WorkloadCreationDrawerEntities,
  items: IDrawerListItem[],
  clusterId?: string,
): IDrawerListItem[] {
  if (entity === WorkloadCreationDrawerEntities.DataSource || entity === WorkloadCreationDrawerEntities.ModelStorage) {
    return inferenceDataSourceRestrictionsUtil.applyInferenceDataSourceRestrictions(items, clusterId || "", true);
  }
  return items;
}

export default defineComponent({
  name: "nim-inference-submit-form",
  components: {
    ComputeSummaryLayout,
    TitleAndBackSection,
    WorkloadFormWrapper,
    WorkloadNameSection,
    HybridComputeResourceSection,
    HybridDataSourceSection,
    WorkloadCreationDrawer,
    HybridNimModelSection,
    RunaiSectionTitle,
    RunaiBtn,
    RunaiDropdownBtnSelect,
    RunaiScopeSection,
    WorkloadTemplateNameSection,
  },
  emits: {
    [EEmitName.UpdateModelValue]: (modelValue: IUISuperWorkloadCreationRequest) => modelValue,
    [EEmitName.UpdateUIState]: (uiState: IInferenceFormUIState) => uiState,
    [EEmitName.DisplayComputesList]: () => true,
    [EEmitName.ResetCompute]: () => true,
    [EEmitName.ClearComputeTemplate]: () => true,
    [EEmitName.DetachComputeAsset]: () => true,
    [EEmitName.DisplayModelStorageList]: () => true,
    [EEmitName.Cancel]: () => true,
    [EEmitName.Submit]: (submitType: string) => submitType,
    [EEmitName.Back]: () => true,
    [EEmitName.LeavePage]: () => true,
    [EEmitName.DrawerAction]: (action: INimInferenceSubmitFormDrawerAction) => action,
    [EEmitName.NavigationAction]: (action: INimInferenceSubmitFormNavigationAction) => action,
    [EEmitName.ToggleLinked]: () => true,
    [EEmitName.ScopeChanged]: (scope: IScopeModel) => scope,
  },
  props: {
    modelValue: {
      type: Object as PropType<IUISuperWorkloadCreationRequest>,
      required: true,
    },
    navigation: {
      type: Object as PropType<INimInferenceSubmitFormNavigation>,
      required: true,
    },
    policy: {
      type: Object as PropType<INimInferenceSubmitFormPolicy>,
      required: false,
    },
    sectionTemplates: {
      type: Object as PropType<INimInferenceSubmitFormSectionTemplates>,
      required: true,
    },
    clusterConfig: {
      type: Object as PropType<INimInferenceSubmitFormClusterConfig>,
      required: true,
    },
    dataSources: {
      type: Object as PropType<INimInferenceSubmitFormDataSources>,
      required: true,
    },
    features: {
      type: Object as PropType<INimInferenceSubmitFormFeatures>,
      required: true,
    },
    uiState: {
      type: Object as PropType<INimInferenceSubmitFormUIState>,
      required: true,
    },
  },
  data() {
    return {
      appStore: useAppStore(),
      inferenceStore: useInferenceStore(),
      clusterStore: useClusterStore(),
      authStore: useAuthStore(),
      dataSourceStore: useDataSourceStore(),
      workloadStore: useWorkloadStore(),
      workloadTemplateStore: useWorkloadTemplateStore(),
      submitOptions: this.uiState.isWorkloadTemplate
        ? [SUBMIT_OPTIONS.submitTemplate, SUBMIT_OPTIONS.advancedSetup]
        : [SUBMIT_OPTIONS.submit, SUBMIT_OPTIONS.advancedSetup],
      workloadFormWrapper: "workloadFormWrapper" as string,
      selectedRecommendation: null as IGpuRecommendation | null,
      previousGpuSettings: null as ReturnType<typeof getGpuSettings> | null,
      recommendationsRevealed: false,
      EEmitName,
      ENimInferenceSubmitFormDrawerActionType,
      EInferenceSubmitFormNavigationActionType,
      EInferenceSubmitFormNavigationSection,
      applyItemModificationsAfterLoaded: applyItemModificationsAfterLoaded,
    };
  },
  setup(props) {
    const isNimCatalogSource = computed(
      () =>
        !props.uiState.isWorkloadTemplate &&
        props.uiState.uiState.selectedModelSource !== EModelSource.HuggingFace &&
        props.modelValue.spec.image !== NIM_IMAGE_FOR_HF_MODELS,
    );
    const showModelResources = computed(
      () =>
        !!props.uiState.isWorkloadTemplate ||
        !!inferenceWorkloadUtil.getNimModelSelection(props.modelValue.spec, props.uiState.uiState.selectedModelSource)
          .name,
    );
    const gpuInventoryProjectId = computed(() =>
      scopeUtil.getGpuInventoryProject(props.modelValue, !!props.uiState.isWorkloadTemplate),
    );
    // The drawer needs the same inventory as the summary before either child mounts.
    const quotaPools = provideSubmissionQuotaPools({
      getClusterId: () => (props.uiState.isWorkloadTemplate ? undefined : props.modelValue.clusterId),
      getProjectId: () => (props.uiState.isWorkloadTemplate ? undefined : gpuInventoryProjectId.value),
      getNames: () => props.modelValue.spec.nodePools,
      isAsset: () => false,
    });
    const gpuInventory = useProjectGpuInventory(
      () => (showModelResources.value ? props.modelValue.clusterId : undefined),
      () => gpuInventoryProjectId.value,
      () =>
        allowedGpuPoolNames(
          props.policy?.policyData?.rules?.nodePools?.options,
          props.clusterConfig.projectNodePoolsResources,
        ),
      quotaPools.inventory,
    );
    // Keep the request stable when applying a recommendation replaces the workload spec.
    const cluster = computed(() => (isNimCatalogSource.value ? props.modelValue.clusterId : ""));
    const image = computed(() => props.modelValue.spec.image);
    const nimRecommendationRequest = computed<RecommendationRequest | undefined>(() =>
      getNimRecommendationRequest(cluster.value, image.value),
    );
    return {
      quotaPools,
      summarySpec: useInferenceSummarySpec(props),
      ...useNimGpuRecommendations(
        gpuInventory,
        () => props.modelValue.projectId,
        () => nimRecommendationRequest.value,
        () => ({
          policy: props.policy?.policyData,
          spec: props.modelValue.spec,
          supportMultiFractionGpu: props.features.supportMultiFractionGpu,
        }),
      ),
      gpuInventory,
      gpuInventoryProjectId,
      showModelResources,
      getGpuRecommendationLabel,
      nimRecommendationRequest,
    };
  },
  computed: {
    gpuRecommendationItems(): IDrawerListItem[] {
      return this.gpuRecommendations.map(gpuRecommendationToDrawerItem);
    },
    showRecommendationHint(): boolean {
      return !this.recommendationsRevealed && this.gpuRecommendations.length > 0;
    },
    allowedScopes(): PermittedScopes {
      return this.workloadTemplateStore.actionPermissionsByScopes[Action.Create];
    },
    scopeModel(): IScopeModel {
      if (!this.modelValue.scopeType || !this.modelValue.scopeId) {
        return scopeUtil.getScopeModelFromTypeAndId(ScopeType.Project, this.modelValue.projectId?.toString() || "");
      }
      return scopeUtil.getScopeModelFromTypeAndId(
        this.modelValue.scopeType as ScopeType,
        this.modelValue.scopeId as string,
      );
    },
    isValidScopeSelected(): boolean {
      if (!this.uiState.isWorkloadTemplate) return true;
      return this.uiState.isValidScopeSelected || false;
    },
  },
  methods: {
    applyRecommendation(recommendation: IGpuRecommendation): void {
      const spec = applyGpuRecommendation(this.modelValue.spec, recommendation);
      if (!this.uiState.isWorkloadTemplate) {
        spec.nodePools = this.gpuInventory.nodePoolsForGpuType(
          recommendation.gpuType,
          spec.nodePools,
          this.policy?.policyData,
          recommendation.gpuMemoryCapacityBytes,
        );
      }
      this.handleWorkloadSpecUpdate(spec);
    },
    resetCompute(): void {
      if (!this.selectedRecommendation) {
        this.$emit(EEmitName.ResetCompute);
        return;
      }
      const id = getGpuRecommendationId(this.selectedRecommendation);
      const current = this.gpuRecommendations.find((item) => getGpuRecommendationId(item) === id);
      if (current) this.applyRecommendation(current);
      else this.clearCompute();
    },
    clearCompute(): void {
      if (!this.previousGpuSettings) {
        this.$emit(EEmitName.ClearComputeTemplate);
        return;
      }
      this.handleWorkloadSpecUpdate(applyGpuSettings(this.modelValue.spec, this.previousGpuSettings));
      this.previousGpuSettings = null;
      this.selectedRecommendation = null;
    },
    closeDrawer() {
      this.handleDrawerAction({ action: ENimInferenceSubmitFormDrawerActionType.Close });
    },
    handleDrawerAction(drawerAction: INimInferenceSubmitFormDrawerAction) {
      const selectedId = drawerAction.selectData?.id;
      if (selectedId?.startsWith(GPU_RECOMMENDATION_ID_PREFIX)) {
        if (this.uiState.applyingSelection) return;
        const recommendation = this.gpuRecommendations.find((item) => getGpuRecommendationId(item) === selectedId);
        if (!recommendation) return;
        this.previousGpuSettings ??= getGpuSettings(this.modelValue.spec);
        this.selectedRecommendation = recommendation;
        this.$emit(EEmitName.DetachComputeAsset);
        this.applyRecommendation(recommendation);
        this.closeDrawer();
        return;
      }
      this.$emit(EEmitName.DrawerAction, drawerAction);
    },
    handleNameChanged(name: string): void {
      this.$emit(EEmitName.UpdateModelValue, {
        ...this.modelValue,
        name,
      });
    },
    handleWorkloadSpecUpdate(workloadSpec: IUISuperWorkloadCreationRequest["spec"]): void {
      const port = workloadSpec.servingPort?.container;
      const previousPort = this.modelValue.spec?.servingPort?.container;
      if (port !== previousPort && port !== undefined) {
        const nimPortEnv = workloadSpec.environmentVariables?.find((e) => e.name === ENimEnvVariableNames.NimServerPort);
        if (nimPortEnv) {
          nimPortEnv.value = String(port);
        }
      }
      this.$emit(EEmitName.UpdateModelValue, {
        ...this.modelValue,
        spec: workloadSpec,
      });
    },
    handleModelStorageUpdate(storage: IUISuperWorkloadCreationRequest["spec"]["storage"]): void {
      this.$emit(EEmitName.UpdateModelValue, {
        ...this.modelValue,
        spec: {
          ...this.modelValue.spec,
          storage,
        },
      });
    },
    async onSubmit(submitType: string): Promise<void> {
      const formElm = this.$refs.workloadFormWrapper as HTMLFormElement;
      const success = await formElm.validate();
      if (!success) {
        formElm.showHint();
        return;
      }

      this.$emit(EEmitName.Submit, submitType);
    },
    handleDescriptionUpdate(description: string): void {
      this.$emit(EEmitName.UpdateModelValue, {
        ...this.modelValue,
        description,
      });
    },
    async updateScope(scope: IScopeModel): Promise<void> {
      this.$emit(EEmitName.ScopeChanged, scope);
    },
  },
  watch: {
    nimRecommendationRequest() {
      if (this.selectedRecommendation) this.clearCompute();
    },
    "modelValue.projectId"() {
      if (this.selectedRecommendation) this.clearCompute();
    },
    recommendationsFailed(failed: boolean) {
      if (failed) this.$q.notify(alertUtil.getError("GPU recommendations could not be loaded"));
    },
    "sectionTemplates.selectedComputeName"(name: string) {
      if (name) {
        this.selectedRecommendation = null;
        this.previousGpuSettings = null;
      }
    },
  },
});
</script>

<style scoped>
.recommendations-hint {
  position: relative;
  gap: var(--space-s);
  min-height: 30px;
  margin-left: 14px;
  padding: 4px var(--space-xs) 4px 4px;
  border: 2px solid var(--border-pressed);
  border-radius: 2px;
  color: var(--text-brand);
  background: var(--bg-primary-default);
  line-height: 18px;
}

.recommendations-hint::before {
  position: absolute;
  top: 50%;
  left: -7px;
  width: 10px;
  height: 10px;
  border: solid var(--border-pressed);
  border-width: 0 0 2px 2px;
  border-bottom-left-radius: 2px;
  background: inherit;
  content: "";
  transform: translateY(-50%) rotate(45deg);
}
</style>
