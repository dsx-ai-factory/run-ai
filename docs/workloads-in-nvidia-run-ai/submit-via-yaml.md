# Submit Supported Workload Types via YAML

This guide describes how to run supported workload types using the NVIDIA Run:ai UI by submitting a YAML manifest directly.

To learn more about workload types in NVIDIA Run:ai and determine what is the most suitable workload type for your goals, see [Workload types and features](workload-types/supported-workload-types.md).

<Note>

**Note**

Workloads can be submitted using YAML outside of NVIDIA Run:ai (for example, with `kubectl`). For details, see [Supported features](workload-types/supported-features.md#externally-submitted-kubernetes-workloads).

</Note>

<figure><img src="../assets/via-Yaml-submission.png" alt=""/><figcaption></figcaption></figure>

## Before You Start

Make sure you have created a [project](../platform-management/aiinitiatives/organization/projects.md) or have one created for you.

<Note>

**Note**

Via YAML submission is enabled by default. If you do not see it in the menu, contact your administrator to enable it under **General settings** → Workloads → Submit supported workload types via YAML.

</Note>

## Supported Workload Types

Supported workload types include a broad range of workloads from the ML and Kubernetes ecosystem that are already registered as workload types in the platform and ready to use. See [Supported workload types](workload-types/supported-workload-types.md) for more details.

* Your administrator can also register additional workload types for your organization. See [Registering new workload types](workload-types/extending-workload-support/#registering-new-workload-types) for more details.
* By default, workload types are grouped into Build, Train and Deploy categories. These categories determine how the workload is scheduled and prioritized within a project and how they are grouped for monitoring and reporting.

<Note>

**Note**

Some supported workload types require additional installation or cluster preparation before they can be used. Refer to the documentation for each workload type for specific prerequisites.

</Note>

## Workload Priority and Preemption
By default, supported workload types are assigned a priority and preemptibility based on their workload type. These defaults determine how workloads are scheduled relative to others within the same project, whether they can use over-quota resources, and whether they may be interrupted once running. You can override the defaults by configuring priority and preemptibility. For more details on the default values per workload type, see [Workload types default](workload-types/supported-workload-types.md#workload-types-defaults).

## Creating a New Workload

1. To create a workload, go to Workload manager → Workloads.
2. Click **+ NEW WORKLOAD** and select **Via YAML** from the dropdown.
3. In the YAML submission form, select the **cluster** where the workload will run.
4. Upload or paste your YAML manifest. Hover over **Supported workload types** to view a full list of available workloads:
   * To upload a file, click **UPLOAD YAML FILE** and choose your YAML.
   * To **paste the YAML**, insert it directly into the editor.
5. Select a **project**:
   * If the `namespace` is not defined in the YAML, select a **project** from the submission form. To create a new project, click **+NEW PROJECT** and refer to [Projects](../platform-management/aiinitiatives/organization/projects.md) for a step-by-step guide.
   * If a project is selected in the form, it **overrides** the `namespace` defined in the YAML.
   *   Alternatively, set the project directly in the YAML using the `metadata.namespace` field.

       ```yaml
       metadata:
         namespace: my-project-name
       ```
6. Set whether the **workload may be interrupted**. Change this setting only if you want to override the default preemptibility defined for the workload type. Non-preemptible workloads use the project's available GPU quota and will not be interrupted once they start running. Preemptible workloads may be interrupted if resources are needed for higher priority workloads. Semi-preemptible workloads guarantee their minimum required replicas run without interruption, while any replicas beyond that minimum behave as preemptible replicas:
   * In the UI, select **Preemptible**, **Semi-preemptible**, or **Non-preemptible** from the dropdown.
   *   In the YAML, set the following label under `metadata.labels`:

       ```yaml
       metadata:
         labels:
           kai.scheduler/preemptibility: non-preemptible
       ```
7. Set the **workload priority**. Change this setting only if you want to override the default priority defined for the workload type. Higher priority workloads are scheduled before lower-priority ones:
   * In the UI, select a **priority** from the dropdown.
   *   In the YAML, set `priorityClassName` under `metadata.labels` using one of the supported values: `very-low`, `low`, `medium-low`, `medium`, `medium-high`, `high`, `very-high`:

       ```yaml
       metadata:
         labels:
           priorityClassName: high
       ```
8.  If the project's node pools support MNNVL, set whether **Multi-Node NVLink (MNNVL) acceleration** is required for this workload. MNNVL provides high-bandwidth, low-latency communication between GPUs on supported nodes, improving performance for multi-GPU workloads:

    * **Not required** - The workload will not use MNNVL acceleration, even if MNNVL-capable nodes are available.
    * **Required** - The workload will require MNNVL-capable nodes. Scheduling may be restricted to compatible nodes, and if none are available, the workload may remain pending.

    For more information, see [Using GB200 NVL72 and Multi-Node NVLink Domains](../platform-management/aiinitiatives/resources/using-gb200.md).
9. Click **CREATE WORKLOAD**

## Configuring Scheduling and Resources

The following scheduling and resource options can be defined in the YAML manifest of a supported workload type.

### GPU Fractions

To enable GPU fractions for workloads submitted via YAML, use the following annotations to define the GPU fraction configuration. You can configure `gpu-fraction`, `gpu-memory`, or the NVIDIA-native `nvidia.com/container.<container-name>.gpu-memory.request` alternative. For concept details, deployment considerations, and a full example, see [GPU Fractions](../platform-management/runai-scheduler/resource-optimization/memory-fractions.md#setting-gpu-memory-fractions-via-yaml).

GPU fractions can be assigned to only one container in the pod. By default, GPU fraction allocation is applied to the first container (index 0) in the pod. Set the `gpu-fraction-container-name` annotation to specify which container should consume the fractional GPU resources. The specified container can be the main container, a sidecar, or an init container, any container other than the default first container.

| Variable | Input Format | Where to Set |
| --- | --- | --- |
| `gpu-fraction` | A portion of GPU memory as a double-precision floating-point number. Example: `0.25`, `0.75`. | Pod annotation (`metadata.annotations`) |
| `gpu-memory` | Memory size in MiB. Example: `2500,` `4096`. The `gpu-memory` values are always in MiB. | Pod annotation (`metadata.annotations`) |
| `gpu-fraction-num-devices` | The number of GPU devices to allocate using the specified `gpu-fraction` or `gpu-memory` value. Set this annotation only if you want to request multiple GPU devices. | Pod annotation (`metadata.annotations`) |
| `gpu-fraction-container-name` | By default, GPU fraction allocation is applied to the first container (index 0) in the pod. Set this annotation to specify a different container to receive the GPU allocation. | Pod annotation (`metadata.annotations`) |
| `nvidia.com/container.<container-name>.gpu-memory.request` | Memory size in Kubernetes resource quantity format. Example: `40G`. This is the official NVIDIA alternative to `gpu-memory`, and names the container directly instead of relying on `gpu-fraction-container-name`. | Pod annotation (`metadata.annotations`) |

To set a memory Limit or a GPU compute mode, use the annotations described in [Dynamic GPU Memory Fractions](../platform-management/runai-scheduler/resource-optimization/dynamic-memory-fractions.md#setting-dynamic-gpu-memory-fractions-via-yaml) and [GPU Compute Modes](../platform-management/runai-scheduler/resource-optimization/compute-modes.md#setting-the-gpu-compute-mode). The following examples combine them:

* Requests a portion of GPU memory with a Limit, SM-sharing, and two node pools:

  ```yaml
  metadata:
    annotations:
      runai-nodepools: "pool-a pool-b"
      gpu-fraction: "0.5"
      gpu-fraction-num-devices: "1"
      gpu-fraction-container-name: "main"
      kai.scheduler/container.main.gpu-memory.portion.limit: "0.8"
      nvidia.com/container.main.gpu-compute.mode: "sm-sharing"
  ```

* Requests an absolute amount of GPU memory with a Limit and time-slicing:

  ```yaml
  metadata:
    annotations:
      nvidia.com/container.main.gpu-memory.request: "40G"
      nvidia.com/container.main.gpu-memory.limit: "60G"
      nvidia.com/container.main.gpu-compute.mode: "time-slicing"
  ```

### Node Pools

To run the workload on specific [node pools](../platform-management/aiinitiatives/resources/node-pools.md), set the `runai-nodepools` annotation on the pod. The value is a list of node pool names separated by a single space. The first node pool in the list has the highest priority. If the annotation is not set, the workload uses the default node pools of its project, or the default node pool if the project has none.

```yaml
metadata:
  annotations:
    runai-nodepools: "pool-a pool-b"
```

### GPU Type

To run the workload on a specific GPU model, set a required node affinity on the `nvidia.com/gpu.product` label. The value must be the exact GPU model string of the node, for example `NVIDIA-H100-80GB-HBM3`.

```yaml
spec:
  affinity:
    nodeAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        nodeSelectorTerms:
          - matchExpressions:
              - key: nvidia.com/gpu.product
                operator: In
                values:
                  - NVIDIA-H100-80GB-HBM3
```

### DRA Resource Claims

To request hardware managed via Kubernetes [Dynamic Resource Allocation (DRA)](../platform-management/runai-scheduler/scheduling/concepts-and-principles.md#dynamic-resource-allocation-dra), reference a `ResourceClaim` or `ResourceClaimTemplate` in the pod spec. For the field reference and a full example, see the Kubernetes documentation on [scheduling DRA resources](https://kubernetes.io/docs/tasks/configure-pod-container/assign-resources/allocate-devices-dra/).

To use a `ResourceClaimTemplate` that is managed by NVIDIA Run:ai:

1. Create the template at the scope of the project, or at a higher scope. For details, see [Resource Claim Templates](workload-assets/resource-claim-templates.md).
2. In the pod spec of the workload, set `resourceClaimTemplateName` to the name of the template, and list the claim under `resources.claims` of each container that uses it.

```yaml
spec:
  resourceClaims:
    - name: gpu
      resourceClaimTemplateName: single-gpu
  containers:
    - name: main
      resources:
        claims:
          - name: gpu
```

The template must exist in the namespace of the project that the workload is submitted to. A template that is created at the project scope or above is created in that namespace.

### Stale Gang Eviction Timeout

For gang-scheduled workloads (for example, distributed training or distributed inference), set the `kai.scheduler/staleness-grace-period` annotation to override the cluster-wide default grace period before the Scheduler evicts a stale pod group. For concept details, see [Stale Gang Eviction](../platform-management/runai-scheduler/scheduling/concepts-and-principles.md#stale-gang-eviction).

```yaml
metadata:
  annotations:
    kai.scheduler/staleness-grace-period: "1m"
```

The value is a duration string, a number followed by a unit (`s`, `m`, or `h`), for example `30s`, `5m`, or `1h`. An invalid value is ignored, and the cluster-wide default applies. A negative value disables stale gang eviction for that pod group entirely.

## Rolling Updates

After you submit a workload via YAML, you may need to change its configuration without deleting and resubmitting it. Rolling updates allow you to submit changes to an existing workload, so it keeps its identity and history.

To update a workload, select the workload and click **UPDATE**.

### Supported Updates

You can update various aspects of the workload specification, for example:

* **Container image** - Deploy a new version.
* **Configuration parameters** - Modify command arguments and environment variables.
* **Compute resources** - Adjust resources to optimize performance.
* **Replica count** - Adapt to changing workload demands.
* **Framework-specific fields** - Change any other field in the manifest that the workload type allows to change.

Keep `apiVersion`, `kind`, `metadata.name`, and `metadata.namespace` unchanged. A request that changes the name or namespace is rejected.

### Update Process

1. Go to Workload manager → Workloads.
2. Select the workload and click **UPDATE**. The YAML editor opens with the latest requested manifest. **Cluster**, **Project**, and **General** are read-only.
3. Edit the YAML, or click **UPLOAD YAML FILE** to replace it.
4. Click **UPDATE WORKLOAD**. When the request is accepted, you return to the Workloads table.

When a workload is updated:

* The updated manifest is applied to the workload's resource in the cluster. The resource is not deleted and recreated.
* How running pods are affected, for example whether they are replaced, depends on the workload type and its controller. Changes that Kubernetes treats as immutable, such as the selector of a Deployment, are rejected.
* Only one update can be pending at a time. **UPDATE** is disabled while a previous update is pending. If another update becomes pending after you open the editor, the request is rejected and your edits stay in the editor, so you can submit them again.
* If an update fails, the editor opens with the latest requested manifest, so you can correct the change and submit it again.

<Note>

**Note**

NVIDIA Run:ai submits the updated manifest to the framework running the workload. Whether the framework accepts the change and how it applies it depend on the framework’s capabilities and behavior.

</Note>

## Managing and Monitoring

After the workload is created, it is added to the [Workloads](workloads.md) table, where it can be managed and monitored.

## Accessing Workload Endpoints

NVIDIA Run:ai automatically discovers and displays network endpoints for workloads that are exposed through Kubernetes networking resources. You can expose a workload in one of the following ways:

* **Through the API** - Set a networking configuration on the workload. NVIDIA Run:ai publishes the Service through the route object you supply, and can restrict who can call the endpoint. You can set it when you submit the workload, or add it later to a workload that is already running by using the [Update workload spec](api:main-api:PUT/api/v2/workloads/{WorkloadV2Id}) API. For the request structure and examples, see [Exposing a Workload Endpoint with Authorization](../tutorials/inference-tutorials/workload-endpoint-authorization.md).
* **By creating an Ingress yourself** - Apply a Kubernetes Ingress that points to the workload's Service, for example with `kubectl apply`. NVIDIA Run:ai discovers it and shows the URL in the **Connections** column. NVIDIA Run:ai authorization does not apply to this endpoint, so anyone who can reach the URL can call it. For an example, see [Exposing the Frontend](../tutorials/inference-tutorials/aggregated-dynamo.md#exposing-the-frontend). For more information about Kubernetes networking, see [Kubernetes Services, Load Balancing, and Networking](https://kubernetes.io/docs/concepts/services-networking/).

For example, this Ingress routes traffic to a Dynamo frontend Service named `secure-llm-frontend`. For the full workload setup, including both ways to expose the Dynamo frontend, refer to the [aggregated Dynamo tutorial](../tutorials/inference-tutorials/aggregated-dynamo.md).

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: secure-llm
spec:
  ingressClassName: <ingress-class>
  tls:
    - hosts:
        - <inference-hostname>
      secretName: <tls-secret-name>
  rules:
    - host: <inference-hostname>
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: secure-llm-frontend
                port:
                  number: 8000
```

Once the workload is running, the **Connections** column shows the endpoint URL directly if there is one, or the number of endpoints if there are multiple. See [Connections associated with the workload](workloads.md#connections-associated-with-the-workload) for more details.

**Using an endpoint:**

* Click **Copy** to copy the URL to your clipboard.

**No endpoints displayed:**

If no endpoints appear, the workload may not yet be in a running state, or the networking configuration in your YAML manifest may not be set up correctly. Check the following:

* Verify the workload status is **Running**.
* Confirm that your YAML manifest includes the required networking configuration.
* Check that the networking configuration is correctly defined and applied.

## Using CLI

To view the available actions, see the [CLI v2 reference](../reference/cli/runai/runai.md).

## Using API

To view the available actions, see the [Workloads V2](api:main-api:POST/api/v2/workloads) API reference. To update a workload, including adding a networking configuration to a running workload, use the [Update workload spec](api:main-api:PUT/api/v2/workloads/{WorkloadV2Id}) API.

## Troubleshooting

<Accordion title="Generic or unknown errors">

**Generic or unknown errors**

**Description:** Not specific enough to diagnose from the message alone.

```
Something went wrong
```

</Accordion>

<Accordion title="Authentication and permissions">

**Authentication and permissions**

**Description**: You may not be authorized to submit/manage workloads in the selected scope, or your token issuer is not recognized.

```
insufficient permissions
Issuer is not familiar
```

</Accordion>

<Accordion title="Cluster or API compatibility">

**Cluster or API compatibility**

**Description**: The API endpoint you used is not compatible with the target cluster version.

```
This API is incompatible with the version of cluster '<clusterId>'
```

</Accordion>

<Accordion title="Priority or category not available">

**Priority or category not available**

**Description**: The selected priority or category isn’t supported in the target cluster.

```
category '<name>' is not available in this cluster
priority '<name>' is not available in this cluster
```

</Accordion>

<Accordion title="Workload name validation">

**Workload name validation**

**Description**: The workload name is missing, invalid, too long, or already exists.

```
Workload name must not be empty
The length of a workload name must not exceed 63 characters
The workload name must consist of lower case alphanumeric characters or '-', and start with an alphabetic character.
workload with name '<name>' already exists in this project
```

</Accordion>

<Accordion title="Project or cluster selection errors">

**Project or cluster selection errors**

**Description**: The request context is missing or ambiguous.

```
either projectId or clusterId must be provided
projectId and clusterId are mutually exclusive, provide only one
Failed to read request body
```

</Accordion>

<Accordion title="Workload type (GVK) not found or not ready in the cluster">

**Workload type (GVK) not found or not ready in the cluster**

**Description**: NVIDIA Run:ai can’t map your manifest’s **GVK** (group/version/kind) to a workload type that is registered and ready in the selected cluster. See [Supported workload types](workload-types/supported-workload-types.md).

```
failed to extract resource info: <error>
failed to get workload types: <error>
workload type not found for GVK: <group>/<version>/<kind>
workload type has no cluster status information
workload type has no status information for cluster <clusterId> and version <version>
workload type phase is not available for this cluster
workload type is not ready in cluster <clusterId> (phase: <phase>) - <conditions>
```

</Accordion>

<Accordion title="Batch job workload stuck in Resuming state">

**Batch job workload stuck in Resuming state**

**Description**: After using the Run action on a batch job workload type (such as Job, PyTorchJob, or RayJob), the workload gets stuck in the **Resuming** state indefinitely. This is a known Kubernetes issue.

**Affected versions**: Kubernetes versions prior to v1.32.9, v1.33.6, v1.34.2, or v1.35.0 (depending on your minor version).

**Resolution**: Upgrade your cluster to a fixed Kubernetes release: v1.32.9 or later, v1.33.6 or later, v1.34.2 or later, or v1.35.0 or later.

</Accordion>

<Accordion title="Manifest structure and parsing errors">

**Manifest structure and parsing errors**

**Description**: The submitted YAML is not a valid Kubernetes-style manifest, or it can’t be parsed.

```
these are all the validations missing required field: apiVersion
missing required field: kind
manifest metadata is not a valid map
failed to convert YAML to JSON
failed to unmarshal JSON manifest
```

</Accordion>
