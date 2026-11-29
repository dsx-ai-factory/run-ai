# Overview

NVIDIA Run:ai supports a broad range of workloads from the ML and Kubernetes ecosystem, in addition to its native workloads. These supported workload types are already registered in the platform and ready to use. NVIDIA Run:ai manages them through Karta, so they receive the same scheduling, orchestration, and monitoring capabilities as native workloads. Administrators can also register new workload types.

## Use Cases

* **Run existing ML and Kubernetes workloads** - Submit workloads from the tools your teams already use, such as Kubeflow, Ray, and Tekton, without moving them to a native workload type.
* **Deploy NVIDIA inference frameworks** - Run NVIDIA NIM Services and NVIDIA Dynamo deployments under the same scheduler as the rest of your workloads.
* **Run distributed workloads** - Run workloads such as MPIJob, RayCluster, and LeaderWorkerSet on shared GPU infrastructure.
* **Bring in workloads submitted outside the platform** - Workloads submitted directly to the cluster, for example with `kubectl` or Helm charts, are scheduled and monitored by NVIDIA Run:ai.
* **Support new frameworks** - Register workload types that are not yet supported, without platform updates or code changes.

## Key Features and Capabilities

Feature availability differs by workload type. For a breakdown of the capabilities that each workload type supports, refer to [Supported features](../workload-types/supported-features.md).

* **Pre-registered workload types** - Workload types from NVIDIA, Kubernetes, Kubeflow, Ray, Tekton, Slinky, and other frameworks are available without additional registration. Refer to [Supported workload types](list-of-supported-workload-types.md) for the full list.
* **Scheduling and monitoring** - Supported workload types are scheduled by the NVIDIA Run:ai Scheduler, appear in the Workloads table, and are monitored in the same way as native workloads.
* **Policies and access control** - Workload policies and role-based access control apply to supported workload types. Workload templates and workload assets are not available for them.
* **Default categories** - Each workload type belongs to a Build, Train, or Deploy category by default. The category determines the default priority and preemptibility. Administrators can change the default mapping. Refer to [Workload priority and preemption](../../platform-management/runai-scheduler/scheduling/workload-priority-control.md).
* **Submission with YAML** - Submit a Kubernetes YAML manifest from the NVIDIA Run:ai UI, or submit it outside of NVIDIA Run:ai, for example with `kubectl`.
* **Scheduling and placement configuration** - Set priority and preemptibility, GPU memory fractions and compute mode, topology-aware placement, GB200 NVL72 placement, and Spectrum-X networking in the YAML manifest. Segment-based placement is supported for PyTorchJob and LeaderWorkerSet. See [Optimize Workload Scheduling and Placement](../../platform-management/runai-scheduler/optimize-workload-scheduling-and-placement/README.md).
* **Extensibility with Karta** - Administrators register new workload types by defining how NVIDIA Run:ai interprets the workload structure, maps its status for monitoring, and applies optimization instructions such as gang scheduling.

## Getting Started

Start with the [list of supported workload types](list-of-supported-workload-types.md) to see which types are registered and their defaults, and then [submit one via YAML](../submit-via-yaml.md). If your teams use a framework that is not registered yet, administrators can add it by [extending workload support with Karta](extending-workload-support/README.md).

To see a supported workload type running from start to finish, follow the tutorials for [NVIDIA Dynamo aggregated inference](../tutorials/inference-tutorials/aggregated-dynamo.md), [NVIDIA Dynamo disaggregated inference](../tutorials/inference-tutorials/disaggregated-dynamo.md), or [model-free NIM service deployment](../tutorials/inference-tutorials/nim-service.md).
