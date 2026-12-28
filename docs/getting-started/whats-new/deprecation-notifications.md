# Deprecation Notifications

This page lists features, APIs, and capabilities that are deprecated as of this release. Deprecated items remain available for a limited time before they are removed; see each entry for details on timing and recommended alternatives.

<Note>

**Note**

Deprecated features, APIs, and capabilities remain available for **two versions** from the time of the deprecation notice, after which they may be removed. For details on how long deprecated features remain supported, see [Support, Lifecycle, and Deprecation Policy](../product-support-policy.md).

</Note>

## Deprecated in Version 3.1

### Tenant-Wide CPU Quota and Over Quota Weight Settings

The **CPU quota** and **Over quota weight** settings in General Settings are deprecated and will be removed in a future release. Configure CPU quota and weights on each node pool instead. Existing scripts can still read and update the deprecated API keys, and runtime behavior, defaults, and permissions are unchanged. A tenant-wide update can overwrite the settings of individual node pools, and weight updates apply only to node pools that have quota enabled.

### CLI Deprecation Notifications

**Deprecated Flags**

| Deprecated Flag | Replacement Flag |
| --------------- | ---------------- |
| `--gpu-portion-request` | `--gpu-memory-portion-request` to request a fraction of GPU memory, or `--gpu-devices-request` to request whole GPUs |
| `--gpu-portion-limit` | `--gpu-memory-portion-limit` |
| `--master-gpu-portion-request` | `--master-gpu-memory-portion-request` to request a fraction of GPU memory, or `--master-gpu-devices-request` to request whole GPUs |
| `--master-gpu-portion-limit` | `--master-gpu-memory-portion-limit` |
| `--worker-gpu-portion-request` | `--worker-gpu-memory-portion-request` to request a fraction of GPU memory, or `--worker-gpu-devices-request` to request whole GPUs |
| `--worker-gpu-portion-limit` | `--worker-gpu-memory-portion-limit` |
| `--master-environment` | `--master-environment-variable` |
| `--worker-environment` | `--worker-environment-variable` |

### API Deprecation Notifications <a href="#api-deprecation-notifications" id="api-deprecation-notifications"></a>

**Deprecated Parameters**

| Endpoint | Deprecated Parameter | Replacement Parameter |
| -------- | -------------------- | --------------------- |
| <ul><li><code>/api/v1/node-pools/settings</code></li><li><code>/api/v1/node-pools/settings/{key}</code></li></ul> | `cpuResourcesQuota` | `schedulingCapabilities.cpuQuota` on each node pool |
| <ul><li><code>/api/v1/node-pools/settings</code></li><li><code>/api/v1/node-pools/settings/{key}</code></li></ul> | `projectManualOverQuota` | `schedulingCapabilities.adjustableWeights` on each node pool |
| <ul><li><code>/api/v1/asset/compute</code></li><li><code>/api/v1/asset/compute/{AssetId}</code></li><li><code>/api/v1/workload-templates</code></li><li><code>/api/v1/workload-templates/distributed</code></li><li><code>/api/v1/workload-templates/distributed/{templateId}</code></li><li><code>/api/v1/workload-templates/inferences</code></li><li><code>/api/v1/workload-templates/inferences/{templateId}</code></li><li><code>/api/v1/workload-templates/trainings</code></li><li><code>/api/v1/workload-templates/trainings/{templateId}</code></li><li><code>/api/v1/workload-templates/workspaces</code></li><li><code>/api/v1/workload-templates/workspaces/{templateId}</code></li><li><code>/api/v1/workload-templates/{templateId}</code></li><li><code>/api/v1/workloads/distributed</code></li><li><code>/api/v1/workloads/distributed/{workloadId}</code></li><li><code>/api/v1/workloads/distributed-inferences</code></li><li><code>/api/v1/workloads/distributed-inferences/{workloadId}</code></li><li><code>/api/v1/workloads/inferences</code></li><li><code>/api/v1/workloads/inferences/{workloadId}</code></li><li><code>/api/v1/workloads/trainings</code></li><li><code>/api/v1/workloads/trainings/{workloadId}</code></li><li><code>/api/v1/workloads/workspaces</code></li><li><code>/api/v1/workloads/workspaces/{workloadId}</code></li><li><code>/api/v2/policy/distributed</code></li><li><code>/api/v2/policy/distributed-inferences</code></li><li><code>/api/v2/policy/inferences</code></li><li><code>/api/v2/policy/nim-services</code></li><li><code>/api/v2/policy/trainings</code></li><li><code>/api/v2/policy/workspaces</code></li><li><code>/api/v2/workloads/nim-services</code></li><li><code>/api/v2/workloads/nim-services/{WorkloadV2Id}</code></li></ul> | <ul><li><code>gpuPortionRequest</code></li><li><code>gpuPortionLimit</code></li></ul> | <ul><li><code>gpuMemoryPortionRequest</code></li><li><code>gpuMemoryPortionLimit</code></li></ul> |

## Removed in Version 3.1

The following features and APIs are removed in version 3.1.

* **Legacy Templates** - The legacy Templates feature is removed, including the Templates UI, the `GET` and `POST /api/v1/asset/workload-template` and `GET /api/v1/asset/workload-template/{AssetId}` endpoints, and the related CLI commands. Use workload templates for flexible workload submission instead.
* **Asset-based workload submission** - The legacy asset-based workload submission flow is removed from the UI. Use flexible workload submission instead.
* **`--environment` variable assignments in the CLI** - The `--environment KEY=VALUE` form is no longer accepted in the submit and update commands and returns an error. Use `--environment-variable KEY=VALUE` or `-e` instead. The `--environment <asset-name>` form, which selects an environment asset, is unchanged.
* **TGI inference server** - Text Generation Inference (TGI) is removed as an inference server option for Hugging Face inference workloads. Use vLLM instead.
* **`runai login app` command** - The `runai login app` command, deprecated and hidden since an earlier release, is removed. Use `runai login access-key` instead.
* **`externalConnections` and `urls` fields in the workloads API** - [TBD #3489. Development has not started, so this may not make 3.1. Do not write until engineering confirms.]
* **Node types** - [TBD #2948. Development has not started, so this may not make 3.1. Do not write until engineering confirms.]
