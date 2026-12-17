<!--
  SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
  SPDX-License-Identifier: Apache-2.0
-->

<template>
  <template v-if="!initialLoading && project">
    <project-edit-form-v3
      v-if="ENABLE_ORG_UNIT_FORMS_V3"
      :key="formKey"
      :project="project"
      :department="department"
      :is-new-project="isNewProject"
      :is-project-submitting="isProjectSubmitting"
      :is-scope-loading="isScopeLoading"
      :read-only="isReadOnly"
      :node-pools-minimal="nodePoolsMinimal"
      @update-scope="updateScope"
      @on-cancel="onCancel"
      @on-save="onSave"
    />
    <project-edit-form-v2
      v-else
      :key="formKey"
      :project="project"
      :department="department"
      :is-new-project="isNewProject"
      :is-project-submitting="isProjectSubmitting"
      :node-pools-minimal="nodePoolsMinimal"
      @update-scope="updateScope"
      @on-cancel="onCancel"
      @on-save="onSave"
    />
  </template>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch, nextTick } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useQuasar } from "quasar";
import { PROJECT_ROUTE_NAMES } from "@/router/project.routes/project.routes.names";

// cmps
import { ProjectEditFormV2 } from "@/components/org-unit/v2/project/project-edit-form-v2";
import { ProjectEditFormV3 } from "@/components/org-unit/v2/project/project-edit-form-v3";

// services
import { requestToLeave } from "@/services/infra/router.service/router.service";
import { orgUnitService } from "@/services/control-plane/org-unit.service/org-unit.service";
import { clusterService } from "@/services/control-plane/cluster.service/cluster.service";
import { permissionService } from "@/services/authorization/permission.service/permission.service";

// stores
import { useAppStore } from "@/stores/app.store";
import { useAuthStore } from "@/stores/auth.store";
import { useSettingStore } from "@/stores/setting.store";
import { useClusterStore } from "@/stores/cluster.store";
import { usePermissionStore } from "@/stores/permissions.store";

// utils
import { alertUtil } from "@/utils/alert.util";
import { orgUnitUtil } from "@/utils/org-unit.util";
import { deepCopy } from "@/utils/common.util";

// models
import type { INodePoolsNameAndId } from "@/models/node-pool.model";
import type { IEmptyProjectModelConfig } from "@/models/org-unit.model";
import type { Department, Project, ProjectCreationRequest, Resources } from "@/swagger-models/org-unit-service-client";
import { Units } from "@/swagger-models/org-unit-service-client";
import { type NodepoolMinimal, NodepoolSortFilterFields } from "@/swagger-models/cluster-service-client";
import { ErrorAlert } from "@/utils/error-alert.util";
import { DEFAULT_NODE_POOL_NAME } from "@/models/resource.model";
import { ESaveOrgUnitAction, type ISaveOrgUnitPayload } from "@/models/org-unit-forms.model";
import { filterUtil } from "@/utils/filter.util/filter.util";
import { ENABLE_ORG_UNIT_FORMS_V3 } from "@/constants/org-unit.constants";
import { Action, ResourceType } from "@/swagger-models/authorization-client";
import { isProjectInScopes } from "@/composables/org-unit/use-department-edit-access.composable";

const route = useRoute();
const router = useRouter();
const $q = useQuasar();
const appStore = useAppStore();
const authStore = useAuthStore();
const settingStore = useSettingStore();
const clusterStore = useClusterStore();
const permissionStore = usePermissionStore();

// null means "inherit from department"; the form always pre-fills a display value, so we
// track both the raw API value and what was displayed to detect whether the user changed it.
let rawProjectDefaultNodePools: string[] | null = null;
let displayedDefaultNodePools: string[] | null = null;

// State
const initialLoading = ref(true);
const loading = ref(false);
const isProjectSubmitting = ref(false);
const isScopeLoading = ref(false);
const department = ref<Department | null>(null);
const project = ref<Project | ProjectCreationRequest | null>(null);
const clusterId = ref("");
const nodePoolsMinimal = ref<NodepoolMinimal[]>([]);
const canUpdateProject = ref(true);

// Computed
const formKey = computed(() => route.query.t?.toString() || "default");
const isNewProject = computed(() => {
  if (project.value && (project.value as Project)?.id) {
    return false;
  }

  return route.name === PROJECT_ROUTE_NAMES.PROJECT_NEW;
});

const projectId = computed(() => route.params.id as string);
const isReadOnly = computed(() => ENABLE_ORG_UNIT_FORMS_V3 && !isNewProject.value && !canUpdateProject.value);
const editTitle = (name: string): string => `${isReadOnly.value ? "Review" : "Edit"} project: ${name}`;
const isCpuEnabled = computed(() => settingStore.isCPUResourcesQuotaEnabled);

// Methods
const initClusterId = (): void => {
  if (route.query.clusterId) {
    clusterId.value = route.query.clusterId.toString();
  }
};

const getNodePoolsNamesAndIds = (): INodePoolsNameAndId[] => {
  return (
    department.value?.resources.map((resources) => {
      return {
        id: orgUnitUtil.getNodePoolIdByResource(resources),
        name: orgUnitUtil.getNodePoolNameByResource(resources),
      };
    }) || []
  );
};

const getEmptyProjectModelConfig = (clusterId: string): IEmptyProjectModelConfig => {
  const nodePoolsNamesAndIds = getNodePoolsNamesAndIds();

  // Inherit defaultNodePools from department, falling back to all available node pools
  // (when department.defaultNodePools is null, it means "use all available pools")
  const defaultNodePools = department.value?.defaultNodePools?.length
    ? [...department.value.defaultNodePools]
    : nodePoolsNamesAndIds.map((np) => np.name);

  return {
    nodePoolsNamesAndIds,
    clusterId: clusterId,
    isCpuEnabled: ENABLE_ORG_UNIT_FORMS_V3 || isCpuEnabled.value,
    parentId: department.value?.id || "",
    defaultNodePools: defaultNodePools.length ? defaultNodePools : [DEFAULT_NODE_POOL_NAME],
    memoryUnits: Units.Mb,
  };
};

const handleUpdateScopeError = (error: unknown): void => {
  const errorAlert = new ErrorAlert({
    generalMessage: `Failed to update project scope`,
  });
  $q.notify(errorAlert.getNotification(error));
};

/**
 * Initialize project with default values for UI display.
 * When defaultNodePools is null/empty (meaning "inherit"), we resolve it using priority:
 * 1. project.effective?.defaultNodePools (resolved inherited value from backend for existing projects)
 * 2. department.defaultNodePools (for new projects or fallback)
 * 3. [DEFAULT_NODE_POOL_NAME] (ultimate fallback)
 */
const initializeProjectNodePools = (projectData: Project | ProjectCreationRequest): Project | ProjectCreationRequest => {
  const initialized = deepCopy(projectData);
  if (!initialized.defaultNodePools?.length) {
    // For existing projects, use the backend's resolved effective value
    const effectiveNodePools = (projectData as Project).effective?.defaultNodePools;
    if (effectiveNodePools?.length) {
      initialized.defaultNodePools = [...effectiveNodePools];
    } else if (department.value?.defaultNodePools?.length) {
      // For new projects or when effective is not available, use department's setting
      initialized.defaultNodePools = [...department.value.defaultNodePools];
    } else {
      // Ultimate fallback
      initialized.defaultNodePools = [DEFAULT_NODE_POOL_NAME];
    }
  }
  displayedDefaultNodePools = initialized.defaultNodePools?.length ? [...initialized.defaultNodePools] : null;
  return initialized;
};

const cpuQuotaNodePoolIds = (): Set<string> =>
  new Set(nodePoolsMinimal.value.filter((np) => np.schedulingCapabilities?.cpuQuota).map((np) => np.id));

// A department switch can start before the previous one ends; only the latest one applies, and none of them
// once the project is created, since the form shows the new department before its empty project is ready.
let scopeRequest = 0;
const updateScope = async (scope: { clusterId: string; departmentId?: string }): Promise<void> => {
  const request = ++scopeRequest;
  const isCurrent = () => request === scopeRequest && !(project.value as Project | null)?.id;
  isScopeLoading.value = true;
  try {
    // The V3 form builds the new project's resources from the node pools' capabilities, so they load first. They
    // apply only with the department: if it fails, the project stays under the earlier one, with its pools.
    let nodePools: NodepoolMinimal[] | undefined;
    if (ENABLE_ORG_UNIT_FORMS_V3 && scope.clusterId) {
      try {
        nodePools = await fetchNodepoolsMinimal(scope.clusterId);
      } catch (err) {
        if (!isCurrent()) return;
        console.error(err);
        $q.notify(alertUtil.getError(ErrorAlert.failedLoadingMessage("node pools")));
        appStore.setFallback(true);
        return;
      }
    }
    await loadNewProject(scope.clusterId, scope.departmentId, isCurrent, nodePools);
    if (!ENABLE_ORG_UNIT_FORMS_V3 && scope.clusterId) {
      await loadNodepoolsSchedulingCapabilities(scope.clusterId, isCurrent);
    }
  } finally {
    if (request === scopeRequest) isScopeLoading.value = false;
  }
};

const isAlwaysCurrent = (): boolean => true;

const loadDefaultDepartment = async (clusterId: string, isCurrent = isAlwaysCurrent): Promise<boolean> => {
  try {
    loading.value = true;
    const loaded = await orgUnitService.getDefaultDepartment(clusterId);
    if (isCurrent()) department.value = loaded;
    return true;
  } catch (err) {
    if (isCurrent()) handleUpdateScopeError(err);
    return false;
  } finally {
    loading.value = false;
  }
};

const loadDepartment = async (departmentId: string, isCurrent = isAlwaysCurrent): Promise<boolean> => {
  try {
    loading.value = true;
    const loaded = await orgUnitService.getDepartment(departmentId);
    if (isCurrent()) department.value = loaded;
    return true;
  } catch (err) {
    if (isCurrent()) handleUpdateScopeError(err);
    return false;
  } finally {
    loading.value = false;
  }
};

const loadNewProject = async (
  clusterId: string,
  parentId?: string,
  isCurrent = isAlwaysCurrent,
  nodePools?: NodepoolMinimal[],
): Promise<void> => {
  let isDepartmentLoaded = true;
  if (parentId) {
    isDepartmentLoaded = await loadDepartment(parentId, isCurrent);
  } else if (clusterId) {
    isDepartmentLoaded = await loadDefaultDepartment(clusterId, isCurrent);
  }
  if (!isCurrent()) return;
  // A department that failed to load must not rebuild the project from the one loaded before it: the project
  // stays as it was, under that earlier department.
  if (!isDepartmentLoaded && project.value) return;
  if (nodePools) nodePoolsMinimal.value = nodePools;
  rawProjectDefaultNodePools = null;
  const emptyModelConfig = getEmptyProjectModelConfig(clusterId);
  const emptyProject = orgUnitUtil.getEmptyProjectModel(emptyModelConfig);
  if (ENABLE_ORG_UNIT_FORMS_V3) {
    // In V3 CPU quota is enabled per node pool, not by the tenant setting.
    const cpuQuotaPoolIds = cpuQuotaNodePoolIds();
    emptyProject.resources = emptyProject.resources?.map((resource) =>
      cpuQuotaPoolIds.has(resource.nodePool?.id ?? "") ? resource : { ...resource, cpu: null, memory: null },
    );
  }
  project.value = initializeProjectNodePools(emptyProject);
};

// The update permission alone doesn't say which projects it covers; the permitted scopes do.
const loadEditAccess = async (loadedProject: Project): Promise<void> => {
  if (!ENABLE_ORG_UNIT_FORMS_V3) return;
  if (!permissionStore.hasPermission(ResourceType.Project, Action.Update)) {
    canUpdateProject.value = false;
    return;
  }
  try {
    const scopes = await permissionService.getPermittedScopesForAction(ResourceType.Project, Action.Update);
    canUpdateProject.value = isProjectInScopes(
      scopes[Action.Update],
      { id: loadedProject.id, parentId: loadedProject.parentId, clusterId: loadedProject.clusterId },
      authStore.currentUser.tenantId,
    );
  } catch {
    canUpdateProject.value = false;
  }
};

const loadExistingProject = async (): Promise<void> => {
  const loadedProject: Project = await orgUnitService.getProject(projectId.value);
  rawProjectDefaultNodePools = loadedProject.defaultNodePools?.length ? [...loadedProject.defaultNodePools] : null;
  await loadEditAccess(loadedProject);
  project.value = initializeProjectNodePools(loadedProject);
  appStore.setPageTitleOverride(editTitle(loadedProject.name));
  if (loadedProject.parentId) {
    await loadDepartment(loadedProject.parentId);
  }
};

const fetchNodepoolsMinimal = (clusterIdToFilter: string): Promise<NodepoolMinimal[]> =>
  clusterService.getAllNodepoolsMinimal([
    filterUtil.getEqualsFilterString(NodepoolSortFilterFields.ClusterId, clusterIdToFilter),
  ]);

// V3 builds the CPU quota and the allocation steps from the node pools, so a failed load must not read as
// "no pools" or "CPU quota off"; it fails the page, which offers a refresh.
const loadNodepoolsSchedulingCapabilities = async (
  clusterIdToFilter: string,
  isCurrent = isAlwaysCurrent,
): Promise<void> => {
  try {
    const loaded = await fetchNodepoolsMinimal(clusterIdToFilter);
    if (isCurrent()) nodePoolsMinimal.value = loaded;
  } catch (err) {
    if (!isCurrent()) throw err;
    nodePoolsMinimal.value = [];
    if (ENABLE_ORG_UNIT_FORMS_V3) {
      $q.notify(alertUtil.getError(ErrorAlert.failedLoadingMessage("node pools")));
      throw err;
    }
    console.error("Failed to load node pools minimal:", err);
  }
};

const loadProject = async (clusterIdParam: string, parentId?: string): Promise<void> => {
  if (isNewProject.value) {
    if (ENABLE_ORG_UNIT_FORMS_V3 && clusterIdParam) {
      await loadNodepoolsSchedulingCapabilities(clusterIdParam);
    }
    await loadNewProject(clusterIdParam, parentId);
    if (!ENABLE_ORG_UNIT_FORMS_V3 && clusterIdParam) {
      await loadNodepoolsSchedulingCapabilities(clusterIdParam);
    }
  } else if (projectId.value) {
    await loadExistingProject();
    // For existing projects, use the project's clusterId
    if (project.value?.clusterId) {
      await loadNodepoolsSchedulingCapabilities(project.value.clusterId);
    }
  }
};

const onCancel = async (): Promise<void> => {
  const allowToLeave: boolean = await requestToLeave();
  if (allowToLeave) {
    router.back();
  }
};

// ==================== Save Logic Helpers ====================

/**
 * When a department has a limited CPU/memory quota, null (unlimited) deserved must become 0.
 * The backend interprets null as unlimited (-1), which exceeds any finite department quota.
 */
const adjustUnlimitedCpuByDepartment = (resources: Resources[]): Resources[] => {
  if (!department.value || !(ENABLE_ORG_UNIT_FORMS_V3 || isCpuEnabled.value)) return resources;

  return resources.map((resource) => {
    const deptResource = department.value?.resources.find((r) => r.nodePool?.name === resource.nodePool?.name);
    if (!deptResource) return resource;

    const isDeptQuotaLimited = (deserved: number | null | undefined) => deserved != null;

    return {
      ...resource,
      cpu:
        resource.cpu && resource.cpu.deserved === null && isDeptQuotaLimited(deptResource.cpu?.deserved)
          ? { ...resource.cpu, deserved: 0 }
          : resource.cpu,
      memory:
        resource.memory && resource.memory.deserved === null && isDeptQuotaLimited(deptResource.memory?.deserved)
          ? { ...resource.memory, deserved: 0 }
          : resource.memory,
    };
  });
};

/**
 * Prepares project data for API submission by applying transformations
 */
const prepareProjectForSave = (projectData: Project | ProjectCreationRequest): Project | ProjectCreationRequest => {
  const prepared = deepCopy(projectData) as Project | ProjectCreationRequest;

  // Transform resources
  if (prepared.resources?.length) {
    // Default null (unlimited) CPU/memory to 0 when department has a finite quota
    prepared.resources = adjustUnlimitedCpuByDepartment(prepared.resources as Resources[]);
    // Align CPU/Memory limits with GPU over-quota state and reset over-quota weights to deserved
    prepared.resources = orgUnitUtil.alignCpuAndMemoryLimitsByGpu(prepared.resources as Resources[]);
    // Ensure limits are not less than deserved to prevent API validation errors
    prepared.resources = orgUnitUtil.ensureLimitsNotBelowDeserved(prepared.resources as Resources[]);
    if (ENABLE_ORG_UNIT_FORMS_V3) {
      // A new project starts every pool with the default weight, which fixed-weight pools reject.
      prepared.resources = orgUnitUtil.resetWeightsWhereNotAdjustable(
        prepared.resources as Resources[],
        nodePoolsMinimal.value,
      );
    } else if (!settingStore.isOverQuotaPriorityEnabled) {
      // Reset over-quota weights to deserved if priority feature is disabled
      prepared.resources = orgUnitUtil.updateOverQuotaWeightToDeserved(prepared.resources as Resources[]);
    }
  }

  // Update scheduling rules
  if (department.value?.schedulingRules && prepared.schedulingRules) {
    prepared.schedulingRules = orgUnitUtil.updateSchedulingRules(
      prepared.schedulingRules,
      department.value.schedulingRules,
    );
  }

  // Inherit parent department's node types for new projects
  if (isNewProject.value && department.value?.nodeTypes) {
    const parentNT = department.value.nodeTypes;
    if (parentNT.training?.length || parentNT.workspace?.length) {
      prepared.nodeTypes = deepCopy(parentNT);
    }
  }

  // Send null (inherit) only when the user hasn't changed the pre-filled display value.
  const poolsUnchanged =
    prepared.defaultNodePools?.length === displayedDefaultNodePools?.length &&
    (prepared.defaultNodePools ?? []).every((v, i) => v === displayedDefaultNodePools?.[i]);
  prepared.defaultNodePools = poolsUnchanged ? rawProjectDefaultNodePools : prepared.defaultNodePools || null;

  return prepared;
};

/**
 * Persists project to API (create or update)
 */
const saveProject = async (projectData: Project | ProjectCreationRequest): Promise<Project> => {
  if (isNewProject.value) {
    const created = await orgUnitService.createProject(projectData as ProjectCreationRequest);
    try {
      await authStore.loadUserOrgUnits();
    } catch (error) {
      // Failing here would lose the new project's id, so a retry would create it again.
      console.error("Project created, but reloading the user's org units failed:", error);
    }
    return created;
  } else {
    const updateRequest = orgUnitUtil.getProjectUpdateRequest(projectData as Project);
    return await orgUnitService.updateProject((projectData as Project).id, updateRequest);
  }
};

/**
 * Handles post-save actions (notification, state update, navigation)
 */
const handleSaveSuccess = (savedProject: Project, action: ESaveOrgUnitAction): void => {
  const wasNew = isNewProject.value;
  const actionVerb = wasNew ? "created" : "saved";
  $q.notify(alertUtil.getSuccess(`Project ${savedProject.name} ${actionVerb}`));

  rawProjectDefaultNodePools = savedProject.defaultNodePools?.length ? [...savedProject.defaultNodePools] : null;
  project.value = initializeProjectNodePools(savedProject);

  if (ENABLE_ORG_UNIT_FORMS_V3 && wasNew && action !== ESaveOrgUnitAction.Close) {
    appStore.setPageTitleOverride(editTitle(savedProject.name));
    // Without this a refresh reopens an empty create form, and creating again makes a duplicate.
    router.replace({ name: PROJECT_ROUTE_NAMES.PROJECT_EDIT, params: { id: savedProject.id }, query: route.query });
    return;
  }

  if (action === ESaveOrgUnitAction.Close || (!ENABLE_ORG_UNIT_FORMS_V3 && isNewProject.value)) {
    const routeQuery = route.meta.backPageName;
    const routeName = routeQuery ? routeQuery.toString() : PROJECT_ROUTE_NAMES.PROJECT_INDEX;
    const shouldApplyClusterFilter = wasNew && routeName === PROJECT_ROUTE_NAMES.PROJECT_INDEX;

    if (shouldApplyClusterFilter) {
      clusterStore.setSelectedClusterById(savedProject.clusterId);
    }

    router.push({
      name: routeName,
      query: { createdEntityId: savedProject.id },
    });
  }
};

/**
 * Handles save errors with appropriate notifications
 */
const handleSaveError = (error: unknown): void => {
  const errorAlert = new ErrorAlert({
    generalMessage: isNewProject.value
      ? ErrorAlert.failedCreateMessage("project")
      : ErrorAlert.failedUpdateMessage("project"),
  });
  $q.notify(errorAlert.getNotification(error));
};

// ==================== Main Save Handler ====================

const onSave = async (payload: ISaveOrgUnitPayload<Project | ProjectCreationRequest>) => {
  const { project: projectData, action, onComplete, onSaved, onError } = payload;

  if (!projectData) return;

  isProjectSubmitting.value = true;

  try {
    const preparedProject = prepareProjectForSave(projectData);
    const savedProject = await saveProject(preparedProject);

    // Refetch department to get updated projectsAggregatedResources (for excess quota banner)
    if (savedProject.parentId) {
      await loadDepartment(savedProject.parentId);
    }

    let isFollowUpFailed = false;
    try {
      await onSaved?.(savedProject);
    } catch (error) {
      // The project is saved by now, so this isn't a failed save, but the form stays open for a retry.
      isFollowUpFailed = true;
      console.error("Project saved, but its follow-up failed:", error);
    }
    handleSaveSuccess(savedProject, isFollowUpFailed ? ESaveOrgUnitAction.Save : action);
    onComplete?.();
  } catch (error: unknown) {
    handleSaveError(error);
    onError?.();
  } finally {
    isProjectSubmitting.value = false;
  }
};

// Lifecycle
onMounted(async () => {
  initClusterId();
  try {
    await loadProject(clusterId.value);
  } catch (err) {
    console.log(err);
    appStore.setFallback(true);
  } finally {
    appStore.setPageLoading(false);
    initialLoading.value = false;
  }
});

onUnmounted(() => {
  appStore.setPageTitleOverride(null);
});

const clearFormState = async (): Promise<void> => {
  initialLoading.value = true;
  project.value = null;
  department.value = null;
  await nextTick(); // Ensure form unmounts before reloading
  initClusterId();
  try {
    await loadProject(clusterId.value);
  } catch (err) {
    console.error(err);
    appStore.setFallback(true);
  } finally {
    initialLoading.value = false;
  }
};

// Reset form when tour timestamp changes (for Help menu tour start)
watch(
  () => route.query.t,
  async (newVal, oldVal) => {
    if (newVal && newVal !== oldVal) {
      await clearFormState();
    }
  },
);

// The router turns page loading on for every route name change, and only onMounted turns it off.
watch(
  () => route.name,
  () => appStore.setPageLoading(false),
);
</script>
