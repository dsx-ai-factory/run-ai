# Start Inference Replicas Faster with Snapshot

[NVIDIA Snapshot](https://github.com/ai-dynamo/snapshot) is a Kubernetes-native checkpoint and restore system for NVIDIA GPU workloads. It checkpoints a fully initialized pod once, including its running process and its CPU and GPU memory, and restores new pods from that snapshot on any compatible node. NVIDIA Run:ai uses it to start inference replicas faster, without repeating model loading and warm-up, when inference scales up, scales up from zero, or restarts.

This guide explains how to use Snapshot with inference workloads in NVIDIA Run:ai. Snapshot is not used by default. Inference workloads use it only when you opt in.

## Before You Start

* Make sure your administrator has [installed Snapshot](../../installation-and-configuration/installation/install-using-helm/prerequisites-and-features.md#snapshot) on the cluster.
* Make sure you have created a [project](../../platform-management/aiinitiatives/organization/projects.md) or have one created for you.

## How NVIDIA Run:ai Uses Snapshot

Snapshot checkpoints and restores pods. NVIDIA Run:ai decides when to capture a snapshot and which replicas restore from it. For how checkpoint and restore work, see [Architecture](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/reference/architecture/README.md) in the Snapshot documentation.

NVIDIA Run:ai creates the snapshot from the workload itself. You do not create it manually.

1. Replicas that start before a snapshot exists start normally, without a snapshot, and load the model. This includes every replica the workload starts with. For example, if the minimum is two replicas, both start normally.
2. When the first of these replicas becomes ready, NVIDIA Run:ai captures a snapshot from a copy of it. Snapshot runs the copy as a temporary capture pod, checkpoints it, and then deletes it. The replicas keep serving. The capture pod uses its own GPU until the capture ends.
3. Replicas of the same version that start after the capture completes restore the snapshot. See [When Replicas Restore](#when-replicas-restore).

<Note>

**Note**

The capture pod needs the same GPU resources as one replica, in addition to the replicas that are running. If they are not available, the capture waits. If it does not complete within the capture timeout, it fails and replicas keep starting without a snapshot.

</Note>

## When Replicas Restore

A replica restores when its pod is created after the snapshot of its workload version is ready. Each version of the workload has its own snapshot, so an update that rolls out a new version needs a new capture.

| When | The new replica |
|---|---|
| The autoscaler adds replicas | Restores. For example, concurrency rises above the target |
| The workload scales up from zero | Restores. NVIDIA Run:ai keeps the newest snapshot while no replica runs |
| A replica is replaced | Restores. For example, its pod is deleted, evicted, or preempted |
| The workload starts, or replicas start during the capture | Starts normally |
| An update rolls out a new version | Starts normally until the new version is captured. For example, a new container image. For an inference workload, a change to its replica settings also rolls out a new version |
| The capture failed | Starts normally. NVIDIA Run:ai does not capture again until an update rolls out a new version |

A restored replica runs only on nodes where Snapshot runs. If the workload's own node placement excludes those nodes, the replica starts normally.

## Requirements

NVIDIA Run:ai uses Snapshot only for workloads that meet all of the following requirements:

* **One pod template** - The workload has a single pod template, such as a Deployment, a StatefulSet, or an inference workload. Workloads with several pod templates cannot use Snapshot, for example a distributed inference workload (LeaderWorkerSet, with a leader template and a worker template) or a Grove PodCliqueSet with several cliques.
* **One container requests GPUs** - Exactly one container in the pod requests GPUs (`nvidia.com/gpu`). Snapshot checkpoints and restores that container. Workloads that request GPU fractions cannot use Snapshot.
* **Pod labels** - NVIDIA Run:ai can add labels to the workload's pods. NVIDIA Run:ai uses a label to find the pods to restore.
* **A snapshot profile** - The workload names a [snapshot profile](#snapshot-profiles) that matches how its inference engine signals that it is ready to be checkpointed.
* **No custom seccomp profile or startup probe** - When Snapshot restores a replica, it sets two things on the GPU container: a seccomp profile that blocks io_uring, which a checkpoint cannot include, and a startup probe that holds the replica until the restore completes. A GPU container that sets its own seccomp profile or startup probe cannot be restored. Most inference workloads set neither.

If a workload does not meet these requirements, its replicas start normally, without a snapshot, and NVIDIA Run:ai reports a warning on the workload.

## Snapshot Profiles

Snapshot calls a workload that can be checkpointed and restored a **snapshot-ready workload**. A workload must reach a state that is safe to checkpoint, signal when it reaches that state, and resume correctly after it is restored. Snapshot defines this in its [Workload Contract](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/reference/workload-contract.md).

Inference engines signal this in different ways. A **snapshot profile** tells NVIDIA Run:ai which way your workload uses. The profile is required. If a workload opts in without a profile, or names an unknown one, its replicas start normally, without a snapshot, and NVIDIA Run:ai reports a warning that lists the profiles.

| Profile | Use it for | How the workload signals | Snapshot version |
|---|---|---|---|
| `vllm` | vLLM 0.34.0 or later | vLLM's checkpoint routes. NVIDIA Run:ai starts the capture pod with the `--checkpoint-prepare-on-startup` argument. Your workload does not need a wrapper | 0.3.0 or later |
| `triton` | Triton Inference Server | The Triton readiness route, `/v2/health/ready`. Triton has nothing to resume after a restore. Your workload does not need a wrapper | 0.3.0 or later |
| `sglang` | SGLang | SGLang's checkpoint routes. NVIDIA Run:ai starts the capture pod with the `--enable-memory-saver` argument and the `--checkpoint-prepare-on-startup` argument, and resumes each restored replica with an added container. Your workload does not need a wrapper. Requires the [`run.ai/snapshot-admin-key-secret`](#submit-the-workload) annotation | 0.3.0 or later |
| `files` | vLLM before 0.34.0, TensorRT-LLM, or your own engine that follows the Snapshot Workload Contract | Snapshot's sentinel files, which a wrapper program around the engine writes and waits for | Any |
| `custom` | An engine with its own HTTP routes or file paths. See [Advanced: Custom Profile](#advanced-custom-profile) | The signals that you name in annotations | 0.3.0 or later |

## Prepare the Workload

### Profiles vllm, triton, and sglang

These profiles need no changes to the container command. For `vllm`, keep `--enable-sleep-mode` in the command, because the checkpoint routes need it.

NVIDIA Run:ai calls the engine's HTTP routes on the container's port. If the GPU container declares exactly one port, NVIDIA Run:ai uses it. Otherwise, add the `run.ai/snapshot-signal-port` annotation with a port number or the name of one of the container's ports.

For `sglang`, the engine also needs an admin API key. Create a Secret in the workload's namespace that holds the key under the key name `key`, and name the Secret in the `run.ai/snapshot-admin-key-secret` annotation. For example:

```bash
kubectl create secret generic sglang-admin --from-literal=key=<admin-api-key> --namespace <project-namespace>
```

NVIDIA Run:ai passes the key to the capture pod's engine and to the container that resumes a restored replica. The engine must not serve on port 8001, which the resume container uses.

### Profile files

Snapshot provides a guide for each supported inference framework. Each guide includes an entrypoint program, `app.py`, that implements the Workload Contract for the framework:

* [vLLM](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/guides/vllm.md)
* [SGLang](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/guides/sglang.md)
* [TensorRT-LLM](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/guides/tensorrt-llm.md)

Replicas that start before a snapshot exists run without Snapshot, so they have no Snapshot control directory. Use the `app.py` from the [examples](#examples) below. It is the `app.py` from the Snapshot guide with one change: it serves right away when the control directory is missing.

To prepare the workload, create the `app.py` ConfigMap in your project's namespace and add the label `run.ai/resource: <resource-name>`, so it can be selected as a data source. See [Creating ConfigMaps in Advance](../workload-assets/datasources.md#creating-configmaps-in-advance).

## Submit the Workload

Submit the inference workload with the following settings, for example by using a [custom inference server](custom-inference.md) or [YAML](../submit-via-yaml.md):

1. For the `files` profile only, add a [ConfigMap data source](../workload-assets/datasources.md) that uses the `app.py` ConfigMap, with the container path `/snapshot-app`. You can select an existing data source or create one from the form. Then change the entrypoint: set the command and arguments to run `app.py`, as shown in the manifests of the guide for your framework. For example, for vLLM, set the command to `python3 /snapshot-app/app.py` and the argument to `{"model": "<model>"}`.
2. Under **annotations(s)**, add the following annotations to opt the workload in and choose its profile:

    | Annotation | Value | Description |
    |---|---|---|
    | `run.ai/snapshot` | `"true"` | Enables Snapshot for the workload |
    | `run.ai/snapshot-profile` | `vllm`, `triton`, `sglang`, `files`, or `custom` | Required. The [snapshot profile](#snapshot-profiles) of the workload |

3. For the `sglang` profile, add the following annotation. It is required:

    | Annotation | Description |
    |---|---|
    | `run.ai/snapshot-admin-key-secret` | The name of a Secret in the workload's namespace that holds SGLang's admin API key under the key name `key`. The capture pod's engine starts with the key, and the container that resumes a restored replica uses it |

4. Optionally, add the following annotations:

    | Annotation | Description |
    |---|---|
    | `run.ai/snapshot-signal-port` | Profiles `vllm`, `triton`, and `sglang`. The port of the engine's HTTP routes, as a number or the name of a container port. Default: the only port that the GPU container declares |
    | `run.ai/snapshot-capture-timeout-seconds` | Maximum time, in seconds, to wait for the capture to complete. Default: 1 hour |

<Note>

**Note**

When you submit using YAML, add the annotations under `metadata.annotations` of the workload. For the `files` profile, also mount the ConfigMap as a volume at `/snapshot-app` in the pod template, as shown in the manifests of the Snapshot guide for your framework.

</Note>

## Examples

The following examples serve Qwen3-0.6B on one GPU with vLLM, SGLang, and TensorRT-LLM. Each one is based on the recipe in the Snapshot guide for that framework ([vLLM](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/guides/vllm.md), [SGLang](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/guides/sglang.md), [TensorRT-LLM](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/guides/tensorrt-llm.md)), Snapshot version 0.3.2, with these changes:

* `app.py` serves right away when the pod has no Snapshot control directory, as replicas that start before a snapshot exists do in NVIDIA Run:ai.
* The Deployment does not set the Snapshot control volume, the readiness check on `ready-for-snapshot`, or the seccomp profile. Snapshot adds them to the capture pod and to restored replicas.
* The readiness probe checks the API port.
* The `run.ai/snapshot` annotation opts the workload in, and `run.ai/snapshot-profile: files` selects the profile for a workload that signals through files.

For what `app.py` must do, see the [Workload Contract](https://github.com/ai-dynamo/snapshot/blob/v0.3.2/docs/reference/workload-contract.md).

### Create the Model Cache

The replicas and the capture pod share a model cache. The init container downloads the model to it, and the server loads it with `HF_HUB_OFFLINE=1`, so the checkpointed process has no open Hugging Face connections. Create the cache once in your project's namespace. It needs a storage class that supports `ReadWriteMany`:

```yaml
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: model-cache
spec:
  accessModes:
    - ReadWriteMany
  resources:
    requests:
      storage: 100Gi
```

```bash
kubectl apply --filename model-cache-pvc.yaml --namespace <project-namespace>
```

### Submit the Example

Save `app.py`, create its ConfigMap, and submit the Deployment [via YAML](../submit-via-yaml.md) in your project:

<Tabs>

<Tab title="vLLM">

<Accordion title="app.py">

```python
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

from contextlib import nullcontext

# The benchmark wrapper supplies these hooks. Normal guide runs need no helper files.
phase = globals().get("benchmark_phase", lambda _: nullcontext())
mark = globals().get("benchmark_mark", lambda _: None)
benchmark_token = globals().get("benchmark_token")

import asyncio
import os
import sys
import json
import traceback
from pathlib import Path
from uuid import uuid4

# This script calls AsyncLLM directly rather than vLLM's CLI wrapper, which
# sets this automatically when unset. Without it, worker startup defaults to
# fork (or switches to spawn only if vLLM detects CUDA already initialized),
# which is unreliable across checkpoint/restore.
os.environ.setdefault("VLLM_WORKER_MULTIPROC_METHOD", "spawn")

import uvicorn
from fastapi import FastAPI
from pydantic import BaseModel, Field
from vllm import SamplingParams
from vllm.engine.arg_utils import AsyncEngineArgs
from vllm.usage.usage_lib import UsageContext
from vllm.v1.engine.async_llm import AsyncLLM

CONTROL_DIR = Path(os.environ.get("SNAPSHOT_CONTROL_DIR", "/snapshot-control"))
# Small single-GPU sizing so the example fits alongside other GPU tenants and
# keeps the checkpoint artifact small. Override through the Pod template.
MAX_MODEL_LEN = int(os.environ.get("VLLM_MAX_MODEL_LEN", "2048"))
GPU_MEMORY_UTILIZATION = float(os.environ.get("VLLM_GPU_MEMORY_UTILIZATION", "0.30"))
TRUST_REMOTE_CODE = False


class GenerateRequest(BaseModel):
    prompt: str = Field(min_length=1)


async def generate_text(
    engine: AsyncLLM,
    prompt: str,
    request_id: str,
) -> str:
    with phase("generation"):
        result = None
        async for output in engine.generate(
            prompt,
            SamplingParams(temperature=0.0, max_tokens=8),
            request_id,
        ):
            result = output
        if result is None or not result.outputs:
            raise RuntimeError("vLLM produced no output")
        text = result.outputs[0].text.strip()
        if not text:
            raise RuntimeError("vLLM produced empty output")
        return text


async def serve_api(engine: AsyncLLM, restored_text: str | None) -> None:
    app = FastAPI()

    @app.post("/generate")
    async def generate(request: GenerateRequest) -> dict[str, str]:
        text = await generate_text(
            engine,
            request.prompt,
            f"request-{uuid4().hex}",
        )
        return {
            "text": text,
            **({"checkpoint_token": benchmark_token} if benchmark_token else {}),
        }

    server = uvicorn.Server(
        uvicorn.Config(
            app,
            host="0.0.0.0",
            port=8000,
        )
    )
    server_task = asyncio.create_task(server.serve())
    while not server.started:
        if server_task.done():
            await server_task
            raise RuntimeError("API stopped before startup")
        await asyncio.sleep(0.1)

    if restored_text is not None:
        CONTROL_DIR.joinpath("vllm-restore-ready").write_text(
            restored_text + "\n",
            encoding="utf-8",
        )
    print("vLLM API listening on port 8000", flush=True)
    await server_task


async def main() -> None:
    # A pod that Snapshot did not prepare has no control directory. Some
    # platforms start replicas this way until a snapshot exists, and capture
    # a copy of one of them. Those replicas serve right away, like the plain
    # engine.
    snapshot_mode = CONTROL_DIR.is_dir()
    if snapshot_mode:
        CONTROL_DIR.joinpath("ready-for-snapshot").unlink(missing_ok=True)

    engine_args = {
        "max_model_len": MAX_MODEL_LEN,
        "gpu_memory_utilization": GPU_MEMORY_UTILIZATION,
        "trust_remote_code": TRUST_REMOTE_CODE,
        # JSON keys are AsyncEngineArgs API keyword arguments, not CLI flags.
        **json.loads(sys.argv[1]),
        # Capture releases KV through sleep mode.
        "enable_sleep_mode": True,
    }
    mark("engine_init_begin")
    engine = AsyncLLM.from_engine_args(
        AsyncEngineArgs(**engine_args),
        usage_context=UsageContext.LLM_CLASS,
    )
    mark("engine_init_end")

    text = await generate_text(
        engine,
        "Reply with one word: ready",
        "snapshot-preflight",
    )
    print(f"vLLM pre-checkpoint output={text!r}", flush=True)
    mark("first_inference_complete")
    if benchmark_token:
        for prompt, expected in [
            ("The capital city of France is", "paris"),
            ("The capital city of Germany is", "berlin"),
            ("The capital city of Japan is", "tokyo"),
        ]:
            answer = await generate_text(engine, prompt, "precheck-" + expected)
            print(
                "CR_SEMANTIC_PRECHECK "
                + json.dumps(dict(expected=expected, answer=answer)),
                flush=True,
            )
            if expected not in answer.lower():
                raise RuntimeError("Source inference check failed: " + repr(answer))

    if not snapshot_mode:
        await serve_api(engine, None)
        return

    with phase("pause_generation"):
        await engine.pause_generation()
    with phase("release_kv_cache"):
        await engine.release_kv_cache_memory()
    CONTROL_DIR.joinpath("ready-for-snapshot").write_text(
        "ready\n",
        encoding="utf-8",
    )

    while True:
        if CONTROL_DIR.joinpath("restore-complete").exists():
            # The restore connects this process's output to the restore
            # container's log. Also record a failure in the control directory,
            # next to the success sentinel, where tools can read it.
            try:
                progress = CONTROL_DIR.joinpath("vllm-restore-progress")
                with phase("wake"):
                    await engine.wake_up()
                progress.write_text("woken\n", encoding="utf-8")
                with phase("resume_generation"):
                    await engine.resume_generation()
                await engine.check_health()
                progress.write_text("generation-resumed\n", encoding="utf-8")
                text = await generate_text(
                    engine,
                    "The capital city of Germany is",
                    "snapshot-restore-check",
                )
                progress.write_text("generated\n", encoding="utf-8")
                print(f"vLLM restored output={text!r}", flush=True)
                await serve_api(engine, text)
            except Exception:
                CONTROL_DIR.joinpath("vllm-restore-error").write_text(
                    traceback.format_exc(),
                    encoding="utf-8",
                )
                raise
        await asyncio.sleep(1)


if __name__ == "__main__":
    asyncio.run(main())
    os._exit(0)
```

</Accordion>

Create the ConfigMap from `app.py`:

```bash
kubectl create configmap vllm-app --from-file=app.py --namespace <project-namespace>
```

Submit the following Deployment via YAML:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vllm-qwen3-0-6b
  annotations:
    run.ai/snapshot: "true"
    run.ai/snapshot-profile: files
spec:
  replicas: 1
  selector:
    matchLabels:
      app: vllm-qwen3-0-6b
  template:
    metadata:
      labels:
        app: vllm-qwen3-0-6b
    spec:
      terminationGracePeriodSeconds: 1
      initContainers:
        - name: model-cache
          image: vllm/vllm-openai:v0.31.0-ubuntu2404@sha256:3fb023cc987cc7c2bca7ca14c1e0aff5ae06bd9431bf07773731ce7e8a682460
          imagePullPolicy: IfNotPresent
          command:
            - python3
            - -c
          args:
            - |
              import sys
              from huggingface_hub import snapshot_download
              snapshot_download(repo_id=sys.argv[1])
            - Qwen/Qwen3-0.6B
          env:
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_DISABLE_XET
              value: "1"
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
      containers:
        - name: main
          image: vllm/vllm-openai:v0.31.0-ubuntu2404@sha256:3fb023cc987cc7c2bca7ca14c1e0aff5ae06bd9431bf07773731ce7e8a682460
          imagePullPolicy: IfNotPresent
          command:
            - python3
            - /snapshot-app/app.py
          args:
            - '{"model": "Qwen/Qwen3-0.6B"}'
          env:
            - name: HF_HUB_DISABLE_XET
              value: "1"
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_OFFLINE
              value: "1"
            - name: VLLM_MAX_MODEL_LEN
              value: "2048"
            - name: VLLM_GPU_MEMORY_UTILIZATION
              value: "0.30"
          ports:
            - name: api
              containerPort: 8000
          resources:
            limits:
              nvidia.com/gpu: "1"
          readinessProbe:
            tcpSocket:
              port: api
            periodSeconds: 2
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
            - name: shm
              mountPath: /dev/shm
            - name: app
              mountPath: /snapshot-app
              readOnly: true
      volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: model-cache
        - name: shm
          emptyDir:
            medium: Memory
            sizeLimit: 1Gi
        - name: app
          configMap:
            name: vllm-app
```

</Tab>

<Tab title="SGLang">

<Accordion title="app.py">

```python
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

from contextlib import nullcontext

# The benchmark wrapper supplies these hooks. Normal guide runs need no helper files.
phase = globals().get("benchmark_phase", lambda _: nullcontext())
mark = globals().get("benchmark_mark", lambda _: None)
benchmark_token = globals().get("benchmark_token")

import argparse
import json
import os
import time
import traceback
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from typing import Any

CONTROL_DIR = Path(os.environ.get("SNAPSHOT_CONTROL_DIR", "/snapshot-control"))


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--mode", choices=("prime", "snapshot"), default="snapshot")
    # JSON keys are Engine API keyword arguments, not CLI flags.
    parser.add_argument("engine_args", type=json.loads)
    return parser.parse_args()


def configure_capture_environment() -> None:
    os.environ.update(
        {
            "NCCL_IB_DISABLE": "1",
            "NCCL_RAS_ENABLE": "0",
            "TORCH_NCCL_ENABLE_MONITORING": "0",
            "TORCH_NCCL_DUMP_ON_TIMEOUT": "0",
            "HF_HUB_OFFLINE": "1",
        }
    )


def create_engine(overrides: dict[str, Any], snapshot_mode: bool) -> Any:
    import sglang as sgl

    engine_args = {
        "context_length": int(os.environ.get("SGLANG_CONTEXT_LENGTH", "10240")),
        "page_size": int(os.environ.get("SGLANG_PAGE_SIZE", "16")),
        "trust_remote_code": False,
        "log_level": "info",
        **overrides,
        # Capture releases KV through the memory saver and keeps no CPU weight copy.
        "enable_memory_saver": snapshot_mode,
        "enable_weights_cpu_backup": False,
    }
    return sgl.Engine(**engine_args)


def generate_text(engine: Any, prompt: str) -> str:
    with phase("generation"):
        result = engine.generate(
            prompt,
            sampling_params={"temperature": 0, "max_new_tokens": 16},
        )
        text = result.get("text", "").strip()
        if not text:
            raise RuntimeError("SGLang produced empty output")
        return text


def pause_generation(engine: Any) -> None:
    from sglang.srt.managers.io_struct import PauseGenerationReqInput

    # "retract" drains the scheduler before pausing: it processes any pending
    # overlap result, clears last_batch and running_batch, and re-queues
    # unfinished requests (there are none here; the warm-up generation has
    # returned). release_memory_occupation() asserts is_fully_idle(), which
    # also requires last_batch to be empty. The default "in_place" mode freezes
    # scheduler state untouched, so pausing right after a generation leaves a
    # stale last_batch and the release fails with "should be called only when
    # server is idle" (SGLang 0.5.17).
    engine.loop.run_until_complete(
        engine.tokenizer_manager.pause_generation(
            PauseGenerationReqInput(mode="retract")
        )
    )


def continue_generation(engine: Any) -> None:
    from sglang.srt.managers.io_struct import ContinueGenerationReqInput

    engine.loop.run_until_complete(
        engine.tokenizer_manager.continue_generation(ContinueGenerationReqInput())
    )


def serve_api(engine: Any, restored_text: str | None) -> None:
    class GenerateHandler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            if self.path != "/generate":
                self.send_error(404)
                return

            try:
                length = int(self.headers.get("Content-Length", "0"))
                payload = json.loads(self.rfile.read(length))
                prompt = payload["prompt"]
                if not isinstance(prompt, str) or not prompt.strip():
                    raise ValueError("prompt must be a non-empty string")
                text = generate_text(engine, prompt)
            except (json.JSONDecodeError, KeyError, TypeError, ValueError) as error:
                self.send_error(400, str(error))
                return
            except Exception as error:
                self.send_error(500, str(error))
                return

            body = json.dumps(
                {
                    "text": text,
                    **(
                        {"checkpoint_token": benchmark_token} if benchmark_token else {}
                    ),
                }
            ).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    server = HTTPServer(("0.0.0.0", 8000), GenerateHandler)
    if restored_text is not None:
        CONTROL_DIR.joinpath("sglang-restore-ready").write_text(
            restored_text + "\n",
            encoding="utf-8",
        )
    print("SGLang API listening on port 8000", flush=True)
    server.serve_forever()


def main() -> None:
    args = parse_args()
    # A pod that Snapshot did not prepare has no control directory. Some
    # platforms start replicas this way until a snapshot exists, and capture
    # a copy of one of them. Those replicas serve right away, like the plain
    # engine.
    serve_now = args.mode == "snapshot" and not CONTROL_DIR.is_dir()
    snapshot_mode = args.mode == "snapshot" and not serve_now
    if snapshot_mode:
        configure_capture_environment()
        CONTROL_DIR.joinpath("ready-for-snapshot").unlink(missing_ok=True)

    mark("engine_init_begin")
    engine = create_engine(args.engine_args, snapshot_mode)
    mark("engine_init_end")
    try:
        text = generate_text(engine, "The capital city of France is")
        print(f"SGLang pre-checkpoint output={text!r}", flush=True)
        mark("first_inference_complete")
        if benchmark_token:
            for prompt, expected in [
                ("The capital city of France is", "paris"),
                ("The capital city of Germany is", "berlin"),
                ("The capital city of Japan is", "tokyo"),
            ]:
                answer = generate_text(engine, prompt)
                print(
                    "CR_SEMANTIC_PRECHECK "
                    + json.dumps(dict(expected=expected, answer=answer)),
                    flush=True,
                )
                if expected not in answer.lower():
                    raise RuntimeError("Source inference check failed: " + repr(answer))

        if serve_now:
            serve_api(engine, None)
            return
        if not snapshot_mode:
            return

        with phase("pause_generation"):
            pause_generation(engine)
        try:
            with phase("release_kv_cache"):
                engine.release_memory_occupation(tags=["kv_cache"])
        except BaseException:
            continue_generation(engine)
            raise

        CONTROL_DIR.joinpath("ready-for-snapshot").write_text(
            "ready\n",
            encoding="utf-8",
        )

        while not CONTROL_DIR.joinpath("restore-complete").exists():
            time.sleep(1)

        # The restore connects this process's output to the restore
        # container's log. Also record a failure in the control directory,
        # next to the success sentinel, where tools can read it.
        try:
            progress = CONTROL_DIR.joinpath("sglang-restore-progress")
            with phase("wake"):
                engine.resume_memory_occupation(tags=["kv_cache"])
            progress.write_text("memory-resumed\n", encoding="utf-8")
            with phase("resume_generation"):
                continue_generation(engine)
            progress.write_text("generation-continued\n", encoding="utf-8")

            text = generate_text(engine, "The capital city of Germany is")
            progress.write_text("generated\n", encoding="utf-8")
            print(f"SGLang restored output={text!r}", flush=True)
            serve_api(engine, text)
        except Exception:
            CONTROL_DIR.joinpath("sglang-restore-error").write_text(
                traceback.format_exc(),
                encoding="utf-8",
            )
            raise
    finally:
        engine.shutdown()


if __name__ == "__main__":
    main()
```

</Accordion>

Create the ConfigMap from `app.py`:

```bash
kubectl create configmap sglang-app --from-file=app.py --namespace <project-namespace>
```

Submit the following Deployment via YAML:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: sglang-qwen3-0-6b
  annotations:
    run.ai/snapshot: "true"
    run.ai/snapshot-profile: files
spec:
  replicas: 1
  selector:
    matchLabels:
      app: sglang-qwen3-0-6b
  template:
    metadata:
      labels:
        app: sglang-qwen3-0-6b
    spec:
      terminationGracePeriodSeconds: 1
      initContainers:
        - name: model-cache
          image: lmsysorg/sglang:v0.5.21@sha256:b1259f3ea3275f66237c498ea388919729018bc9f01c3d638391e06e2cf3f469
          imagePullPolicy: IfNotPresent
          command:
            - python3
            - -c
          args:
            - |
              import sys
              from huggingface_hub import snapshot_download
              snapshot_download(repo_id=sys.argv[1])
            - Qwen/Qwen3-0.6B
          env:
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_DISABLE_XET
              value: "1"
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
      containers:
        - name: main
          image: lmsysorg/sglang:v0.5.21@sha256:b1259f3ea3275f66237c498ea388919729018bc9f01c3d638391e06e2cf3f469
          imagePullPolicy: IfNotPresent
          command:
            - python3
            - -u
            - /snapshot-app/app.py
          args:
            - --mode
            - snapshot
            - '{"model_path": "Qwen/Qwen3-0.6B"}'
          env:
            - name: SGLANG_CONTEXT_LENGTH
              value: "10240"
            - name: SGLANG_PAGE_SIZE
              value: "16"
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_OFFLINE
              value: "1"
            - name: HF_HUB_DISABLE_XET
              value: "1"
            - name: NCCL_IB_DISABLE
              value: "1"
            - name: NCCL_RAS_ENABLE
              value: "0"
            - name: TORCH_NCCL_ENABLE_MONITORING
              value: "0"
            - name: TORCH_NCCL_DUMP_ON_TIMEOUT
              value: "0"
          ports:
            - name: api
              containerPort: 8000
          resources:
            limits:
              nvidia.com/gpu: "1"
          readinessProbe:
            tcpSocket:
              port: api
            periodSeconds: 2
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
            - name: shm
              mountPath: /dev/shm
            - name: app
              mountPath: /snapshot-app
              readOnly: true
      volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: model-cache
        - name: shm
          emptyDir:
            medium: Memory
            sizeLimit: 1Gi
        - name: app
          configMap:
            name: sglang-app
```

</Tab>

<Tab title="TensorRT-LLM">

<Accordion title="app.py">

```python
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

from contextlib import nullcontext

# The benchmark wrapper supplies these hooks. Normal guide runs need no helper files.
phase = globals().get("benchmark_phase", lambda _: nullcontext())
mark = globals().get("benchmark_mark", lambda _: None)
benchmark_token = globals().get("benchmark_token")

import gc
import json
import os
import sys
import time
import traceback
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

# Forked compiler workers can inherit CUDA mappings that CRIU cannot restore.
os.environ["TORCHINDUCTOR_COMPILE_THREADS"] = "1"
from tensorrt_llm import LLM, SamplingParams

CONTROL_DIR = Path(os.environ.get("SNAPSHOT_CONTROL_DIR", "/snapshot-control"))
# Small single-GPU sizing so the example fits alongside other GPU tenants and
# keeps the checkpoint artifact small. Override through the Pod template.
MAX_NUM_TOKENS = int(os.environ.get("TRTLLM_MAX_NUM_TOKENS", "1024"))
MAX_BATCH_SIZE = int(os.environ.get("TRTLLM_MAX_BATCH_SIZE", "1"))
FREE_GPU_MEMORY_FRACTION = float(
    os.environ.get("TRTLLM_FREE_GPU_MEMORY_FRACTION", "0.10")
)
TRUST_REMOTE_CODE = False


def generate_text(llm: LLM, prompts: list[str]) -> list[str]:
    with phase("generation"):
        outputs = llm.generate(
            prompts,
            SamplingParams(temperature=0.0, max_tokens=16),
            use_tqdm=False,
        )
        texts = []
        for output in outputs:
            if not output.outputs:
                raise RuntimeError("TensorRT-LLM produced no output")
            text = output.outputs[0].text.strip()
            if not text:
                raise RuntimeError("TensorRT-LLM produced empty output")
            texts.append(text)
        return texts


def serve_api(llm: LLM, restored_text: str | None) -> None:
    class GenerateHandler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            if self.path != "/generate":
                self.send_error(404)
                return

            try:
                length = int(self.headers.get("Content-Length", "0"))
                payload = json.loads(self.rfile.read(length))
                prompt = payload["prompt"]
                if not isinstance(prompt, str) or not prompt.strip():
                    raise ValueError("prompt must be a non-empty string")
                text = generate_text(llm, [prompt])[0]
            except (json.JSONDecodeError, KeyError, TypeError, ValueError) as error:
                self.send_error(400, str(error))
                return
            except Exception as error:
                self.send_error(500, str(error))
                return

            body = json.dumps(
                {
                    "text": text,
                    **(
                        {"checkpoint_token": benchmark_token} if benchmark_token else {}
                    ),
                }
            ).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    server = HTTPServer(("0.0.0.0", 8000), GenerateHandler)
    if restored_text is not None:
        CONTROL_DIR.joinpath("trtllm-restore-ready").write_text(
            restored_text + "\n",
            encoding="utf-8",
        )
    print("TensorRT-LLM API listening on port 8000", flush=True)
    server.serve_forever()


def main() -> None:
    # A pod that Snapshot did not prepare has no control directory. Some
    # platforms start replicas this way until a snapshot exists, and capture
    # a copy of one of them. Those replicas serve right away, like the plain
    # engine.
    snapshot_mode = CONTROL_DIR.is_dir()
    if snapshot_mode:
        CONTROL_DIR.joinpath("ready-for-snapshot").unlink(missing_ok=True)

    engine_args = {
        "backend": "pytorch",
        "dtype": "auto",
        "trust_remote_code": TRUST_REMOTE_CODE,
        "max_num_tokens": MAX_NUM_TOKENS,
        "max_seq_len": 512,
        "max_batch_size": MAX_BATCH_SIZE,
        "enable_chunked_prefill": False,
        "kv_cache_config": {"free_gpu_memory_fraction": FREE_GPU_MEMORY_FRACTION},
    }
    # JSON keys are LLM API keyword arguments, not CLI flags.
    engine_args.update(json.loads(sys.argv[1]))
    revision = engine_args.pop("revision", None)
    if revision is not None:
        from huggingface_hub import snapshot_download

        # rc24 does not forward revision to every tokenizer/config read.
        engine_args["model"] = snapshot_download(
            repo_id=engine_args["model"], revision=revision, local_files_only=True
        )
    # rc24 supports KV-only sleep through its executor collective RPC.
    # Discard KV contents and keep weights resident, without a CPU backup.
    engine_args["kv_cache_config"]["use_kv_cache_manager_v2"] = False
    engine_args["kv_cache_config"]["enable_block_reuse"] = False
    engine_args["sleep_config"] = {"restore_modes": {"kv_cache": "NONE"}}
    mark("engine_init_begin")
    llm = LLM(**engine_args)
    mark("engine_init_end")

    for text in generate_text(
        llm,
        [
            "Summarize why checkpoint and restore testing matters.",
            "Continue this sequence with four numbers: 1, 2, 3, 4,",
        ],
    ):
        print(f"TensorRT-LLM pre-checkpoint output={text!r}", flush=True)
    mark("first_inference_complete")
    if benchmark_token:
        for prompt, expected in [
            ("The capital city of France is", "paris"),
            ("The capital city of Germany is", "berlin"),
            ("The capital city of Japan is", "tokyo"),
        ]:
            answer = generate_text(llm, [prompt])[0]
            print(
                "CR_SEMANTIC_PRECHECK "
                + json.dumps(dict(expected=expected, answer=answer)),
                flush=True,
            )
            if expected not in answer.lower():
                raise RuntimeError("Source inference check failed: " + repr(answer))

    if not snapshot_mode:
        serve_api(llm, None)
        return

    with phase("sleep"):
        llm._collective_rpc("sleep", args=(["kv_cache"],))
    gc.collect()
    CONTROL_DIR.joinpath("ready-for-snapshot").write_text(
        "ready\n",
        encoding="utf-8",
    )

    while True:
        if CONTROL_DIR.joinpath("restore-complete").exists():
            # The restore connects this process's output to the restore
            # container's log. Also record a failure in the control directory,
            # next to the success sentinel, where tools can read it.
            try:
                progress = CONTROL_DIR.joinpath("trtllm-restore-progress")
                with phase("wake"):
                    llm._collective_rpc("wakeup", args=(["kv_cache"],))
                text = generate_text(llm, ["The capital city of Germany is"])[0]
                progress.write_text("generated\n", encoding="utf-8")
                print(f"TensorRT-LLM restored output={text!r}", flush=True)
                serve_api(llm, text)
            except Exception:
                CONTROL_DIR.joinpath("trtllm-restore-error").write_text(
                    traceback.format_exc(),
                    encoding="utf-8",
                )
                raise
        time.sleep(1)


if __name__ == "__main__":
    main()
```

</Accordion>

Create the ConfigMap from `app.py`:

```bash
kubectl create configmap tensorrt-llm-app --from-file=app.py --namespace <project-namespace>
```

Submit the following Deployment via YAML:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: tensorrt-llm-qwen3-0-6b
  annotations:
    run.ai/snapshot: "true"
    run.ai/snapshot-profile: files
spec:
  replicas: 1
  selector:
    matchLabels:
      app: tensorrt-llm-qwen3-0-6b
  template:
    metadata:
      labels:
        app: tensorrt-llm-qwen3-0-6b
    spec:
      terminationGracePeriodSeconds: 1
      securityContext:
        fsGroup: 1000
        fsGroupChangePolicy: OnRootMismatch
      initContainers:
        - name: model-cache
          image: nvcr.io/nvidia/tensorrt-llm/release:1.3.0rc24@sha256:16a103b8b1b682d287e8043fc674d23fa52d5b5f2127da913bf6c0643db3a073
          imagePullPolicy: IfNotPresent
          command:
            - python3
            - -c
          args:
            - |
              import sys
              from huggingface_hub import snapshot_download
              snapshot_download(repo_id=sys.argv[1])
            - Qwen/Qwen3-0.6B
          env:
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_DISABLE_XET
              value: "1"
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
      containers:
        - name: main
          image: nvcr.io/nvidia/tensorrt-llm/release:1.3.0rc24@sha256:16a103b8b1b682d287e8043fc674d23fa52d5b5f2127da913bf6c0643db3a073
          imagePullPolicy: IfNotPresent
          command:
            - python3
            - /snapshot-app/app.py
          args:
            - '{"model": "Qwen/Qwen3-0.6B"}'
          env:
            - name: TRTLLM_FREE_GPU_MEMORY_FRACTION
              value: "0.75"
            - name: HF_HUB_DISABLE_XET
              value: "1"
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_OFFLINE
              value: "1"
            - name: OMPI_MCA_pml
              value: ob1
            - name: OMPI_MCA_btl
              value: "tcp,self"
          ports:
            - name: api
              containerPort: 8000
          resources:
            limits:
              nvidia.com/gpu: "1"
          readinessProbe:
            tcpSocket:
              port: api
            periodSeconds: 2
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
            - name: shm
              mountPath: /dev/shm
            - name: app
              mountPath: /snapshot-app
              readOnly: true
      volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: model-cache
        - name: shm
          emptyDir:
            medium: Memory
            sizeLimit: 1Gi
        - name: app
          configMap:
            name: tensorrt-llm-app
```

</Tab>

</Tabs>

`app.py` answers `POST /generate` on port 8000. To send a request, forward the port and call it:

```bash
kubectl port-forward deployment/<deployment-name> 8000:8000 --namespace <project-namespace>
curl -X POST http://localhost:8000/generate -H 'Content-Type: application/json' -d '{"prompt": "The capital city of France is"}'
```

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

* Snapshot works only with workloads that are snapshot ready, as described in [Snapshot Profiles](#snapshot-profiles). It does not work with every inference workload in NVIDIA Run:ai.
* There is no profile for TensorRT-LLM's native checkpoint routes yet. Use the `files` profile with the wrapper from the Snapshot guide. SGLang can use either the `sglang` profile or the `files` profile.
* Replicas that use more than one GPU are not supported yet.

## Advanced: Custom Profile

Use the `custom` profile for an engine that signals over HTTP or through files at paths of its own. Add the following annotations:

| Annotation | Description |
|---|---|
| `run.ai/snapshot-ready` | Required. How Snapshot learns that the engine is safe to checkpoint. Use `file:<path>` for a file the workload writes, or `http:<port><path>` for a route that returns success when the engine is ready. The port is a number or the name of a container port |
| `run.ai/snapshot-resume` | How Snapshot tells a restored engine to resume. Use the same forms as `run.ai/snapshot-ready`. Leave it out when the engine has nothing to do after a restore. For a file, name a path that Snapshot creates and the workload waits for, not one of the files that Snapshot writes itself |
| `run.ai/snapshot-capture-args` | Arguments, separated by spaces, that only the capture pod starts with, for example the flag that prepares the engine for a checkpoint. Replicas never get them |

Snapshot sends no headers and no body with HTTP calls, so the engine's routes must not require authentication.

For example, an engine that serves its checkpoint routes on port 8000 and prepares with its own flag:

```yaml
metadata:
  annotations:
    run.ai/snapshot: "true"
    run.ai/snapshot-profile: custom
    run.ai/snapshot-capture-args: "--my-prepare-flag"
    run.ai/snapshot-ready: http:8000/checkpoint/status
    run.ai/snapshot-resume: http:8000/checkpoint/restore
```
