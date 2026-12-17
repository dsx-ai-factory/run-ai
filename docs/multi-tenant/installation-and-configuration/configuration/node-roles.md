# Node Roles

This guide explains how to designate specific node roles in a Kubernetes cluster to ensure optimal performance and reliability in production deployments.

For optimal performance in production clusters, it is essential to avoid extensive CPU usage on GPU nodes where possible. This can be done by ensuring the following:

* NVIDIA Run:ai system-level services run on dedicated CPU-only nodes.
* Workloads that do not request GPU resources (e.g. Machine Learning jobs) are executed on CPU-only nodes.

NVIDIA Run:ai services are scheduled on the defined node roles by applying [Kubernetes Node Affinity](https://kubernetes.io/docs/concepts/scheduling-eviction/assign-pod-node/#affinity-and-anti-affinity) using node labels .

## Configure Node Roles

The following node roles can be configured on the cluster:

* **System node:** Reserved for NVIDIA Run:ai system-level services.
* **GPU Worker node:** Dedicated for GPU-based workloads.
* **CPU Worker node:** Used for CPU-only workloads.

### System Nodes

NVIDIA Run:ai system nodes run system-level services required to operate. This can be done via [Kubectl](https://kubernetes.io/docs/reference/kubectl/).

By default, NVIDIA Run:ai applies a node affinity rule to prefer nodes that are labeled with `node-role.kubernetes.io/runai-system` for system services scheduling. You can modify the default node affinity rule by:

* Editing the `global.affinity` configuration parameter as detailed in [Advanced cluster configurations](cluster-config.md).
* Editing the `global.affinity` configuration as detailed in [Advanced control plane configurations](control-plane-config.md) for self-hosted deployments.

To set a system role for a node in your Kubernetes cluster using Kubectl, follow these steps:

1. Use the `kubectl get nodes` command to list all the nodes in your cluster and identify the name of the node you want to modify.
2. Add the role with `=true`, or remove the role label with a trailing `-`.

    ```bash
    kubectl label nodes <node-name> node-role.kubernetes.io/runai-system=true
    kubectl label nodes <node-name> node-role.kubernetes.io/runai-system-
    ```

<Note>

**Note**

* To ensure [high availability](../../../installation-and-configuration/operations/high-availability.md) and prevent a single point of failure, it is recommended to configure at least three system nodes in your cluster.
* By default, Kubernetes master nodes are configured to prevent workloads from running on them as a best-practice measure to safeguard control plane stability. While this restriction is generally recommended, certain NVIDIA reference architectures allow adding tolerations to the NVIDIA Run:ai deployment so critical system services can run on these nodes.

</Note>

### Worker Nodes

NVIDIA Run:ai worker nodes run user-submitted workloads and system-level [DaemonSets](https://kubernetes.io/docs/concepts/workloads/controllers/daemonset/) required to operate. This can be managed via [Kubectl](https://kubernetes.io/docs/reference/kubectl/).

By default (`restrictScheduling: false`), KAI Scheduler uses advertised GPU capacity to place GPU workloads. Nodes advertise this capacity through the NVIDIA device plugin or through Dynamic Resource Allocation (DRA) `ResourceSlice` objects. The NVIDIA GPU Operator sets `nvidia.com/gpu.present=true` when Node Feature Discovery detects NVIDIA GPUs. GPU fractioning uses this label to select nodes for its DaemonSets.

Set `clusterConfig.global.nodeAffinity.restrictScheduling` to `true` in the [Advanced cluster configurations](cluster-config.md) to restrict scheduling by worker role. KAI Scheduler enforces worker roles directly in its node filter, independently of any node affinity configured on the workload pod.

* GPU workloads require nodes with the `node-role.kubernetes.io/runai-gpu-worker` label.
* CPU-only workloads require nodes with the `node-role.kubernetes.io/runai-cpu-worker` label.

Apply the GPU worker label to every GPU node you want KAI Scheduler to use, including nodes managed through a `GPUCluster` resource for DRA. KAI Scheduler excludes GPU capacity on nodes without that label.

To set a worker role for a node in your Kubernetes cluster using Kubectl, follow these steps:

1. Validate the `clusterConfig.global.nodeAffinity.restrictScheduling` is set to true in the [advanced cluster configurations](cluster-config.md).
2. Use the `kubectl get nodes` command to list all the nodes in your cluster and identify the name of the node you want to modify.
3. Add the worker role with `=true`, or remove the role label with a trailing `-`. KAI Scheduler checks whether the label key exists, so a value of `false` leaves the role active.

    ```bash
    # Add a GPU or CPU worker role.
    kubectl label nodes <node-name> node-role.kubernetes.io/runai-gpu-worker=true
    kubectl label nodes <node-name> node-role.kubernetes.io/runai-cpu-worker=true

    # Remove a GPU or CPU worker role.
    kubectl label nodes <node-name> node-role.kubernetes.io/runai-gpu-worker-
    kubectl label nodes <node-name> node-role.kubernetes.io/runai-cpu-worker-
    ```
