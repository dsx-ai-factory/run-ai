# What's New in Version 3.1

The NVIDIA Run:ai v3.1 what's new provides a detailed summary of the latest features, enhancements, and updates introduced in this version. It serves as a guide to help you understand the new capabilities and how to leverage them for improved workload management, resource optimization, and more.

<Note>

**Note**

For a complete list of deprecated features, APIs, and capabilities, see [Deprecation Notifications](deprecation-notifications.md).

</Note>

## Feature Life Cycle

NVIDIA Run:ai uses life cycle labels to indicate the maturity and stability of features across releases:

* <Badge intent="success" minimal outlined>Experimental</Badge> - This feature is in early development. It may not be stable and could be removed or changed significantly in future versions. Use with caution.
* <Badge intent="warning" minimal outlined>Beta</Badge> - This feature is still being developed for official release in a future version and may have some limitations. Use with caution.
* <Badge intent="note" minimal outlined>Legacy</Badge> - This feature is scheduled to be removed in future versions. We recommend using alternatives if available. Use only if necessary.

## AI Workloads and Applications

### Workloads and Scheduling

* **GPU resource configuration in workload submission** - NVIDIA Run:ai now supports selecting the GPU type and compute sharing mode per workload through the UI, CLI, and API. Both settings can also be configured through workload policies. The workload submission form provides visibility into GPU resource requirements and available project quota before submission.
  * **GPU type selection** - Workloads can request a specific GPU type, such as H100, without requiring users to identify which node pools provide it. The default is **Any**, preserving existing scheduling behavior. If no accessible node pool provides the requested GPU type, a warning appears and the workload remains pending after submission.
  * **GPU compute mode selection** - Workloads using GPU fractions support two compute modes for sharing GPU compute between workloads - time-slicing (default) and SM sharing. Refer to [GPU Compute Modes](../../platform-management/runai-scheduler/resource-optimization/compute-modes.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>
  * **Compute summary and quota preview** - The new **Compute Summary** section in the workload submission form displays the total GPUs requested, available project quota, and replica or worker ranges. A warning appears when the requested resources are likely to exceed the available quota or trigger preemption. Warnings are informational and do not prevent workload submission. Resource totals are currently limited to GPUs.
  * **GPU type and node pool selection in YAML submission** - Workload submission via YAML now supports specifying the GPU type and selecting node pools in order of preference across all workload types. Refer to [Submit via YAML](../../workloads-in-nvidia-run-ai/submit-via-yaml.md) for more details.
* **Networking and persistent volume claims in the Workloads v2 API** - The Workloads v2 API now supports configuring networking and creating persistent volume claims (PVCs) as part of a single workload submission request, eliminating the need for separate configuration steps. Refer to the [Workloads v2 API reference](api:main-api:POST/api/v2/workloads) for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>
  * **Networking** - Workloads can be exposed externally through a Service using a Gateway API HTTPRoute, a Kubernetes Ingress, or an OpenShift Route. Access can be granted to all authenticated users or restricted to specific users or groups. Refer to [Exposing a Workload Endpoint with Authorization](../../tutorials/inference-tutorials/workload-endpoint-authorization.md) for more details.
  * **PVCs** - PVCs can be created and managed alongside the workload. Supported configuration options include the PVC name, storage size, access mode, and optional storage class and volume mode. PVCs can also be configured for automatic deletion when the workload finishes.
* **Rolling updates for workloads submitted via YAML** - Workloads submitted via YAML can be updated directly from the UI without deleting and resubmitting them, preserving their identity and history. Supported updates include changes to the container image, command arguments, environment variables, compute resources, replica count, and other editable manifest fields. The underlying framework determines whether the changes are accepted and how they are applied. Refer to [Submit via YAML](../../workloads-in-nvidia-run-ai/submit-via-yaml.md#rolling-updates) for more details.
* **User actions in workload event history** - The Event history tab of a workload now includes a User actions view that shows who created, updated, stopped, resumed, or deleted the workload, and when. This gives administrators and workload owners a record of who changed a workload, which helps when investigating unexpected changes or auditing activity on shared projects. The records can be filtered, searched, and sorted, and remain available for deleted workloads for 14 days. Refer to [Workloads](../../workloads-in-nvidia-run-ai/workloads.md#event-history) for more details.
* **Resource claim templates for Dynamic Resource Allocation (DRA)** - Administrators can define reusable device requests, such as one GPU per pod, and make them available across a cluster, department, or project. Users reference the template by name in their workload manifests, simplifying workload submission and ensuring consistent device requests across workloads. Templates are automatically made available to newly created projects within their scope. Template management is supported through the API only, and templates can only be referenced by workloads submitted via YAML. Refer to [Resource Claim Templates](../../workloads-in-nvidia-run-ai/workload-assets/resource-claim-templates.md) for more details.

### Workflows

**Multi-stage AI pipelines with workflows** - Workflows allow users to define and run multi-stage AI pipelines as a single workload, with dependencies between CPU and GPU tasks. Pipelines can include data preparation, simulation, synthetic data generation, distributed training, evaluation, and post-processing. Workflows are subject to the same project quotas and scheduling priorities as other workloads. Workflows are supported through the API only and require Argo Workflows to be installed in the cluster. Refer to TBD for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>

* **Workflow configuration** - Users define task groups, individual tasks, and their dependencies in a workflow specification. NVIDIA Run:ai automatically generates the corresponding Argo Workflow and supporting resources.
* **Task scheduling and execution** - Tasks within a group are scheduled together on the same node pool, with the option to synchronize their start times. Independent groups run in parallel, while dependent groups start only after their dependencies complete successfully. Each task has its own compute profile, allowing CPU-only and GPU tasks to run within the same workflow.
* **Data sharing and retries** - Tasks can share files through storage and pass outputs to subsequent tasks. Configurable retries per task allow workflows to recover from transient failures.
* **Workflow monitoring and management** - Each workflow and its individual tasks are represented as separate workload types, allowing users to track the status and logs of each step. Running workflows can be canceled but cannot be resumed.

### Inference

* **Dynamo on the v1beta1 API** - NVIDIA Run:ai supports running NVIDIA Dynamo workloads using the Dynamo `nvidia.com/v1beta1` API, which keeps Dynamo inference workloads aligned with the current Dynamo operator API. The `nvidia.com/v1alpha1` API remains supported for as long as the installed Dynamo operator serves it. Refer to [Supported Workload Types](../../workloads-in-nvidia-run-ai/workload-types/supported-workload-types.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.0 onward</Badge>
* **Faster inference replica startup with NVIDIA Snapshot** - NVIDIA Snapshot reduces inference replica startup time when scaling up from zero, responding to traffic spikes, or recovering from a restart or rescheduling. Snapshot captures the process state and CPU and GPU memory of a fully initialized replica. Subsequent replicas are restored from the snapshot on compatible nodes, eliminating the need to reload the model and repeat warm-up. This allows inference deployments to respond to changes in demand without keeping idle replicas running. Snapshot requires separate installation by an administrator and is enabled per workload. Refer to [Start Inference Replicas Faster with Snapshot](../../workloads-in-nvidia-run-ai/using-inference/snapshot-fast-startup.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>
* **GPU sizing recommendations for NVIDIA NIM** - GPU sizing recommendations help users determine the minimum GPU resources required to start an NVIDIA NIM model, avoiding unnecessary allocation of entire GPUs when a fraction is sufficient. Based on the GPU memory requirements published in the model’s NGC profiles, recommendations specify either a GPU count or a GPU memory request for each GPU type in the cluster. Recommendations are available through the UI, CLI, and API for NVIDIA NIM models with published profiles in the NGC catalog. They provide a starting point for resource allocation and do not account for production workload requirements. Refer to [GPU Sizing Recommendations for NVIDIA NIM](../../workloads-in-nvidia-run-ai/using-inference/nim-gpu-sizing.md) for more details.
* **Token usage metrics for vLLM inference workloads** - The Workloads API provides per-workload token usage metrics to help track inference costs and plan capacity. Metrics include input and output token counts, cached input tokens, completed requests, and average and percentile token counts per request over a specified period. Refer to [vLLM Token Usage Metrics via API](../../rest-api/api-guides/vllm-token-usage-metrics-via-api.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>
* **Load-aware routing for inference workloads** - Load-aware routing distributes inference requests across replicas based on their current load and KV cache availability. Routing decisions take into account each replica’s queue length, available KV cache capacity, and cached prompt prefixes. This reduces request queuing and improves cache reuse, particularly for conversational AI, retrieval-augmented generation (RAG), and other applications with shared prompt prefixes. Load-aware routing is supported through the API only for distributed inference and NVIDIA NIM service workloads using vLLM or SGLang. Refer to TBD for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>
  * **Routing configuration** - Load-aware routing is disabled by default and can be enabled per workload at creation time without changing the workload’s hostname.
  * **Routing profiles** - Four routing profiles determine how inference requests are distributed across replicas:
    * **balanced** (default) - Balances replica load and prompt cache reuse.
    * **leastLoaded** - Routes requests to the least busy replica.
    * **cacheAffinity** - Routes requests with shared prompt prefixes to the same replica unless it is overloaded.
    * **custom** - Allows users to configure the relative weight of each routing signal.
  * **Cluster prerequisites** - Load-aware routing requires the Gateway API and Gateway API Inference Extension CRDs, a Gateway controller that supports the Inference Extension, and a Gateway enabled in the cluster settings. Administrators must also enable the inference endpoint controller. These prerequisites require manual installation and configuration in v3.1.

### Agent Skills and MCP Server

* **New Agent Skills** - NVIDIA Run:ai adds three Agent Skills for operational checks that AI agents can run through the NVIDIA Run:ai MCP server. Together they help administrators find unhealthy capacity and unused GPUs with a single prompt. Refer to [Agent Skills](../../agents/agent-skills.md) for more details.
  * [`runai-get-cluster-health-summary`](https://github.com/dsx-ai-factory/run-ai/tree/main/skills/runai-get-cluster-health-summary) - Checks cluster and node pool health and returns a healthy, degraded, or stuck verdict for each node pool, along with the main blocker, such as NotReady nodes, failing GPUs, or a stuck scheduler.
  * [`runai-get-utilization-overview`](https://github.com/dsx-ai-factory/run-ai/tree/main/skills/runai-get-utilization-overview) - Checks how efficiently projects, departments, and node pools use their GPUs, classifies each as well utilized, under-utilized, or idle, and quantifies the idle GPUs and GPU-hours.
  * [`runai-get-workload-health-summary`](https://github.com/dsx-ai-factory/run-ai/tree/main/skills/runai-get-workload-health-summary) - Summarizes the health of a scoped set of workloads, such as the failed or idle workloads in a project or the workloads running on a node, or gives a snapshot of a single workload, and points out which workload needs attention. It reports what is happening and does not explain root causes.
* **MCP tools for workload policies** - The NVIDIA Run:ai MCP server adds tools that let AI agents discover, inspect, and manage workload policies, so an administrator using an MCP client no longer needs to call the separate policy APIs. Refer to [Tools Reference](../../agents/tools-reference.md) for the full list.
  * `list_workload_policies` - Lists legacy policies and policies for supported workload types, with filtering and pagination.
  * `manage_workload_policy` - Creates, updates, and deletes policies at the tenant, cluster, department, and project scopes. It asks for confirmation before it updates or deletes a policy, or creates a legacy policy that may overwrite an existing one.
  * `get_workload_policy_mapping` - Discovers the rule fields, selectors, and enforcement settings that policies for supported workload types accept.
  * `get_workload_effective_policy` - The existing tool now also returns the declared legacy settings and the rules inherited from higher scopes, including for a project that has no policy of its own.

## Platform Management

### Node Pools and Nodes

* **Scheduling modes for GPU resource allocation** - Scheduling modes allow administrators to control how the Scheduler distributes GPU resources among departments and projects based on the needs of each node pool. Previously, all node pools followed a guaranteed quota model. Version 3.1 introduces two additional scheduling modes that allow resources to be shared based on relative weights or priorities without guaranteeing GPU allocations. Existing node pools retain their current scheduling behavior. Refer to TBD for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>
  * **Scheduling modes** - Three scheduling modes are available:
    * **Proportional** - GPU resources are distributed based on the relative weights assigned to departments and projects, without guaranteed GPU allocations.
    * **Ranked** - GPU resources are allocated to higher-ranked departments and projects first, with remaining resources distributed in rank order, without guaranteed GPU allocations.
    * **Guaranteed quota** - Each department and project is entitled to a specified GPU quota. Unused GPU resources are redistributed based on rank and weight.
  * **Node pool creation and configuration** - The updated node pool creation and editing workflow guides administrators through selecting a scheduling mode and distributing resources among departments and projects. A simulation shows how GPU resources will be distributed across departments before saving the configuration.
  * **Node label suggestions** - When adding node labels to a node pool, the **Key** and **Value** fields suggest existing labels from nodes in the selected cluster. Custom keys and values can also be entered. Refer to [Node Pools](../../platform-management/aiinitiatives/resources/node-pools.md) for more details.
* **CPU quota and weights per node pool** - CPU quota and over quota weights are now configured on each node pool instead of tenant-wide. The tenant-wide **CPU quota** and **Over quota weight** settings in General Settings are deprecated. Refer to [Deprecation Notifications](deprecation-notifications.md) for the replacement API fields.

### Departments and Projects

* **Department and project resource configuration** - When creating or editing a department or project, the available resource settings depend on the scheduling mode of each node pool. Only applicable settings are displayed, such as guaranteed GPUs, rank, weight, CPU quota, and maximum GPU allocation. This simplifies resource configuration across node pools with different scheduling modes. A simulation shows how resources will be distributed among departments and projects before saving the configuration. Refer to [Departments](../../platform-management/aiinitiatives/organization/departments.md) and [Projects](../../platform-management/aiinitiatives/organization/projects.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.1 onward</Badge>

### Policies

* **Workload policy status enhancements** - The policies table for supported workload types provides more visibility into policy issues and updates. The **Issues found** status replaces **Degraded** and indicates that a policy references an element that no longer exists in the workload type mapping. The new **Updating...** status indicates that a policy is being applied. Hover over either status to view the identified issues or the reason for the update. Refer to [Supported Workload Types Policies](../../platform-management/policies/supported-workload-type-policies.md#policy-statuses) for more details.

## Installation

* **IPv6-only Kubernetes clusters** - Added support for deploying the NVIDIA Run:ai control plane and clusters in IPv6-only Kubernetes environments, for both single-cluster and multi-cluster deployments. The installation procedure is the same as for IPv4-only environments. The control plane and all connected clusters must use the same IP family. IPv6-only deployments require an IPv6-compatible load balancer and ingress, along with DNS AAAA records for the NVIDIA Run:ai domains. Ensure that external services available only over IPv4, such as the NGC catalog API, remain accessible. Refer to [Support Matrix](../../installation-and-configuration/support-matrix.md), [Networking Setup](../../installation-and-configuration/system-requirements/networking-setup.md), and [External Access to Critical Services](../../installation-and-configuration/system-requirements/external-access-to-critical-services.md) for more details.
* **Streamlined cluster installation** - The **New cluster** wizard supports two installation methods, **Guided installation** (recommended and selected by default) and **Manual Helm**. Guided installation simplifies cluster setup by providing the `runai-installer` download and a generated `cluster.yaml` configuration file, allowing administrators to install the cluster with a single command. For Manual Helm, the wizard continues to generate the required Helm command. Refer to [Clusters](../../installation-and-configuration/operations/clusters.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.0 onward</Badge>
* **Long-lived installation credentials** - Administrators can use long-lived credentials for cluster installation as an alternative to the bootstrap token, which expires two hours after generation. This enables automated and unattended installations, as well as installations that exceed the bootstrap token’s lifetime. Refer to [Clusters](../../installation-and-configuration/operations/clusters.md) for more details. <Badge intent="tip" minimal outlined>From cluster v3.0 onward</Badge>

## Upgrade and Compatibility

### Upgrade to 3.1

<Note>

**Note**

If you are upgrading to 3.1 from version 2.2x, follow the steps below. See [Plan the Upgrade](../../installation-and-configuration/upgrade/plan-the-upgrade.md) for the specific changes to plan for, and [Upgrade NVIDIA Run:ai](../../installation-and-configuration/upgrade/upgrade.md) for the base upgrade procedure. If you are upgrading from 3.0 to 3.1 or later, these additional steps do not apply.

</Note>

* **Upstream third-party images** - NVIDIA Run:ai v3.0 changes how third-party service images are sourced. For connected environments, third-party service images are now pulled directly from their official upstream registries, including Docker Hub, Quay, and `registry.k8s.io`. Before upgrading, ensure that the required registries are accessible from the cluster and back up your NVIDIA Run:ai configurations and third-party services. See [Back Up Before Upgrading](../../installation-and-configuration/upgrade/backup-before-upgrading.md) and [Third-Party Services](../../installation-and-configuration/system-requirements/third-party-services.md) for more details.
* **NVIDIA CUDA-based GPU fractions** - GPU fractions remain supported in v3.0, now powered by NVIDIA CUDA instead of the previous proprietary engine. This makes the capability part of the standard NVIDIA stack, with broader compatibility and long-term maintenance by NVIDIA. Native workload types use the same UI, API, and CLI fields as before; supported workload types require a manifest change only if their manifest sets a fraction limit. See [Migrate GPU Fractions](../../installation-and-configuration/upgrade/migrate-gpu-fractions.md) for prerequisites and the full procedure.
* **Unified controller for all workload types** - The controllers and CRDs behind native workload types (workspace, training, distributed training, standard inference, distributed inference) are removed in v3.0 and replaced by a single, unified controller and CRD. Running and pending native workloads submitted before upgrading through a legacy workload type - workspace, training, distributed training, standard inference, or distributed inference - are affected by the upgrade and lose some capabilities until resubmitted. See [Migrate Legacy Workloads](../../installation-and-configuration/upgrade/migrate-legacy-workloads.md) for the affected capabilities and the resubmission procedure.
* **New flags for Support-Entitled Manual Helm upgrades** - When upgrading the control plane with Manual Helm, add two new flags to the `helm upgrade` command: `supportEntitled=true` and `global.imagePullSecrets[0].name`. See [Upgrade NVIDIA Run:ai](../../installation-and-configuration/upgrade/upgrade.md#upgrade-the-control-plane) for the full commands.
* **DRA driver** - Upgrading the GPU Operator does not install or change the NVIDIA DRA driver, so keep a separately installed DRA driver. GPU Operator 26.7 can deploy the DRA driver itself in the new `GPUCluster` mode, for new installations only. See [Plan the Upgrade](../../installation-and-configuration/upgrade/plan-the-upgrade.md) for details.
* **GPU memory swap disabled** - Upgrading to v3.0 forces GPU memory swap and the node-level scheduler off, even if they were previously enabled, and neither can be re-enabled afterward. The node-level scheduler was deprecated in v2.25 and GPU memory swap in v2.26. Snapshot, the planned replacement capability, is targeted for v3.1 and is not available in v3.0. See [Plan the Upgrade](../../installation-and-configuration/upgrade/plan-the-upgrade.md) for what to check before upgrading.
* **New air-gapped upgrade workflow** - Air-gapped upgrades in v3.0 use the new image-bundle workflow. `runai-installer airgap pack` creates a single bundle on a connected machine containing the NVIDIA Run:ai platform and third-party service images required for the target release. After the bundle is transferred into the air-gapped environment, `airgap load` pushes the images to the internal mirror registry and generates the Helm values required for the upgrade. See [Upgrade NVIDIA Run:ai](../../installation-and-configuration/upgrade/upgrade.md) for the full upgrade procedure.

### Support Matrix

NVIDIA Run:ai v3.1 updates supported versions across Kubernetes distributions, NVIDIA operators, and framework operators. Refer to [Support Matrix](../../installation-and-configuration/support-matrix.md) for the complete list of supported versions.

* **NVIDIA GPU Operator 26.7.3** - The maximum supported version is now 26.7.3, and the minimum supported version is now 26.3. GPU Operator 25.10 has reached end of support.
* **NVIDIA DRA driver 0.5.x** - The supported version is now 0.5.x. Versions 25.8 to 25.12 are no longer supported.
* **NVIDIA Network Operator 26.10** - The maximum supported version is now 26.10, and the minimum supported version is now 26.7. Versions 25.10 and 26.1 have reached end of life.
* **Upstream Kubernetes 1.35–1.38** - The supported range is now Kubernetes 1.35 through 1.38. The same range applies to supported managed Kubernetes distributions that track upstream Kubernetes.
* **Red Hat OpenShift 4.20–5.0** - The supported range is now OpenShift 4.20 through 5.0. The NVIDIA Network Operator is not available on OpenShift 5.0.
* **NVIDIA Snapshot 0.3.0 or later** - Snapshot is now listed in the support matrix as an optional feature for faster inference replica startup. Version 0.3.0 or later is supported.
