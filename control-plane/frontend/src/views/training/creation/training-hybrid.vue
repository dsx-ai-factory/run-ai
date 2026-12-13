<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <compute-summary-layout
    class="training-hybrid"
    :spec="trainingModel.spec"
    :project="selectedProject"
    :support-preemptibility="supportPreemptibility"
    :preemptibility-rules="policy?.rules?.preemptibility"
  >
    <workload-form-wrapper
      ref="formWrapperRef"
      :greedy="triggerValidationOnStartUp"
      :form-state="trainingModel"
      :submitting="submitting"
      submit-btn-text="Create Training"
      cancel-btn-text="Cancel"
      init-dirty
      :blurred="isDrawerOpen"
      @unblur="closeDrawer"
      @leave-page="redirectToPrevRoute"
      @canceled="onCancel"
      @submit="onSubmit"
    >
      <template v-if="!appStore.isPageLoading">
        <title-and-back-section label="Cluster" :summary="clusterName" back-tooltip="Change cluster" @on-back="onBack" />

        <title-and-back-section
          label="Project"
          :summary="projectName"
          back-tooltip="Change project"
          aid="project-section"
          @on-back="onBack"
        />

        <workload-name-section
          :default-open="!!$route.query.fromCopyId"
          entity-type="training"
          :name="trainingModel.name"
          @update:name="onNameChanged"
          :project-id="+trainingModel.projectId"
          :cluster-id="trainingModel.clusterId"
        />
        <hybrid-environment-section
          :key="`he-${selectedTemplates.environment.sectionKey}`"
          :render-key="selectedTemplates.environment.renderKey.toString()"
          :selected-name="selectedEnvironmentName"
          :workload-spec="trainingModel.spec"
          :environment-variable-source-value-options="environmentVariablesSourceValueOptions"
          :policy="policy"
          :cluster-id="trainingModel.clusterId"
          :support-config-map-as-env-var="supportConfigMapAsEnvVar"
          :support-user-credentials="supportUserCredentials"
          support-authenticated-ngc
          :scope-id="trainingModel.projectId.toString()"
          scope-type="project"
          :support-image-pull-secrets="supportImagePullSecrets"
          :required-fields="{ image: true }"
          @load-section-templates="displayEnvironmentsList"
          @update="updateModelSpec"
          @reset="resetEnvironmentToDefault"
          @clear="clearEnvironmentTemplate"
          @credential-created="onCredentialCreated"
        />
        <hybrid-compute-resource-section
          :key="`hc-${selectedTemplates['compute-resource'].sectionKey}`"
          :render-key="selectedTemplates['compute-resource'].renderKey.toString()"
          :selected-name="selectedComputeName"
          :workload-spec="trainingModel.spec"
          :project-node-types="selectedProjectNodeTypes"
          :node-pools-resources="projectNodePoolsResources"
          :policy="policy"
          :cluster-id="trainingModel.clusterId"
          :project-id="trainingModel.projectId?.toString()"
          :support-multi-fraction-gpu="supportMultiFractionGpu"
          :support-tolerations="supportTolerations"
          section-sub-title="Set the resources for your workload"
          @load-section-templates="displayComputesList"
          @update="trainingModel.spec = $event"
          @reset="resetComputeToDefault"
          @clear="clearComputeTemplate"
        />

        <hybrid-data-source-section
          :default-opened="shouldOpenDataSourceSection"
          :workload-storage="trainingModel.spec.storage"
          @load-section-templates="displayDataSourcesList"
          @update="updateModelStorage"
          :secrets="secrets"
          :allowed-data-source-types="allowedDatasourceOptions"
          :policy-rules="policy?.rules?.storage"
          :policy-defaults="policy?.defaults?.storage"
          :cluster-id="trainingModel.clusterId"
        />

        <general-section
          should-auto-validate
          :show-runs-and-parallelism="supportRunsAndParallelism"
          :workload-form-type="EWorkloadFormType.Training"
          :general-model="generalSectionModel"
          :show-backoff-limit="supportBackoffLimit"
          :policy-rules="policy?.rules"
          :itemize-defaults="generalSectionItemizeDefaults"
          :show-termination-grace-period="isClusterSupportTerminationGracePeriod"
          :workload-priority-data="workloadPriorityData"
          :support-preemptibility="supportPreemptibility"
          @general-model-changed="updateGeneralModel"
        />
      </template>
    </workload-form-wrapper>

    <workload-creation-drawer
      :is-open="isDrawerOpen"
      :comply-to="drawerFilters"
      :entity="drawerDataEntity"
      :policy-details="policyViewDetails"
      :created-entity-id="recentlyCreatedEntityId"
      :allowed-data-source-options="allowedDatasourceOptions"
      @close="closeDrawer"
      @select="handleSelection"
      @select-multiple="handleMultiSelection"
      @create-new="onCreateNew"
    />
  </compute-summary-layout>
</template>

<script lang="ts">
import { ComputeSummaryLayout } from "@/components/workload-creation/compute-summary";
import { defineComponent, type DefineComponent } from "vue";
// Components
import { WorkloadCreationDrawer } from "@/components/workload-creation/workload-creation-drawer";
import { HybridEnvironmentSection } from "@/components/workload-creation/hybrid-environment-section";
import { HybridComputeResourceSection } from "@/components/workload-creation/hybrid-compute-resource-section";
import { TitleAndBackSection } from "@/components/section/title-and-back-section";
import { WorkloadNameSection } from "@/components/section/workload-name-section";
import { WorkloadFormWrapper } from "@/components/workload/workload-form-wrapper";
import { HybridDataSourceSection } from "@/components/workload-creation/hybrid-data-source-section";
import { GeneralSection } from "@/components/section/general-section";
// Stores & Services
import { useAuthStore } from "@/stores/auth.store";
import { useAppStore } from "@/stores/app.store";
import { useTrainingStore } from "@/stores/training.store";
import { useClusterStore } from "@/stores/cluster.store";
import { trainingService } from "@/services/control-plane/training.service/training.service";
import { workloadHybridUtil } from "@/utils/workload-hybrid.util/workload-hybrid.util";
import { alertUtil } from "@/utils/alert.util";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { deepCopy } from "@/utils/common.util";
import { policyUtil, clearWorkloadBlockedFields } from "@/utils/policy.util";
import { ErrorAlert } from "@/utils/error-alert.util";
import { useSettingStore } from "@/stores/setting.store";
// Models
import { AssetKind, Scope } from "@/swagger-models/assets-service-client";
import type { StringOption, TrainingPolicyDefaultsAndRulesV2 } from "@/swagger-models/policy-service-client";
import { EWorkloadTypeSupportedInAssetsService, EWorkloadFormType, EWorkloadName } from "@/models/workload.model";
import { WORKLOAD_ROUTE_NAMES } from "@/router/workloads.routes/workloads.routes.names";
import { TRAINING_ROUTE_NAMES } from "@/router/training.routes/training.routes.names";
import { getPolicyViewDetails, type IPolicyViewDetails } from "@/utils/policy.util/policy-view.util";
import type {
  UnifiedPolicyInfoPerReplicaType,
  UnifiedProjectInfo,
  UnifiedWorkloadRequest,
} from "@/swagger-models/workloads-client";
import { useWorkloadStore } from "@/stores/workload.store";
import { useDataSourceStore } from "@/stores/data-source.store";
import {
  MIN_CLUSTER_VERSION_FOR_CONFIG_MAP_ENV_VAR,
  MIN_CLUSTER_VERSION_FOR_MULTI_FRACTION_GPU,
  MIN_CLUSTER_VERSION_FOR_TERMINATION_GRACE_PERIOD,
  MIN_CLUSTER_VERSION_FOR_COMPLETIONS_AND_PARALLELISM,
  MIN_CLUSTER_VERSION_FOR_USER_CREDENTIALS,
  MIN_CLUSTER_VERSION_FOR_TOLERATIONS,
  MIN_CLUSTER_VERSION_FOR_PREEMPTIBILITY,
  MIN_CLUSTER_VERSION_FOR_SEMI_PREEMPTIBILITY,
} from "@/common/version.constant";
import type { TDataSourceKinds } from "@/models/data-source.model";
import type { IAssetsFilter } from "@/models/filter.model";
import type { IUIGeneralSectionModel } from "@/components/section/general-section";
import type { IItemizedListItem } from "@/components/common/runai-itemized-list";
import type { THybridFormState } from "@/models/workload-hybrid.model";
import type { IUIStorageFields, IUISuperWorkloadSpec } from "@/models/workload.model";
import type { ILoadedItemizeDefaults } from "@/models/policy.model";
import { useEnvironmentVariablesSection } from "@/composables/use-environment-variables-section.composable";
import { credentialService } from "@/services/control-plane/credential.service/credential.service";
import type { SecretListInfo } from "@/swagger-models/k8s-objects-tracker-client";
import { EHybridFormTypes } from "@/composables/helpers/use-hybrid-templates.mapper";
import { useHybridTemplates } from "@/composables/use-hybrid-templates.composable";
import { useImagePullSecrets } from "@/composables/use-image-pull-secrets.composable";
import { useWorkloadPriorities } from "@/composables/use-workload-priorities.composable";
import { useRoute } from "vue-router";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { workloadService } from "@/services/cluster/workload.service/workload.service";
import type { Project } from "@/swagger-models/org-unit-service-client";
import type { IWorkloadPriorityData } from "@/components/section/general-section/general-section.model";

const TrainingHybrid = defineComponent({
  name: "training-hybrid",
  components: {
    ComputeSummaryLayout,
    WorkloadCreationDrawer,
    HybridEnvironmentSection,
    HybridComputeResourceSection,
    TitleAndBackSection,
    WorkloadNameSection,
    WorkloadFormWrapper,
    HybridDataSourceSection,
    GeneralSection,
  },
  data() {
    return {
      appStore: useAppStore(),
      authStore: useAuthStore(),
      trainingStore: useTrainingStore(),
      clusterStore: useClusterStore(),
      workloadStore: useWorkloadStore(),
      dataSourceStore: useDataSourceStore(),
      settingStore: useSettingStore(),
      EWorkloadFormType,
      submitting: false as boolean,

      policy: undefined as UnifiedPolicyInfoPerReplicaType | undefined | null,
      policyViewDetails: {} as IPolicyViewDetails,
      selectedProjectNodeTypes: [] as string[],
      projectInfo: {} as UnifiedProjectInfo,
      projectNodePoolsResources: [] as StringOption[],
      secrets: [] as SecretListInfo[],
      allowedDatasourceOptions: undefined as Set<TDataSourceKinds> | undefined,
      selectedProject: {} as Project,

      triggerValidationOnStartUp: false as boolean,
    };
  },
  setup() {
    const route = useRoute();
    const {
      // state
      isDrawerOpen,
      drawerDataEntity,
      hybridWorkloadModel,
      selectedTemplates,
      recentlyCreatedEntityId,
      // methods
      closeDrawer,
      displayEnvironmentsList,
      displayComputesList,
      displayDataSourcesList,
      handleSelection,
      handleMultiSelection,
      createSectionsClearedStates,
      clearComputeTemplate,
      clearEnvironmentTemplate,
      resetEnvironmentToDefault,
      resetComputeToDefault,
      handleCreatedAssets,
      getUnifiedHybridWorkload,
      onCreateNewSetup,
      // computed
      selectedEnvironmentName,
      selectedComputeName,
    } = useHybridTemplates(EHybridFormTypes.Training);

    const { environmentVariablesSourceValueOptions, loadSourceValueOptions, validateEnvironmentVariables } =
      useEnvironmentVariablesSection();

    const { supportImagePullSecrets } = useImagePullSecrets(route.query.clusterId?.toString());

    const { workloadPriorities, loadWorkloadPriorities, loadDefaultWorkloadPriority, supportPriorityClass } =
      useWorkloadPriorities(route.query.clusterId?.toString());

    return {
      environmentVariablesSourceValueOptions,
      loadSourceValueOptions,
      validateEnvironmentVariables,

      // state
      isDrawerOpen,
      drawerDataEntity,
      trainingModel: hybridWorkloadModel,
      selectedTemplates,
      recentlyCreatedEntityId,
      // methods
      closeDrawer,
      displayEnvironmentsList,
      displayComputesList,
      displayDataSourcesList,
      handleSelection,
      handleMultiSelection,
      createSectionsClearedStates,
      clearComputeTemplate,
      clearEnvironmentTemplate,
      resetEnvironmentToDefault,
      resetComputeToDefault,
      handleCreatedAssets,
      getUnifiedHybridWorkload,
      onCreateNewSetup,
      // computed
      selectedEnvironmentName,
      selectedComputeName,
      supportImagePullSecrets,

      // workload priorities composable
      workloadPriorities,
      loadWorkloadPriorities,
      loadDefaultWorkloadPriority,
      supportPriorityClass,
    };
  },
  async created() {
    const { fromCopyId, templateId, projectId, clusterId, kind, createdEntityId, trainingName } = this.$route.query;

    this.handleCreatedAssets(kind?.toString(), createdEntityId?.toString());

    const formState = this.trainingStore.getFlatFormState();
    if (formState) this.loadFormState();
    else
      await this.initTrainingModel(
        fromCopyId?.toString(),
        projectId?.toString(),
        clusterId?.toString(),
        trainingName?.toString(),
        templateId?.toString(),
      );

    try {
      await Promise.all([
        this.loadSourceValueOptions(true, this.trainingModel.projectId),
        this.loadSecrets(),
        this.loadAvailableDataSource(),
        this.loadWorkloadPriorities(this.trainingModel.clusterId),
        this.loadProjectById(this.trainingModel.projectId.toString()),
      ]);
    } catch {
      this.appStore.setFallback(true);
      return;
    }

    // Load default priority
    if (this.supportPriorityClass) {
      const defaultPriority = await this.loadDefaultWorkloadPriority(EWorkloadName.Training);
      if (defaultPriority && !this.trainingModel.spec.priorityClass && !this.$route.query.fromCopyId) {
        this.trainingModel.spec.priorityClass = defaultPriority;
      }

      if (this.supportPreemptibility) {
        const defaultPreemptibility = workloadService.getDefaultPreemptibilityByType(EWorkloadName.Training);
        if (!this.trainingModel.spec.preemptibility && !this.$route.query.fromCopyId) {
          this.trainingModel.spec.preemptibility = defaultPreemptibility;
        }
      }
    }
    this.validateEnvironmentVariables(this.trainingModel.spec.environmentVariables || []);
    this.appStore.setPageLoading(false);

    if (this.triggerValidationOnStartUp) {
      this.$nextTick(async () => {
        const formWrapperRef = this.$refs.formWrapperRef as typeof WorkloadFormWrapper;
        await formWrapperRef?.validate();
        this.triggerValidationOnStartUp = false;
      });
    }
  },
  computed: {
    shouldOpenDataSourceSection(): boolean {
      return (
        !!this.$route.query.createdEntityId &&
        [
          AssetKind.HostPath,
          AssetKind.Nfs,
          AssetKind.Pvc,
          AssetKind.Git,
          AssetKind.S3,
          AssetKind.ConfigMap,
          AssetKind.SecretVolume,
          AssetKind.DataVolume,
        ].includes(this.$route.query.kind as TDataSourceKinds)
      );
    },
    drawerFilters(): IAssetsFilter {
      return {
        projectId: +this.trainingModel.projectId,
        complyToProject: +this.trainingModel.projectId,
        complyToWorkloadType: EWorkloadTypeSupportedInAssetsService.Training,
        isTraining: true,
      };
    },
    clusterName(): string {
      return this.clusterStore.clusterList.find((cluster) => cluster.uuid === this.trainingModel.clusterId)?.name || "";
    },
    projectName(): string {
      return this.projectInfo.name || "-";
    },
    generalSectionModel(): IUIGeneralSectionModel {
      return {
        autoDeletionTimeAfterCompletionSeconds: Number.isInteger(
          this.trainingModel.spec?.autoDeletionTimeAfterCompletionSeconds,
        )
          ? this.trainingModel.spec?.autoDeletionTimeAfterCompletionSeconds
          : null,
        annotations: (this.trainingModel.spec?.annotations as IItemizedListItem[]) || undefined,
        labels: (this.trainingModel.spec?.labels as IItemizedListItem[]) || undefined,
        backoffLimit: Number.isInteger(this.trainingModel.spec?.backoffLimit)
          ? this.trainingModel.spec?.backoffLimit
          : null,
        terminationGracePeriodSeconds: this.trainingModel.spec?.terminationGracePeriodSeconds || null,
        completions: this.trainingModel.spec?.completions || null,
        parallelism: this.trainingModel.spec?.parallelism || null,
        priorityClass: this.trainingModel.spec?.priorityClass || null,
        preemptibility: this.trainingModel.spec?.preemptibility || null,
      };
    },
    generalSectionItemizeDefaults(): ILoadedItemizeDefaults {
      return {
        environmentVariables: this.policy?.defaults?.environmentVariables,
        annotations: this.policy?.defaults?.annotations,
        labels: this.policy?.defaults?.labels,
        tolerations: this.policy?.defaults?.tolerations,
      };
    },
    supportBackoffLimit(): boolean {
      return this.clusterStore.isClusterVersionSupportBackoffLimit(this.trainingModel.clusterId);
    },
    isClusterSupportTerminationGracePeriod(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId,
        MIN_CLUSTER_VERSION_FOR_TERMINATION_GRACE_PERIOD,
      );
    },
    supportMultiFractionGpu(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId || "",
        MIN_CLUSTER_VERSION_FOR_MULTI_FRACTION_GPU,
      );
    },
    supportConfigMapAsEnvVar(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId || "",
        MIN_CLUSTER_VERSION_FOR_CONFIG_MAP_ENV_VAR,
      );
    },
    supportUserCredentials(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId || "",
        MIN_CLUSTER_VERSION_FOR_USER_CREDENTIALS,
      );
    },
    supportRunsAndParallelism(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId,
        MIN_CLUSTER_VERSION_FOR_COMPLETIONS_AND_PARALLELISM,
      );
    },
    supportTolerations(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId,
        MIN_CLUSTER_VERSION_FOR_TOLERATIONS,
      );
    },

    supportPreemptibility(): boolean {
      return this.clusterStore.isClusterVersionSufficient(
        this.trainingModel.clusterId,
        MIN_CLUSTER_VERSION_FOR_PREEMPTIBILITY,
      );
    },
    workloadPriorityData(): IWorkloadPriorityData {
      const totalGpuRequest = workloadHybridUtil.calculateTotalGpuRequest({
        specCompute: this.trainingModel.spec?.compute,
      });

      return {
        currProject: this.selectedProject,
        selectedNodePoolsResources: this.trainingModel.spec?.nodePools || undefined,
        totalGpuRequest: totalGpuRequest,
        workloadPriorities: this.workloadPriorities,
        supportPriorityClass: this.supportPriorityClass,
        supportSemiPreemptibility: this.clusterStore.isClusterVersionSufficient(
          this.trainingModel.clusterId,
          MIN_CLUSTER_VERSION_FOR_SEMI_PREEMPTIBILITY,
        ),
      };
    },
  },
  methods: {
    async onCredentialCreated(): Promise<void> {
      await this.loadSourceValueOptions(true, this.trainingModel.projectId);
    },
    async loadSecrets(): Promise<void> {
      try {
        this.secrets = await credentialService.listExistingSecrets(
          Scope.Project,
          this.trainingModel.projectId,
          undefined,
          "all",
          true,
        );
      } catch (error: unknown) {
        console.error("Failed to load secrets:\n", error);
        this.$q.notify(alertUtil.getError("Failed to load secrets"));
      }
    },
    onNameChanged(name: string) {
      this.trainingModel.name = name;
    },
    updateModelSpec(spec: IUISuperWorkloadSpec): void {
      this.trainingModel.spec = spec;
    },
    updateModelStorage(storage: IUIStorageFields): void {
      this.trainingModel.spec.storage = storage;
    },
    saveFormState(): void {
      const formState: THybridFormState = {
        projectInfo: this.projectInfo,
        projectNodePoolsResources: this.projectNodePoolsResources,
        selectedTemplates: this.selectedTemplates,
        policy: this.policy,
        policyViewDetails: this.policyViewDetails,
        selectedProjectNodeTypes: this.selectedProjectNodeTypes,
        workloadModel: this.trainingModel,
      };
      this.trainingStore.setFlatFormState(deepCopy(formState));
    },
    loadFormState(): void {
      const formState = this.trainingStore.getFlatFormState();
      if (!formState) return;
      this.projectInfo = formState?.projectInfo;
      this.projectNodePoolsResources = formState?.projectNodePoolsResources;
      this.selectedTemplates = formState?.selectedTemplates;
      this.policy = formState?.policy;
      this.policyViewDetails = formState?.policyViewDetails;
      this.selectedProjectNodeTypes = formState?.selectedProjectNodeTypes;
      this.trainingModel = formState?.workloadModel;
    },
    clearFormState(): void {
      this.trainingStore.clearFlatFormState();
    },
    async initTrainingModel(
      workloadId?: string,
      projectId?: string,
      clusterId?: string,
      trainingName?: string,
      templateId?: string,
    ): Promise<void> {
      try {
        const request: UnifiedWorkloadRequest = {
          workloadId,
          projectId,
          clusterId,
        };

        if (templateId) {
          request.templateId = templateId;
          this.triggerValidationOnStartUp = true;
        } else request.assetId = templateId;

        const unifiedWorkload = await this.getUnifiedHybridWorkload(request);

        this.policy = unifiedWorkload.policyInfo?.worker;
        this.policyViewDetails = getPolicyViewDetails((this.policy || {}) as TrainingPolicyDefaultsAndRulesV2);

        this.projectInfo = unifiedWorkload.projectInfo || {};
        this.projectNodePoolsResources = unifiedWorkload.policyInfo?.worker?.rules?.nodePools?.options || [];

        const uiModel = workloadHybridUtil.getHybridTrainingModel(unifiedWorkload);

        const clusterVersion = this.clusterStore.getClusterVersion(clusterId || "");
        this.trainingModel = workloadHybridUtil.setTrainingUIDefaults(
          uiModel,
          this.authStore.isSSO,
          this.policy,
          clusterVersion,
        );

        clearWorkloadBlockedFields(this.trainingModel.spec, this.policy);
        this.createSectionsClearedStates();
        // need to take for account the id coming from copy
        if (projectId) this.trainingModel.projectId = projectId;
        if (clusterId) this.trainingModel.clusterId = clusterId;
        if (trainingName) this.trainingModel.name = trainingName;
      } catch (e) {
        this.$q.notify(alertUtil.getError("Failed to load training model"));
        console.error("Failed to get unified training:\n", e);
        this.appStore.setFallback(true);
      }
    },
    async onSubmit(): Promise<void> {
      try {
        this.submitting = true;

        // Copying the training model to avoid mutating the original model and make UI glitches
        const trainingModelCopy = deepCopy(this.trainingModel);
        trainingModelCopy.spec = policyUtil.cleanupFlatItemizeBeforeSubmission(trainingModelCopy.spec, this.policy);

        const request = workloadHybridUtil.prepareTrainingFlatRequest(trainingModelCopy);

        const createdTraining = await trainingService.createTrainingFlat(request);
        if (createdTraining) this.workloadStore.setWorkloadAdded(createdTraining);

        this.$q.notify(alertUtil.getSuccess(`Training ${this.trainingModel.name} created`));
        this.redirectToPrevRoute(true);
      } catch (error: unknown) {
        const errorAlert = new ErrorAlert({
          generalMessage: ErrorAlert.failedCreateMessage("training"),
        });
        this.$q.notify(errorAlert.getNotification(error));
        console.error("Failed to create training:\n", error);
      } finally {
        this.submitting = false;
      }
    },
    async onCancel(): Promise<void> {
      const allowToLeave: boolean = await requestToLeave();
      if (allowToLeave) {
        this.redirectToPrevRoute();
      }
    },
    redirectToPrevRoute(fromSubmit?: boolean): void {
      this.clearFormState();

      const query = fromSubmit ? { clusterId: this.trainingModel.clusterId } : undefined;
      this.$router.push({ name: WORKLOAD_ROUTE_NAMES.WORKLOAD_INDEX, query });
    },
    onBack(): void {
      this.clearFormState();

      this.$router.push({ name: TRAINING_ROUTE_NAMES.TRAINING_NEW });
    },
    updateGeneralModel(generalModel: IUIGeneralSectionModel): void {
      this.trainingModel = {
        ...this.trainingModel,
        spec: {
          ...this.trainingModel.spec,
          annotations: generalModel.annotations,
          labels: generalModel.labels,
          backoffLimit: generalModel.backoffLimit,
          terminationGracePeriodSeconds: generalModel.terminationGracePeriodSeconds,
          autoDeletionTimeAfterCompletionSeconds: generalModel.autoDeletionTimeAfterCompletionSeconds,
          parallelism: generalModel.parallelism,
          completions: generalModel.completions,
          priorityClass: generalModel.priorityClass,
          preemptibility: this.supportPreemptibility ? generalModel.preemptibility : undefined,
        },
      };
    },
    onCreateNew(type: string): void {
      this.saveFormState();
      this.onCreateNewSetup(type, { workloadType: EWorkloadFormType.Training });
    },
    async loadAvailableDataSource(): Promise<void> {
      this.allowedDatasourceOptions = await this.dataSourceStore.getAvailableDataSources();
      if (this.dataSourceStore.fallbackPolicyLoadingError) this.appStore.setFallback(true);
    },
    async loadProjectById(projectId: string): Promise<Project | void> {
      try {
        this.selectedProject = await orgUnitService.getProject(projectId);
      } catch (error: unknown) {
        console.error(error);
        this.appStore.setFallback(true);
      }
    },
  },
});

export default TrainingHybrid as typeof TrainingHybrid & DefineComponent;
</script>
