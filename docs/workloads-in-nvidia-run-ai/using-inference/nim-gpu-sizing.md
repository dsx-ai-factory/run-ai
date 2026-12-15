# GPU Sizing Recommendations for NVIDIA NIM

GPU sizing recommendations tell you how much GPU a NVIDIA NIM model needs on the GPUs installed in your cluster. For a NIM image and tag, NVIDIA Run:ai returns, for each GPU type in the cluster, the smallest GPU allocation that fits the model, or the reason why no allocation fits. Each recommendation is derived from the minimum GPU memory that the model needs to start. This page explains what a recommendation is, how it is calculated, and how to read and apply it.

## What a Recommendation Is

A recommendation is a starting point for the compute resources of an inference workload. It answers one question: what is the smallest GPU allocation on which this model can start, on each GPU type that exists in this cluster?

The recommendation is based on the minimum GPU memory that the model needs to start. It is not production sizing. Long contexts or many concurrent requests may need more GPU memory than the recommendation.

A recommendation does not check:

* Throughput, latency, or the number of replicas that your workload needs.
* Whether the model performs well enough for your latency or throughput goals.
* Whether the GPUs are free right now or whether your project has quota for them. The calculation uses the GPUs installed in the cluster, not the GPUs currently available.
* Whether the model can run across more than one node. Only profiles that fit on a single node are considered.

A recommendation is available for NVIDIA NIM images from the NGC catalog, in the form `nvcr.io/nim/<organization>/<model>`, together with an image tag. It is not available for models selected from Hugging Face or for images from other registries.

## When to Use It

Use a recommendation when you deploy a NVIDIA NIM model and need to decide the GPU type, the number of GPU devices per pod, and whether to use a whole GPU or a share of one. A recommendation is most useful when the cluster has more than one GPU type, or when you want to avoid reserving a whole GPU for a model that needs only part of it. See [GPU memory fractions](../../platform-management/runai-scheduler/resource-optimization/memory-fractions.md) for how GPU memory shares work.

## What the Minimum GPU Memory Represents

The minimum GPU memory of a model is the sum of the following parts:

```text
minimum GPU memory = model weights + KV cache + runtime overhead
```

* **Model weights** - The number of parameters multiplied by the bytes per parameter. The bytes per parameter depend on the precision: about 2 bytes for BF16, 1 byte for FP8, and 0.5 bytes for 4-bit.
* **KV cache** - The memory for the attention keys and values. It grows with the context length and the number of concurrent requests.
* **Runtime overhead** - The memory for activations, CUDA graphs, and engine buffers, typically a few GB.

NVIDIA Run:ai does not calculate these parts. NVIDIA publishes the total for each NIM profile, so the precision and the tensor parallel size of a profile change the number. NVIDIA Run:ai reads the published value from the NGC metadata for the exact image and tag, and caches the metadata for 15 minutes. For the per-GPU minimum of each precision and tensor parallel size, see [Model Profiles and Selection](https://docs.nvidia.com/nim/large-language-models/latest/deployment/model-profiles-and-selection.html) and the [Support Matrix for NIMs](https://docs.nvidia.com/nim/large-language-models/latest/support-matrix.html).

## How a Recommendation Is Calculated

The inputs are the cluster, the NIM image in the form `nvcr.io/nim/<organization>/<model>` without a tag, and the exact image tag. The GPU type is optional. When it is omitted, NVIDIA Run:ai evaluates every GPU type in the cluster. The precision is not an input. The result reports the precision and the inference backend of the selected profile.

NVIDIA Run:ai calculates a recommendation in five steps:

1. **Read the GPU inventory of the cluster.** For each GPU type, NVIDIA Run:ai reads the GPU memory per device and the largest number of GPUs on a single node.
2. **Read the profiles that NVIDIA publishes for the model.** A NIM profile describes one way to run the model, for example a precision and an inference backend. NVIDIA Run:ai reads the profiles that NGC publishes for the exact image and tag, including the minimum GPU memory per device of each profile.
3. **Keep the profiles that can run on the cluster.** A profile is kept when all of the following are true:
   * It does not depend on a specific GPU model.
   * It states a tensor parallel size and a pipeline parallel size, and a minimum GPU memory per device greater than zero.
   * The number of GPUs it needs, which is the tensor parallel size multiplied by the pipeline parallel size, fits on one node of the cluster.
   * Its minimum GPU memory per device is not larger than the memory of one GPU of that type.
4. **Select one profile.** NVIDIA Run:ai selects the profile that needs the fewest GPUs. If profiles are tied, it selects the one with the lowest minimum GPU memory, and then the lowest profile ID.
5. **Convert the profile into a GPU allocation.** See [Whole GPU or Share of a GPU](#whole-gpu-or-share-of-a-gpu).

NVIDIA Run:ai repeats the calculation for each GPU type, and for each GPU memory size within a GPU type, so a cluster with several GPU types receives several results.

## Whole GPU or Share of a GPU

The allocation depends on the number of GPUs that the selected profile needs:

* **More than one GPU** - The recommendation is whole GPUs. It states the number of GPU devices, and each device is given its full memory.
* **One GPU** - NVIDIA Run:ai compares the minimum GPU memory of the profile with the memory of the GPU:
  * If the minimum is at or above the whole GPU cutoff, the recommendation is one whole GPU. Sharing a GPU would leave too little memory unused to be worth it.
  * If the minimum is below the cutoff, the recommendation is a GPU memory request equal to the published minimum. The workload can then share the GPU with other workloads.

The whole GPU cutoff is 90% of the GPU memory by default. For example, a model whose minimum is 72 GB on an 80 GB GPU is at the 90% cutoff and receives a whole GPU. A model whose minimum is 40 GB on the same GPU is below the cutoff and receives a GPU memory request of 40 GB.

Your administrator can change the cutoff to a value from 1 to 100 with the Helm value `catalogService.config.wholeGPUCutoffPercent`. If the value is not set, the default of 90% applies. The cutoff is a sharing policy, not runtime headroom for the model. It changes only how much GPU memory is allocated. It never changes which profile is selected or the published minimum.

## How to Read a Recommendation

Each result describes one GPU type. A result contains the following information:

| Field | Description |
| --- | --- |
| Status | `recommended` when an allocation was found, or `no_recommendation` when it was not. |
| Reason | For `no_recommendation`, the reason why no allocation was found. |
| GPU memory capacity | The memory of one GPU of this type, in bytes. |
| Minimum GPU memory per device | The minimum that the selected profile needs on each GPU to start the model, in decimal GB. |
| Profile | The ID of the selected profile, with its precision, inference backend, tensor parallel size, and pipeline parallel size. |
| Recommendation | The allocation type, the number of GPU devices, and the GPU memory per device, in bytes. The allocation type is `gpu_count` for whole GPUs or `gpu_memory` for a share of a GPU. |

When the allocation type is `gpu_count`, request that number of GPU devices without GPU fractioning. When the allocation type is `gpu_memory`, request one GPU device with a GPU memory request equal to the recommended value.

## When There Is No Recommendation

A result has the status `no_recommendation` for one of the following reasons:

* The cluster does not report the GPU memory of this GPU type.
* The cluster does not report the largest number of GPUs per node for this GPU type.
* No published profile fits. Every profile is tied to a specific GPU model, lacks the parallel sizes or the memory minimum, needs more GPUs than one node has, or needs more memory per device than the GPU has. NGC also returns no profiles when it does not publish metadata for the image and tag.
* The whole GPU cutoff is not valid.

A cluster that has no GPUs returns an empty list of results.

A request fails with an error when the cluster ID, image, or tag is not valid, or when you request a GPU type that the cluster does not report. Image and tag errors are also returned when the image is not an untagged `nvcr.io/nim/<organization>/<model>` reference. When NGC cannot be reached, the request fails with a 503 error.

## Limitations

* The recommendation is the minimum GPU memory to start the model, based on the profiles that NVIDIA publishes. It is not a measurement on your cluster, and it is not performance or production sizing. Long contexts or heavy concurrency may need more GPU memory.
* The calculation uses installed capacity. A recommended GPU type or size may not be available to your project at the time you submit the workload.
* NGC does not refresh the metadata of the `latest` tag, so a recommendation for `latest` may be out of date. When an image has no tag, the UI requests a recommendation for `latest`. Use an exact image tag to get a current recommendation.
* In the UI, a recommendation is shown only when the project can use it. The form checks the node pools of the project, the workload policy, and whether the cluster supports GPU fractions across multiple devices.
* Multi-node layouts are not considered. Only single-node profiles are evaluated.
* Images outside the public `nvcr.io/nim` registry, Hugging Face models, and custom images do not receive a recommendation.
* The recommendation does not check whether the model is supported on the GPU model.

## Applying a Recommendation to a Workload

Recommendations apply to inference workloads that use NVIDIA NIM, as described in [Deploy Inference Workloads with NVIDIA NIM](nim-inference.md).

In the UI, you apply a recommendation from the compute resources side pane. The CLI and the API return the recommendation only and do not apply it. Use the result when you submit the workload:

* For `gpu_count`, request the recommended number of GPU devices.
* For `gpu_memory`, request one GPU device with a GPU memory request equal to the recommended value.
* Request the recommended GPU type.

## Using CLI

To get a recommendation, see the [runai inference recommend](../../reference/cli/runai/runai_inference_recommend.md) CLI reference. For the available inference workload actions, see the inference workload [CLI v2 reference](../../reference/cli/runai/runai_inference.md).

## Using API

To get a recommendation, see the [Recommend GPU allocation](api:main-api:POST/api/v1/catalog/right-sizing/recommendation) API reference.
