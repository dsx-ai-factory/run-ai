# Configuring NVIDIA MIG Profiles

NVIDIA’s Multi-Instance GPU (MIG) enables splitting a GPU into multiple logical GPU devices, each with its own memory and compute portion of the physical GPU.

NVIDIA provides two MIG strategies:

* **Single** - A GPU can be divided evenly. This means all MIG profiles are the same.
* **Mixed** - A GPU can be divided into different profiles.

The NVIDIA Run:ai platform supports running workloads using NVIDIA MIG. Administrators can set the Kubernetes nodes to their preferred MIG strategy and configure the appropriate MIG profiles for researchers and MLOPS engineers to use.

This guide explains how to configure MIG in each strategy to [submit workloads](../../../workloads-in-nvidia-run-ai/workloads.md). It also outlines the individual implications of each strategy and best practices for administrators.

<Note>

**Note**

* Starting from v2.19, Dynamic MIG feature began a [deprecation process](https://docs.run.ai/v2.19/home/whats-new-2-19/#dynamic-mig-deprecation) and is now no longer supported. With Dynamic MIG, the NVIDIA Run:ai platform automatically configured MIG profiles according to on-demand user requests for different MIG profiles or memory fractions.
* GPU fractions and memory fractions are not supported with MIG profiles.
* Single strategy supports both NVIDIA Run:ai and third-party workloads. Using mixed strategy can only be done using third-party workloads. For more details on NVIDIA Run:ai and third-party workloads, see [Introduction to workloads](../../../workloads-in-nvidia-run-ai/introduction-to-workloads.md).

</Note>

## Before You Start

To use MIG single and mixed strategy effectively, make sure to familiarize yourself with the following NVIDIA resources:

* [NVIDIA Multi-Instance GPU](https://www.nvidia.com/en-eu/technologies/multi-instance-gpu/)
* [MIG User Guide](https://docs.nvidia.com/datacenter/tesla/mig-user-guide/index.html)
* [GPU Operator with MIG](https://docs.nvidia.com/datacenter/cloud-native/gpu-operator/latest/gpu-operator-mig.html)

## Configuring Single MIG Strategy

When deploying MIG using single strategy, all GPUs within a [node](../../aiinitiatives/resources/nodes.md) are configured with the same profile. For example, a node might have GPUs configured with 3 MIG slices of profile type 2g.20gb, or 7 MIG slices of profile 1g.10gb. With this strategy, MIG profiles are displayed as whole GPU devices by CUDA.

The NVIDIA Run:ai platform discovers these MIG profiles as whole GPU devices as well, ensuring MIG devices are transparent to the end-user (practitioner). For example, a node that consists of 8 physical GPUs split into MIG slices, 3×2g20gb slices each, is discovered by the NVIDIA Run:ai platform as a node with 24 GPU devices.

Users can submit workloads by requesting a specific number of GPU devices (X GPU) and NVIDIA Run:ai will allocate X MIG slices (logical devices). The NVIDIA Run:ai platform deducts X GPUs from the workload’s [Project quota](../organization/projects.md), regardless of whether this ‘logical GPU’ represents 1/3 of a physical GPU device or 1/7 of a physical GPU device.

The resource request does not name a MIG profile. To run on a specific profile, select the nodes by their `nvidia.com/gpu.product` label, which includes a `-MIG-<profile>` suffix in single strategy, or submit to a [node pool](../../aiinitiatives/resources/node-pools.md) defined on that label. For example:

```yaml
spec:
  nodeSelector:
    nvidia.com/gpu.product: A100-SXM4-40GB-MIG-3g.20gb
  containers:
    - name: example-container
      resources:
        limits:
          nvidia.com/gpu: 1
```

## Configuring Mixed MIG Strategy

When deploying MIG using mixed strategy, each GPU in a [node](../../aiinitiatives/resources/nodes.md) can be configured with a different combination of MIG profiles such as 2×2g.20gb and 3×1g.10gb. For details on supported combinations per GPU type, refer to [Supported MIG Profiles](https://docs.nvidia.com/datacenter/tesla/mig-user-guide/index.html#supported-mig-profiles).

In mixed strategy, physical GPU devices continue to be displayed as physical GPU devices by CUDA, and each MIG profile is shown individually. The NVIDIA Run:ai platform identifies the physical GPU devices normally, however, MIG profiles are not visible in the UI or node APIs.

When submitting third-party workloads with this strategy, the user should explicitly request the exact MIG profile as a container resource named `nvidia.com/mig-<profile>` (for example, `nvidia.com/mig-3g.20gb`). The NVIDIA Run:ai [Scheduler](../../runai-scheduler/scheduling/how-the-scheduler-works.md) finds a node that can provide this specific profile and binds it to the workload.

For example:

```yaml
spec:
  containers:
    - name: example-container
      resources:
        limits:
          nvidia.com/mig-3g.20gb: 1
```

In mixed strategy, the `nvidia.com/gpu.product` node label holds the GPU model alone, so it cannot be used to select a MIG profile.

A third-party workload submitted with a MIG profile of type Xg.Ygb (e.g. 3g.40gb or 2g.20gb) is considered as consuming X GPUs. These X GPUs will be deducted from the workload’s project quota of GPUs. For example, a 3g.40gb profile deducts 3 GPUs from the associated Project’s quota, while 2g.20gb deducts 2 GPUs from the associated Project’s quota. This is done to maintain a logical ratio according to the characteristics of the MIG profile.

## Nodes with Different MIG Configurations

MIG profiles are configured per node, so the nodes of one cluster can hold different profiles or have MIG disabled. The [MIG strategy](https://docs.nvidia.com/datacenter/cloud-native/gpu-operator/latest/gpu-operator-mig.html), however, is set by the NVIDIA GPU Operator for the whole cluster, and it determines how a workload requests GPUs on each node:

| Cluster strategy | Node or GPU configuration | Resource to request |
| --- | --- | --- |
| Single | All GPUs on the node have the same MIG profile | `nvidia.com/gpu`, and select the profile with the `nvidia.com/gpu.product` label |
| Single | MIG disabled on the node | `nvidia.com/gpu` |
| Mixed | GPU with MIG enabled | `nvidia.com/mig-<profile>` |
| Mixed | GPU with MIG disabled | `nvidia.com/gpu` |

In single strategy, a `nvidia.com/gpu` request that does not select nodes by label or node pool can be scheduled on either a full GPU or a MIG slice. A node that combines different profiles, or GPUs with MIG enabled and disabled, is not valid in single strategy (its `nvidia.com/gpu.product` label ends in `-MIG-INVALID`). Such a layout requires mixed strategy.

## Best Practices for Administrators

### Single Strategy

* Configure proper and uniform sizes of MIG slices (profiles) across all GPUs within a node.
* Set the same MIG profiles on all nodes of a single [node pool](../../aiinitiatives/resources/node-pools.md).
* Create separate node pools with different MIG profile configurations allowing users to select the pool that best matches their workloads’ needs.
* Ensure Project quotas are allocated according to the MIG profile sizes.

### Mixed Strategy

* Use mixed strategy with workloads that require diverse resources. Make sure to evaluate the workload requirements and plan accordingly.
* Configure individual MIG profiles on each node by using a limited set of MIG profile combinations to minimize complexity. Make sure to evaluate your requirements and node configurations.
* Ensure Project quotas are allocated according to the MIG profile sizes.

<Note>

**Note**

Since MIG slices are a fixed size, once configured, changing MIG profiles requires administrative intervention.

</Note>
