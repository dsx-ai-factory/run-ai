<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <runai-form-wrapper
    ref="formWrapperRef"
    :form-state="{}"
    :init-dirty="
      unsavedGuard.isAnyStepDirty.value || isScopeNameDirty || isNodePoolOrderDirty || hasUnsavedAdministrators
    "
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
        :node-pools="departmentNodePools"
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
            :quotas-locked="quotaReadOnly"
            :read-only-message="quotaReadOnlyMessage"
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
            :department-id="currentDepartmentId() ?? ''"
            :node-pool-id="selectedNodePoolId"
            :node-pool-name="selectedNodePool"
            :resources="localDepartment.resources ?? []"
            :node-pool-quota-statuses="cpuValidationSource.status?.nodePoolQuotaStatuses"
            :subordinate-resources="cpuValidationSource.projectsAggregatedResources"
            :node-pool-totals="nodePoolTotals"
            :read-only="quotaReadOnly"
            :read-only-message="quotaReadOnlyMessage"
            v-bind="quotaRevision(localDepartment)"
            :is-only-node-pool="isSingleNodePool"
            :resources-pending="savedResourcesStale && !savedResourcesLoadFailed"
            :resources-load-failed="savedResourcesStale && savedResourcesLoadFailed"
            @saved="handleCpuAllocationSaved"
            @retry-resources="retrySavedResources"
          />
          <div v-else class="step-placeholder" :aid="`department-step-${currentStep?.name}-${selectedNodePool}`" />
        </runai-expansion-item>
      </node-pools-priority-list>

      <org-unit-quota-source
        v-else-if="!isNewDepartment && currentStep?.name === EStepNames.QuotaSource"
        :management="quotaSource.management.value"
        entity-type="department"
        :name="department.name"
        :can-update="canUpdate"
        :busy="quotaSource.busy.value || isDepartmentSubmitting"
        @change-source="quotaSource.changeSource"
        @refresh="quotaSource.refresh"
      />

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
          :read-only="
            readOnly ||
            currentStep?.name === EStepNames.QuotaSource ||
            (currentStep?.name === EStepNames.CPUQuota && quotaReadOnly)
          "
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
          :administrators-count="
            isAdministratorsCountKnown ? savedAdministrators.length + pendingAdministratorsCount : undefined
          "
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
import OrgUnitQuotaSource from "@/components/org-unit/v2/common/org-unit-quota-source/org-unit-quota-source.vue";
import { useQuotaSource } from "@/composables/org-unit/use-quota-source.composable";
import { quotaRevision, quotasLocked } from "@/models/quota-management.model";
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
import type { SubmittingAction } from "@/components/org-unit/v2/org-unit-form-footer/org-unit-form-footer.vue";
import { OrgUnitCreationWarningDialog } from "@/components/org-unit/v2/common/org-unit-creation-warning-dialog";
import { ExploreNewExperienceDialog } from "@/components/org-unit/v2/common/explore-new-experience-dialog";
import { useGuidedTourStore } from "@/stores/guided-tour.store";
import { EDepartmentTourVariant } from "@/services/guided-tour.service/guided-tours";
import { STORAGE_KEYS } from "@/models/storage.model";
import { UnsavedChangesDialog } from "@/components/org-unit/v2/common/unsaved-changes-dialog";
import { NodePoolsPriorityList } from "@/components/org-unit/v2/common/node-pools-priority-list";
import { GpuAllocationStep } from "@/components/org-unit/v2/department/steps/gpu-allocation-step";
import { ProjectsStep } from "@/components/org-unit/v2/department/steps/projects-step";
import { CpuAllocationStep } from "@/components/org-unit/v2/department/steps/cpu-allocation-step";
import { SchedulingRulesStep } from "@/components/org-unit/v2/common/scheduling-rules-step";
import { AccessRulesStep } from "@/components/org-unit/v2/common/access-rules-step";
import { ScopeNameStep } from "@/components/org-unit/v2/department/steps/scope-name-step";
import { OrgUnitAdministratorsFields } from "@/components/org-unit/v2/common/org-unit-administrators-fields";
import { useWizardLayout } from "@/composables/use-wizard-layout.composable";
import { provideUnsavedChangesGuard } from "@/composables/org-unit/use-unsaved-changes-guard.composable";
import { provideWizardPreview } from "@/composables/org-unit/use-wizard-preview.composable";
import { isOrgUnitAdministratorRole } from "@/composables/org-unit/use-access-rule-roles.composable";
import {
  ProjectFilterSortFields,
  type Department,
  type DepartmentCreationRequest,
  type NodeTypesPerWorkload,
  type SchedulingRules,
} from "@/swagger-models/org-unit-service-client";
import type { NodepoolMinimal } from "@/swagger-models/cluster-service-client";
import {
  AccessRulesSortFilterFields,
  Action,
  ResourceType,
  ScopeType,
  type AccessRule,
  type AccessRulesBatchCreateResponse,
  type Role,
} from "@/swagger-models/authorization-client";
import { EQuotaEntity } from "@/models/resource.model";
import { EAccessRuleModalPage } from "@/models/access-rule.model";
import {
  DEPARTMENT_ADMINISTRATOR_ROLE,
  QUOTA_SOURCE_WIZARD_STEP,
  EOrgUnitFormTooltip,
  ESaveOrgUnitAction,
  EStepNames,
  type INodePoolTotals,
  type ISaveOrgUnitPayload,
} from "@/models/org-unit-forms.model";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import {
  departmentPoolSummary,
  type IDepartmentPoolValues,
} from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import { rolesService } from "@/services/control-plane/rbac/roles.service/roles.service";
import { deepCopy } from "@/utils/common.util";
import { storageUtil } from "@/utils/storage.util";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { ErrorAlert } from "@/utils/error-alert.util";
import { alertUtil } from "@/utils/alert.util/alert.util";
import { filterDepartmentFormV3Steps } from "@/utils/wizard-steps.util/wizard-steps.util";
import { resourceUtil } from "@/utils/resource.util/resource.util";
import { DEPARTMENT_CREATION_WARNING_DIALOG_DONT_SHOW } from "@/common/storage.constant";
import { VIEW_ONLY_SECTIONS_KEY } from "@/components/common/runai-view-only-badge";

export interface Props {
  initialStep?: string;
  refreshQuotaObject?: (discardUnsaved?: boolean, editState?: string) => Promise<void>;
  invalidateQuotaRefresh?: () => void;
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
  (e: "refresh", discardUnsaved?: boolean): void;
  (e: "on-save", payload: ISaveOrgUnitPayload<Department | DepartmentCreationRequest>): void;
  (e: "update-scope", scope: { clusterId: string }): void;
}>();

const NODE_POOL_STEPS: string[] = [EStepNames.GpuQuota, EStepNames.CPUQuota, EStepNames.Projects];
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

const unsavedGuard = provideUnsavedChangesGuard();
provideWizardPreview();

const initialScopeName = ref(props.department.name);
const initialScopeDescription = ref(props.department.description);
const isScopeNameDirty = computed(
  () =>
    localDepartment.value.name !== initialScopeName.value ||
    localDepartment.value.description !== initialScopeDescription.value,
);

const initialNodePoolOrder = ref<string[]>([...(props.department.defaultNodePools ?? [])]);
// The backend never adds pools created after the department was saved, so they follow the saved order.
function withClusterPools(saved: string[]): string[] {
  const savedNames = new Set(saved);
  const added = props.nodePoolsMinimal.map(({ name }) => name).filter((name) => name && !savedNames.has(name));
  return [...saved, ...resourceUtil.sortNodePoolNames(added)];
}

const isNodePoolOrderDirty = computed(
  () =>
    withClusterPools(localDepartment.value.defaultNodePools ?? []).join() !==
    withClusterPools(initialNodePoolOrder.value).join(),
);

const accessRulesCount = ref(0);
const administratorsRef = ref<InstanceType<typeof OrgUnitAdministratorsFields> | null>(null);
const savedAdministrators = ref<AccessRule[]>([]);
const pendingAdministratorsCount = ref(0);
const hasUnsavedAdministrators = ref(false);
const isAdministratorsCountKnown = ref(props.isNewDepartment);
const clusterName = computed(() =>
  localDepartment.value.clusterId
    ? (clusterStore.getClusterById(localDepartment.value.clusterId)?.name ?? localDepartment.value.clusterId)
    : "None",
);
const submittingAction = ref<SubmittingAction>(null);
const showWarningDialog = ref(false);

const cpuQuotaPoolNames = computed(
  () => new Set(props.nodePoolsMinimal.filter((np) => np.schedulingCapabilities?.cpuQuota).map((np) => np.name)),
);
const hasCpuQuotaPool = computed(() => cpuQuotaPoolNames.value.size > 0);

const isSingleNodePool = computed(() => props.nodePoolsMinimal.length === 1);

const getInitialSteps = (): IRunaiWizardLayoutStep[] => {
  const filtered = filterDepartmentFormV3Steps({
    nodepoolCapabilities: { cpuQuota: hasCpuQuotaPool.value },
    hasPermission: (resource, action) => permissionStore.hasPermission(resource, action),
  });
  if (!props.isNewDepartment) {
    const index = filtered.findIndex((step) =>
      [EStepNames.SchedulingRules, EStepNames.AccessRules].includes(step.name as EStepNames),
    );
    filtered.splice(index < 0 ? filtered.length : index, 0, QUOTA_SOURCE_WIZARD_STEP);
  }
  return deepCopy(filtered);
};

// Links built for today's form can still point at its GPU over quota step, which the GPU allocation step replaces.
const LEGACY_STEP_NAMES = new Map<string, string>([[EStepNames.OverQuota, EStepNames.GpuQuota]]);

const resolveInitialStep = (requested: string | undefined): string | undefined => {
  if (!requested) return undefined;
  const stepName = LEGACY_STEP_NAMES.get(requested) ?? requested;
  if (props.isNewDepartment) return undefined;
  return getInitialSteps().some((step) => step.name === stepName) ? stepName : undefined;
};

const initialActiveStep = resolveInitialStep(props.initialStep ?? route.query.stepName?.toString());

const wizard = useWizardLayout(getInitialSteps(), initialActiveStep);
const { steps, currentStep, activeStep, isFirstStep, isLastStep, nextStep, handleStepClick, setSteps } = wizard;

const wizardSteps = computed<IRunaiWizardLayoutStep[]>(() =>
  steps.value.map((step) =>
    step.name === EStepNames.ScopeName || !step.disabled
      ? step
      : { ...step, tooltip: EOrgUnitFormTooltip.StepsDisabledUntilScopeComplete },
  ),
);

const isNodePoolStep = computed(() => NODE_POOL_STEPS.includes(currentStep.value?.name ?? ""));
const isReorderStep = computed(() => currentStep.value?.name === EStepNames.GpuQuota);
// Access rules follow their own permission and stay editable while the department itself is view-only.
const isDepartmentViewOnly = inject(VIEW_ONLY_SECTIONS_KEY, null);
provide(
  VIEW_ONLY_SECTIONS_KEY,
  computed(() => !!isDepartmentViewOnly?.value && currentStep.value?.name !== EStepNames.AccessRules),
);

const departmentNodePools = computed<string[]>(() => withClusterPools(localDepartment.value.defaultNodePools ?? []));

// The CPU step lists every pool, so the order matches the other steps, but only CPU quota pools can be opened.
const disabledNodePools = computed<string[]>(() =>
  currentStep.value?.name === EStepNames.CPUQuota
    ? departmentNodePools.value.filter((name) => !cpuQuotaPoolNames.value.has(name))
    : [],
);
const selectableNodePools = computed<string[]>(() =>
  departmentNodePools.value.filter((name) => !disabledNodePools.value.includes(name)),
);

const selectedNodePool = ref("");
const gpuAllocationRef = ref<InstanceType<typeof GpuAllocationStep>>();
const cpuAllocationRef = ref<InstanceType<typeof CpuAllocationStep>>();
const projectsStepRef = ref<InstanceType<typeof ProjectsStep>>();
const projectsCount = ref<number | undefined>(props.isNewDepartment ? 0 : undefined);

const MAX_GPU_LOADING_ROWS = 10;
const gpuTableRows = ref(5);

const selectedNodePoolMinimal = computed(() =>
  props.nodePoolsMinimal.find((nodePool) => nodePool.name === selectedNodePool.value),
);

const selectedNodePoolId = computed(() => selectedNodePoolMinimal.value?.id ?? "");

// Switching pools drops the table's edits, so it goes through the same unsaved-changes dialog as leaving the step.
const guardedSelectedNodePool = computed({
  get: () => selectedNodePool.value,
  set: (name: string) => {
    if (name === selectedNodePool.value) return;
    // The pool order isn't lost by switching pools, so in the GPU step only the table's edits need the dialog.
    if (currentStep.value?.name === EStepNames.GpuQuota && !gpuAllocationRef.value?.isDirty) {
      selectedNodePool.value = name;
      return;
    }
    runGuardedAction(() => {
      selectedNodePool.value = name;
    });
  },
});

const footerSavesStep = computed(
  () =>
    (currentStep.value?.name === EStepNames.GpuQuota && !!gpuAllocationRef.value?.savesInFooter) ||
    (currentStep.value?.name === EStepNames.CPUQuota && !!cpuAllocationRef.value?.savesInFooter) ||
    (currentStep.value?.name === EStepNames.Projects && !!projectsStepRef.value?.savesInFooter),
);

const departmentValuesByNodePool = ref<Record<string, IDepartmentPoolValues | undefined>>({});
const setDepartmentValues = (nodePoolName: string, values: IDepartmentPoolValues | undefined): void => {
  departmentValuesByNodePool.value = { ...departmentValuesByNodePool.value, [nodePoolName]: values };
};

const summaryNodePoolResources = computed(() =>
  departmentNodePools.value.map((name) => {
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

watch(
  selectableNodePools,
  (nodePools) => {
    if (!nodePools.includes(selectedNodePool.value)) {
      selectedNodePool.value = nodePools[0] ?? "";
    }
  },
  { immediate: true },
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

const isSavingUnsavedChanges = ref(false);

const unsavedDialogModel = computed({
  get: () => unsavedGuard.dialog.isOpen.value,
  set: (value: boolean) => {
    if (!value && !isSavingUnsavedChanges.value) unsavedGuard.cancelPending();
  },
});

const runGuardedAction = async (action: () => Promise<void> | void): Promise<boolean> => {
  const stepName = currentStep.value?.name;
  if (!stepName) {
    await action();
    return true;
  }
  try {
    return await unsavedGuard.requestAction({ stepName, onProceed: action });
  } catch {
    return false;
  }
};

const validate = async (): Promise<boolean> => {
  return (await formWrapperRef.value?.validate()) ?? true;
};

// By the time a step is left, the guard has saved or discarded a node pool step's edits. Its saved values can break
// a rule that changed since (for example the over-subscription setting), which mustn't trap the user on the step.
const validateBeforeLeaving = async (): Promise<boolean> => isNodePoolStep.value || (await validate());

const handleScopeUpdate = (scope: { clusterId: string }): void => {
  localDepartment.value.clusterId = scope.clusterId;
  emit("update-scope", scope);
};

// Reordering happens only in the GPU allocation step, which lists every pool.
const handleNodePoolsReorder = (reordered: string[]): void => {
  localDepartment.value.defaultNodePools = [...reordered];
};

// The GPU and CPU allocation steps save their values on their own, but every department update sends all pools'
// values, so after such a save the form's copy is stale and the next update (name, scheduling rules, pool order)
// would undo it. Each update first takes the saved values.
const resourcesSavedVersion = ref(0);
const resourcesSyncedVersion = ref(0);
// The CPU step derives CPU and memory limits from the GPU maximum, so it can't save from a copy older than the last
// GPU save; a stale copy would store limits for the previous maximum.
const savedResourcesStale = computed(() => resourcesSyncedVersion.value < resourcesSavedVersion.value);
const savedResourcesLoadFailed = ref(false);
// Loads can resolve out of order, so a response older than the applied one, or for another department, is dropped.
const applySavedResources = (saved: Department, id: string, version: number): void => {
  if (version <= resourcesSyncedVersion.value || currentDepartmentId() !== id) return;
  const savedByPool = new Map(saved.resources.map((resource) => [resource.nodePool?.id, resource]));
  localDepartment.value.resources = localDepartment.value.resources?.map((resource) => {
    const savedResource = savedByPool.get(resource.nodePool?.id);
    return savedResource
      ? {
          ...resource,
          gpu: savedResource.gpu,
          rank: savedResource.rank,
          cpu: savedResource.cpu,
          memory: savedResource.memory,
        }
      : resource;
  });
  resourcesSyncedVersion.value = version;
  savedResourcesLoadFailed.value = false;
};
const syncSavedResources = async ({ notifyFailure = true } = {}): Promise<void> => {
  const version = resourcesSavedVersion.value;
  const id = currentDepartmentId();
  if (!id || resourcesSyncedVersion.value >= version) return;
  try {
    applySavedResources(await orgUnitService.getDepartment(id), id, version);
  } catch (error) {
    savedResourcesLoadFailed.value = true;
    if (notifyFailure)
      $q.notify(alertUtil.getError("The department wasn't saved: its saved node pool allocation couldn't be loaded"));
    throw error;
  }
};

// The CPU step shows the form's copy, so it takes the saved values right away. If that load fails, the step
// keeps what it saved and the next department update loads it again.
const handleCpuAllocationSaved = async (): Promise<void> => {
  resourcesSavedVersion.value++;
  await syncSavedResources({ notifyFailure: false }).catch(() => undefined);
};
const retrySavedResources = async (): Promise<void> => {
  savedResourcesLoadFailed.value = false;
  await syncSavedResources({ notifyFailure: false }).catch(() => undefined);
};

// Resolves only once the update succeeds, so a failed save keeps the order unsaved and the user on the step.
const saveNodePoolOrder = async (): Promise<void> => {
  const savedOrder = [...(localDepartment.value.defaultNodePools ?? [])];
  await syncSavedResources();
  return new Promise((resolve, reject) => {
    emit("on-save", {
      department: localDepartment.value,
      action: ESaveOrgUnitAction.Save,
      onComplete: () => {
        initialNodePoolOrder.value = savedOrder;
        resolve();
      },
      onError: () => reject(new Error("The node pool order wasn't saved")),
    });
  });
};

const discardNodePoolOrder = (): void => {
  localDepartment.value.defaultNodePools = [...initialNodePoolOrder.value];
};

// A new department saves its order on create, so only an existing one is guarded.
// A step component that later registers under one of these names replaces this guard,
// so it has to include the node pool order in its own dirty state.
NODE_POOL_STEPS.forEach((stepName) =>
  unsavedGuard.registerStepGuard(stepName, {
    isDirty: () => !props.isNewDepartment && isNodePoolOrderDirty.value,
    save: saveNodePoolOrder,
    discard: discardNodePoolOrder,
  }),
);

// Replaces the node pool order guard above for this step, so it saves and discards both.
const saveGpuAllocationStep = async (): Promise<void> => {
  await gpuAllocationRef.value?.save();
  if (!props.isNewDepartment && isNodePoolOrderDirty.value) await saveNodePoolOrder();
};

unsavedGuard.registerStepGuard(EStepNames.GpuQuota, {
  isDirty: () => !!gpuAllocationRef.value?.isDirty || (!props.isNewDepartment && isNodePoolOrderDirty.value),
  save: saveGpuAllocationStep,
  discard: () => {
    gpuAllocationRef.value?.discard();
    discardNodePoolOrder();
  },
});

// Reordering is locked in this step, so its guard covers only the projects' edits.
const saveProjectsStep = async (): Promise<void> => {
  await projectsStepRef.value?.save();
};

unsavedGuard.registerStepGuard(EStepNames.Projects, {
  isDirty: () => !!projectsStepRef.value?.isDirty,
  save: saveProjectsStep,
  discard: () => projectsStepRef.value?.discard(),
});

// Reordering is locked in this step too, so its guard covers only the CPU values.
const saveCpuAllocationStep = async (): Promise<void> => {
  await cpuAllocationRef.value?.save();
};

unsavedGuard.registerStepGuard(EStepNames.CPUQuota, {
  isDirty: () => !!cpuAllocationRef.value?.isDirty,
  save: saveCpuAllocationStep,
  discard: () => cpuAllocationRef.value?.discard(),
});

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

// The Access rules step can add or remove administrator rules too, so the summary reloads them.
const handleAccessRulesCreated = (createdAccessRules: AccessRulesBatchCreateResponse): void => {
  accessRulesCount.value += createdAccessRules?.succeeded?.length ?? 0;
  const id = currentDepartmentId();
  if (id) loadAdministrators(id);
};

const handleAccessRuleDeleted = (): void => {
  accessRulesCount.value = Math.max(0, accessRulesCount.value - 1);
  const id = currentDepartmentId();
  if (id) loadAdministrators(id);
};

const completeStepAndContinue = (): void => {
  wizard.markStepComplete(activeStep.value);
  nextStep();
};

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
    await syncSavedResources();
  } catch {
    return payload.onFailed?.();
  }
  const schedulingRules = payload.schedulingRules ? deepCopy(payload.schedulingRules) : null;
  const nodeTypes = payload.nodeTypes ? deepCopy(payload.nodeTypes) : undefined;

  const closesForm = !!payload.navigateAfterSave && isLastStep.value;
  emit("on-save", {
    department: { ...localDepartment.value, schedulingRules, nodeTypes },
    action: closesForm ? ESaveOrgUnitAction.Close : ESaveOrgUnitAction.Save,
    onComplete: () => {
      localDepartment.value.schedulingRules = schedulingRules;
      localDepartment.value.nodeTypes = nodeTypes;
      if (closesForm) leaveApproved.value = true;
      payload.onSaved?.();
      if (payload.navigateAfterSave && !closesForm) completeStepAndContinue();
    },
    onError: payload.onFailed,
  });
};

const onStepClick = async (payload: { step: IRunaiWizardLayoutStep; name: string }): Promise<void> => {
  await runGuardedAction(async () => {
    if (!(await validateBeforeLeaving())) return;
    handleStepClick(payload);
  });
};

const handleSaveUnsavedChanges = async (): Promise<void> => {
  if (isSavingUnsavedChanges.value) return;
  isSavingUnsavedChanges.value = true;
  try {
    if (!(await validate())) {
      if (currentStep.value?.name === EStepNames.CPUQuota) cpuAllocationRef.value?.showInvalid();
      unsavedGuard.cancelPending();
      return;
    }
    await unsavedGuard.confirmAction("save");
  } finally {
    isSavingUnsavedChanges.value = false;
  }
};

const handleClose = async (): Promise<void> => {
  await runGuardedAction(() => emit("on-cancel"));
};

const handleNext = async (): Promise<void> => {
  if (props.readOnly) return completeStepAndContinue();
  await runGuardedAction(async () => {
    if (!(await validateBeforeLeaving())) return;
    completeStepAndContinue();
  });
};

const reloadCounts = async (scopeId: string): Promise<void> => {
  await Promise.all([loadAccessRulesCount(scopeId), loadAdministrators(scopeId)]);
};

// Rejects when some administrators couldn't be saved, which keeps the page open on Step 1 for a retry.
const saveAdministrators = async (
  saved: Department | DepartmentCreationRequest,
  { refreshCounts }: { refreshCounts: boolean },
): Promise<void> => {
  if (!administratorsRef.value?.hasPendingAdministrators) return;
  const scopeId = (saved as Department).id;
  try {
    await administratorsRef.value.save({ scopeId, scopeType: ScopeType.Department, clusterId: saved.clusterId });
    $q.notify(alertUtil.getSuccess("Administrator saved"));
  } catch (error) {
    $q.notify(alertUtil.getError("Administrator couldn't be saved"));
    await reloadCounts(scopeId);
    throw error;
  }
  if (refreshCounts) await reloadCounts(scopeId);
};

const isAdministratorsValid = (): boolean => administratorsRef.value?.validate().valid ?? true;

// Resolves only when the department and its new administrators are all saved.
const saveScopeStep = async (
  action: ESaveOrgUnitAction,
  { refreshCounts }: { refreshCounts: boolean },
): Promise<void> => {
  await syncSavedResources();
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
      },
      onComplete: () => (isAdministratorsFailed ? reject(new Error("Some administrators weren't saved")) : resolve()),
      onError: () => reject(new Error("The department wasn't saved")),
    });
  });
};

const proceedWithSaveAndClose = async (): Promise<void> => {
  submittingAction.value = "close";
  leaveApproved.value = true;
  await saveScopeStep(ESaveOrgUnitAction.Close, { refreshCounts: false }).catch(() => {
    leaveApproved.value = false;
  });
  submittingAction.value = null;
};

// Step 1's buttons save Step 1 itself, so only they skip its guard; the last step's close still asks first.
const runUnlessStep1 = async (action: () => Promise<void>): Promise<void> => {
  if (isFirstStep.value) await action();
  else await runGuardedAction(action);
};

const isSaving = (): boolean => !!submittingAction.value || props.isDepartmentSubmitting;

const saveStepFromFooter = async (action: SubmittingAction, then: () => void | Promise<void>): Promise<void> => {
  submittingAction.value = action;
  try {
    if (currentStep.value?.name === EStepNames.Projects) await saveProjectsStep();
    else if (currentStep.value?.name === EStepNames.CPUQuota) await saveCpuAllocationStep();
    else await saveGpuAllocationStep();
    await then();
  } catch {
    // The step shows why the save failed.
  } finally {
    submittingAction.value = null;
  }
};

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

const canReadAccessRules = (): boolean => permissionStore.hasPermission(ResourceType.AccessRules, Action.Read);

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

const loadAccessRulesCount = async (departmentId: string): Promise<void> => {
  if (!canReadAccessRules()) return;
  try {
    const filterBy = [filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeId, departmentId)];
    accessRulesCount.value = await accessRuleService.getAccessRulesCount(filterBy);
  } catch (error) {
    if (!props.readOnly) {
      $q.notify(new ErrorAlert({ generalMessage: "Failed to fetch access rules count" }).getNotification(error));
    }
    accessRulesCount.value = 0;
  }
};

// Loads can overlap (mount, then quick rule changes), so only the latest response is applied.
let administratorsRequest = 0;
// Read from the API rather than the role store, which can hold a search-filtered subset from the Roles page.
let allRolesRequest: Promise<Role[]> | null = null;

const loadAllRoles = (): Promise<Role[]> => {
  allRolesRequest ??= rolesService.list().catch((error) => {
    allRolesRequest = null;
    throw error;
  });
  return allRolesRequest;
};

const loadAdministrators = async (id: string): Promise<void> => {
  const request = ++administratorsRequest;
  if (!canReadAccessRules()) {
    savedAdministrators.value = [];
    isAdministratorsCountKnown.value = false;
    return;
  }
  const filterBy = [
    filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeType, ScopeType.Department),
    filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeId, id),
  ];
  const canReadRoles = permissionStore.hasPermission(ResourceType.Roles, Action.Read);
  try {
    const [roles, rules] = await Promise.all([
      canReadRoles ? loadAllRoles().catch(() => null) : null,
      accessRuleService.getAllAccessRules(filterBy),
    ]);
    if (request !== administratorsRequest) return;
    const administratorRoleIds = new Set(
      (roles ?? [])
        .filter((role) => isOrgUnitAdministratorRole(role, DEPARTMENT_ADMINISTRATOR_ROLE))
        .map(({ id }) => id),
    );
    savedAdministrators.value = rules.filter(
      (rule) => rule.roleName === DEPARTMENT_ADMINISTRATOR_ROLE || administratorRoleIds.has(rule.roleId),
    );
    // Without the roles, custom administrator roles can't be told apart, so the count isn't reliable.
    isAdministratorsCountKnown.value = roles !== null;
  } catch {
    if (request !== administratorsRequest) return;
    savedAdministrators.value = [];
    isAdministratorsCountKnown.value = false;
  }
};

const deletingAdministrators = new Set<number>();

const deleteAdministrator = async (rule: AccessRule): Promise<void> => {
  const id = currentDepartmentId();
  if (!id || props.isDepartmentSubmitting || deletingAdministrators.has(rule.id)) return;
  deletingAdministrators.add(rule.id);
  try {
    await accessRuleService.deleteAccessRule(rule.id);
    $q.notify(alertUtil.getSuccess("Access rule deleted"));
    savedAdministrators.value = savedAdministrators.value.filter(({ id: ruleId }) => ruleId !== rule.id);
  } catch (error) {
    $q.notify(new ErrorAlert({ generalMessage: "Failed to delete access rule" }).getNotification(error));
    return;
  } finally {
    deletingAdministrators.delete(rule.id);
  }
  await reloadCounts(id);
};

watch(
  () => props.isNewDepartment,
  (isNew) => {
    if (isNew) return;
    setSteps(getInitialSteps());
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

    initialScopeName.value = localDepartment.value.name;
    initialScopeDescription.value = localDepartment.value.description;
    initialNodePoolOrder.value = [...(localDepartment.value.defaultNodePools ?? [])];
  },
);

watch(hasCpuQuotaPool, () => setSteps(getInitialSteps()));

// Set once the user confirmed leaving or the form saved and closes, so the route guard doesn't ask again.
const leaveApproved = ref(false);
const hasUnsavedEdits = (): boolean =>
  unsavedGuard.isAnyStepDirty.value ||
  isScopeNameDirty.value ||
  isNodePoolOrderDirty.value ||
  hasUnsavedAdministrators.value;
const getEditState = () =>
  JSON.stringify([
    localDepartment.value,
    unsavedGuard.getEditState(),
    gpuAllocationRef.value?.isDirty ? gpuAllocationRef.value.getEditState?.() : null,
    cpuAllocationRef.value?.isDirty ? cpuAllocationRef.value.getEditState?.() : null,
    projectsStepRef.value?.isDirty ? projectsStepRef.value.getEditState?.() : null,
    pendingAdministratorsCount.value,
    hasUnsavedAdministrators.value,
  ]);
const canUpdate = computed(
  () => !props.readOnly && !!permissionStore.hasPermission(ResourceType.Department, Action.Update),
);
const quotaSource = useQuotaSource({
  kind: "departments",
  unit: () => props.department,
  canUpdate: () => canUpdate.value,
  dirty: hasUnsavedEdits,
  editState: getEditState,
  invalidateRefresh: () => props.invalidateQuotaRefresh?.(),
  refresh: (discardUnsaved, editState) =>
    props.refreshQuotaObject ? props.refreshQuotaObject(discardUnsaved, editState) : emit("refresh", discardUnsaved),
});
const quotaReadOnly = computed(
  () => props.readOnly || (!props.isNewDepartment && (quotaSource.locked.value || quotasLocked(props.department))),
);
const quotaReadOnlyMessage = computed(() => {
  if (props.isNewDepartment || !quotaReadOnly.value || props.readOnly) return "";
  return quotaSource.management.value.source === "kubernetes"
    ? "Quotas are managed by Kubernetes. Edit them in Kubernetes or switch Quota source to Run:ai to edit here."
    : "Quotas are read-only until the quota source change has finished and the latest department is refreshed.";
});
const discard = () => {
  gpuAllocationRef.value?.discard();
  cpuAllocationRef.value?.discard();
  projectsStepRef.value?.discard();
  discardNodePoolOrder();
  localDepartment.value.name = initialScopeName.value;
  localDepartment.value.description = initialScopeDescription.value;
  administratorsRef.value?.reset();
  hasUnsavedAdministrators.value = false;
  pendingAdministratorsCount.value = 0;
};
defineExpose({ getActiveStep: () => activeStep.value, getEditState, hasUnsavedChanges: hasUnsavedEdits, discard });

const isSameDepartmentRoute = (to: RouteLocationNormalized): boolean =>
  (to.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT || to.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW) &&
  !!currentDepartmentId() &&
  to.params.id === currentDepartmentId();

// Browser back and in-app links bypass the header's close button, which is the only other place that asks.
onBeforeRouteLeave(async (to) => {
  if (leaveApproved.value || props.readOnly || isSameDepartmentRoute(to)) return true;
  return await requestToLeave();
});
// Starting a guide changes only the `t` query, which remounts the form and would drop a new department's draft.
onBeforeRouteUpdate(async (to, from) => {
  const isSameForm = to.params.id === from.params.id && to.query.t === from.query.t;
  if (isSameForm || leaveApproved.value || props.readOnly || !hasUnsavedEdits()) return true;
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
    await Promise.all([loadAccessRulesCount(id), loadAdministrators(id), loadProjectsCount(id)]);
  }
});
</script>

<style scoped lang="scss">
.department-edit-form-v3 {
  padding: 0 var(--space-l) var(--space-xl);

  // The design's collapsed layout puts the stepper at the screen edge, with 4px on the right (no token for 4px).
  &--compact {
    padding-inline: 0 4px;
  }
}

.node-pool-step {
  background: var(--bg-primary-default);
  box-shadow: var(--shadow-s);

  :deep(.runai-expansion-item.q-expansion-item--popup) {
    padding: 0;

    > .q-expansion-item__container {
      border: 0;
      box-shadow: none;
    }

    .runai-expansion-header {
      height: 47px;
      min-height: 47px;
      padding: 0 var(--space-m);
    }
  }
}

:deep(.wizard-content-footer) .org-unit-form-footer {
  padding-top: 30px;
}

.step-placeholder {
  min-height: 480px;
}
</style>
