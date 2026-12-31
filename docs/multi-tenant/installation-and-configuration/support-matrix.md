---
---

# Support Matrix

The support matrix outlines the verified compatibility standards for NVIDIA Run:ai multi-tenant v3.1, and applies whether you install the control plane using [Guided Installation](installation/guided-installation/README.md) or [Manual Helm](installation/install-using-helm/preparations.md). To ensure a stable and performant deployment, all infrastructure components, including Kubernetes/OpenShift distributions, NVIDIA Operators, and specialized frameworks, must align with the versions specified below. Use this matrix as a validation checklist prior to performing new installations or upgrades. Once you've confirmed your versions, continue to [System Requirements](system-requirements/README.md) to prepare your control plane and tenant cluster infrastructure.

## Operator and Framework Versions <a href="#operator-and-framework-versions" id="operator-and-framework-versions"></a>

<Note>

**Note**

The component versions listed in these tables were tested and validated with the corresponding NVIDIA Run:ai release and were supported at the time of release. Subsequent infrastructure changes or components reaching end of support may affect compliance with this support matrix. Verify that each component is still supported and upgrade any components that have reached end of support.

</Note>

### Prerequisites

The following apply to each tenant cluster.

| Component                            | Supported Versions   |
| ------------------------------------- | -------------------- |
| NVIDIA GPU Operator<sup>1</sup>       | 26.3 - 26.7.3        |
| NVIDIA DRA driver<sup>2</sup>         | 0.5.x                 |
| NVIDIA Network Operator               | 26.7 - 26.10         |
| Prometheus / Kube‑Prometheus Stack    | 3.13.1 / 88.6.5 and above |

<sup>1</sup> GPU Operator 26.7.1 or later is required to use GPU fractions, alongside CUDA driver r615 or later. GPU Operator 26.7.1 does not default to CUDA driver r615, so the driver version must be set explicitly. See [GPU Memory Fractions](../../platform-management/runai-scheduler/resource-optimization/memory-fractions.md#prerequisites).

<sup>2</sup> Applies to a separately installed DRA driver, used when the GPU Operator runs in `ClusterPolicy` mode (the default). With GPU Operator 26.7 in `GPUCluster` mode, the GPU Operator deploys the DRA driver itself. See [NVIDIA Dynamic Resource Allocation (DRA) Driver](installation/guided-installation/prerequisites-and-features.md#nvidia-dynamic-resource-allocation-dra-driver).

### Features

The following apply to each tenant cluster.

| Component                            | Supported Versions   |
| ------------------------------------- | -------------------- |
| Knative Serving<sup>3</sup>                | 1.21 - 1.23          |
| Kubeflow Training Operator            | 1.9.4                |
| MPI Operator                          | 0.6.0 - 0.8.2         |
| Leader-Worker Set (LWS)               | 0.7.0 - 0.10.0       |
| NIM Operator                          | 3.1.x                |
| Dynamo Operator                        | 1.5.x                |
| Snapshot                              | 0.3.0 or later       |

<sup>3</sup> On OpenShift, Knative is installed through the OpenShift Serverless operator, which supports Knative 1.17 only.

## Third-Party Service Versions

Each NVIDIA Run:ai release is tested and validated against a single minor version of each dependency.

| Component    | Deployed On                | Supported Version |
| ------------ | --------------------------- | ----------------- |
| Keycloak     | NVIDIA Run:ai control plane | 26.6              |
| PostgreSQL (built-in)  | NVIDIA Run:ai control plane | 16                |
| PostgreSQL (external)  | Customer-managed            | 16, 17\*, 18\*    |
| Traefik      | NVIDIA Run:ai control plane | 3.7               |
| NATS         | NVIDIA Run:ai control plane | 2.11.8            |
| Valkey       | NVIDIA Run:ai cluster       | 9.0.4             |
| oauth2-proxy | NVIDIA Run:ai cluster       | 7.15.4            |
| git-sync     | NVIDIA Run:ai cluster       | 4.7.0             |

\* New NVIDIA Run:ai installations only. Upgrading an existing installation to this version is not supported.

## Supported NVIDIA GPUs

NVIDIA Run:ai multi-tenant v3.1 is compatible with all Data Center GPUs supported by the NVIDIA GPU Operator. Hardware compatibility is determined by the specific version of the GPU Operator deployed within each tenant cluster.

* Supported operator range - NVIDIA Run:ai multi-tenant v3.1 supports GPU Operator versions 26.3 through 26.7.3.
* Hardware verification - To confirm if a specific GPU model is supported, please cross-reference your Operator version with the [Supported NVIDIA Data Center GPUs and Systems](https://docs.nvidia.com/datacenter/cloud-native/gpu-operator/latest/platform-support.html#supported-nvidia-data-center-gpus-and-systems) documentation.

<Note>

**Note**

* NVIDIA DGX Spark, NVIDIA Jetson and workstations are not supported.
* vGPU is not supported. NVIDIA Run:ai currently supports GPU passthrough only.

</Note>

## NVIDIA Run:ai Compatible Distributions

NVIDIA Run:ai multi-tenant v3.1 supports a wide range of Kubernetes distributions across on-premises, hybrid, and public cloud environments. Use the table below to verify version requirements for your specific platform.

<Note>

**Note**

Red Hat OpenShift applies to tenant clusters. The NVIDIA Run:ai control plane runs on Kubernetes.

</Note>

| Orchestration Platform                 | Versions                         | Engine     | x86       | ARM       |
| -------------------------------------- | -------------------------------- | ---------- | --------- | --------- |
| Upstream Kubernetes                    | 1.35 - 1.38                      | Containerd | Supported | Supported |
| Red Hat OpenShift<sup>4</sup>          | 4.20 - 5.0                       | CRI-O      | Supported | Supported |
| Amazon Elastic Kubernetes Service (EKS) | Based on the upstream Kubernetes | Containerd | Supported | Supported |
| Google Kubernetes Engine (GKE)         | Based on the upstream Kubernetes | Containerd | Supported | Supported |
| Azure Kubernetes Service (AKS)         | Based on the upstream Kubernetes | Containerd | Supported | Supported |
| Oracle Kubernetes Engine (OKE)         | Based on the upstream Kubernetes | Containerd | Supported | Supported |
| Rancher Kubernetes Engine 2 (RKE2)     | Based on the upstream Kubernetes | Containerd | Supported | Supported |

<sup>4</sup> The NVIDIA Network Operator is not available on OpenShift 5.0.

## Supported Network Configurations

NVIDIA Run:ai supports IPv4-only and IPv6-only (single-stack) Kubernetes clusters. The installation steps are the same for both.

| Network configuration | Support status |
| --------------------- | -------------- |
| IPv4-only             | Supported      |
| IPv6-only             | Supported      |
| Dual-stack            | Not tested     |

NVIDIA Run:ai detects the IP family of each node automatically. No IPv6-specific configuration is needed, and on nodes where IPv6 is disabled in the kernel, components listen on IPv4 only. To restrict traffic to one IP family, use your infrastructure (for example, a NetworkPolicy or a firewall rule).

On IPv6-only clusters, the frameworks and integrations you run as workloads (for example, vLLM, NVIDIA NIM, or NVIDIA Dynamo) must also support IPv6. Check each framework's own documentation.

On IPv6-only clusters, the prerequisites and features you install must also support IPv6. See Prerequisites and Features for [Guided Installation](installation/guided-installation/prerequisites-and-features.md) or [Manual Helm](installation/install-using-helm/prerequisites-and-features.md).

<Note>

**Note**

The control plane cluster and all tenant clusters must use the same IP family.

</Note>
