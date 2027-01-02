# Enable Load-Aware Routing on a Cluster

Load-aware routing sends each inference request to the replica of a workload that is best able to handle it. For users to enable it on their workloads, you install and enable a set of components on the cluster once. This page explains what to install, in which order, and how to check each step. For how users enable and use the feature, refer to [Load-Aware Routing for Inference Workloads](../../../workloads-in-nvidia-run-ai/using-inference/load-aware-routing.md).

Load-aware routing needs a cluster that uses the [Kubernetes Gateway API](kubernetes-gateway-api.md). A cluster that uses only Ingress is not supported. The guided installation does not install the components on this page, so follow the Helm and `kubectl` steps below.

## Prerequisites

The following components must be in place before users can enable load-aware routing:

| Component                                      | Version or setting                                                                                                                                                                                                       |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Gateway API CRDs                               | The version that your Gateway controller requires. Refer to [Installing a Gateway Controller](kubernetes-gateway-api.md#installing-a-gateway-controller).                                                                                                 |
| Gateway controller that supports InferencePool | Refer to [Supported Gateway Controllers](#supported-gateway-controllers).                                                                                                                                                |
| Gateway                                        | Refer to [Gateway API with Host-Based Routing](kubernetes-gateway-api.md#gateway-api-with-host-based-routing) or [Gateway API with Path-Based Routing](kubernetes-gateway-api.md#gateway-api-with-path-based-routing).    |
| Gateway API setting of NVIDIA Run:ai           | Refer to [Introduce the Gateway API to NVIDIA Run:ai Services](kubernetes-gateway-api.md#introduce-the-gateway-api-to-nvidia-runai-services).                                                                            |
| Inference Extension CRDs                       | v1.5.0 only.                                                                                                                                                                     |
| Inference endpoint controller                  | Enabled in the cluster configuration.                                                                                                                                                                                    |
| Endpoint picker image                          | `registry.k8s.io/gateway-api-inference-extension/epp:v1.5.0`                                                                                                                                                             |

## Choose a Gateway Controller

NVIDIA Run:ai uses one Gateway for all workloads, so the Gateway controller that you choose serves every route of the cluster, not only inference. For load-aware routing, the controller must support the Inference Extension `InferencePool` resource. Choose the controller before you install it. Replacing a controller later affects all routes of the cluster.

The Gateway API page installs KGateway v2.2.1 as an example. That version does not support load-aware routing. If you plan to use load-aware routing, install one of the controllers in [Supported Gateway Controllers](#supported-gateway-controllers) instead, and set `gatewayClassName` in the Gateway to the class of that controller. Follow [Kubernetes Gateway API](kubernetes-gateway-api.md) for the Gateway API CRDs, the Gateway itself, and the setting that points NVIDIA Run:ai at the Gateway.

The following example installs agentgateway v1.5.0:

```bash
helm upgrade -i agentgateway-crds oci://cr.agentgateway.dev/charts/agentgateway-crds \
  --version v1.5.0 -n agentgateway-system --create-namespace

helm upgrade -i agentgateway oci://cr.agentgateway.dev/charts/agentgateway \
  --version v1.5.0 -n agentgateway-system \
  --set inferenceExtension.enabled=true
```

To check the installation, run the following commands. The first shows the class as accepted, and the second shows the version:

```bash
kubectl get gatewayclass
helm list -n agentgateway-system
```

If the Gateway controller is missing or does not support the Inference Extension, a workload with load-aware routing is created, but its endpoint does not become ready.

### Supported Gateway Controllers

The following table lists the Gateway controllers and versions that support load-aware routing:

| Gateway controller                  | Version            | Support       | Notes                                                                                                                                      |
| ----------------------------------- | ------------------ | ------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| agentgateway                        | v1.5.0             | Supported     | Version v1.0.0 is not supported.                                                                                                           |
| NGINX Gateway Fabric                | 2.9.2              | Supported     | Does not apply the 300 s request timeout of the route.                                                                                     |
| Envoy Gateway with Envoy AI Gateway | v1.10.1 and v1.3.0 | Supported     | Install the Envoy AI Gateway chart before Envoy Gateway, and create the GatewayClass manually. Envoy Gateway alone is not supported.      |
| Istio                               | 1.32.2             | Supported     |                                                                                                                                            |
| Higress                             | 2.2.8              | Supported     |                                                                                                                                            |
| KGateway                            | v2.1.x             | Supported     | Deprecated.                                                                                                                                |
| KGateway                            | v2.2.0 and later   | Not supported | Requests return a 500 error.                                                                                                               |

## Install the Inference Extension CRDs

The Gateway API Inference Extension defines the resources that the endpoint picker uses. Install its CRDs:

```bash
kubectl apply --server-side -f https://github.com/kubernetes-sigs/gateway-api-inference-extension/releases/download/v1.5.0/manifests.yaml
```

To check the installation, run:

```bash
kubectl get crd inferencepools.inference.networking.k8s.io inferenceobjectives.inference.networking.x-k8s.io inferencemodelrewrites.inference.networking.x-k8s.io
```

The endpoint picker needs the `InferenceObjective` and `InferenceModelRewrite` CRDs, although users never create them. If the CRDs are missing, the inference endpoint controller is not ready, and the cluster rejects a new workload with load-aware routing. The status of the `RunaiConfig` resource shows the reason, for example `Required API InferencePool (inference.networking.k8s.io/v1) is not installed`.

## Enable the Inference Endpoint Controller

The inference endpoint controller creates the routing objects for each workload. It is off by default. To turn it on, update the cluster configuration:

```bash
helm upgrade runai-cluster -n runai runai/runai-cluster \
  --reuse-values \
  --set clusterConfig.inference-endpoint-controller.enabled=true
```

To check the controller, run the following commands. The first shows all replicas available. The second shows `"ready":true`, or the reasons when the controller is not ready:

```bash
kubectl get deployment inference-endpoint-controller -n runai
kubectl get runaiconfig runai -n runai -o jsonpath='{.status.operands.inference-endpoint-controller}'
```

If the controller is off, the cluster rejects a new workload with load-aware routing and returns `load-aware routing is not available on this cluster`. If Prometheus does not run in the `runai` namespace, also set `metricsScrapeNamespace` under `inference-endpoint-controller`. For both settings, refer to [Advanced Cluster Configurations](../cluster-config.md).

## Make the Images Available

The nodes pull the endpoint picker image `registry.k8s.io/gateway-api-inference-extension/epp:v1.5.0`. This image does not follow the image registry setting of NVIDIA Run:ai. On an air-gapped cluster, make the image available to the nodes.

For a protected endpoint, the endpoint picker pod also runs an Envoy container, `docker.io/envoyproxy/envoy:distroless-v1.33.2`, on port 8081. Make this image available to the nodes as well. The network policy of the pod accepts traffic on port 8081 only from the authorization proxy, so the cluster needs a CNI that enforces `NetworkPolicy`. Make sure that no other policy opens port 8081.

After the first workload with load-aware routing is created, check the endpoint picker. The first command shows a running pod named `inference-<uid>-epp-<suffix>`, and the second shows the endpoint, named `inference-<uid>`:

```bash
kubectl get pods -n <project-namespace>
kubectl get inferenceendpoints -n <project-namespace>
```

If the node cannot pull the image, the endpoint does not become ready and requests to the workload fail.

## Upgrades and Changes on the Cluster

The following table describes what each change does to workloads that use load-aware routing:

| Change                                   | Effect on workloads                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Enable the inference endpoint controller | Running workloads do not change. Only new workloads can use load-aware routing.                                                                                                                                                                                                                                                                                                                                                      |
| Upgrade NVIDIA Run:ai                    | Workloads without load-aware routing do not change. A workload with load-aware routing keeps the weights it was created with. Its endpoint picker restarts only when the upgrade changes its deployment, for example with a new image. The old pod stops before the new one starts, so requests to the workload fail until the new pod is ready. During an upgrade, the feature can be unavailable for a short time until the cluster components finish their rollout. |
| Upgrade a prerequisite                   | Use the versions listed on this page. If an upgrade removes an API version that the cluster needs, the cluster rejects new workloads with load-aware routing.                                                                                                                                                                                                  |
| Disable the inference endpoint controller | Workloads with load-aware routing keep serving, but their routing objects are no longer repaired. The cluster rejects new workloads with load-aware routing.                                                                                                                                                                                                                                                                       |
| Remove the Inference Extension CRDs      | The pool of every workload with load-aware routing is deleted, and these workloads stop serving. Delete those workloads first.                                                                                                                                                                                                                                                                                                       |
| Remove the Gateway controller            | Do not remove it while NVIDIA Run:ai uses its Gateway. It serves all routes, not only inference.                                                                                                                                                                                                                                                                                                                                     |
