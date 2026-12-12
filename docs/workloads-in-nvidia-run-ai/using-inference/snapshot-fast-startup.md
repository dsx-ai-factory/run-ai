# Start Inference Replicas Faster with Snapshot

[NVIDIA Snapshot](https://github.com/ai-dynamo/snapshot) is a Kubernetes-native checkpoint and restore system for NVIDIA GPU workloads. It checkpoints a fully initialized pod once, including its running process and its CPU and GPU memory, and restores new pods from that snapshot on any compatible node. NVIDIA Run:ai uses it to start inference replicas faster, without repeating model loading and warm-up, when inference scales up, scales up from zero, or restarts.

This guide explains how to use Snapshot with inference workloads in NVIDIA Run:ai. Snapshot is not used by default. Inference workloads use it only when you opt in.

## Before You Start

* Make sure your administrator has [installed Snapshot](../../installation-and-configuration/installation/install-using-helm/prerequisites-and-features.md#snapshot) on the cluster.
* Make sure you have created a [project](../../platform-management/aiinitiatives/organization/projects.md) or have one created for you.

## How NVIDIA Run:ai Uses Snapshot

Snapshot checkpoints and restores pods. NVIDIA Run:ai decides when to capture a snapshot and which replicas restore from it. For how checkpoint and restore work, see [Core Concepts](https://github.com/ai-dynamo/snapshot/blob/main/docs/overview/core-concepts.md) in the Snapshot documentation.

NVIDIA Run:ai creates the snapshot from the workload itself. You do not create it manually.

1. The first replica of the workload starts normally, without a snapshot, and loads the model.
2. When that replica becomes ready, NVIDIA Run:ai captures a snapshot from a copy of it. Snapshot runs the copy as a temporary capture pod, checkpoints it, and then deletes it. The first replica keeps serving. The capture pod uses its own GPU until the capture ends.
3. Later replicas with the same pod shape start by restoring the snapshot. This includes the first replica after the workload scales down to zero.

<Note>

**Note**

The capture pod needs the same GPU resources as one replica, in addition to the replicas that are running. If they are not available, the capture waits. If it does not complete within the capture timeout, it fails and replicas keep starting without a snapshot.

</Note>

NVIDIA Run:ai identifies a snapshot by the shape of the pod: the target container, any init containers that run to completion, the volumes, and the pod spec. Sidecar containers, probes, scheduling settings, and metadata are not part of the shape. When you change the shape, for example by changing the container image, NVIDIA Run:ai treats it as a new version of the workload. The first replica of the new version starts normally and a new snapshot is captured.

## Requirements

NVIDIA Run:ai uses Snapshot only for workloads that meet all of the following requirements:

* **One pod template** - The workload runs one kind of pod. Workloads made of several components, each with its own pod template, cannot use Snapshot.
* **One GPU container** - Exactly one container in the pod requests GPUs (`nvidia.com/gpu`). Snapshot checkpoints and restores this container.
* **Pod labels** - NVIDIA Run:ai can add labels to the workload's pods. NVIDIA Run:ai uses a label to find the pods to restore.
* **No seccomp profile or startup probe on the GPU container** - The GPU container does not set its own seccomp profile or startup probe. A restored pod uses the ones that Snapshot sets, so it cannot keep its own.
* **Same shape for all replicas** - All replicas of a workload version have the same pod shape, as described in [How NVIDIA Run:ai Uses Snapshot](#how-nvidia-runai-uses-snapshot).

If a workload does not meet these requirements, its replicas start normally, without a snapshot, and NVIDIA Run:ai reports a warning on the workload.

## Prepare the Workload

Snapshot calls a workload that can be checkpointed and restored a **snapshot-ready workload**. Not every inference workload is snapshot ready. A workload must cooperate with the checkpoint and restore process: it must reach a state that is safe to checkpoint, signal when it reaches that state, and resume correctly after it is restored. Snapshot defines this in its [Workload Contract](https://github.com/ai-dynamo/snapshot/blob/main/docs/reference/workload-contract.md).

Snapshot provides a guide for each supported inference framework. Each guide includes an entrypoint program, `app.py`, that implements these steps for the framework:

* [vLLM](https://github.com/ai-dynamo/snapshot/blob/main/docs/using-snapshot/supported-frameworks/vllm.md)
* [SGLang](https://github.com/ai-dynamo/snapshot/blob/main/docs/using-snapshot/supported-frameworks/sglang.md)
* [TensorRT-LLM](https://github.com/ai-dynamo/snapshot/blob/main/docs/using-snapshot/supported-frameworks/tensorrt-llm.md)

To prepare the workload, create the `app.py` ConfigMap as described in **Create the app.py ConfigMap** in the guide for your framework. Create it in your project's namespace and add the label `run.ai/resource: <resource-name>`, so it can be selected as a data source. See [Creating ConfigMaps in Advance](../workload-assets/datasources.md#creating-configmaps-in-advance).

## Submit the Workload

Submit the inference workload with the following settings, for example by using a [custom inference server](custom-inference.md) or [YAML](../submit-via-yaml.md):

1. Add a [ConfigMap data source](../workload-assets/datasources.md) that uses the `app.py` ConfigMap, with the container path `/snapshot-app`. You can select an existing data source or create one from the form.
2. Change the entrypoint: set the command and arguments to run `app.py`, as shown in the manifests of the guide for your framework. For example, for vLLM, set the command to `python3 /snapshot-app/app.py` and the argument to `{"model": "<model>"}`.
3. Under **annotations(s)**, add the following annotation to opt the workload in:

    | Annotation | Value | Description |
    |---|---|---|
    | `run.ai/snapshot` | `"true"` | Enables Snapshot for the workload |

4. Optionally, to change how long NVIDIA Run:ai waits for a capture to complete, add the following annotation:

    | Annotation | Description |
    |---|---|
    | `run.ai/snapshot-capture-timeout-seconds` | Maximum time, in seconds, to wait for the capture to complete. Default: 1 hour |

<Note>

**Note**

When you submit using YAML, mount the ConfigMap as a volume at `/snapshot-app` in the pod template, as shown in the manifests of the Snapshot guide for your framework, and add the annotations under `metadata.annotations` of the workload.

</Note>

## Monitor Snapshot Activity

NVIDIA Run:ai records the following events on the workload:

| Event | Meaning |
|---|---|
| `SnapshotCaptureStarted` | A capture started from the first ready replica |
| `SnapshotCaptured` | The capture completed. Later replicas restore from it |
| `SnapshotCaptureFailed` | The capture failed |
| `SnapshotDisabled` | Snapshot is not used for the workload |

If the capture of a snapshot that the workload uses fails, the workload status becomes **Degraded** with the message "the snapshot capture failed, so replicas start cold". The replicas keep starting normally, without a snapshot.

## Limitations

* The first replica of each new workload version starts without a snapshot.
* Snapshot works only with workloads that are snapshot ready, as described in [Prepare the Workload](#prepare-the-workload). It does not work with every inference workload in NVIDIA Run:ai.
