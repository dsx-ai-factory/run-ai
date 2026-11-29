# Configure Stale Gang Eviction

Gang-scheduled workloads, such as distributed training and distributed inference workloads, run as a group of pods that must run together. When some of the pods fail or stop while the rest keep running, the gang becomes stale, and the Scheduler evicts the remaining pods after a grace period. During the grace period, the workload's controller can recover the missing pods. You can set a different grace period for an individual workload, or disable stale gang eviction for it.

For how stale gang eviction works, the default behavior, and how administrators set the cluster-wide default grace period, refer to [Stale gang eviction](../scheduling/concepts-and-principles.md#stale-gang-eviction).

## Setting the Grace Period for a Workload

Set the `kai.scheduler/staleness-grace-period` annotation on a workload to override the cluster-wide default grace period for that workload only. The annotation applies to gang-scheduled workloads, for example distributed training and distributed inference workloads.

The following values are supported:

| Value | Behavior |
| --- | --- |
| A duration string, a number followed by a unit (`s`, `m`, or `h`), for example `30s`, `5m`, or `1h` | The grace period for the workload. This value replaces the cluster-wide default. |
| A negative value | Stale gang eviction is disabled for the workload's pod group entirely. |
| An invalid value | The value is ignored, and the cluster-wide default applies. |

If the annotation is not set, the cluster-wide default applies. The annotation does not change the cluster-wide default or the behavior of other workloads.

## Setting the Annotation During Workload Submission

### NVIDIA Run:ai Native Workloads

For native distributed training and distributed inference workloads, the annotation can be set during workload submission using one of the following methods:

* **UI** - Add the annotation under the **annotation(s)** field in the workload's **General settings**. In **Name**, enter `kai.scheduler/staleness-grace-period`. In **Value**, enter the grace period, for example `5m`.
* **CLI** - Set the annotation using the `--annotation` flag, for example `--annotation kai.scheduler/staleness-grace-period=5m`. For the available commands, see the [PyTorch](../../../reference/cli/runai/runai_training_pytorch_submit.md), [MPI](../../../reference/cli/runai/runai_training_mpi_submit.md), and [distributed inference](../../../reference/cli/runai/runai_inference_distributed_submit.md) submit commands.
* **API** - Add the annotation to the annotations of the workload in the request. For the available fields, see the Using API section of [Distributed training](../../../workloads-in-nvidia-run-ai/using-training/distributed-training-models.md#using-api) and [Distributed inference](../../../workloads-in-nvidia-run-ai/using-inference/distributed-inference.md#using-api).

### Supported Workload Types

For [supported workload types](../../../workloads-in-nvidia-run-ai/supported-workload-types/list-of-supported-workload-types.md) submitted with a YAML manifest, add the annotation under `metadata.annotations` in the manifest:

```yaml
metadata:
  annotations:
    kai.scheduler/staleness-grace-period: "1m"
```

Submit the manifest through the UI, API, or CLI. For the steps, see [Submit supported workload types via YAML](../../../workloads-in-nvidia-run-ai/submit-via-yaml.md).
