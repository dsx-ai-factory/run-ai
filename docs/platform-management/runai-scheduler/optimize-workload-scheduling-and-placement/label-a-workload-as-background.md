# Label a Workload as Background

Label a workload as a background workload, such as a health check, diagnostics, or monitoring agent, so that the Scheduler does not count it when it plans resources for AI workloads. The Scheduler runs the workload on resources that no AI workload needs, and evicts it when an AI workload needs those resources. Any workload type can be a background workload, and you label native workloads and supported workload types as described on this page.

For what background workloads are and how to create the project that runs them, refer to [Background workloads](../scheduling/background-workloads.md).

## Label the Workloads

Add the `kai.scheduler/background` label to each workload that should be treated as a background workload, and submit it under the project created for background workloads.

| Field | Value | Notes |
| --- | --- | --- |
| `kai.scheduler/background` | `"true"` | Identifies the workload as a background workload. Set on the workload. |
| Termination grace period (`terminationGracePeriodSeconds`) | `5` | Recommended. Controls how long the workload has to shut down when evicted. The Kubernetes default is 30 seconds. |

The following are handled for you and do not need to be set manually:

* **Project** - Derived from the project the workload is submitted under. There is no need to set a queue name.
* **Scheduler name** - Set automatically by the NVIDIA Run:ai platform.

### NVIDIA Run:ai Native Workloads

For [native NVIDIA Run:ai workloads](../../../workloads-in-nvidia-run-ai/workload-types/workload-types.md), the label can be set during workload submission using one of the following methods:

* **UI** - Under **General** settings, click **+LABEL** in **Set label(s)**. In **Name**, enter `kai.scheduler/background`, and in **Value**, enter `true`
* **API** - Set using the `labels` field, with `kai.scheduler/background` as the `name` and `true` as the `value`
* **CLI** - Set using the `--label` flag, for example `--label kai.scheduler/background=true`

### Supported Workload Types

For [supported workload types](../../../workloads-in-nvidia-run-ai/supported-workload-types/list-of-supported-workload-types.md) submitted with a YAML manifest, add the label to your YAML manifest under the `metadata.labels` section of your workload definition:

```yaml
metadata:
  labels:
    kai.scheduler/background: "true"
spec:
  terminationGracePeriodSeconds: 5
```
