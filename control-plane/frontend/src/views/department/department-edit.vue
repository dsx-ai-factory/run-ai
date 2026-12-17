<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <component
    :is="ENABLE_ORG_UNIT_FORMS_V3 ? DepartmentEditFormV3 : DepartmentEditFormV2"
    v-if="!initialLoading && department"
    :key="formKey"
    :initial-step="quotaRefreshStep"
    ref="editFormRef"
    :department="department"
    :is-new-department="isNewDepartment"
    :is-department-submitting="isDepartmentSubmitting"
    :node-pools-minimal="nodePoolsMinimal"
    :read-only="isReadOnly"
    :node-pool-totals="nodePoolTotals"
    @on-cancel="onCancel"
    @on-save="onSave"
    :refresh-quota-object="refreshQuotaObject"
    :invalidate-quota-refresh="invalidateQuotaRefresh"
    @refresh="refreshQuotaObject"
    @update-scope="updateScope"
  />
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, nextTick, provide } from "vue";
import { quotasLocked } from "@/models/quota-management.model";
import { useRoute, useRouter } from "vue-router";
import { useQuasar } from "quasar";
import { DEPARTMENT_ROUTE_NAMES } from "@/router/department.routes/department.routes.names";

// cmps
import { DepartmentEditFormV2 } from "@/components/org-unit/v2/department/department-edit-form-v2";
import { DepartmentEditFormV3 } from "@/components/org-unit/v2/department/department-edit-form-v3";

// services
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";

// stores
import { useAppStore } from "@/stores/app.store";
import { useAuthStore } from "@/stores/auth.store";
import { useClusterStore } from "@/stores/cluster.store";
import { useSettingStore } from "@/stores/setting.store";

// utils
import { alertUtil } from "@/utils/alert.util";
import { orgUnitUtil } from "@/utils/org-unit.util";
import { deepCopy } from "@/utils/common.util";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { resourceUtil } from "@/utils/resource.util/resource.util";

// models
import type { Department, DepartmentCreationRequest, Resources } from "@/swagger-models/org-unit-service-client";
import {
  type NodepoolMinimal,
  NodepoolSortFilterFields,
  NodeTelemetryType,
  type TelemetryResponseValuesInner,
} from "@/swagger-models/cluster-service-client";
import { ENodeTelemetryGroupBy } from "@/models/cluster.model";
import { ErrorAlert } from "@/utils/error-alert.util";
import { ESaveOrgUnitAction, type ISaveOrgUnitPayload, type INodePoolTotals } from "@/models/org-unit-forms.model";
import type { INodePoolsNameAndId } from "@/models/node-pool.model";
import { ENABLE_ORG_UNIT_FORMS_V3 } from "@/constants/org-unit.constants";
import { useDepartmentEditAccess } from "@/composables/org-unit/use-department-edit-access.composable";
import { VIEW_ONLY_SECTIONS_KEY } from "@/components/common/runai-view-only-badge";

const route = useRoute();
const router = useRouter();
const { loadEditAccess, canEditDepartment } = useDepartmentEditAccess({ onRetried: () => returnToEditIfAllowed() });
const redirectedFromEdit = ref(false);
const $q = useQuasar();
const appStore = useAppStore();
const authStore = useAuthStore();
const clusterStore = useClusterStore();
const settingStore = useSettingStore();

// State
const initialLoading = ref(true);
const isDepartmentSubmitting = ref(false);
const department = ref<Department | DepartmentCreationRequest | null>(null);
const clusterId = ref("");
const nodePoolsMinimal = ref<NodepoolMinimal[]>([]);
const nodePoolTotals = ref<INodePoolTotals>({});

// Computed
const editFormRef = ref<InstanceType<typeof DepartmentEditFormV2> | InstanceType<typeof DepartmentEditFormV3> | null>(
  null,
);
const quotaRefreshKey = ref(0);
const quotaRefreshStep = ref<string>();
const formKey = computed(() => `${route.query.t?.toString() || "default"}-${quotaRefreshKey.value}`);
let refreshRequest = 0;
let disposed = false;
const invalidateQuotaRefresh = () => {
  refreshRequest++;
};
const refreshRoute = () => {
  const query = { ...route.query };
  delete query.stepName;
  return JSON.stringify([route.name, route.params, query]);
};
watch(
  refreshRoute,
  () => {
    invalidateQuotaRefresh();
    quotaRefreshStep.value = undefined;
  },
  { flush: "sync" },
);
const refreshQuotaObject = async (discardUnsaved = false, editState = editFormRef.value?.getEditState()) => {
  const request = ++refreshRequest;
  const routeState = refreshRoute();
  const form = editFormRef.value;
  const isCurrent = () =>
    !disposed && request === refreshRequest && routeState === refreshRoute() && form === editFormRef.value;
  try {
    const loaded = await orgUnitService.getDepartment(departmentId.value);
    if (!isCurrent() || editState !== form?.getEditState() || (!discardUnsaved && form?.hasUnsavedChanges())) return;
    quotaRefreshStep.value = form?.getActiveStep();
    department.value = initializeDepartmentNodePools(loaded);
    quotaRefreshKey.value++;
  } catch (error) {
    if (isCurrent()) handleSaveError(error);
  }
};
const isNewDepartment = computed(() => {
  if (department.value && (department.value as Department)?.id) {
    return false;
  }

  return route.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_NEW;
});

const departmentId = computed(() => route.params.id as string);
const isCpuEnabled = computed(() => settingStore.isCPUResourcesQuotaEnabled);
const isReadOnly = computed(() => route.name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW);
const loadedDepartmentName = ref("");
const isViewOnly = computed(
  () =>
    isReadOnly.value &&
    !!department.value &&
    !canEditDepartment({ id: departmentId.value, clusterId: department.value.clusterId }),
);
// Only the V3 form leaves the access rules step out, so the V2 form must not get the badge.
provide(
  VIEW_ONLY_SECTIONS_KEY,
  computed(() => ENABLE_ORG_UNIT_FORMS_V3 && isViewOnly.value),
);

// Methods
const initClusterId = (): void => {
  if (route.query.clusterId) {
    clusterId.value = route.query.clusterId.toString();
  }
};

const getNodePoolsNamesAndIds = (): INodePoolsNameAndId[] => {
  return nodePoolsMinimal.value.map((nodePool) => ({
    id: nodePool.id,
    name: nodePool.name,
  }));
};

const loadNewDepartment = async (clusterIdParam: string): Promise<void> => {
  const emptyDepartment = orgUnitUtil.getEmptyDepartmentModel({
    clusterId: clusterIdParam,
    nodePoolsNamesAndIds: getNodePoolsNamesAndIds(),
    isCpuEnabled: ENABLE_ORG_UNIT_FORMS_V3 || isCpuEnabled.value,
  });
  if (ENABLE_ORG_UNIT_FORMS_V3) {
    // In V3 CPU quota is enabled per node pool, not by the tenant setting.
    const cpuQuotaPoolIds = new Set(
      nodePoolsMinimal.value.filter((np) => np.schedulingCapabilities?.cpuQuota).map((np) => np.id),
    );
    emptyDepartment.resources = emptyDepartment.resources?.map((resource) =>
      cpuQuotaPoolIds.has(resource.nodePool?.id ?? "") ? resource : { ...resource, cpu: null, memory: null },
    );
  }
  department.value = emptyDepartment;
};

// Every step past the first needs the node pools, so a failed load isn't swallowed.
const fetchNodePools = async (clusterIdToFilter: string): Promise<NodepoolMinimal[]> => {
  try {
    const filterBy = [filterUtil.getEqualsFilterString(NodepoolSortFilterFields.ClusterId, clusterIdToFilter)];
    return await clusterService.getNodepoolsMinimal(filterBy);
  } catch (err) {
    $q.notify(alertUtil.getError(ErrorAlert.failedLoadingMessage("node pools")));
    throw err;
  }
};

/**
 * Extracts node pool name from telemetry groups
 */
const getNodePoolNameFromGroups = (groups?: Array<{ key: string; value: string }>): string | null => {
  if (!groups) return null;
  const nodepoolGroup = groups.find((g) => g.key === "Nodepool");
  return nodepoolGroup?.value ?? null;
};

/**
 * Loads node pool total resources for validation.
 */
const fetchNodePoolTotals = async (clusterIdToLoad: string): Promise<INodePoolTotals> => {
  if (!clusterIdToLoad) return {};

  try {
    const groupBy = [ENodeTelemetryGroupBy.Nodepool];
    // CPU quota is enabled per node pool, not by the tenant setting. Missing CPU telemetry mustn't drop the GPU totals.
    const optional = (type: NodeTelemetryType) =>
      clusterService.getNodeTelemetry(type, clusterIdToLoad, undefined, groupBy).catch(() => null);
    const [gpuResponse, cpuResponse, memoryResponse] = await Promise.all([
      clusterService.getNodeTelemetry(NodeTelemetryType.TotalGpus, clusterIdToLoad, undefined, groupBy),
      optional(NodeTelemetryType.TotalCpuCores),
      optional(NodeTelemetryType.TotalCpuMemoryBytes),
    ]);

    const totals: INodePoolTotals = {};

    const ensureNodePool = (nodePoolName: string) => {
      if (!totals[nodePoolName]) {
        totals[nodePoolName] = { cpuCores: 0, memoryBytes: 0, totalGpus: 0 };
      }
    };

    // Process total GPUs (always)
    gpuResponse.values?.forEach((item: TelemetryResponseValuesInner) => {
      const nodePoolName = getNodePoolNameFromGroups(item.groups);
      if (nodePoolName) {
        ensureNodePool(nodePoolName);
        totals[nodePoolName].totalGpus = parseFloat(item.value) || 0;
      }
    });

    cpuResponse?.values?.forEach((item: TelemetryResponseValuesInner) => {
      const nodePoolName = getNodePoolNameFromGroups(item.groups);
      if (nodePoolName) {
        ensureNodePool(nodePoolName);
        totals[nodePoolName].cpuCores = parseFloat(item.value) || 0;
      }
    });

    memoryResponse?.values?.forEach((item: TelemetryResponseValuesInner) => {
      const nodePoolName = getNodePoolNameFromGroups(item.groups);
      if (nodePoolName) {
        ensureNodePool(nodePoolName);
        totals[nodePoolName].memoryBytes = parseFloat(item.value) || 0;
      }
    });

    return totals;
  } catch (err) {
    console.warn("Failed to load node pool totals:", err);
    return {};
  }
};

/**
 * Initialize department with default values for UI display.
 * Ensures defaultNodePools is always populated - for departments, use ALL available node pools.
 * The "default" node pool is always placed first.
 */
const initializeDepartmentNodePools = (
  departmentData: Department | DepartmentCreationRequest,
): Department | DepartmentCreationRequest => {
  const initialized = deepCopy(departmentData);
  if (!initialized.defaultNodePools?.length) {
    // For departments: use ALL node pools from the cluster, with "default" first
    const allNodePoolNames = nodePoolsMinimal.value.map((np) => np.name).filter(Boolean) as string[];
    initialized.defaultNodePools = resourceUtil.sortNodePoolNames(allNodePoolNames);
  }
  return initialized;
};

// A cluster or department switch can start a load before the previous one ends; only the latest one applies.
let loadRequest = 0;
const loadClusterData = async (clusterIdToLoad: string, isCurrent: () => boolean): Promise<boolean> => {
  const [pools, totals] = clusterIdToLoad
    ? await Promise.all([fetchNodePools(clusterIdToLoad), fetchNodePoolTotals(clusterIdToLoad)])
    : [[], {}];
  if (!isCurrent()) return false;
  nodePoolsMinimal.value = pools;
  nodePoolTotals.value = totals;
  return true;
};

const loadDepartment = async (clusterIdParam: string): Promise<void> => {
  const request = ++loadRequest;
  const isCurrent = () => request === loadRequest;
  if (isNewDepartment.value) {
    if (!(await loadClusterData(clusterIdParam, isCurrent))) return;
    await loadNewDepartment(clusterIdParam);
    if (department.value) {
      department.value = initializeDepartmentNodePools(department.value);
    }
  } else if (departmentId.value) {
    const loadedDepartment = await orgUnitService.getDepartment(departmentId.value);
    if (!isCurrent()) return;
    if (!(await loadClusterData(loadedDepartment.clusterId, isCurrent))) return;
    department.value = initializeDepartmentNodePools(deepCopy(loadedDepartment));
    loadedDepartmentName.value = loadedDepartment.name;
  }
};

const updateScope = async (scope: { clusterId: string }): Promise<void> => {
  clusterId.value = scope.clusterId;
  const request = ++loadRequest;
  try {
    if (!(await loadClusterData(scope.clusterId, () => request === loadRequest))) return;
  } catch {
    nodePoolsMinimal.value = [];
    nodePoolTotals.value = {};
  }
  await loadNewDepartment(scope.clusterId);
  if (department.value) {
    department.value = initializeDepartmentNodePools(department.value);
  }
};

const leavePage = (): void => {
  // A deep link opened in a new tab has no history to go back to.
  if (window.history.state?.back) {
    router.back();
    return;
  }
  router.push({ name: route.meta.backPageName?.toString() || DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX });
};

const onCancel = async (): Promise<void> => {
  const allowToLeave: boolean = await requestToLeave();
  if (allowToLeave) {
    leavePage();
  }
};

// ==================== Save Logic Helpers ====================

/**
 * Prepares department data for API submission by applying transformations
 */
const prepareDepartmentForSave = (
  departmentData: Department | DepartmentCreationRequest,
): Department | DepartmentCreationRequest => {
  const prepared = deepCopy(departmentData) as Department | DepartmentCreationRequest;
  if (department.value && quotasLocked(department.value)) return prepared;

  prepared.resources = prepared.resources?.map((resource) => {
    const original = department.value?.resources?.find((pool) => pool.nodePool?.id === resource.nodePool?.id);
    // Description-only saves and untouched pools must preserve the observed quota values exactly.
    if (!isNewDepartment.value && JSON.stringify(resource) === JSON.stringify(original)) return resource;
    let resources = orgUnitUtil.alignCpuAndMemoryLimitsByGpu([resource] as Resources[]);
    resources = orgUnitUtil.ensureLimitsNotBelowDeserved(resources);
    const adjustable =
      nodePoolsMinimal.value.find((pool) => pool.id === resource.nodePool?.id)?.schedulingCapabilities
        ?.adjustableWeights ??
      (!ENABLE_ORG_UNIT_FORMS_V3 && settingStore.isOverQuotaPriorityEnabled);
    const normalized = orgUnitUtil.updateOverQuotaWeightToDeserved(deepCopy(resources))[0];
    if (adjustable) normalized.gpu.overQuotaWeight = resources[0].gpu.overQuotaWeight;
    return normalized;
  });

  return prepared;
};

/**
 * Persists department to API (create or update)
 */
const saveDepartment = async (departmentData: Department | DepartmentCreationRequest): Promise<Department> => {
  if (isNewDepartment.value) {
    const created = await orgUnitService.createDepartment(departmentData as DepartmentCreationRequest);
    try {
      await authStore.loadUserOrgUnits();
    } catch (error) {
      // Failing here would lose the new department's id, so a retry would create it again.
      console.error("Department created, but reloading the user's org units failed:", error);
    }
    return created;
  } else {
    const updateRequest = orgUnitUtil.getDepartmentUpdateRequest(departmentData as Department);
    return await orgUnitService.updateDepartment((departmentData as Department).id, updateRequest);
  }
};

/**
 * Handles post-save actions (notification, state update, navigation)
 */
const handleSaveSuccess = (savedDepartment: Department, action: ESaveOrgUnitAction): void => {
  const wasNew = isNewDepartment.value;
  const actionVerb = wasNew ? "created" : "saved";
  $q.notify(alertUtil.getSuccess(`Department ${savedDepartment.name} ${actionVerb}`));

  // The API response from update/create does not include projectsAggregatedResources, this cause subordinate quota validation fails,
  // remove next line after this is fixed
  const previousProjectsAggregatedResources = (department.value as Department)?.projectsAggregatedResources;

  const updatedDepartment = initializeDepartmentNodePools(savedDepartment);
  if (previousProjectsAggregatedResources) {
    (updatedDepartment as Department).projectsAggregatedResources = previousProjectsAggregatedResources;
  }

  department.value = updatedDepartment;
  loadedDepartmentName.value = savedDepartment.name;

  if (wasNew && action !== ESaveOrgUnitAction.Close && ENABLE_ORG_UNIT_FORMS_V3) {
    // Without this a refresh reopens an empty create form, and creating again makes a duplicate.
    router.replace({
      name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT,
      params: { id: savedDepartment.id },
      query: route.query,
    });
    return;
  }

  if (action === ESaveOrgUnitAction.Close) {
    const routeQuery = route.meta.backPageName;
    const routeName = routeQuery ? routeQuery.toString() : DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX;
    const shouldApplyClusterFilter = wasNew && routeName === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_INDEX;

    if (shouldApplyClusterFilter) {
      clusterStore.setSelectedClusterById(savedDepartment.clusterId);
    }

    router.push({
      name: routeName,
      query: { createdEntityId: savedDepartment.id },
    });
  }
};

/**
 * Handles save errors with appropriate notifications
 */
const handleSaveError = (error: unknown): void => {
  const errorAlert = new ErrorAlert({
    generalMessage: isNewDepartment.value
      ? ErrorAlert.failedCreateMessage(department.value?.name ? `department ${department.value.name}` : "department")
      : ErrorAlert.failedUpdateMessage("department"),
  });
  $q.notify(errorAlert.getNotification(error));
};

// ==================== Main Save Handler ====================

const numericQuota = (quota: Resources["gpu"] | Resources["cpu"] | Resources["memory"]) =>
  quota && { deserved: quota.deserved, limit: quota.limit, overQuotaWeight: quota.overQuotaWeight };

// Rank and display order stay editable when Kubernetes owns numeric quotas.
const ownedQuotaState = (unit: Department | DepartmentCreationRequest): string =>
  JSON.stringify({
    pools: [...(unit.defaultNodePools ?? [])].sort(),
    resources: (unit.resources ?? [])
      .map((resource) => ({
        poolId: resource.nodePool?.id,
        gpu: numericQuota(resource.gpu),
        cpu: numericQuota(resource.cpu),
        memory: numericQuota(resource.memory),
        memoryUnits: resource.memory?.units,
      }))
      .sort((a, b) => (a.poolId ?? "").localeCompare(b.poolId ?? "")),
  });

const onSave = async (payload: ISaveOrgUnitPayload<Department | DepartmentCreationRequest>) => {
  const { department: departmentData, action, onComplete, onSaved, onError } = payload;

  if (!departmentData || isReadOnly.value) return;
  if (
    department.value &&
    quotasLocked(department.value) &&
    ownedQuotaState(departmentData) !== ownedQuotaState(department.value)
  ) {
    onError?.();
    handleSaveError(new Error("Quota values and node pool membership are locked by the quota source."));
    return;
  }

  isDepartmentSubmitting.value = true;

  try {
    const preparedDepartment = prepareDepartmentForSave(departmentData);

    const savedDepartment = await saveDepartment(preparedDepartment);
    let isFollowUpFailed = false;
    try {
      await onSaved?.(savedDepartment);
    } catch (error) {
      // The department is saved by now, so this isn't a failed save, but the form stays open for a retry.
      isFollowUpFailed = true;
      console.error("Department saved, but its follow-up failed:", error);
    }
    handleSaveSuccess(savedDepartment, isFollowUpFailed ? ESaveOrgUnitAction.Save : action);
    onComplete?.();
  } catch (error: unknown) {
    handleSaveError(error);
    onError?.();
  } finally {
    isDepartmentSubmitting.value = false;
  }
};

// Lifecycle
const canEditLoadedDepartment = (): boolean =>
  !!department.value && canEditDepartment({ id: departmentId.value, clusterId: department.value.clusterId });

const redirectToViewIfNotEditable = async (): Promise<void> => {
  if (route.name !== DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT || !department.value || canEditLoadedDepartment()) return;
  redirectedFromEdit.value = true;
  await router.replace({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW, params: route.params, query: route.query });
};

const returnToEditIfAllowed = async (): Promise<void> => {
  if (!redirectedFromEdit.value || route.name !== DEPARTMENT_ROUTE_NAMES.DEPARTMENT_VIEW || !canEditLoadedDepartment())
    return;
  redirectedFromEdit.value = false;
  await router.replace({ name: DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT, params: route.params, query: route.query });
};

onMounted(async () => {
  initClusterId();
  try {
    await Promise.all([loadDepartment(clusterId.value), loadEditAccess()]);
    await redirectToViewIfNotEditable();
  } catch (err) {
    console.log(err);
    appStore.setFallback(true);
  } finally {
    appStore.setPageLoading(false);
    initialLoading.value = false;
  }
});

onUnmounted(() => {
  disposed = true;
  invalidateQuotaRefresh();
  appStore.setPageTitleOverride(null);
});

const clearFormState = async (): Promise<void> => {
  invalidateQuotaRefresh();
  quotaRefreshStep.value = undefined;
  initialLoading.value = true;
  department.value = null;
  nodePoolTotals.value = {};
  await nextTick(); // Ensure form unmounts before reloading
  initClusterId();
  try {
    await loadDepartment(clusterId.value);
  } catch (err) {
    console.error(err);
    appStore.setFallback(true);
  } finally {
    initialLoading.value = false;
  }
};

// The router reuses this view across departments and between edit and view, so onMounted runs only once.
watch(
  () => route.params.id,
  async (newId) => {
    // Create-and-continue lands here with the saved record already loaded; arriving from New otherwise needs a load.
    if (!newId || newId === (department.value as Department | null)?.id) return;
    redirectedFromEdit.value = false;
    initialLoading.value = true;
    department.value = null;
    nodePoolTotals.value = {};
    await nextTick();
    initClusterId();
    try {
      await loadDepartment(clusterId.value);
      await redirectToViewIfNotEditable();
    } catch (err) {
      console.error(err);
      appStore.setFallback(true);
    } finally {
      initialLoading.value = false;
    }
  },
);

watch([isReadOnly, loadedDepartmentName], ([readOnly, name]) => {
  if (name) appStore.setPageTitleOverride(`${readOnly ? "Review" : "Edit"} department: ${name}`);
});

// The router turns page loading on for every route name change, and only onMounted turns it off.
watch(
  () => route.name,
  async (name) => {
    if (name === DEPARTMENT_ROUTE_NAMES.DEPARTMENT_EDIT) await redirectToViewIfNotEditable();
    appStore.setPageLoading(false);
  },
);

// Reset form when tour timestamp changes (for Help menu tour start)
watch(
  () => route.query.t,
  async (newVal, oldVal) => {
    if (newVal && newVal !== oldVal) {
      await clearFormState();
    }
  },
);
</script>
