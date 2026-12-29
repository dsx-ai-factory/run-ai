# Load-Aware Routing for Inference Workloads

Load-aware routing sends each inference request to the replica of a workload that is best able to handle it. A replica is one copy of the model server that runs the workload. Without load-aware routing, the Gateway sends a request to a replica without checking its state, so one replica can build up a long queue while another sits idle. With load-aware routing, an [endpoint picker](https://gateway-api-inference-extension.sigs.k8s.io/) checks every replica for each request. It looks at how many requests are queued, how much key-value (KV) cache is free, and whether the replica already holds the beginning of the prompt, and it sends the request to the replica with the best result. Reusing the beginning of a prompt saves the replica from processing it again, which helps most with long system prompts and multi-turn conversations.

This guide explains how load-aware routing works and how to enable it for an inference workload. Load-aware routing is not used by default. A workload uses it only when you enable it as you create the workload. Clients keep calling the same serving endpoint URL.

## Benefits of Load-Aware Routing

* **Evenly loaded replicas** - Requests move away from replicas with long queues, so busy replicas do not hold requests while others sit idle.
* **Reuse of cached prompts** - Requests that share the beginning of a prompt can go to the replica that already holds it. This helps workloads with long system prompts and multi-turn conversations.
* **No change for clients** - The serving endpoint URL stays the same, and protected endpoints keep the same authentication.
* **No routing setup** - NVIDIA Run:ai creates the routing objects for the workload and keeps them in sync as replicas scale up and down.
* **Control per workload** - Each workload chooses its own profile, and administrators can set defaults and rules for it with policies.

## How Load-Aware Routing Works

By default, a Gateway forwards each request to a replica of the workload without checking the state of that replica. When the requests differ in cost, some replicas build up queues while others sit idle.

When you enable load-aware routing, NVIDIA Run:ai places an endpoint picker in front of the replicas of the workload. The endpoint picker is an open-source component of the [Gateway API Inference Extension](https://gateway-api-inference-extension.sigs.k8s.io/). For each request, it reads the metrics that the model servers of the replicas export, scores every replica, and sends the request to the replica with the best score. NVIDIA Run:ai creates the route, the pool of replicas, the endpoint picker, and its network policy for the workload, and keeps them in sync as the replicas scale.

The endpoint picker scores each replica on three signals:

| Signal       | API name      | Meaning                                                        |
| ------------ | ------------- | -------------------------------------------------------------- |
| Queue        | `queue`       | Prefer replicas with fewer queued requests.                    |
| KV cache     | `kvCache`     | Prefer replicas with more free key-value (KV) cache.           |
| Prefix cache | `prefixCache` | Prefer replicas that already hold the beginning of the prompt. |

### Routing Profiles

A profile sets how much each signal counts in the score. The following profiles are available:

| Profile         | Behavior                                                                                   | Use it for                                                                |
| --------------- | ------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------- |
| `balanced`      | Balances replica load and reuse of cached prompts. This is the default.                    | Chat and assistants.                                                      |
| `leastLoaded`   | Sends each request to the least busy replica.                                              | Traffic with little prompt reuse.                                         |
| `cacheAffinity` | Keeps requests that share a prompt beginning on the same replica, unless it is overloaded. | Long system prompts, retrieval-augmented generation (RAG), and multi-turn chat. |
| `custom`        | Uses the weight that you set for each signal.                                              | Workloads with traffic that you have measured.                            |

The weights of the fixed profiles can change between releases. If you need stable weights, use the `custom` profile and set `queue`, `kvCache`, and `prefixCache` to a whole number from 0 to 100. Only the ratios between the weights matter, a weight of 0 turns that signal off, and at least one weight must be above 0.

## Prerequisites

Load-aware routing needs components on the cluster that an administrator installs and enables. Refer to [Enable Load-Aware Routing on a Cluster](../../installation-and-configuration/configuration/networking/enable-load-aware-routing.md) for the steps and the supported Gateway controllers.

Before you enable load-aware routing on a workload, make sure that:

* You have a [project](../../platform-management/aiinitiatives/organization/projects.md), or have one created for you.
* The model server of the workload exports the metrics that the endpoint picker reads. For vLLM, use a version that exports the `vllm:kv_cache_usage_perc` metric. For SGLang, run it with `--enable-metrics`.
* The workload has one serving port. For distributed inference, it is a port of the main container of the leader. For NVIDIA NIM, it is exposed externally (`servingPort.exposeExternally: true`).

## Enabling and Configuring Load-Aware Routing

In this release, you enable load-aware routing through the API only. The UI and the CLI do not have an option for it. You set it when you create the workload, and you cannot change it afterward.

### Configuration Fields

You configure load-aware routing with the `loadAwareRouting` block in the `spec` of the create request. The block has the following fields:

| Field         | Type    | Default    | Description                                                                       |
| ------------- | ------- | ---------- | --------------------------------------------------------------------------------- |
| `enabled`     | boolean | `false`    | Turns load-aware routing on.                                                      |
| `profile`     | string  | `balanced` | How a replica is picked: `balanced`, `leastLoaded`, `cacheAffinity`, or `custom`. |
| `weights`     | object  | None       | The weight of `queue`, `kvCache`, and `prefixCache`. Use only with `custom`.      |
| `modelServer` | string  | `vllm`     | The model server of the workload: `vllm` or `sglang`.                             |

When `enabled` is `true`, the stored workload shows the defaults that were filled in.

### Enable Load-Aware Routing on a Workload

To enable load-aware routing on a new workload:

1. Choose a profile. Use the default `balanced` profile unless your traffic matches another profile in [Routing Profiles](#routing-profiles).
2. Add the `loadAwareRouting` block to the `spec` of the create request, and set `enabled` to `true`.
3. Send the request to the [Distributed Inferences](api:main-api:POST/api/v1/workloads/distributed-inferences) API or the [NVIDIA NIM](api:main-api:POST/api/v2/workloads/nim-services) API.
4. Wait until the endpoint is ready. If it does not become ready, refer to [Load-Aware Routing Status](#load-aware-routing-status).
5. Send inference requests to the serving endpoint URL of the workload, as you would without load-aware routing. The URL appears in the **Connections** column of the [Workloads](../../workloads-in-nvidia-run-ai/workloads.md#workloads-table) table. For protected endpoints, refer to [Accessing the Inference Workload](nim-inference.md#accessing-the-inference-workload).

#### Examples

The following request creates an NVIDIA NIM workload with two replicas and the default profile. Update the placeholders as described in [Model-Free NIM Service Deployment](../../tutorials/inference-tutorials/nim-service.md):

```bash
curl -L 'https://<COMPANY-URL>/api/v2/workloads/nim-services' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <TOKEN>' \
  -d '{
    "metadata": {
      "name": "<workload-name>",
      "projectId": "<PROJECT-ID>"
    },
    "spec": {
      "image": "nvcr.io/nim/nvidia/llm-nim:1.12",
      "imagePullSecrets": [
        {"name": "<image-pull-secret-name>"}
      ],
      "ngcAuthSecret": "<ngc-auth-secret-name>",
      "environmentVariables": [
        {"name": "NIM_MODEL_NAME", "value": "hf://meta-llama/Llama-3.2-1B-Instruct"},
        {"name": "NIM_SERVER_PORT", "value": "8000"},
        {"name": "NIM_HTTP_API_PORT", "value": "8000"},
        {"name": "HF_TOKEN", "value": "<HF_TOKEN>"}
      ],
      "modelStore": {
        "pvc": {
          "existingPvc": false,
          "claimInfo": {
            "size": "20Gi",
            "accessModes": {
              "readWriteOnce": true
            }
          }
        }
      },
      "servingPort": {
        "port": 8000,
        "exposeExternally": true
      },
      "compute": {
        "gpuDevicesRequest": 1
      },
      "replicas": 2,
      "loadAwareRouting": {
        "enabled": true
      }
    }
  }'
```

For a distributed inference workload, add the same block to the `spec` of the create request. The following block selects the `cacheAffinity` profile for a workload that runs SGLang:

```json
"spec": {
  "loadAwareRouting": {
    "enabled": true,
    "profile": "cacheAffinity",
    "modelServer": "sglang"
  }
}
```

The following block sets custom weights:

```json
"spec": {
  "loadAwareRouting": {
    "enabled": true,
    "profile": "custom",
    "weights": { "queue": 2, "kvCache": 2, "prefixCache": 3 }
  }
}
```

### Validation Errors

The API rejects a request with one of the following messages when the `loadAwareRouting` block or the workload does not meet the requirements:

* `profile, weights and modelServer require loadAwareRouting.enabled: true` - The request sets `profile`, `weights`, or `modelServer` without `enabled: true`.
* `weights can only be used with profile: custom` - The request sets `weights` with a profile other than `custom`.
* `profile custom needs weights with at least one weight above 0` - The `custom` profile has no weight above 0.
* `load-aware routing is supported only for distributed inference and NIM service workloads` - The workload is of another type.
* `load-aware routing requires one serving port endpoint` - The workload does not have exactly one serving port.
* `distributed inference target port must address the primary leader container directly; proxy routing is unsupported` - The serving port of a distributed inference workload is not a port of the main container of the leader.
* `load-aware routing requires servingPort.exposeExternally to be true` - The serving port of an NVIDIA NIM workload is not exposed externally.
* `load-aware routing is not available for NIM services that serve gRPC` - The NVIDIA NIM workload serves gRPC.
* `loadAwareRouting settings can only be set when the workload is created` - The request changes the settings of an existing workload.
* `load-aware routing is not available on this cluster`, `requires a Gateway cluster, but this cluster has no administrator-enabled Gateway`, or `inference endpoint integration requires ready operand <name>` - The cluster does not meet the prerequisites, or a cluster component is not ready. Ask your administrator to check the [cluster prerequisites](../../installation-and-configuration/configuration/networking/enable-load-aware-routing.md).

A weight that is not a whole number from 0 to 100, or a `profile` or `modelServer` value that is not listed, returns the standard validation error of the API.

### Workload Policies

An administrator can use [policies](../../platform-management/policies/policies-and-rules.md) to set rules and defaults for `enabled`, `profile`, and `modelServer`. For example, a policy can turn load-aware routing on by default, lock the profile, or block the `custom` profile. A policy cannot set rules or defaults for `weights`.

### Protected Endpoints

Load-aware routing works with protected endpoints. A request passes the authorization proxy first, then the endpoint picker, and then a replica.

<Note>

**Note**

Authentication applies to traffic that comes through the Gateway. For a protected distributed inference workload, a pod inside the cluster can call the model service directly without a token.

</Note>

### Updating a Workload

The settings of load-aware routing are fixed when the workload is created. You cannot turn load-aware routing on or off, or change `profile`, `weights`, or `modelServer`, for an existing workload. The API rejects the request. To change these settings, delete the workload and create it again.

You can update other settings, such as the image, the resources, or the environment variables. The update is merged with the stored workload, so you do not need to send the `loadAwareRouting` block again. If you do send it, `profile` and `modelServer` must match the stored values, and for the `custom` profile the weights must match too. When replicas scale up or down, manually or with autoscaling, the endpoint picker follows them. When you delete the workload, its routing objects are deleted with it.

## Load-Aware Routing Status

While the endpoint is not ready, the external access status of the workload shows the reason `InferenceEndpointNotReady` and a message that starts with `inferenceendpoint <name>:`. The status also gives one of the following causes:

| Reason                   | Message                                                                                                            | Meaning                                                                                                     |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| `GatewayNotReady`        | Load-aware routing is not active: the inference gateway is not ready.                                              | The Gateway has not accepted the route of the workload.                                                     |
| `RoutingComponentFailed` | Load-aware routing component failed: ...                                                                           | The endpoint picker stopped after the endpoint was ready. The workload serves no requests until it is back. |
| `EndpointNotReady`       | The detail from the inference endpoint controller, for example `EPP Deployment <name>-epp rollout is pending: ...` | The endpoint picker has not started yet, or cannot start.                                                   |

## Deployment Considerations

Consider the following before you enable load-aware routing on a workload:

* **Supported workloads** - Load-aware routing is available for distributed inference and NVIDIA NIM workloads only. A NVIDIA NIM service that serves gRPC is not supported.
* **Supported model servers** - The endpoint picker reads the metrics of vLLM and SGLang. Other model servers are not supported.
* **Settings fixed at creation** - To change the settings of load-aware routing, you must delete the workload and create it again.
* **API only** - You can set load-aware routing only through the API in this release.

Each workload has one endpoint picker pod, and the pod has no high availability. While the pod is down, requests to the workload fail. After a restart, the endpoint picker has to learn again which replica holds which prompt beginning. The pod restarts when it is moved, for example when a node is drained, and when an upgrade of NVIDIA Run:ai changes its deployment, for example with a new image. A workload keeps the weights that it was created with after an upgrade.

## Using API

* To view the available actions for creating a distributed inference workload, go to the [Distributed Inferences](api:main-api:POST/api/v1/workloads/distributed-inferences) API reference.
* To view the available actions for creating an NVIDIA NIM workload, go to the [NVIDIA NIM](api:main-api:POST/api/v2/workloads/nim-services) API reference.
