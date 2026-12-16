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
    class="project-edit-form-v3"
    :class="{ 'project-edit-form-v3--compact': isCompactLayout }"
    @leave-page="leaveApproved = true"
  >
    <unsaved-changes-dialog
      v-model="unsavedDialogModel"
      @save="handleSaveUnsavedChanges"
      @discard="unsavedGuard.confirmAction('discard')"
    />

    <org-unit-creation-warning-dialog
      v-model="showWarningDialog"
      :storage-key="PROJECT_CREATION_WARNING_DIALOG_DONT_SHOW"
      title="Create Project & Close?"
      message="No dedicated resources or scheduling guarantees have been set.<br> Workloads can only run when spare GPUs are available. To dedicate <br> resources, continue editing."
      continue-editing-label="Continue Editing"
      create-and-close-label="Create Project & Close"
      @create-and-close="proceedWithSaveAndClose"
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
          v-model:name="localProject.name"
          v-model:description="localProject.description"
          v-model:namespace="localProject.requestedNamespace"
          :project="localProject"
          :department="department"
          :is-new-project="isNewProject"
          :cluster-id="localProject.clusterId"
          :parent-id="localProject.parentId"
          :read-only="readOnly"
          :is-scope-loading="isScopeLoading"
          @update-scope="emit('update-scope', $event)"
        />
        <runai-expansion-item
          v-if="localProject.clusterId && !readOnly"
          label="Administrators"
          default-opened
          disable-closing
          prevent-top-padding-when-open
        >
          <org-unit-administrators-fields
            ref="administratorsRef"
            title="Set the project's administrator(s)"
            :tooltip="EOrgUnitFormTooltip.ProjectAdministrators"
            :default-role="PROJECT_ADMINISTRATOR_ROLE"
            :disable="isProjectSubmitting"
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
        :node-pools="projectNodePools"
        :disabled-node-pools="disabledNodePools"
        :disabled-node-pool-tooltip="cpuQuotaDisabledTooltip"
        :always-show="!isSingleNodePool"
        :hide-reorder="readOnly"
        :disable-reorder="!isReorderStep || isProjectSubmitting"
        :disable-reorder-tooltip="isReorderStep ? undefined : EOrgUnitFormTooltip.NodePoolsReorderOnGpuStep"
        @update:node-pools="handleNodePoolsReorder"
      >
        <runai-expansion-item :label="currentStep?.title" default-opened disable-closing body-no-padding>
          <projects-step
            v-if="currentStep?.name === EStepNames.GpuQuota && projectId && selectedNodePoolId"
            ref="gpuAllocationRef"
            :key="selectedNodePoolId"
            :department-id="localProject.parentId ?? ''"
            :current-project-id="projectId"
            :node-pool-id="selectedNodePoolId"
            :node-pool-name="selectedNodePool"
            :minimal-node-pool="selectedNodePoolMinimal"
            :loading-rows="gpuTableRows"
            :read-only="readOnly"
            :is-only-node-pool="isSingleNodePool"
            @update:table-rows="gpuTableRows = Math.min($event, MAX_GPU_LOADING_ROWS)"
            @update:current-values="setProjectValues"
            @saved="resourcesSavedVersion++"
          />
          <cpu-allocation-step
            v-else-if="currentStep?.name === EStepNames.CPUQuota && projectId && selectedNodePoolId"
            ref="cpuAllocationRef"
            :key="selectedNodePoolId"
            :entity-type="EQuotaEntity.project"
            :org-unit-id="projectId"
            :node-pool-id="selectedNodePoolId"
            :node-pool-name="selectedNodePool"
            :resources="(localProject.resources as Resources[]) ?? []"
            :parent-resources="department?.resources"
            :node-pool-quota-statuses="(localProject as Project).status?.nodePoolQuotaStatuses"
            :read-only="readOnly"
            :is-only-node-pool="isSingleNodePool"
            :resources-pending="savedResourcesStale && !savedResourcesLoadFailed"
            :resources-load-failed="savedResourcesStale && savedResourcesLoadFailed"
            @saved="handleCpuAllocationSaved"
            @retry-resources="retrySavedResources"
          />
          <div v-else class="step-placeholder" :aid="`project-step-${currentStep?.name}-${selectedNodePool}`" />
        </runai-expansion-item>
      </node-pools-priority-list>

      <scheduling-rules-step
        v-else-if="currentStep?.name === EStepNames.SchedulingRules"
        :entity-type="EQuotaEntity.project"
        :cluster-id="localProject.clusterId || ''"
        :scheduling-rules="localProject.schedulingRules"
        :node-types="localProject.nodeTypes"
        :parent-scheduling-rules="department?.schedulingRules"
        :parent-node-types="department?.nodeTypes"
        :loading="isProjectSubmitting"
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
          entity-type="Project"
          :is-new-entity="isNewProject"
          :is-first-step="isFirstStep || footerSavesStep"
          :is-last-step="isLastStep"
          :submitting-action="submittingAction"
          :disabled="isScopeLoading"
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
          :entity-type="EQuotaEntity.project"
          :department-name="department?.name ?? 'None'"
          :administrators-count="
            isAdministratorsCountKnown ? savedAdministrators.length + pendingAdministratorsCount : undefined
          "
          :scheduling-rules="localProject.schedulingRules"
          :access-rules-count="accessRulesCount"
          :node-pool-resources="summaryNodePoolResources"
        />
      </template>
    </runai-wizard-layout>
  </runai-form-wrapper>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter, type RouteLocationNormalized } from "vue-router";
import { useQuasar } from "quasar";
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { PROJECT_ROUTE_NAMES } from "@/router/project.routes/project.routes.names";
import { usePermissionStore } from "@/stores/permissions.store";
import { RunaiFormWrapper } from "@/components/common/runai-form-wrapper";
import { RunaiWizardLayout } from "@/components/common/runai-wizard-layout/";
import { RunaiExpansionItem } from "@/components/common/runai-expansion-item";
import { OrgUnitWizardSummaryV3 } from "@/components/org-unit/v2/wizard-summary-v3";
import { OrgUnitFormFooter } from "@/components/org-unit/v2/org-unit-form-footer";
import type { SubmittingAction } from "@/components/org-unit/v2/org-unit-form-footer/org-unit-form-footer.vue";
import { OrgUnitCreationWarningDialog } from "@/components/org-unit/v2/common/org-unit-creation-warning-dialog";
import { UnsavedChangesDialog } from "@/components/org-unit/v2/common/unsaved-changes-dialog";
import { NodePoolsPriorityList } from "@/components/org-unit/v2/common/node-pools-priority-list";
import { ProjectsStep } from "@/components/org-unit/v2/common/projects-step";
import { CpuAllocationStep } from "@/components/org-unit/v2/common/cpu-allocation-step";
import { SchedulingRulesStep } from "@/components/org-unit/v2/common/scheduling-rules-step";
import { AccessRulesStep } from "@/components/org-unit/v2/common/access-rules-step";
import { ScopeNameStep } from "@/components/org-unit/v2/project/steps/scope-name-step";
import { OrgUnitAdministratorsFields } from "@/components/org-unit/v2/common/org-unit-administrators-fields";
import { useWizardLayout } from "@/composables/use-wizard-layout.composable";
import { provideUnsavedChangesGuard } from "@/composables/org-unit/use-unsaved-changes-guard.composable";
import { provideWizardPreview } from "@/composables/org-unit/use-wizard-preview.composable";
import { isOrgUnitAdministratorRole } from "@/composables/org-unit/use-access-rule-roles.composable";
import type {
  Department,
  NodeTypesPerWorkload,
  Project,
  ProjectCreationRequest,
  Resources,
  SchedulingRules,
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
  EOrgUnitFormTooltip,
  ESaveOrgUnitAction,
  EStepNames,
  PROJECT_ADMINISTRATOR_ROLE,
  type ISaveOrgUnitPayload,
} from "@/models/org-unit-forms.model";
import type { IRunaiWizardLayoutStep } from "@/models/runai-wizard-layout.model";
import { accessRuleService } from "@/services/control-plane/rbac/access-rule.service/access-rule.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { rolesService } from "@/services/control-plane/rbac/roles.service/roles.service";
import { getGpuSchedulingFields } from "@/models/scheduling-mode.model";
import {
  departmentPoolSummary,
  type IDepartmentPoolValues,
} from "@/components/org-unit/v2/common/node-pool-department-table/node-pool-department-table.util";
import { deepCopy } from "@/utils/common.util";
import { storageUtil } from "@/utils/storage.util";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { ErrorAlert } from "@/utils/error-alert.util";
import { alertUtil } from "@/utils/alert.util/alert.util";
import { filterProjectFormV3Steps } from "@/utils/wizard-steps.util/wizard-steps.util";
import { resourceUtil } from "@/utils/resource.util/resource.util";
import { PROJECT_CREATION_WARNING_DIALOG_DONT_SHOW } from "@/common/storage.constant";

export interface Props {
  project: Project | ProjectCreationRequest;
  department?: Department | null;
  isNewProject: boolean;
  isProjectSubmitting?: boolean;
  isScopeLoading?: boolean;
  nodePoolsMinimal?: NodepoolMinimal[];
  readOnly?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  department: null,
  isProjectSubmitting: false,
  isScopeLoading: false,
  nodePoolsMinimal: () => [],
  readOnly: false,
});

const emit = defineEmits<{
  (e: "on-cancel"): void;
  (e: "on-save", payload: ISaveOrgUnitPayload<Project | ProjectCreationRequest>): void;
  (e: "update-scope", scope: { clusterId: string; departmentId?: string }): void;
}>();

const NODE_POOL_STEPS: string[] = [EStepNames.GpuQuota, EStepNames.CPUQuota];
// The 1201px form fits beside the full stepper and summary only from the design's 1680px frame;
// below it the design collapses the stepper and hides the summary instead of shrinking the form.
const WIDE_LAYOUT_MIN_WIDTH = 1680;

const route = useRoute();
const router = useRouter();
const $q = useQuasar();
const isCompactLayout = computed(() => $q.screen.width < WIDE_LAYOUT_MIN_WIDTH);
const permissionStore = usePermissionStore();

const localProject = ref<Project | ProjectCreationRequest>(deepCopy(props.project));
const formWrapperRef = ref<InstanceType<typeof RunaiFormWrapper> | null>(null);
const projectId = computed(() => (localProject.value as Project).id as string | undefined);

const unsavedGuard = provideUnsavedChangesGuard();
provideWizardPreview();

const initialScopeName = ref(props.project.name);
const initialScopeDescription = ref(props.project.description);
const isScopeNameDirty = computed(
  () =>
    localProject.value.name !== initialScopeName.value ||
    localProject.value.description !== initialScopeDescription.value,
);

const initialNodePoolOrder = ref<string[]>([...(props.project.defaultNodePools ?? [])]);
// The backend never adds pools created after the project was saved, so they follow the saved order.
function withClusterPools(saved: string[]): string[] {
  const savedNames = new Set(saved);
  const added = props.nodePoolsMinimal.map(({ name }) => name).filter((name) => name && !savedNames.has(name));
  return [...saved, ...resourceUtil.sortNodePoolNames(added)];
}

const isNodePoolOrderDirty = computed(
  () =>
    withClusterPools(localProject.value.defaultNodePools ?? []).join() !==
    withClusterPools(initialNodePoolOrder.value).join(),
);

const accessRulesCount = ref(0);
const administratorsRef = ref<InstanceType<typeof OrgUnitAdministratorsFields> | null>(null);
const savedAdministrators = ref<AccessRule[]>([]);
const pendingAdministratorsCount = ref(0);
const hasUnsavedAdministrators = ref(false);
const isAdministratorsCountKnown = ref(props.isNewProject);
const submittingAction = ref<SubmittingAction>(null);
const showWarningDialog = ref(false);

const cpuQuotaPoolNames = computed(
  () => new Set(props.nodePoolsMinimal.filter((np) => np.schedulingCapabilities?.cpuQuota).map((np) => np.name)),
);
const hasCpuQuotaPool = computed(() => cpuQuotaPoolNames.value.size > 0);
const isSingleNodePool = computed(() => props.nodePoolsMinimal.length === 1);
// CPU quota is a node pool setting that the department form edits; the project form only shows it.
const cpuQuotaDisabledTooltip = computed(() =>
  permissionStore.hasPermission(ResourceType.Nodepools, Action.Update)
    ? EOrgUnitFormTooltip.ProjectNodePoolCpuQuotaDisabled
    : EOrgUnitFormTooltip.NodePoolCpuQuotaDisabledNoPermission,
);

const getInitialSteps = (): IRunaiWizardLayoutStep[] =>
  deepCopy(
    filterProjectFormV3Steps({
      nodepoolCapabilities: { cpuQuota: hasCpuQuotaPool.value },
      hasPermission: (resource, action) => permissionStore.hasPermission(resource, action),
    }),
  );

// Links built for today's form can still point at its GPU over quota step, which the GPU allocation step replaces.
const LEGACY_STEP_NAMES = new Map<string, string>([[EStepNames.OverQuota, EStepNames.GpuQuota]]);

const resolveInitialStep = (requested: string | undefined): string | undefined => {
  if (!requested || props.isNewProject) return undefined;
  const stepName = LEGACY_STEP_NAMES.get(requested) ?? requested;
  return getInitialSteps().some((step) => step.name === stepName) ? stepName : undefined;
};

const initialActiveStep = resolveInitialStep(route.query.stepName?.toString());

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

const projectNodePools = computed<string[]>(() => withClusterPools(localProject.value.defaultNodePools ?? []));

// The CPU step lists every pool, so the order matches the GPU step, but only CPU quota pools can be opened.
const disabledNodePools = computed<string[]>(() =>
  currentStep.value?.name === EStepNames.CPUQuota
    ? projectNodePools.value.filter((name) => !cpuQuotaPoolNames.value.has(name))
    : [],
);
const selectableNodePools = computed<string[]>(() =>
  projectNodePools.value.filter((name) => !disabledNodePools.value.includes(name)),
);

const selectedNodePool = ref("");
const gpuAllocationRef = ref<InstanceType<typeof ProjectsStep>>();
const cpuAllocationRef = ref<InstanceType<typeof CpuAllocationStep>>();

const MAX_GPU_LOADING_ROWS = 10;
const gpuTableRows = ref(5);

const selectedNodePoolMinimal = computed(() =>
  props.nodePoolsMinimal.find((nodePool) => nodePool.name === selectedNodePool.value),
);
const selectedNodePoolId = computed(() => selectedNodePoolMinimal.value?.id ?? "");

// Switching pools drops the step's edits, so it goes through the same unsaved-changes dialog as leaving the step.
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
    (currentStep.value?.name === EStepNames.CPUQuota && !!cpuAllocationRef.value?.savesInFooter),
);

const projectValuesByNodePool = ref(new Map<string, IDepartmentPoolValues | undefined>());
const setProjectValues = (nodePoolName: string, values: IDepartmentPoolValues | undefined): void => {
  projectValuesByNodePool.value = new Map(projectValuesByNodePool.value).set(nodePoolName, values);
};

const summaryNodePoolResources = computed(() =>
  projectNodePools.value.map((name) => {
    const capabilities = props.nodePoolsMinimal.find((nodePool) => nodePool.name === name)?.schedulingCapabilities;
    const saved = localProject.value.resources?.find((resource) => resource.nodePool?.name === name);
    const values = projectValuesByNodePool.value.get(name) ?? {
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
  scopeId: projectId.value ?? "",
  scopeType: ScopeType.Project,
  scopeName: localProject.value.name,
  page: EAccessRuleModalPage.Project,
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

const validate = async (): Promise<boolean> => (await formWrapperRef.value?.validate()) ?? true;

// By the time a step is left, the guard has saved or discarded a node pool step's edits. Its saved values can break
// a rule that changed since (for example the over-subscription setting), which mustn't trap the user on the step.
const validateBeforeLeaving = async (): Promise<boolean> => isNodePoolStep.value || (await validate());

// Reordering happens only in the GPU allocation step, which lists every pool.
// The list also shows cluster pools that aren't saved, so a drag back to the start would otherwise leave them in
// the copy, unseen by the dirty check, and the next save would store them.
const handleNodePoolsReorder = (reordered: string[]): void => {
  const isInitialOrder = reordered.join() === withClusterPools(initialNodePoolOrder.value).join();
  localProject.value.defaultNodePools = isInitialOrder ? [...initialNodePoolOrder.value] : [...reordered];
};

// The GPU and CPU allocation steps save their values on their own, but every project update sends all pools'
// values, so after such a save the form's copy is stale and the next update (description, scheduling rules, pool
// order) would undo it. Each update first takes the saved values.
const resourcesSavedVersion = ref(0);
const resourcesSyncedVersion = ref(0);
// The CPU step derives CPU and memory limits from the GPU maximum, so it can't save from a copy older than the last
// GPU save; a stale copy would store limits for the previous maximum.
const savedResourcesStale = computed(() => resourcesSyncedVersion.value < resourcesSavedVersion.value);
const savedResourcesLoadFailed = ref(false);
// Loads can resolve out of order, so a response older than the applied one, or for another project, is dropped.
const applySavedResources = (saved: Project, id: string, version: number): void => {
  if (version <= resourcesSyncedVersion.value || projectId.value !== id) return;
  const savedByPool = new Map(saved.resources.map((resource) => [resource.nodePool?.id, resource]));
  localProject.value.resources = (localProject.value.resources as Resources[]).map((resource) => {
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
  const id = projectId.value;
  if (!id || resourcesSyncedVersion.value >= version) return;
  try {
    applySavedResources(await orgUnitService.getProject(id), id, version);
  } catch (error) {
    savedResourcesLoadFailed.value = true;
    if (notifyFailure)
      $q.notify(alertUtil.getError("The project wasn't saved: its saved node pool allocation couldn't be loaded"));
    throw error;
  }
};

// The CPU step shows the form's copy, so it takes the saved values right away. If that load fails, the step
// keeps what it saved and the next project update loads it again.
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
  const savedOrder = [...(localProject.value.defaultNodePools ?? [])];
  await syncSavedResources();
  return new Promise((resolve, reject) => {
    emit("on-save", {
      project: localProject.value,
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
  localProject.value.defaultNodePools = [...initialNodePoolOrder.value];
};

const saveGpuAllocationStep = async (): Promise<void> => {
  await gpuAllocationRef.value?.save();
  if (!props.isNewProject && isNodePoolOrderDirty.value) await saveNodePoolOrder();
};

unsavedGuard.registerStepGuard(EStepNames.GpuQuota, {
  isDirty: () => !!gpuAllocationRef.value?.isDirty || (!props.isNewProject && isNodePoolOrderDirty.value),
  save: saveGpuAllocationStep,
  discard: () => {
    gpuAllocationRef.value?.discard();
    discardNodePoolOrder();
  },
});

// Reordering is locked in this step, so its guard covers only the CPU values.
const saveCpuAllocationStep = async (): Promise<void> => {
  await cpuAllocationRef.value?.save();
};

unsavedGuard.registerStepGuard(EStepNames.CPUQuota, {
  isDirty: () => !!cpuAllocationRef.value?.isDirty,
  save: saveCpuAllocationStep,
  discard: () => cpuAllocationRef.value?.discard(),
});

// A GPU save changes the CPU and memory limits the CPU step sends, so entering the step loads the saved values.
watch(
  () => currentStep.value?.name === EStepNames.CPUQuota && savedResourcesStale.value && projectId.value,
  async (id) => {
    if (!id) return;
    await syncSavedResources({ notifyFailure: false }).catch(() => undefined);
  },
  { immediate: true },
);

// The Access rules step can add or remove administrator rules too, so the summary reloads them.
const handleAccessRulesCreated = (createdAccessRules: AccessRulesBatchCreateResponse): void => {
  accessRulesCount.value += createdAccessRules?.succeeded?.length ?? 0;
  if (projectId.value) loadAdministrators(projectId.value);
};

const handleAccessRuleDeleted = (): void => {
  accessRulesCount.value = Math.max(0, accessRulesCount.value - 1);
  if (projectId.value) loadAdministrators(projectId.value);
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
    project: { ...localProject.value, schedulingRules, nodeTypes },
    action: closesForm ? ESaveOrgUnitAction.Close : ESaveOrgUnitAction.Save,
    onSaved: async () => {
      if (closesForm) leaveApproved.value = true;
    },
    onComplete: () => {
      localProject.value.schedulingRules = schedulingRules;
      localProject.value.nodeTypes = nodeTypes;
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
  saved: Project | ProjectCreationRequest,
  { refreshCounts }: { refreshCounts: boolean },
): Promise<void> => {
  if (!administratorsRef.value?.hasPendingAdministrators) return;
  const scopeId = (saved as Project).id;
  try {
    await administratorsRef.value.save({ scopeId, scopeType: ScopeType.Project, clusterId: saved.clusterId });
    $q.notify(alertUtil.getSuccess("Administrator saved"));
  } catch (error) {
    $q.notify(alertUtil.getError("Administrator couldn't be saved"));
    await reloadCounts(scopeId);
    throw error;
  }
  if (refreshCounts) await reloadCounts(scopeId);
};

const isAdministratorsValid = (): boolean => administratorsRef.value?.validate().valid ?? true;

// Resolves only when the project and its new administrators are all saved.
const saveScopeStep = async (
  action: ESaveOrgUnitAction,
  { refreshCounts }: { refreshCounts: boolean },
): Promise<void> => {
  await syncSavedResources();
  return new Promise((resolve, reject) => {
    let isAdministratorsFailed = false;
    emit("on-save", {
      project: localProject.value,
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
      onError: () => reject(new Error("The project wasn't saved")),
    });
  });
};

const proceedWithSaveAndClose = async (): Promise<void> => {
  submittingAction.value = "close";
  await saveScopeStep(ESaveOrgUnitAction.Close, { refreshCounts: false }).catch(() => undefined);
  submittingAction.value = null;
};

const isSaving = (): boolean => !!submittingAction.value || props.isProjectSubmitting || props.isScopeLoading;

const saveStepFromFooter = async (action: SubmittingAction, then: () => void | Promise<void>): Promise<void> => {
  submittingAction.value = action;
  try {
    if (currentStep.value?.name === EStepNames.CPUQuota) await saveCpuAllocationStep();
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
  // Past Step 1 the project exists and each step saves its own changes, so the last step only closes.
  if (!isFirstStep.value) return handleClose();
  if (!(await validate()) || !isAdministratorsValid()) return;

  if (props.isNewProject && storageUtil.get<boolean>(PROJECT_CREATION_WARNING_DIALOG_DONT_SHOW) !== true) {
    showWarningDialog.value = true;
    return;
  }
  await proceedWithSaveAndClose();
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
  if (isSaved) completeStepAndContinue();
};

unsavedGuard.registerStepGuard(EStepNames.ScopeName, {
  isDirty: () => !props.isNewProject && (isScopeNameDirty.value || hasUnsavedAdministrators.value),
  save: async () => {
    if (!isAdministratorsValid()) throw new Error("The administrators are incomplete");
    await saveScopeStep(ESaveOrgUnitAction.Save, { refreshCounts: true });
  },
  discard: () => {
    localProject.value.name = initialScopeName.value;
    localProject.value.description = initialScopeDescription.value;
    administratorsRef.value?.reset();
  },
});

const canReadAccessRules = (): boolean => permissionStore.hasPermission(ResourceType.AccessRules, Action.Read);

const loadAccessRulesCount = async (id: string): Promise<void> => {
  if (!canReadAccessRules()) return;
  try {
    const filterBy = [filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeId, id)];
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
    filterUtil.getEqualsFilterString(AccessRulesSortFilterFields.ScopeType, ScopeType.Project),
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
      (roles ?? []).filter((role) => isOrgUnitAdministratorRole(role, PROJECT_ADMINISTRATOR_ROLE)).map(({ id }) => id),
    );
    savedAdministrators.value = rules.filter(
      (rule) => rule.roleName === PROJECT_ADMINISTRATOR_ROLE || administratorRoleIds.has(rule.roleId),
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
  const id = projectId.value;
  if (!id || props.isProjectSubmitting || deletingAdministrators.has(rule.id)) return;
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
  () => props.isNewProject,
  (isNew) => {
    if (isNew) return;
    steps.value.forEach((step) => wizard.setStepDisabled(step.name, false));
  },
  { immediate: true },
);

watch(
  () => props.project,
  (newProject) => {
    const updatedProject = deepCopy(newProject);
    if (props.isNewProject) {
      // Choosing another department reloads the empty project; what the user typed stays.
      updatedProject.name = localProject.value.name;
      updatedProject.description = localProject.value.description;
      updatedProject.requestedNamespace = localProject.value.requestedNamespace;
    }
    // The backend may not return nodeTypes names, so the local copy is kept.
    localProject.value = { ...updatedProject, nodeTypes: localProject.value.nodeTypes };

    // What the user typed for a new project is kept above and isn't saved yet, so it stays an unsaved draft.
    if (!props.isNewProject) {
      initialScopeName.value = localProject.value.name;
      initialScopeDescription.value = localProject.value.description;
    }
    initialNodePoolOrder.value = [...(localProject.value.defaultNodePools ?? [])];
  },
);

watch(hasCpuQuotaPool, () => setSteps(getInitialSteps()));

// Set once the user confirmed leaving or the form saved and closes, so the route guard doesn't ask again. A save
// that closes sets it only when all of it is saved, right before the page navigates.
const leaveApproved = ref(false);
const hasUnsavedEdits = (): boolean =>
  unsavedGuard.isAnyStepDirty.value ||
  isScopeNameDirty.value ||
  isNodePoolOrderDirty.value ||
  hasUnsavedAdministrators.value;
const isSameProjectRoute = (to: RouteLocationNormalized): boolean =>
  to.name === PROJECT_ROUTE_NAMES.PROJECT_EDIT && !!projectId.value && to.params.id === projectId.value;

// Browser back and in-app links bypass the header's close button, which is the only other place that asks.
onBeforeRouteLeave(async (to) => {
  if (leaveApproved.value || props.readOnly || isSameProjectRoute(to)) return true;
  // Leaving unmounts the form, and the administrators that a pending save still has to store would be dropped.
  if (submittingAction.value || props.isProjectSubmitting) return false;
  return await requestToLeave();
});
// Starting a guide changes only the `t` query, which remounts the form and would drop a new project's draft.
onBeforeRouteUpdate(async (to, from) => {
  const isSameProject = to.params.id === from.params.id;
  if ((isSameProject && to.query.t === from.query.t) || leaveApproved.value || props.readOnly) return true;
  if (isSameProject && !hasUnsavedEdits()) return true;
  return await requestToLeave();
});

// Keeps the open step in the URL, so a reload or a shared link opens it again. Creating the project moves the
// form to the edit route, and replacing the URL before that lands would cancel the move, leaving the page loading.
watch([activeStep, () => route.name], ([stepName]) => {
  if (!stepName || route.name === PROJECT_ROUTE_NAMES.PROJECT_NEW || route.query.stepName === stepName) return;
  router.replace({ query: { ...route.query, stepName } });
});

onMounted(async () => {
  if (initialActiveStep) {
    wizard.markStepComplete(EStepNames.ScopeName);
  }
  if (projectId.value) {
    await Promise.all([loadAccessRulesCount(projectId.value), loadAdministrators(projectId.value)]);
  }
});
</script>

<style scoped lang="scss">
.project-edit-form-v3 {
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
