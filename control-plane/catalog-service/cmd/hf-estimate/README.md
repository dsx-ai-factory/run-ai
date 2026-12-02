# Hugging Face model memory estimate PoC

This development command runs the model-metadata stage of catalog right-sizing on a CPU. Give it a public Hub model ID or model URL. It returns an estimate before cluster selection. Both the JSON CLI and the loopback HTTP endpoint call the same worker. The command is opt-in and runs independently of the deployed catalog.

From `control-plane/catalog-service`:

```sh
python3 -m venv /tmp/runai-hf-estimate-venv   # Python 3.10+
. /tmp/runai-hf-estimate-venv/bin/activate
python -m pip install -r cmd/hf-estimate/requirements.txt
go build -o /tmp/runai-hf-estimate ./cmd/hf-estimate
echo '{"model":"Qwen/Qwen2.5-7B-Instruct-AWQ","contextLength":4096}' | /tmp/runai-hf-estimate
```

The response includes the resolved commit, estimator version, effective vLLM settings, weight bytes, KV cache bytes, single-GPU capacity estimate and warnings. Context defaults to the configured model maximum and includes prompt plus output tokens. Batch defaults to one. The PoC uses one pipeline stage, a scheduler sequence limit equal to batch size, a 2,048-token prefill budget and 90% memory utilization.

## Evaluate raw NGC profiles

The following example uses NVIDIA's published GPT-OSS-120B budgets directly. It selects vLLM, MXFP4, PP=1 profiles without LoRA, collapses duplicate budgets and compares them with the public HF checkpoint. This works without a Run:ai login, cluster or GPU.

```sh
curl -fsSL 'https://api.ngc.nvidia.com/v2/nim/openai/gpt-oss-120b/2.0.13/metadata' |
  jq '{
    model: "openai/gpt-oss-120b",
    revision: "b5c939de8f754692c1647ca79fbf85e8c1e70f8a",
    contextLength: 4096,
    batchSize: 1,
    layouts: [.profiles[]
      | select(.inference_backend == "vllm" and .precision == "mxfp4"
               and .pipeline_parallel_size == 1 and .feat_lora == false)
      | {tensorParallelSize: .tensor_parallel_size,
         gpuMemoryPerDeviceBytes: (.min_vram_per_device_gb * 1000000000)}]
      | unique_by([.tensorParallelSize, .gpuMemoryPerDeviceBytes])
  }' > /tmp/runai-hf-layouts.json
/tmp/runai-hf-estimate < /tmp/runai-hf-layouts.json
```

| TP | Published NIM minimum per device | hf-mem estimated capacity across all GPUs | Estimated memory fit |
|---:|---:|---:|:---|
| 1 | 72 GB | 80.82 GB | No |
| 2 | 46 GB | 86.26 GB | Yes |
| 4 | 25 GB | 89.43 GB | Yes |
| 8 | 14 GB | 95.39 GB | Yes |

All values above use decimal GB. With no device budget the single-GPU estimate is 74.70 GB. Supplying a budget lets hf-mem infer hardware-dependent runtime costs, so the TP=1 candidate can differ from that baseline. A positive `memoryFits` means the estimated bytes fit the supplied budget. For TP=2, 4 and 8 hf-mem also warns that the quantized projection cannot split evenly into whole blocks. The response preserves those warnings. A serving test on the target engine and devices is still needed. The NIM metadata does not specify the HF commit, context or batch used for its published minimum.

## Local API

Start the prototype with the same virtual environment active:

```sh
/tmp/runai-hf-estimate -serve
```

Send the same JSON from another shell:

```sh
curl --fail-with-body -sS http://127.0.0.1:8081/api/v1/catalog/right-sizing/estimate \
  -H 'Content-Type: application/json' --data-binary @/tmp/runai-hf-layouts.json
```

An unsupported or incomplete checkpoint returns `status: unavailable` and a reason. Malformed inputs return HTTP 400, inaccessible public models return 404, and transient dependency failures return 503. The loopback demo is for local development. The existing authenticated catalog service and the installed Run:ai CLI have separate entry points.

## Scope

The worker resolves `main` or a full commit SHA and reads public, root-level Safetensors metadata for text-only causal models. It reads the pinned config, weight index and tensor header ranges once per request, checks indexed shard and tensor coverage, and reuses the header snapshot for all requested layouts. Model code and weight payloads are unnecessary. The worker uses hf-mem 1.1.2 from the Python environment. Gated model credentials, persistent caching, multi-tenant authorization, deployment and runtime qualification are follow-up work.

```sh
go test ./cmd/hf-estimate
(cd cmd/hf-estimate && python -B -m unittest -v)
```
