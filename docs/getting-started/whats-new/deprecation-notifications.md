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

| Command | Deprecated Flag | Replacement Flag |
| ------- | --------------- | ---------------- |
| <ul><li><code>runai workspace submit</code></li><li><code>runai training standard submit</code></li><li><code>runai training jax submit</code></li><li><code>runai inference standard submit</code></li><li><code>runai inference nim submit</code></li><li><code>runai inference standard update</code></li><li><code>runai inference nim update</code></li></ul> | <ul><li><code>--gpu-portion-request</code></li><li><code>--gpu-portion-limit</code></li></ul> | <ul><li><code>--gpu-memory-portion-request</code> to request a fraction of GPU memory, or <code>--gpu-devices-request</code> to request whole GPUs</li><li><code>--gpu-memory-portion-limit</code></li></ul> |
| <ul><li><code>runai training pytorch submit</code></li><li><code>runai training tensorflow submit</code></li><li><code>runai training xgboost submit</code></li></ul> | <ul><li><code>--gpu-portion-request</code></li><li><code>--gpu-portion-limit</code></li><li><code>--master-gpu-portion-request</code></li><li><code>--master-gpu-portion-limit</code></li><li><code>--master-environment</code></li></ul> | <ul><li><code>--gpu-memory-portion-request</code> to request a fraction of GPU memory, or <code>--gpu-devices-request</code> to request whole GPUs</li><li><code>--gpu-memory-portion-limit</code></li><li><code>--master-gpu-memory-portion-request</code> to request a fraction of GPU memory, or <code>--master-gpu-devices-request</code> to request whole GPUs</li><li><code>--master-gpu-memory-portion-limit</code></li><li><code>--master-environment-variable</code></li></ul> |
| <ul><li><code>runai training mpi submit</code></li></ul> | <ul><li><code>--gpu-portion-request</code></li><li><code>--gpu-portion-limit</code></li><li><code>--master-gpu-portion-request</code></li><li><code>--master-gpu-portion-limit</code></li><li><code>--master-environment</code></li></ul> | <ul><li><code>--gpu-memory-portion-request</code> to request a fraction of GPU memory, or <code>--gpu-devices-request</code> to request whole GPUs</li><li><code>--gpu-memory-portion-limit</code></li><li>N/A. GPU resources are not supported on the MPI master pod.</li><li>N/A. GPU resources are not supported on the MPI master pod.</li><li><code>--master-environment-variable</code></li></ul> |
| <ul><li><code>runai inference distributed submit</code></li></ul> | <ul><li><code>--gpu-portion-request</code></li><li><code>--gpu-portion-limit</code></li><li><code>--worker-gpu-portion-request</code></li><li><code>--worker-gpu-portion-limit</code></li><li><code>--worker-environment</code></li></ul> | <ul><li><code>--gpu-memory-portion-request</code> to request a fraction of GPU memory, or <code>--gpu-devices-request</code> to request whole GPUs</li><li><code>--gpu-memory-portion-limit</code></li><li><code>--worker-gpu-memory-portion-request</code> to request a fraction of GPU memory, or <code>--worker-gpu-devices-request</code> to request whole GPUs</li><li><code>--worker-gpu-memory-portion-limit</code></li><li><code>--worker-environment-variable</code></li></ul> |

### API Deprecation Notifications <a href="#api-deprecation-notifications" id="api-deprecation-notifications"></a>

**Deprecated Parameters**

| Endpoint | Deprecated Parameter | Replacement Parameter |
| -------- | -------------------- | --------------------- |
| <ul><li><code>/api/v1/node-pools/settings</code></li><li><code>/api/v1/node-pools/settings/{key}</code></li></ul> | `cpuResourcesQuota` | `schedulingCapabilities.cpuQuota` on each node pool |
| <ul><li><code>/api/v1/node-pools/settings</code></li><li><code>/api/v1/node-pools/settings/{key}</code></li></ul> | `projectManualOverQuota` | `schedulingCapabilities.adjustableWeights` on each node pool |
| <ul><li><code>/api/v1/asset/compute</code></li><li><code>/api/v1/asset/compute/{AssetId}</code></li><li><code>/api/v1/workload-templates</code></li><li><code>/api/v1/workload-templates/distributed</code></li><li><code>/api/v1/workload-templates/distributed/{templateId}</code></li><li><code>/api/v1/workload-templates/inferences</code></li><li><code>/api/v1/workload-templates/inferences/{templateId}</code></li><li><code>/api/v1/workload-templates/trainings</code></li><li><code>/api/v1/workload-templates/trainings/{templateId}</code></li><li><code>/api/v1/workload-templates/workspaces</code></li><li><code>/api/v1/workload-templates/workspaces/{templateId}</code></li><li><code>/api/v1/workload-templates/{templateId}</code></li><li><code>/api/v1/workloads/distributed</code></li><li><code>/api/v1/workloads/distributed/{workloadId}</code></li><li><code>/api/v1/workloads/distributed-inferences</code></li><li><code>/api/v1/workloads/distributed-inferences/{workloadId}</code></li><li><code>/api/v1/workloads/inferences</code></li><li><code>/api/v1/workloads/inferences/{workloadId}</code></li><li><code>/api/v1/workloads/trainings</code></li><li><code>/api/v1/workloads/trainings/{workloadId}</code></li><li><code>/api/v1/workloads/workspaces</code></li><li><code>/api/v1/workloads/workspaces/{workloadId}</code></li><li><code>/api/v2/policy/distributed</code></li><li><code>/api/v2/policy/distributed-inferences</code></li><li><code>/api/v2/policy/inferences</code></li><li><code>/api/v2/policy/nim-services</code></li><li><code>/api/v2/policy/trainings</code></li><li><code>/api/v2/policy/workspaces</code></li><li><code>/api/v2/workloads/nim-services</code></li><li><code>/api/v2/workloads/nim-services/{WorkloadV2Id}</code></li></ul> | <ul><li><code>gpuPortionRequest</code></li><li><code>gpuPortionLimit</code></li></ul> | <ul><li><code>gpuMemoryPortionRequest</code></li><li><code>gpuMemoryPortionLimit</code></li></ul> |

## Removed in Version 3.1

The following features, CLI flags and commands, and APIs are removed in version 3.1 and are no longer available.

### Legacy Templates

The legacy Templates feature is removed, including the Templates UI and the related CLI commands. Use workload templates for flexible workload submission instead.

### Asset-Based Workload Submission

The legacy asset-based workload submission flow is removed from the UI. Use flexible workload submission instead.

### TGI Inference Server

Text Generation Inference (TGI) is removed as an inference server option for Hugging Face inference workloads. Use vLLM instead.

### CLI Removals

**Removed Flags and Commands**

| Command | Removed Flag or Command | Replacement |
| ------- | ----------------------- | ----------- |
| <ul><li><code>runai workspace submit</code></li><li><code>runai training standard submit</code></li><li><code>runai training pytorch submit</code></li><li><code>runai training tensorflow submit</code></li><li><code>runai training xgboost submit</code></li><li><code>runai training jax submit</code></li><li><code>runai training mpi submit</code></li><li><code>runai inference standard submit</code></li><li><code>runai inference standard update</code></li><li><code>runai inference distributed submit</code></li></ul> | `--environment KEY=VALUE`. The form is no longer accepted and returns an error. The `--environment <asset-name>` form, which selects an environment asset, is unchanged. | `--environment-variable KEY=VALUE` or `-e` |
| `runai login` | `runai login app` | `runai login access-key` |

### API Removals

**Removed Endpoints**

| Removed Endpoint | Replacement Endpoint |
| ---------------- | -------------------- |
| <ul><li><code>GET /api/v1/asset/workload-template</code></li><li><code>POST /api/v1/asset/workload-template</code></li><li><code>GET /api/v1/asset/workload-template/{AssetId}</code></li></ul> | `/api/v1/workload-templates` |
