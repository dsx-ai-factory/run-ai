# Deprecation Notifications

This page lists features, APIs, and capabilities that are deprecated as of this release. Deprecated items remain available for a limited time before they are removed; see each entry for details on timing and recommended alternatives.

<Note>

**Note**

For details on how long deprecated features remain supported, see [Support, Lifecycle, and Deprecation Policy](../product-support-policy.md).

</Note>

## Deprecated in Version 3.1

* **GPU portion flags and API fields** - The `--gpu-portion-request` and `--gpu-portion-limit` CLI flags, and the `gpuPortionRequest` and `gpuPortionLimit` API fields, are deprecated. Use `--gpu-memory-portion-request` and `--gpu-memory-portion-limit` (`gpuMemoryPortionRequest` and `gpuMemoryPortionLimit` in the API) to request a fraction of GPU memory, or `--gpu-devices-request` to request whole GPUs.
* **`--worker-environment` flag** - The `--worker-environment` flag in the distributed inference submit commands is deprecated. Use `--worker-environment-variable` instead.
* **Tenant-wide CPU quota and Over quota weight settings** - The **CPU quota** and **Over quota weight** toggles in General Settings, and their API keys `cpuResourcesQuota` and `projectManualOverQuota`, are deprecated. Configure CPU quota and weights on each node pool instead, using `schedulingCapabilities.cpuQuota` and `schedulingCapabilities.adjustableWeights` in the API. Existing scripts can still read and update the deprecated keys, and runtime behavior, defaults, and permissions are unchanged. A tenant-wide update can overwrite the settings of individual node pools, and weight updates apply only to node pools that have quota enabled. [TBC #5761. The API change is in PR #8998, which is still open. Verify against the merged PR.]

## Removed in Version 3.1

The following features and APIs are removed in version 3.1.

* **Legacy Templates** - The legacy Templates feature is removed, including the Templates UI, the `GET` and `POST /api/v1/asset/workload-template` and `GET /api/v1/asset/workload-template/{AssetId}` endpoints, and the related CLI commands. Use workload templates for flexible workload submission instead.
* **Asset-based workload submission** - The legacy asset-based workload submission flow is removed from the UI. Use flexible workload submission instead.
* **`--environment` variable assignments in the CLI** - The `--environment KEY=VALUE` form is no longer accepted in the submit and update commands and returns an error. Use `--environment-variable KEY=VALUE` or `-e` instead. The `--environment <asset-name>` form, which selects an environment asset, is unchanged.
* **TGI inference server** - Text Generation Inference (TGI) is removed as an inference server option for Hugging Face inference workloads. Use vLLM instead.
* **`runai login app` command** - The `runai login app` command, deprecated and hidden since an earlier release, is removed. Use `runai login access-key` instead.
* **`externalConnections` and `urls` fields in the workloads API** - [TBD #3489. Development has not started, so this may not make 3.1. Do not write until engineering confirms.]
* **Node types** - [TBD #2948. Development has not started, so this may not make 3.1. Do not write until engineering confirms.]

## Deprecated in Version 3.0

No features, APIs, or capabilities are newly deprecated in version 3.0.

## Removed in Version 3.0

The following features and APIs are removed in version 3.0.

* **Applications and user applications APIs** - The `/api/v1/apps` and `/api/v1/user-applications` endpoints, and the `/api/v1/administration/user-applications` endpoints, are removed. Use service accounts (`/api/v1/service-accounts`) and user access keys (`/api/v1/administration/access-keys`) instead.
* **Cluster nodes endpoint** - The `/api/v1/clusters/{clusterUuid}/nodes` endpoint is removed. Use `/api/v1/nodes` instead.
* **Org unit priorities endpoint** - The `/api/v1/org-unit/priorities` endpoint is removed. Use `/api/v1/org-unit/ranks` instead.
* **`tenantIsCspManaged` field removed** - The `tenantIsCspManaged` field has been removed from the `/api/v1/authorization/settings` endpoints.
* **Roles v1 endpoints** - The `GET /api/v1/authorization/roles` and `GET /api/v1/authorization/roles/{roleIdPath}` endpoints, deprecated since v2.24, are removed. Use `/api/v2/authorization/roles` and `/api/v2/authorization/roles/{roleIdPath}` instead.
* **`priority` field in project and department resources** - The `resources[].priority` field is removed from the projects and departments APIs. Responses no longer return it, and requests that still send it are rejected. Use `rank` instead.
* **JFrog as a software artifact source** - JFrog is no longer supported as a source for NVIDIA Run:ai software artifacts, following a deprecation that started in v2.25. NGC is the only supported path for installing and upgrading NVIDIA Run:ai. See [Upgrade NVIDIA Run:ai](../../installation-and-configuration/upgrade/upgrade.md) for the upgrade procedure.
* **Node-level scheduler and GPU memory swap** - The node-level scheduler (deprecated in v2.25) and GPU memory swap (deprecated in v2.26) are turned off when upgrading to v3.0 and cannot be re-enabled. See [Plan the Upgrade](../../installation-and-configuration/upgrade/plan-the-upgrade.md) for what to check before upgrading.
