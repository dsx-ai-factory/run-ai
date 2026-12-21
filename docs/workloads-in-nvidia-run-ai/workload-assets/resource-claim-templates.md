# Resource Claim Templates

Resource claim templates are one type of [workload assets](overview.md). They define the devices, such as GPUs, that a pod requests through Kubernetes [Dynamic Resource Allocation (DRA)](../../platform-management/runai-scheduler/scheduling/concepts-and-principles.md#dynamic-resource-allocation-dra), so the same device request can be reused by many workloads.

In Kubernetes, a `ResourceClaimTemplate` describes a device request. When a pod references the template, Kubernetes creates a separate claim from it for the pod. A resource claim template asset lets you create and manage this Kubernetes object from the NVIDIA Run:ai control plane, with a scope, permissions and a sync status like any other asset.

When a resource claim template is created, NVIDIA Run:ai creates a `ResourceClaimTemplate` in the namespace of each project in the scope of the asset, including projects that are created later. Workloads reference the template by its name.

<Note>

**Note**

Resource claim templates are supported via API only.

</Note>

## Before You Start

* Kubernetes 1.34 or later, where DRA is GA and enabled by default.
* The NVIDIA DRA driver installed. Install it separately when the GPU Operator runs in `ClusterPolicy` mode, or use GPU Operator 26.7 in `GPUCluster` mode, which deploys the driver. See the [Support Matrix](../../installation-and-configuration/support-matrix.md) and [Prerequisites](../../installation-and-configuration/installation/install-using-helm/prerequisites-and-features.md#nvidia-dynamic-resource-allocation-dra-driver).
* A `DeviceClass` that exists in the cluster, for example `gpu.nvidia.com`. To check, run `kubectl get deviceclass`.

## Adding a New Resource Claim Template

To add a resource claim template, use the [Create resource claim template](api:main-api:POST/api/v1/k8s-objects/resource-claim-templates) API. For example:

```bash
curl -L 'https://<COMPANY-URL>/api/v1/k8s-objects/resource-claim-templates' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <TOKEN>' \
  -d '{
    "meta": {
      "name": "single-gpu",
      "description": "One GPU per pod",
      "scope": "project",
      "projectId": <PROJECT-ID>
    },
    "spec": {
      "objectMeta": {
        "labels": {
          "app": "my-app"
        }
      },
      "objectSpec": {
        "devices": {
          "requests": [
            {
              "name": "gpu",
              "exactly": {
                "deviceClassName": "gpu.nvidia.com"
              }
            }
          ]
        }
      }
    }
  }'
```

Replace the following placeholders:

* `<COMPANY-URL>` - The NVIDIA Run:ai user interface URL.
* `<TOKEN>` - An API access token. For details, see [How to authenticate to the API](../../rest-api/how-to-authenticate-to-the-api.md).

In the request body:

* `meta.name` - The name of the template. The name must be unique in the scope. It is also the name of the Kubernetes `ResourceClaimTemplate`, which workloads use to reference the template.
* `meta.scope` - The [scope](overview.md#asset-scope) of the template: `cluster`, `department` or `project`. Provide `clusterId`, `departmentId` or `projectId` to match the scope. In the example, replace `<PROJECT-ID>` with the ID of the project.
* `spec.objectMeta` - Optional. The labels and annotations to set on the Kubernetes object.
* `spec.objectSpec` - The devices that each pod requests. See [Resource Claim Template Spec](#resource-claim-template-spec).

The request returns `202 Accepted`. The template is then applied to the cluster.

### Resource Claim Template Spec

The spec of a resource claim template defines the devices that each pod requests. It uses the Kubernetes `ResourceClaimSpec` format (`resource.k8s.io/v1`) and is sent in the `objectSpec` field of the request. For the available fields, see the Kubernetes documentation on [Dynamic Resource Allocation](https://kubernetes.io/docs/concepts/scheduling-eviction/dynamic-resource-allocation/).

A spec requests devices by naming a `DeviceClass`, a Kubernetes object that describes a type of device, for example `gpu.nvidia.com` for NVIDIA GPUs. Every `DeviceClass` that the spec names must exist in the cluster. This applies to `deviceClassName` in `exactly` requests and in each `firstAvailable` entry. If a `DeviceClass` does not exist, NVIDIA Run:ai rejects the request with a `400` error that lists the missing names.

<Note>

**Note**

* If NVIDIA Run:ai cannot read the list of `DeviceClass` objects from the cluster, it skips this check. If the template then cannot be applied, the cluster reports a sync issue.
* The `DeviceClass` is checked only when the template is created or updated. NVIDIA Run:ai does not react when a `DeviceClass` is removed later.

</Note>

## Resource Claim Template Status

After a template is created or changed, NVIDIA Run:ai applies it to the cluster and to the project namespaces in its scope. With `statusInfo=true`, the response reports the status of the template. When the template cannot be applied or replicated, the status lists the issue and the scope it relates to.

## Editing a Resource Claim Template

To edit a resource claim template, use the [Update a resource claim template](api:main-api:PUT/api/v1/k8s-objects/resource-claim-templates/{AssetId}) API with the same body as when you add one. A Kubernetes `ResourceClaimTemplate` spec cannot be changed in place, so NVIDIA Run:ai replaces the template in the cluster with the new spec.

## Deleting a Resource Claim Template

To delete a resource claim template, use the [Delete a resource claim template](api:main-api:DELETE/api/v1/k8s-objects/resource-claim-templates/{AssetId}) API. The template is removed from the cluster.

A template can be deleted even when workloads are using it. Deleting it does not affect pods that are already running, since Kubernetes already created their claims from the template and keeps them. A pod that references the deleted template cannot start, whether it is a new pod or an existing pod that is rescheduled. Before you delete a template, check which workloads use it, as described in [Viewing Template Usage](#viewing-template-usage).

## Using a Resource Claim Template

To use a template, reference it by name in the `resourceClaims` field of the pod spec of a [supported workload type](../workload-types/supported-workload-types.md) that is submitted via YAML. The template must exist in the namespace of the project that the workload is submitted to. For more details, see [Submit Supported Workload Types via YAML](../submit-via-yaml.md#setting-dra-resource-claims).

To use the `single-gpu` template, set `resourceClaimTemplateName` in the pod spec, and list the claim under `resources.claims` of the container that uses it. The following is a complete Kubernetes `Job` manifest that does this. It runs `nvidia-smi` to list the GPU that the claim allocates.

```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: dra-single-gpu
spec:
  template:
    spec:
      restartPolicy: Never
      resourceClaims:
        - name: gpu
          resourceClaimTemplateName: single-gpu
      containers:
        - name: main
          image: nvidia/cuda:<CUDA-IMAGE-TAG>
          command: ["nvidia-smi"]
          resources:
            claims:
              - name: gpu
```

### Viewing Template Usage

To list the workloads whose pods reference a template, use the [List the workloads using a resource claim template](api:main-api:GET/api/v1/k8s-objects/resource-claim-templates/{AssetId}/workloads) API. For each workload, the response lists the pods that use the template and the `ResourceClaim` that Kubernetes created for each pod. To use this API, you need read permission on the resource claim template. The response lists only the workloads in the scope of the template that you have permission to view. If you do not have permission to view workloads, the request is rejected.

To see the claims that one workload uses, use the [Get workload resource claims](api:main-api:GET/api/v1/workloads/{workloadId}/resource-claims) API. The response lists the claims for each pod, and for claims that came from a template, the template name. This covers claims from templates managed by NVIDIA Run:ai, templates you created in the cluster yourself, and claims that you created directly.
