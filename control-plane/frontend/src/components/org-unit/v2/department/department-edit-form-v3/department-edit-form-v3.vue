<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-form-wrapper
    ref="formWrapperRef"
    :form-state="{}"
    :init-dirty="hasUnsavedEdits"
    full-width
    class="department-edit-form-v3"
    @leave-page="leaveApproved = true"
    :class="{ 'department-edit-form-v3--compact': isCompactLayout }"
  >
    <unsaved-changes-dialog
      v-model="unsavedDialogModel"
      :saving="isSavingUnsavedChanges"
      @save="handleSaveUnsavedChanges"
      @discard="unsavedGuard.confirmAction('discard')"
    />

    <org-unit-creation-warning-dialog
      v-model="showWarningDialog"
      :storage-key="DEPARTMENT_CREATION_WARNING_DIALOG_DONT_SHOW"
      title="Create Department & Close?"
      message="No dedicated resources or scheduling guarantees have been set.<br> Workloads can only run when spare GPUs are available. To dedicate <br> resources, continue editing."
      continue-editing-label="Continue Editing"
      create-and-close-label="Create Department & Close"
      @create-and-close="proceedWithSaveAndClose"
    />

    <explore-new-experience-dialog
      v-if="tourVariant"
      v-model="showExploreDialog"
      entity-type="department-v3"
      @skip="markTourSeen"
      @start-tour="startTour"
    />

    <runai-wizard-layout
      :steps="wizardSteps"
      :active-step="activeStep"
      width="1201px"
      left-width="200px"
      right-width="200px"
      margin-top="26px"
      collapse-left-on-small-screen
      hide-right-on-small-screen
      :collapse-left-breakpoint="WIDE_LAYOUT_MIN_WIDTH"
      :hide-right-breakpoint="WIDE_LAYOUT_MIN_WIDTH"
      @step-click="onStepClick"
    >
      <template v-if="currentStep?.name === EStepNames.ScopeName">
        <scope-name-step
          v-model:name="localDepartment.name"
          v-model:description="localDepartment.description"
          :department="localDepartment"
          :is-new-department="isNewDepartment"
          :cluster-id="localDepartment.clusterId"
          :read-only="readOnly"
          :locked-tooltip="EOrgUnitFormTooltip.DepartmentScopeLockedV3"
          @update-scope="handleScopeUpdate"
        />
        <runai-expansion-item
          v-if="localDepartment.clusterId && !readOnly"
          label="Administrators"
          default-opened
          disable-closing
          prevent-top-padding-when-open
        >
          <org-unit-administrators-fields
            ref="administratorsRef"
            title="Set the department administrator(s)"
            :tooltip="EOrgUnitFormTooltip.DepartmentAdministrators"
            :default-role="DEPARTMENT_ADMINISTRATOR_ROLE"
            :disable="isDepartmentSubmitting"
            :existing-administrators="savedAdministrators"
            @delete-existing="deleteAdministrator"
            @update:count="pendingAdministratorsCount = $event"
            @update:has-unsaved="hasUnsavedAdministrators = $event"
          />
        </runai-expansion-item>
      </template>

      <node-pools-priority-list
        v-else-if="isNodePoolStep"
        v-model="guardedSelectedNodePool"
        class="node-pool-step"
        :node-pools="orderedNodePools"
        :disabled-node-pools="disabledNodePools"
        :disabled-node-pool-tooltip="EOrgUnitFormTooltip.NodePoolCpuQuotaDisabled"
        :always-show="!isSingleNodePool"
        :hide-reorder="readOnly"
        :disable-reorder="!isReorderStep || isDepartmentSubmitting"
        :disable-reorder-tooltip="isReorderStep ? undefined : EOrgUnitFormTooltip.NodePoolsReorderOnGpuStep"
        @update:node-pools="handleNodePoolsReorder"
      >
        <runai-expansion-item
          :label="currentStep?.title"
          default-opened
          disable-closing
          :body-no-padding="
            currentStep?.name === EStepNames.GpuQuota ||
            currentStep?.name === EStepNames.CPUQuota ||
            currentStep?.name === EStepNames.Projects
          "
        >
          <gpu-allocation-step
            v-if="currentStep?.name === EStepNames.GpuQuota && currentDepartmentId() && selectedNodePoolId"
            ref="gpuAllocationRef"
            :key="selectedNodePoolId"
            :department-id="currentDepartmentId() ?? ''"
            :node-pool-id="selectedNodePoolId"
            :node-pool-name="selectedNodePool"
            :minimal-node-pool="selectedNodePoolMinimal"
            :loading-rows="gpuTableRows"
            @update:table-rows="gpuTableRows = Math.min($event, MAX_GPU_LOADING_ROWS)"
            :read-only="readOnly"
            :is-only-node-pool="isSingleNodePool"
            :is-order-dirty="!isNewDepartment && isNodePoolOrderDirty"
            :save-order="saveNodePoolOrder"
            @update:department-values="setDepartmentValues"
            @saved="resourcesSavedVersion++"
          />
          <projects-step
            v-else-if="currentStep?.name === EStepNames.Projects && currentDepartmentId() && selectedNodePoolId"
            ref="projectsStepRef"
            :key="selectedNodePoolId"
            :department-id="currentDepartmentId() ?? ''"
            :node-pool-id="selectedNodePoolId"
            :node-pool-name="selectedNodePool"
            :cluster-name="clusterName"
            :minimal-node-pool="selectedNodePoolMinimal"
            :loading-rows="gpuTableRows"
            :read-only="readOnly"
            :is-only-node-pool="isSingleNodePool"
            @update:table-rows="gpuTableRows = Math.min($event, MAX_GPU_LOADING_ROWS)"
            @project-created="reloadProjectsCount"
          />
          <cpu-allocation-step
            v-else-if="currentStep?.name === EStepNames.CPUQuota && currentDepartmentId() && selectedNodePoolId"
            ref="cpuAllocationRef"
            :key="selectedNodePoolId"
            :org-unit-id="currentDepartmentId() ?? ''"
            :node-pool-id="selectedNodePoolId"
            :node-pool-name="selectedNodePool"
            :resources="localDepartment.resources ?? []"
            :node-pool-quota-statuses="cpuValidationSource.status?.nodePoolQuotaStatuses"
            :subordinate-resources="cpuValidationSource.projectsAggregatedResources"
            :node-pool-totals="nodePoolTotals"
            :read-only="readOnly"
            :is-only-node-pool="isSingleNodePool"
            :resources-pending="savedResourcesStale && !savedResourcesLoadFailed"
            :resources-load-failed="savedResourcesStale && savedResourcesLoadFailed"
            @saved="handleCpuAllocationSaved"
          />
          <div v-else class="step-placeholder" :aid="`department-step-${currentStep?.name}-${selectedNodePool}`" />
        </runai-expansion-item>
      </node-pools-priority-list>

      <scheduling-rules-step
        v-else-if="currentStep?.name === EStepNames.SchedulingRules"
        :entity-type="EQuotaEntity.department"
        :cluster-id="localDepartment.clusterId || ''"
        :scheduling-rules="localDepartment.schedulingRules"
        :node-types="localDepartment.nodeTypes"
        :loading="isDepartmentSubmitting"
        :read-only="readOnly"
        :is-single-node-pool="isSingleNodePool"
        :is-last-step="isLastStep"
        confirms-save
        @save-scheduling-rules="handleSaveSchedulingRules"
        @close="handleClose"
      />

      <access-rules-step
        v-else-if="currentStep?.name === EStepNames.AccessRules"
        :form-options="accessRulesFormOptions"
        @access-rules-created="handleAccessRulesCreated"
        @access-rule-deleted="handleAccessRuleDeleted"
      />

      <template #content-footer>
        <org-unit-form-footer
          v-if="showFooter"
          entity-type="Department"
          :is-new-entity="isNewDepartment"
          :is-first-step="isFirstStep || footerSavesStep"
          :is-last-step="isLastStep"
          :submitting-action="submittingAction"
          omit-entity-when-saving
          :read-only="readOnly"
          continue-in-read-only
          @close="handleClose"
          @next="handleNext"
          @submit-and-close="handleSubmitAndClose"
          @submit-and-continue="handleSubmitAndContinue"
        />
      </template>

      <template #right-sidebar>
        <org-unit-wizard-summary-v3
          :entity-type="EQuotaEntity.department"
          :cluster-name="clusterName"
          :administrators-count="administratorsCount"
          :scheduling-rules="localDepartment.schedulingRules"
          :access-rules-count="accessRulesCount"
          :projects-count="projectsCount"
          :node-pool-resources="summaryNodePoolResources"
        />
      </template>
    </runai-wizard-layout>
  </runai-form-wrapper>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, onUnmounted, provide, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter, type RouteLocationNormalized } from "vue-router";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { DEPARTMENT_ROUTE_NAMES } from "@/router/department.routes/department.routes.names";
import { useQuasar } from "quasar";
import { usePermissionStore } from "@/stores/permissions.store";
import { useClusterStore } from "@/stores/cluster.store";
import { RunaiFormWrapper } from "@/components/common/runai-form-wrapper";
import { RunaiWizardLayout } from "@/components/common/runai-wizard-layout/";
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { OrgUnitWizardSummaryV3 } from "@/components/org-unit/v2/wizard-summary-v3";
import { OrgUnitFormFooter } from "@/components/org-unit/v2/org-unit-form-footer";
import { OrgUnitCreationWarningDialog } from "@/components/org-unit/v2/common/org-unit-creation-warning-dialog";
import { ExploreNewExperienceDialog } from "@/components/org-unit/v2/common/explore-new-experience-dialog";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { EDepartmentTourVariant } from "@/services/guided-tour.service/guided-tours";
import { STORAGE_KEYS } from "@/models/storage.model";
import { UnsavedChangesDialog } from "@/components/org-unit/v2/common/unsaved-changes-dialog";
import { NodePoolsPriorityList } from "@/components/org-unit/v2/common/node-pools-priority-list";
import { GpuAllocationStep } from "@/components/org-unit/v2/department/steps/gpu-allocation-step";
import { ProjectsStep } from "@/components/org-unit/v2/common/projects-step";
import { CpuAllocationStep } from "@/components/org-unit/v2/common/cpu-allocation-step";
import { SchedulingRulesStep } from "@/components/org-unit/v2/common/scheduling-rules-step";
import { AccessRulesStep } from "@/components/org-unit/v2/common/access-rules-step";
import { ScopeNameStep } from "@/components/org-unit/v2/department/steps/scope-name-step";
import { OrgUnitAdministratorsFields } from "@/components/org-unit/v2/common/org-unit-administrators-fields";
import { useWizardLayout } from "@/composables/use-wizard-layout.composable";
import { useOrgUnitFormSteps } from "@/composables/org-unit/use-org-unit-form-steps.composable";
import { provideWizardPreview } from "@/composables/org-unit/use-wizard-preview.composable";
import { useOrgUnitResourcesSync } from "@/composables/org-unit/use-org-unit-resources-sync.composable";
import { useOrgUnitNodePools } from "@/composables/org-unit/use-org-unit-node-pools.composable";
import { useOrgUnitAdministrators } from "@/composables/org-unit/use-org-unit-administrators.composable";
import {
  ProjectFilterSortFields,
  type Department,
  type DepartmentCreationRequest,
  type NodeTypesPerWorkload,
  type SchedulingRules,
} from "@/swagger-models/org-unit-service-client";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import { Action, ResourceType, ScopeType } from "@/swagger-models/authorization-client";
import { EOrgUnitSchedulingEntity } from "@/models/node-pool-scheduling.model";
import { EQuotaEntity } from "@/models/resource.model";
import { EAccessRuleModalPage } from "@/models/access-rule.model";
import {
  DEPARTMENT_ADMINISTRATOR_ROLE,
  EOrgUnitFormTooltip,
  ESaveOrgUnitAction,
  EStepNames,
  type INodePoolTotals,
  type ISaveOrgUnitPayload,
} from "@/models/org-unit-forms.model";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import {
  departmentPoolSummary,
  type IDepartmentPoolValues,
} from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import { deepCopy } from "@/utils/common.util";
import { storageUtil } from "@/utils/storage.util";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { filterDepartmentFormV3Steps } from "@/utils/wizard-steps.util/wizard-steps.util";
import { DEPARTMENT_CREATION_WARNING_DIALOG_DONT_SHOW } from "@/common/storage.constant";
import { VIEW_ONLY_SECTIONS_KEY } from "@/components/common/runai-view-only-badge";

export interface Props {
  department: Department | DepartmentCreationRequest;
  isNewDepartment: boolean;
  isDepartmentSubmitting?: boolean;
  nodePoolsMinimal?: NodepoolMinimal[];
  readOnly?: boolean;
  nodePoolTotals?: INodePoolTotals;
}

const props = withDefaults(defineProps<Props>(), {
  isDepartmentSubmitting: false,
  nodePoolsMinimal: () => [],
  readOnly: false,
  nodePoolTotals: () => ({}),
});

const emit = defineEmits<{
  (e: "on-cancel"): void;
  (e: "on-save", payload: ISaveOrgUnitPayload<Department | DepartmentCreationRequest>): void;
  (e: "update-scope", scope: { clusterId: string }): void;
}>();

// The 1201px form fits beside the full stepper and summary only from the design's 1680px frame;
// below it the design collapses the stepper and hides the summary instead of shrinking the form.
const WIDE_LAYOUT_MIN_WIDTH = 1680;

const route = useRoute();
const router = useRouter();
const $q = useQuasar();
const isCompactLayout = computed(() => $q.screen.width < WIDE_LAYOUT_MIN_WIDTH);
const permissionStore = usePermissionStore();
const clusterStore = useClusterStore();

const localDepartment = ref<Department | DepartmentCreationRequest>(deepCopy(props.department));
const formWrapperRef = ref<InstanceType<typeof RunaiFormWrapper> | null>(null);

provideWizardPreview();

const initialScopeName = ref(props.department.name);
const initialScopeDescription = ref(props.department.description);
const isScopeNameDirty = computed(
  () =>
    localDepartment.value.name !== initialScopeName.value ||
    localDepartment.value.description !== initialScopeDescription.value,
);

const administratorsRef = ref<InstanceType<typeof OrgUnitAdministratorsFields> | null>(null);
const {
  accessRulesCount,
  savedAdministrators,
  pendingAdministratorsCount,
  hasUnsavedAdministrators,
  administratorsCount,
  reloadCounts,
  saveAdministrators,
  isAdministratorsValid,
  deleteAdministrator,
  handleAccessRulesCreated,
  handleAccessRuleDeleted,
} = useOrgUnitAdministrators({
  scopeType: ScopeType.Department,
  administratorRole: DEPARTMENT_ADMINISTRATOR_ROLE,
  administratorsRef,
  currentId: () => currentDepartmentId(),
  isNew: props.isNewDepartment,
  isReadOnly: () => props.readOnly,
  isSubmitting: () => !!props.isDepartmentSubmitting,
});
const clusterName = computed(() =>
  localDepartment.value.clusterId
    ? (clusterStore.getClusterById(localDepartment.value.clusterId)?.name ?? localDepartment.value.clusterId)
    : "None",
);
const showWarningDialog = ref(false);

const hasCpuQuotaPool = computed(() => props.nodePoolsMinimal.some((pool) => pool.schedulingCapabilities?.cpuQuota));
const isSingleNodePool = computed(() => props.nodePoolsMinimal.length === 1);

const getInitialSteps = (): IRunaiWizardLayoutStep[] =>
  deepCopy(
    filterDepartmentFormV3Steps({
      nodepoolCapabilities: { cpuQuota: hasCpuQuotaPool.value },
      hasPermission: (resource, action) => permissionStore.hasPermission(resource, action),
    }),
  );

// Links built for today's form can still point at its GPU over quota step, which the GPU allocation step replaces.
const LEGACY_STEP_NAMES = new Map<string, string>([[EStepNames.OverQuota, EStepNames.GpuQuota]]);

const resolveInitialStep = (requested: string | undefined): string | undefined => {
  if (!requested) return undefined;
  const stepName = LEGACY_STEP_NAMES.get(requested) ?? requested;
  if (props.isNewDepartment) return undefined;
  return getInitialSteps().some((step) => step.name === stepName) ? stepName : undefined;
};

const initialActiveStep = resolveInitialStep(route.query.stepName?.toString());

const wizard = useWizardLayout(getInitialSteps(), initialActiveStep);
const { steps, currentStep, activeStep, isFirstStep, isLastStep, setSteps } = wizard;

const wizardSteps = computed<IRunaiWizardLayoutStep[]>(() =>
  steps.value.map((step) =>
    step.name === EStepNames.ScopeName || !step.disabled
      ? step
      : { ...step, tooltip: EOrgUnitFormTooltip.StepsDisabledUntilScopeComplete },
  ),
);

// Access rules follow their own permission and stay editable while the department itself is view-only.
const isDepartmentViewOnly = inject(VIEW_ONLY_SECTIONS_KEY, null);
provide(
  VIEW_ONLY_SECTIONS_KEY,
  computed(() => !!isDepartmentViewOnly?.value && currentStep.value?.name !== EStepNames.AccessRules),
);

const {
  resourcesSavedVersion,
  savedResourcesStale,
  savedResourcesLoadFailed,
  applySavedResources,
  syncSavedResources,
  handleCpuAllocationSaved,
} = useOrgUnitResourcesSync(EOrgUnitSchedulingEntity.Department, localDepartment);

const nodePools = useOrgUnitNodePools({
  orgUnit: localDepartment,
  nodePools: () => props.nodePoolsMinimal,
  stepName: () => currentStep.value?.name,
  syncSavedResources,
  onSave: (payload) => emit("on-save", { department: localDepartment.value, ...payload }),
});

const {
  orderedNodePools,
  disabledNodePools,
  selectedNodePool,
  selectedNodePoolMinimal,
  selectedNodePoolId,
  isNodePoolOrderDirty,
  handleNodePoolsReorder,
  saveNodePoolOrder,
  resetNodePoolOrder,
} = nodePools;

const gpuAllocationRef = ref<InstanceType<typeof GpuAllocationStep>>();
const cpuAllocationRef = ref<InstanceType<typeof CpuAllocationStep>>();
const projectsStepRef = ref<InstanceType<typeof ProjectsStep>>();
const projectsCount = ref<number | undefined>(props.isNewDepartment ? 0 : undefined);

const MAX_GPU_LOADING_ROWS = 10;
const gpuTableRows = ref(5);

const validate = async (): Promise<boolean> => (await formWrapperRef.value?.validate()) ?? true;
const {
  isNodePoolStep,
  isReorderStep,
  guardedSelectedNodePool,
  footerSavesStep,
  submittingAction,
  saveStepFromFooter,
  unsavedGuard,
  unsavedDialogModel,
  isSavingUnsavedChanges,
  runGuardedAction,
  handleSaveUnsavedChanges,
  onStepClick,
  handleNext,
  handleClose,
  completeStepAndContinue,
} = useOrgUnitFormSteps({
  wizard,
  nodePools,
  gpuAllocationRef,
  cpuAllocationRef,
  projectsStepRef,
  isNew: () => props.isNewDepartment,
  readOnly: () => props.readOnly,
  validate,
  onClose: () => emit("on-cancel"),
});

const departmentValuesByNodePool = ref<Record<string, IDepartmentPoolValues | undefined>>({});
const setDepartmentValues = (nodePoolName: string, values: IDepartmentPoolValues | undefined): void => {
  departmentValuesByNodePool.value = { ...departmentValuesByNodePool.value, [nodePoolName]: values };
};

const summaryNodePoolResources = computed(() =>
  orderedNodePools.value.map((name) => {
    const capabilities = props.nodePoolsMinimal.find((nodePool) => nodePool.name === name)?.schedulingCapabilities;
    const saved = localDepartment.value.resources?.find((resource) => resource.nodePool?.name === name);
    const values = departmentValuesByNodePool.value[name] ?? {
      quota: saved?.gpu?.deserved ?? undefined,
      rank: saved?.rank ?? undefined,
      weight: saved?.gpu?.overQuotaWeight ?? undefined,
      limit: saved?.gpu?.limit,
    };
    return { name, details: departmentPoolSummary(getGpuSchedulingFields(capabilities), values) };
  }),
);

// Steps that render their own save buttons when there's a single node pool would otherwise show two footers.
const showFooter = computed(
  () => !(currentStep.value?.name === EStepNames.SchedulingRules && isSingleNodePool.value && !props.readOnly),
);

const accessRulesFormOptions = computed(() => ({
  scopeId: (localDepartment.value as Department).id,
  scopeType: ScopeType.Department,
  scopeName: localDepartment.value.name,
  page: EAccessRuleModalPage.Department,
}));

const handleScopeUpdate = (scope: { clusterId: string }): void => {
  localDepartment.value.clusterId = scope.clusterId;
  emit("update-scope", scope);
};

const currentDepartmentId = (): string | undefined => (localDepartment.value as Department).id;

// Projects created or edited in this form change what the CPU quota is checked against, and a GPU save changes the
// CPU and memory limits the step sends, so the form's copy takes the saved values too.
const cpuValidationDepartment = ref<Department>();
watch(
  () => currentStep.value?.name === EStepNames.CPUQuota && currentDepartmentId(),
  async (departmentId) => {
    if (!departmentId) return;
    const version = resourcesSavedVersion.value;
    try {
      const department = await orgUnitService.getDepartment(departmentId);
      cpuValidationDepartment.value = department;
      applySavedResources(department, departmentId, version);
    } catch {
      cpuValidationDepartment.value = undefined;
      savedResourcesLoadFailed.value = true;
    }
  },
  { immediate: true },
);
const cpuValidationSource = computed(() => cpuValidationDepartment.value ?? (props.department as Department));

// The form's copy takes the rules only once they're saved, so a failed save can't ride along with a later update.
const handleSaveSchedulingRules = async (payload: {
  schedulingRules: SchedulingRules | null;
  nodeTypes?: NodeTypesPerWorkload;
  navigateAfterSave?: boolean;
  onSaved?: () => void;
  onFailed?: () => void;
}): Promise<void> => {
  if (!(await validate())) return payload.onFailed?.();

  try {
    await syncSavedResources({ latest: true });
  } catch {
    return payload.onFailed?.();
  }
  const schedulingRules = payload.schedulingRules ? deepCopy(payload.schedulingRules) : null;
  const nodeTypes = payload.nodeTypes ? deepCopy(payload.nodeTypes) : undefined;

  const closesForm = !!payload.navigateAfterSave && isLastStep.value;
  emit("on-save", {
    department: { ...localDepartment.value, schedulingRules, nodeTypes },
    action: closesForm ? ESaveOrgUnitAction.Close : ESaveOrgUnitAction.Save,
    onSaved: async () => {
      if (closesForm) leaveApproved.value = true;
    },
    onComplete: () => {
      localDepartment.value.schedulingRules = schedulingRules;
      localDepartment.value.nodeTypes = nodeTypes;
      payload.onSaved?.();
      if (payload.navigateAfterSave && !closesForm) completeStepAndContinue();
    },
    onError: payload.onFailed,
  });
};

// Resolves only when the department and its new administrators are all saved.
const saveScopeStep = async (
  action: ESaveOrgUnitAction,
  { refreshCounts }: { refreshCounts: boolean },
): Promise<void> => {
  await syncSavedResources({ latest: true });
  return new Promise((resolve, reject) => {
    let isAdministratorsFailed = false;
    emit("on-save", {
      department: localDepartment.value,
      action,
      onSaved: async (saved) => {
        try {
          await saveAdministrators(saved, { refreshCounts });
        } catch (error) {
          isAdministratorsFailed = true;
          throw error;
        }
        if (action === ESaveOrgUnitAction.Close) leaveApproved.value = true;
      },
      onComplete: () => (isAdministratorsFailed ? reject(new Error("Some administrators weren't saved")) : resolve()),
      onError: () => reject(new Error("The department wasn't saved")),
    });
  });
};

const proceedWithSaveAndClose = async (): Promise<void> => {
  submittingAction.value = "close";
  await saveScopeStep(ESaveOrgUnitAction.Close, { refreshCounts: false }).catch(() => undefined);
  submittingAction.value = null;
};

// Step 1's buttons save Step 1 itself, so only they skip its guard; the last step's close still asks first.
const runUnlessStep1 = async (action: () => Promise<void>): Promise<void> => {
  if (isFirstStep.value) await action();
  else await runGuardedAction(action);
};

const isSaving = (): boolean => !!submittingAction.value || props.isDepartmentSubmitting;

const handleSubmitAndClose = async (): Promise<void> => {
  if (isSaving()) return;
  if (footerSavesStep.value) return saveStepFromFooter("close", () => emit("on-cancel"));
  // Past Step 1 the department exists and each step saves its own changes, so the last step only closes.
  if (!isFirstStep.value) return handleClose();
  await runUnlessStep1(async () => {
    if (!(await validate()) || !isAdministratorsValid()) return;

    if (props.isNewDepartment && storageUtil.get<boolean>(DEPARTMENT_CREATION_WARNING_DIALOG_DONT_SHOW) !== true) {
      showWarningDialog.value = true;
      return;
    }
    await proceedWithSaveAndClose();
  });
};

const handleSubmitAndContinue = async (): Promise<void> => {
  if (isSaving()) return;
  if (footerSavesStep.value) return saveStepFromFooter("continue", completeStepAndContinue);
  if (!(await validate()) || !isAdministratorsValid()) return;

  submittingAction.value = "continue";
  const isSaved = await saveScopeStep(ESaveOrgUnitAction.Continue, { refreshCounts: true }).then(
    () => true,
    () => false,
  );
  submittingAction.value = null;
  if (isSaved) {
    completeStepAndContinue();
    guidedTourStore.continueDepartmentTourAfterCreate();
  }
};

unsavedGuard.registerStepGuard(EStepNames.ScopeName, {
  isDirty: () => !props.isNewDepartment && (isScopeNameDirty.value || hasUnsavedAdministrators.value),
  save: async () => {
    if (!isAdministratorsValid()) throw new Error("The administrators are incomplete");
    await saveScopeStep(ESaveOrgUnitAction.Save, { refreshCounts: true });
  },
  discard: () => {
    localDepartment.value.name = initialScopeName.value;
    localDepartment.value.description = initialScopeDescription.value;
    administratorsRef.value?.reset();
  },
});

let projectsCountRequest = 0;
const loadProjectsCount = async (departmentId: string): Promise<void> => {
  const request = ++projectsCountRequest;
  try {
    const count = await orgUnitService.countProjects({
      filterBy: [filterUtil.getEqualsFilterString(ProjectFilterSortFields.ParentId, departmentId)],
    });
    if (request === projectsCountRequest) projectsCount.value = count;
  } catch {
    if (request === projectsCountRequest) projectsCount.value = undefined;
  }
};
const reloadProjectsCount = async (): Promise<void> => {
  const id = currentDepartmentId();
  if (id) await loadProjectsCount(id);
};

watch(
  () => props.isNewDepartment,
  (isNew) => {
    if (isNew) return;
    steps.value.forEach((step) => wizard.setStepDisabled(step.name, false));
  },
  { immediate: true },
);

watch(
  () => props.department,
  (newDepartment) => {
    const updatedDepartment = deepCopy(newDepartment);
    if (props.isNewDepartment) {
      updatedDepartment.name = localDepartment.value.name;
      updatedDepartment.description = localDepartment.value.description;
    }
    // The backend may not return nodeTypes names, so the local copy is kept.
    localDepartment.value = { ...updatedDepartment, nodeTypes: localDepartment.value.nodeTypes };

    // What the user typed for a new department is kept above and isn't saved yet, so it stays an unsaved draft.
    if (!props.isNewDepartment) {
      initialScopeName.value = localDepartment.value.name;
      initialScopeDescription.value = localDepartment.value.description;
    }
    resetNodePoolOrder();
  },
);

watch(hasCpuQuotaPool, () => setSteps(getInitialSteps()));

// Set once the user confirmed leaving or the form saved and closes, so the route guard doesn't ask again. A save
// that closes sets it only when all of it is saved, right before the page navigates.
const leaveApproved = ref(false);
const hasUnsavedEdits = computed(
  () =>
    unsavedGuard.isAnyStepDirty.value ||
    isScopeNameDirty.value ||
    isNodePoolOrderDirty.value ||
    hasUnsavedAdministrators.value,
);
const isSameDepartmentRoute = (to: RouteLocationNormalized): boolean =>
  (to.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT || to.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW) &&
  !!currentDepartmentId() &&
  to.params.id === currentDepartmentId();

// Browser back and in-app links bypass the header's close button, which is the only other place that asks.
onBeforeRouteLeave(async (to) => {
  if (leaveApproved.value || props.readOnly || isSameDepartmentRoute(to)) return true;
  // Leaving unmounts the form, and the administrators that a pending save still has to store would be dropped.
  if (submittingAction.value || props.isDepartmentSubmitting) return false;
  return await requestToLeave();
});
// Starting a guide changes only the `t` query, which remounts the form and would drop a new department's draft.
onBeforeRouteUpdate(async (to, from) => {
  const isSameForm = to.params.id === from.params.id && to.query.t === from.query.t;
  if (isSameForm || leaveApproved.value || props.readOnly || !hasUnsavedEdits.value) return true;
  return await requestToLeave();
});

// Keeps the open step in the URL, so a reload or a shared link opens it again. Creating the department moves the
// form to the edit route, and replacing the URL before that lands would cancel the move, leaving the page loading.
watch([activeStep, () => route.name], ([stepName]) => {
  if (!stepName || route.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_NEW || route.query.stepName === stepName) return;
  router.replace({ query: { ...route.query, stepName } });
});

const guidedTourStore = useGuidedTourStore();
const showExploreDialog = ref(false);
const hasProjectsStep = (): boolean => steps.value.some((step) => step.name === EStepNames.Projects);

// Fixed at mount: creating the department moves the form to the edit route, which must not switch the tour.
const tourVariant = ((): EDepartmentTourVariant | null => {
  if (props.readOnly) return null;
  if (props.isNewDepartment) return EDepartmentTourVariant.Creation;
  if (permissionStore.hasPermission(ResourceType.Department, Action.Create) || !hasProjectsStep()) return null;
  return EDepartmentTourVariant.Projects;
})();

const markTourSeen = (): void => {
  storageUtil.save(STORAGE_KEYS.DEPARTMENT_V3_TOUR_SEEN, true);
};

const goToStep = (name: string): void => {
  const step = steps.value.find((item) => item.name === name);
  if (step && activeStep.value !== name) onStepClick({ step, name });
};

const startTour = (): void => {
  if (!tourVariant) return;
  markTourSeen();
  if (tourVariant === EDepartmentTourVariant.Projects) goToStep(EStepNames.Projects);
  guidedTourStore.openDepartmentV3GuidedTour(
    () => ({
      variant: tourVariant,
      hasMultipleNodePools: !isSingleNodePool.value,
      hasProjectsStep: hasProjectsStep(),
      hasCpuQuota: hasCpuQuotaPool.value,
    }),
    goToStep,
  );
};

const openTourDialogIfDue = (): void => {
  if (!tourVariant) return;
  const isRequested = route.query.startTour === "true";
  if (isRequested) {
    // Creating the department carries the query to the edit route, where a reload would offer the tour again.
    const query = { ...route.query };
    delete query.startTour;
    router.replace({ query });
  }
  if (isRequested || storageUtil.get<boolean>(STORAGE_KEYS.DEPARTMENT_V3_TOUR_SEEN) !== true) {
    showExploreDialog.value = true;
  }
};

onUnmounted(() => {
  if (guidedTourStore.isDepartmentTourActive) guidedTourStore.destroy();
});

onMounted(async () => {
  if (initialActiveStep) {
    wizard.markStepComplete(EStepNames.ScopeName);
  }
  openTourDialogIfDue();

  const id = currentDepartmentId();
  if (id) {
    await Promise.all([reloadCounts(id), loadProjectsCount(id)]);
  }
});
</script>

<style scoped lang="scss" src="../../common/org-unit-edit-form-v3.scss"></style>
