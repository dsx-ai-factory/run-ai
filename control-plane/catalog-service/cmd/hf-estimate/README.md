# Estimate per-GPU memory from a Hugging Face model ID

This Run:ai proof of concept answers “how much memory does each GPU need if I run this model across 1, 2, 4 or 8 GPUs?” It runs on a CPU before cluster selection. One Go binary reads the Hub metadata and calculates the estimates in process. The CLI and loopback HTTP endpoint use the same Go implementation.

From `control-plane/catalog-service` run

```sh
go build -o /tmp/runai-hf-estimate ./cmd/hf-estimate
echo '{"model":"openai/gpt-oss-120b"}' | /tmp/runai-hf-estimate
```

The only required field is `model`. By default, one sequence uses the model's full configured context, counting prompt and generated tokens together. Optional fields are `contextLength`, `batchSize` and `revision` (main or a full commit SHA). For the local API, start `/tmp/runai-hf-estimate -serve`, then run

```sh
curl -sS http://127.0.0.1:8081/api/v1/catalog/right-sizing/estimate \
  -H 'Content-Type: application/json' -d '{"model":"openai/gpt-oss-120b"}'
```

The response includes the resolved HF commit, runtime assumptions, and four `layouts`. Each estimated layout reports `minimumGpuMemoryPerDeviceBytes` and its component bytes. The minimum is the capacity required **under the stated serving assumptions**. For example, `Qwen/Qwen2.5-7B-Instruct-AWQ` has 28 query heads. TP 1, 2 and 4 each get a number. TP 8 gets `reasonCode: unsupported_layout` because 28 heads cannot be evenly split eight ways.

## How Run:ai calculates the estimate

The Go client resolves the model ID once and reads the pinned config, optional weight index and Safetensors headers. It reads two HTTP byte ranges per shard and verifies the tensor names, dimensions, storage lengths and offsets. All four calculations reuse the same metadata. Only the optional comparison command uses hf-mem and raw NIM profiles.

| Per-GPU component | Calculation |
| --- | --- |
| Weights | Split each tensor along its physical parallel axis. Shard Q, output and FFN projections. Split K/V across at most the available KV heads and replicate them across surplus ranks. Count norms, routers and row-output biases in full on each rank. Pad vocabulary rows to 64 and count tied embeddings once. |
| Packed weights | Count actual stored bytes, including AWQ scales/zeros and MXFP4 blocks/scales. Round each GPT-OSS expert's local FFN width up to a whole 32-value storage block, including the matching gate/up rows. All experts are resident. |
| KV cache | `2 × batch × sum(retained tokens per layer) × local KV heads × head dimension × 2 bytes`. The first factor accounts for K and V. Round tokens up to blocks of 16. Full-attention layers retain the requested context. Sliding layers use up to `min(context, window − 1 + 2048)` tokens, including space for the active prefill chunk. |
| Workspace | Use up to 2,048 prefill tokens. Model two hidden-state buffers plus the larger of local Q/K/V and gated-FFN intermediates at 2 bytes per element. Include routed inputs for active experts. Use the larger of that scratch allocation and one FP32 logits vector per sequence. Eager execution reuses scratch between layers. |
| Runtime and capacity | Reserve 512 MiB per GPU and another 64 MiB per GPU for TP communication when TP > 1. Return `ceil((weights + KV + workspace + reserves) / 0.90)` using integer arithmetic. Both reserves and the utilization target are PoC assumptions. |

The estimator models one pipeline stage, eager execution, native checkpoint precision, no expert parallelism, CPU offload, LoRA or graph capture. Kernel alignment beyond storage blocks, checkpoint loading peaks and hardware-specific runtime allocations can increase required capacity. Device fit requires validation with the intended engine and GPU. [vLLM parallel linear layers](https://docs.vllm.ai/en/stable/api/vllm/model_executor/layers/linear/)

## Worked comparison

Public checkpoint `openai/gpt-oss-120b`, revision `b5c939de8f754692c1647ca79fbf85e8c1e70f8a`, batch 1. Values are **decimal GB per GPU**. The 131,072-token columns use the model-ID-only default. The 4,096-token columns show the effect of a shorter context. [Checkpoint configuration](https://huggingface.co/openai/gpt-oss-120b/blob/b5c939de8f754692c1647ca79fbf85e8c1e70f8a/config.json)

| TP | Run:ai at 131,072 | hf-mem at 131,072 | Run:ai at 4,096 | hf-mem at 4,096 | Raw NIM profile minimum |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 78.74 | 86.03 | 73.54 | 80.82 | 72 |
| 2 | 39.81 | 45.73 | 37.21 | 43.13 | 46 |
| 4 | 20.69 | 23.66 | 19.39 | 22.36 | 25 |
| 8 | 11.13 | 12.58 | 10.47 | 11.92 | 14 |

NIM publishes per-device minima for named profiles. The comparison takes the smallest published value for each TP at tag `2.0.13`, vLLM, MXFP4, PP 1, LoRA disabled. The profile metadata omits serving context, batch size and the exact HF commit. hf-mem 1.1.2 accepts the published device budget plus TP as an input and returns recommended capacity for the whole group. Its columns show that total divided by TP. For TP 2, 4 and 8, it also warns about 128-value kernel alignment. At TP 8 the default Run:ai figure is 2.87 GB below the published NIM minimum. These results have not been validated by loading the model on GPUs. [Raw NIM profiles](https://api.ngc.nvidia.com/v2/nim/openai/gpt-oss-120b/2.0.13/metadata) · [hf-mem](https://github.com/alvarobartt/hf-mem)

To reproduce the comparison, pass a completed estimate into the separate Go comparison command. It runs the upstream hf-mem CLI as a reference. The Run:ai estimator and its tests run with Go alone.

```sh
echo '{"model":"openai/gpt-oss-120b","revision":"b5c939de8f754692c1647ca79fbf85e8c1e70f8a"}' |
  /tmp/runai-hf-estimate > /tmp/runai-gpt-oss-estimate.json
go build -o /tmp/runai-compare ./cmd/hf-estimate/compare
uv run --no-project --with hf-mem==1.1.2 /tmp/runai-compare < /tmp/runai-gpt-oss-estimate.json
```

## Coverage and tests

The prototype recognizes public text-only Llama, Mistral, Qwen2, dense Qwen3, and GPT-OSS checkpoints with supported tensor layouts. It handles FP16/BF16, GEMM-packed 4-bit AWQ with zero points, and GPT-OSS native MXFP4. Unsupported metadata gets an explicit reason. Gated credentials, offline caching, deployment and GPU qualification are outside this draft. The command runs independently of the installed Run:ai CLI and catalog service.

```sh
go test ./cmd/hf-estimate
```
