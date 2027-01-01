# Inference endpoint controller

## TL;DR

Viper-owned controller that turns an `InferenceEndpoint` into an HTTPRoute,
InferencePool, endpoint-picker Deployment, and NetworkPolicy. Every request to
the endpoint's hostnames goes through the endpoint picker.
The Run:ai operator installs it on the workload cluster, with configurable
image, replicas, resources, affinity, logging, and metrics.

## Installation

The controller is opt-in (`enabled: false` by default): Gateway API and GIE CRDs are
prerequisites the chart does not install, and a cluster without them would report the
operand as not ready.

Install Gateway API v1 CRDs, InferencePool v1, and the GIE v1alpha2
InferenceModelRewrite and InferenceObjective CRDs (the endpoint picker watches
them) on the workload cluster.
The llm-d-router picker (`epp.profile: llm-d-router-v1.1`) watches the same two kinds in the
`llm-d.ai` group instead, and only on a cluster that has those CRDs; it starts without them.
The pinned test manifests are under `test/crds/`. Configure a compatible Gateway
implementation and an existing Gateway before creating an endpoint. These upstream
components are prerequisites; the Run:ai chart installs the Run:ai-owned
InferenceEndpoint CRD through its CRD subchart and CRD upgrader.

Helm passes controller settings through `runai-operator.config`:

```yaml
runai-operator:
  config:
    inference-endpoint-controller:
      enabled: true
      replicas: 2
      image:
        registry: nvcr.io/nvidia/runai
        name: inference-endpoint-controller
        tag: <runai-release-tag>
```

The same controller block is available directly under `RunaiConfig.spec`.
Setting `enabled: false` removes the operator-managed controller resources.
Existing InferenceEndpoints and their children are retained.

The controller's cluster-wide ClusterRole is read-only on child resources and
grants write access only to InferenceEndpoints. Write permissions on the rendered
children (Deployments, Services, ConfigMaps, ServiceAccounts, Roles, RoleBindings,
HTTPRoutes, InferencePools) come from the
`runai-inference-endpoint-controller-project` ClusterRole, which KRM binds in every
project namespace through its project role bindings. The controller renders children
only in namespaces that host InferenceEndpoints, so an endpoint outside a project
namespace is not reconciled.

## Network policy

Every endpoint-picker Deployment gets an ingress-only `NetworkPolicy` named `<endpoint>-epp`
in the endpoint namespace. It admits TCP 9002 (ext_proc) and 9003 (gRPC health) from Pods in
the Gateway namespace, and TCP 9090 (metrics) from Pods in the metrics namespace. Kubelet
probes are not subject to NetworkPolicy. The policy is enforced only where the CNI enforces
NetworkPolicy. Egress is deliberately open: the EPP scrapes model Pods, the API server, and
DNS, and both the API-server address and the CNI behaviour differ per cluster, so an egress
allow-list is a follow-up. The metrics namespace defaults to `runai`, where the platform Prometheus runs; set
`inference-endpoint-controller.metricsScrapeNamespace` in `RunaiConfig` (passed to the
controller as `--metrics-scrape-namespace`) when Prometheus runs elsewhere.

## Protected endpoints

`spec.routing.authProxy` puts an auth proxy in front of the endpoint. The HTTPRoute then sends
every request to `authProxy.serviceRef` instead of the InferencePool. The EPP Pod gets an Envoy
container (`envoyproxy/envoy:distroless-v1.33.2`, the image of the GIE v1.5.0 standalone chart)
on port 8081, exposed on the `<endpoint>-epp` Service: Envoy asks the EPP for a Pod over ext_proc
on localhost and forwards the request to that Pod. The creator of the endpoint runs the proxy and
sets its upstream to `http://<endpoint>-epp.<namespace>.svc.cluster.local:8081`. The NetworkPolicy
admits 8081 only from the Pods that `authProxy.podSelector` selects. NetworkPolicies are additive:
another policy that selects the EPP Pod and allows 8081 lets other Pods skip the proxy, so review
the policies that select the EPP Pod in the endpoint's namespace.

Use `config/samples/inference_v1alpha1_inferenceendpoint.yaml` for the baseline
API, `_tuned.yaml` for scorer weights and `_llm_d_router.yaml` for the llm-d-router picker
(`epp.profile: llm-d-router-v1.1`). The API group remains `inference.platform.run.ai/v1alpha1`.
The controller manages routing resources; it does not create serving workloads.

## Build and validation

| Command | Purpose |
|---|---|
| `make build` | Shared monorepo build, including amd64 and arm64 binaries |
| `make test` | Containerized renderer and controller/envtest suites |
| `make test-dev` | The same suites with local envtest binaries |
| `make lint` | Shared cluster Go lint configuration |
| `make validate` | Regenerate and check API, CRD, and Helm RBAC artifacts |
| `make test-e2e` | Create a disposable Kind cluster and run the smoke suite |
| `make generate manifests copy-crds` | Update deepcopy, CRD, RBAC, and packaged manifests |
| `make format` | Shared Go formatting |
| `make run` | Run against the selected kubeconfig |
| `make docker-build IMG=<image>` | Build the host-architecture binary and a test image; used by the Kind smoke suite |
| `make install` / `make uninstall` | Apply or delete the CRD from `config/crd` on the selected cluster |
| `make deploy IMG=<image>` / `make undeploy` | Apply or delete the standalone test deployment from `config/default` |
| `make build-installer` | Write the `config/default` manifests to `dist/install.yaml` |
| `make controller-gen`, `make kustomize`, `make setup-envtest` | Install the pinned tools into `bin/` |

### Local build (local-dev.sh)

`inference-endpoint-controller` is a runai-cluster Go service (listed in `RC_GO_SERVICES` in
[`local-dev.sh`](../../../local-dev.sh)). `local-dev.sh` builds amd64 only, with the image tag
`0.0.0-dev` that the runai-cluster chart values reference:

```bash
# amd64, what local-dev.sh runs (build_go_service)
make build-go-amd OS=linux ARCH=amd64 DOCKERHUB_PROXY= GITHUB_TOKEN=
docker build --build-arg TARGETARCH=amd64 -t runai-local/inference-endpoint-controller:0.0.0-dev .
```

For an arm64 cluster, build manually. `build-go-arm` sets `GOOS=linux GOARCH=arm64` itself, so
do not pass `OS=` or `ARCH=`:

```bash
# arm64, manual
make build-go-arm DOCKERHUB_PROXY= GITHUB_TOKEN=
docker build --build-arg TARGETARCH=arm64 -t runai-local/inference-endpoint-controller:0.0.0-dev .
```

To rebuild and redeploy only the cluster services, run `./local-dev.sh --skip-build-cp --skip-cluster`
from the repository root.

The normal artifact metadata drives PR/release builds and controller image inventory.
The scoped GitHub workflow adds the Kind smoke test.

`test/testdata/golden/` contains the hand-authored rendering fixtures.
`test/acceptance/` and `hack/e2e.sh` retain the standalone lab acceptance checks;
run them only against a prepared test cluster. `hack/e2e.sh` requires Python 3 with
PyYAML (`python3 -m pip install PyYAML`) to compare embedded YAML by value.
Product E2E scenarios belong in the separate `runai-e2e-internal` repository.

## Current limits

EPP configuration changes replace its single Pod using `Recreate`; this does not
provide EPP high availability. Controller replicas use leader election independently.
EPP and Envoy images and external Gateway components require their own registry/mirror setup;
changing the controller image registry does not rewrite endpoint-picker or Envoy images.

Imported from `NaelAsbi123/inference-networking-controller` at
`253d8fb2ef3f495e4806d13de5d4f6dea631d35f`; research and presentation files remain there.
