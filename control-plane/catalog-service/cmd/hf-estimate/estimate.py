# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Private CPU worker for the model-only sizing PoC."""

import json
from math import prod
import re
import struct
import sys
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen


class InvalidRequest(ValueError):
    pass


class MetadataUnavailable(ValueError):
    pass


def integer(value, name, maximum):
    if type(value) is not int or not 1 <= value <= maximum:
        raise InvalidRequest(f"{name} must be an integer from 1 through {maximum}")
    return value


def fields(obj, allowed):
    if not isinstance(obj, dict) or obj.keys() - allowed:
        raise InvalidRequest(f"Expected an object with fields from {sorted(allowed)}")


def validate(request):
    fields(request, {"model", "revision", "contextLength", "batchSize"})
    model = request.get("model")
    if isinstance(model, str):
        model = model.removeprefix("https://huggingface.co/").removesuffix("/")
    part = r"[a-zA-Z0-9_][a-zA-Z0-9._-]{0,95}"
    if (
        not isinstance(model, str)
        or not re.fullmatch(f"(?:{part}/)?{part}", model)
        or ".." in model
        or "--" in model
    ):
        raise InvalidRequest("model must be a public Hub ID or model URL")
    request["model"] = model
    revision = request.get("revision", "main")
    if not isinstance(revision, str) or not (
        revision == "main" or re.fullmatch("[0-9a-f]{40}", revision)
    ):
        raise InvalidRequest("revision must be main or a full commit SHA")
    if "contextLength" in request:
        integer(request["contextLength"], "contextLength", 2**31 - 1)
    integer(request.get("batchSize", 1), "batchSize", 1024)


def fetch_json(url):
    with urlopen(url, timeout=15) as response:
        data = response.read(4 * 1024**2 + 1)
    if len(data) > 4 * 1024**2:
        raise MetadataUnavailable("Metadata JSON exceeds the PoC size limit.")
    return json.loads(data)


def read_range(url, start, end):
    interval = f"{start}-{end}"
    request = Request(
        f"{url}?range={interval}",
        headers={"Range": f"bytes={interval}", "Accept-Encoding": "identity"},
    )
    with urlopen(request, timeout=15) as response:
        match = re.fullmatch(
            rf"bytes {interval}/([0-9]+)", response.headers.get("Content-Range", "")
        )
        if response.status != 206 or not match:
            raise MetadataUnavailable(
                "Hub did not return the requested header byte range."
            )
        length = end - start + 1
        data = response.read(length + 1)
        if len(data) != length:
            raise MetadataUnavailable("Incomplete tensor header.")
        return data, int(match[1])


def snapshot(model, revision):
    info = fetch_json(f"https://huggingface.co/api/models/{model}/revision/{revision}")
    sha = info["sha"]
    if not re.fullmatch("[0-9a-f]{40}", sha) or revision not in ("main", sha):
        raise MetadataUnavailable("Unexpected Hub revision.")
    base = f"https://huggingface.co/{model}/resolve/{sha}"
    files = {entry["rfilename"] for entry in info["siblings"]}
    if "config.json" not in files:
        raise MetadataUnavailable("Missing model configuration.")
    config = fetch_json(base + "/config.json")
    if not any(
        name.endswith("ForCausalLM") for name in config.get("architectures", [])
    ) or any(key in config for key in ("vision_config", "text_config", "audio_config")):
        raise MetadataUnavailable("The PoC supports text-only causal language models.")
    index = "model.safetensors.index.json"
    expected = {}
    if index in files:
        manifest = fetch_json(f"{base}/{index}")
        for tensor, filename in manifest["weight_map"].items():
            if not isinstance(filename, str) or not re.fullmatch(
                r"model-[0-9]+-of-[0-9]+\.safetensors", filename
            ):
                raise MetadataUnavailable("Unsupported shard filename.")
            expected.setdefault(filename, set()).add(tensor)
    else:
        expected["model.safetensors"] = None
    if not expected or len(expected) > 256 or not expected.keys() <= files:
        raise MetadataUnavailable(
            "The selected checkpoint has an incomplete or unsupported shard set."
        )

    checkpoint = {}
    total_headers = 0
    for name, tensor_names in expected.items():
        url = f"{base}/{name}"
        prefix, size = read_range(url, 0, 7)
        length = struct.unpack("<Q", prefix)[0]
        total_headers += length
        if (
            not 2 <= length <= min(8 * 1024**2, size - 8)
            or total_headers > 64 * 1024**2
        ):
            raise MetadataUnavailable("Invalid or oversized tensor header.")
        header, actual_size = read_range(url, 8, 7 + length)
        tensors = json.loads(header)
        tensors.pop("__metadata__", None)
        if (
            actual_size != size
            or not tensors
            or (tensor_names is not None and tensors.keys() != tensor_names)
        ):
            raise MetadataUnavailable("Tensor header does not match its index.")
        intervals = []
        for tensor in tensors.values():
            start, end = tensor["data_offsets"]
            if not (
                type(start) is int
                and type(end) is int
                and 0 <= start <= end <= size - length - 8
            ):
                raise MetadataUnavailable("Tensor offsets exceed the shard size.")
            intervals.append((start, end))
        previous = 0
        for start, end in sorted(intervals):
            if start != previous:
                raise MetadataUnavailable("Overlapping or missing checkpoint storage.")
            previous = end
        if previous != size - length - 8:
            raise MetadataUnavailable(
                "Tensor storage does not account for the shard size."
            )
        if checkpoint.keys() & tensors.keys():
            raise MetadataUnavailable("Duplicate tensor across checkpoint shards.")
        checkpoint.update(tensors)
    return sha, config, checkpoint


TP_SIZES = (1, 2, 4, 8)
PREFILL_TOKENS = 2048
CACHE_BLOCK_TOKENS = 16
RUNTIME_BYTES = 512 * 2**20
COLLECTIVE_BYTES = 64 * 2**20
DTYPE_BYTES = {"BF16": 2, "F16": 2, "I32": 4, "U8": 1}


class UnsupportedLayout(ValueError):
    pass


def ceil_div(n, d):
    return (n + d - 1) // d


def positive(config, key):
    value = config[key]
    if type(value) is not int or value <= 0:
        raise MetadataUnavailable(f"Expected a positive integer for {key}.")
    return value


def tensor_plan(config, tensors):
    """Build the expected tensor inventory, including the physical packing axes."""
    family = config.get("model_type")
    if family not in ("llama", "mistral", "qwen2", "qwen3", "gpt_oss"):
        raise MetadataUnavailable(f"Unsupported text model family: {family}.")
    quant = config.get("quantization_config") or {}
    method = quant.get("quant_method")
    if family == "gpt_oss":
        if method != "mxfp4":
            raise MetadataUnavailable("GPT-OSS requires native MXFP4 expert weights.")
    elif method is not None and not (
        method == "awq"
        and quant.get("bits") == 4
        and str(quant.get("version", "")).lower() == "gemm"
        and quant.get("zero_point") is True
    ):
        raise MetadataUnavailable(f"Unsupported checkpoint quantization: {method}.")

    layers = positive(config, "num_hidden_layers")
    if layers > 1024:
        raise MetadataUnavailable("Unsupported layer count.")
    hidden = positive(config, "hidden_size")
    inner = positive(config, "intermediate_size")
    heads = positive(config, "num_attention_heads")
    kv = (
        positive(config, "num_key_value_heads")
        if "num_key_value_heads" in config
        else heads
    )
    dim = positive(config, "head_dim") if "head_dim" in config else hidden // heads
    if not dim or heads % kv or ("head_dim" not in config and hidden % heads):
        raise MetadataUnavailable("Inconsistent attention head geometry.")
    vocab = positive(config, "vocab_size")
    plan = []
    consumed = set()

    def take(name, shape, split=None, axis=0, dtype=None, tied_alias=False):
        tensor = tensors.get(name)
        if tensor is None:
            raise MetadataUnavailable(f"Missing tensor {name}.")
        storage = tensor["dtype"]
        if storage not in ((dtype,) if dtype else ("F16", "BF16")) or tensor[
            "shape"
        ] != list(shape):
            raise MetadataUnavailable(f"Unsupported shape or dtype for {name}.")
        start, end = tensor["data_offsets"]
        size = end - start
        if size != prod(shape) * DTYPE_BYTES[storage]:
            raise MetadataUnavailable(f"Inconsistent storage length for {name}.")
        consumed.add(name)
        if not tied_alias:
            plan.append((size, split, shape[axis]))

    take("model.embed_tokens.weight", (vocab, hidden), "vocab")
    if "lm_head.weight" in tensors or not config.get("tie_word_embeddings", False):
        take(
            "lm_head.weight",
            (vocab, hidden),
            "vocab",
            tied_alias=config.get("tie_word_embeddings", False),
        )
    take("model.norm.weight", (hidden,))
    for i in range(layers):
        prefix = f"model.layers.{i}."
        take(prefix + "input_layernorm.weight", (hidden,))
        take(prefix + "post_attention_layernorm.weight", (hidden,))
        if family == "qwen3":
            take(prefix + "self_attn.q_norm.weight", (dim,))
            take(prefix + "self_attn.k_norm.weight", (dim,))
        projections = [
            ("self_attn.q_proj", heads * dim, hidden, "column"),
            ("self_attn.k_proj", kv * dim, hidden, "kv"),
            ("self_attn.v_proj", kv * dim, hidden, "kv"),
            ("self_attn.o_proj", hidden, heads * dim, "row"),
        ]
        if family == "gpt_oss":
            experts = positive(config, "num_local_experts")
            if inner % 32 or hidden % 32:
                raise MetadataUnavailable(
                    "MXFP4 experts require whole 32-value blocks."
                )
            take(prefix + "self_attn.sinks", (heads,), "column")
            take(prefix + "mlp.router.weight", (experts, hidden))
            take(prefix + "mlp.router.bias", (experts,))
            for gate, shape, role, axis in (
                ("gate_up_proj", (experts, 2 * inner, hidden // 32), "expert_gate", 1),
                ("down_proj", (experts, hidden, inner // 32), "expert_down", 2),
            ):
                base = prefix + "mlp.experts." + gate
                take(base + "_blocks", (*shape, 16), role, axis, "U8")
                take(base + "_scales", shape, role, axis, "U8")
                take(base + "_bias", shape[:2], role if axis == 1 else None, 1)
        else:
            projections.extend(
                (
                    ("mlp.gate_proj", inner, hidden, "column"),
                    ("mlp.up_proj", inner, hidden, "column"),
                    ("mlp.down_proj", hidden, inner, "row"),
                )
            )
        for name, output, inputs, role in projections:
            base = prefix + name
            if method == "awq" and base + ".qweight" in tensors:
                group = positive(quant, "group_size")
                if inputs % group or output % 8:
                    raise MetadataUnavailable(f"Unsupported AWQ packing for {base}.")
                axis = 0 if role == "row" else 1
                take(base + ".qweight", (inputs, output // 8), role, axis, "I32")
                take(
                    base + ".qzeros", (inputs // group, output // 8), role, axis, "I32"
                )
                take(base + ".scales", (inputs // group, output), role, axis)
            else:
                take(
                    base + ".weight", (output, inputs), role, 1 if role == "row" else 0
                )
            if base + ".bias" in tensors:
                take(base + ".bias", (output,), None if role == "row" else role)
    if consumed != tensors.keys():
        raise MetadataUnavailable("Checkpoint contains unrecognized tensors.")
    return plan, heads, kv, dim


def rank_weights(plan, tp, kv):
    total = 0
    for size, role, width in plan:
        parts = min(tp, kv) if role == "kv" else tp
        if role is None:
            total += size
            continue
        if role == "vocab":
            local_width = ceil_div(ceil_div(width, 64) * 64, tp)
        elif role == "expert_gate":
            # Each gate/up pair must cover the same padded local FFN dimension
            # as the down projection's whole 32-value MXFP4 blocks.
            local_width = 64 * ceil_div(width, 64 * tp)
        elif role == "expert_down":
            local_width = ceil_div(width, tp)
        else:
            if width % parts:
                raise UnsupportedLayout(
                    "Tensor-parallel split crosses a head, packed word or quantization group."
                )
            local_width = width // parts
        total += size // width * local_width
    return total


def retained_tokens(config, context):
    layers = positive(config, "num_hidden_layers")
    kinds = config.get("layer_types")
    if kinds is None:
        if config["model_type"] == "mistral" and config.get("sliding_window"):
            kinds = ["sliding_attention"] * layers
        elif config.get("use_sliding_window") or (
            config.get("sliding_window") and "use_sliding_window" not in config
        ):
            raise MetadataUnavailable(
                "Sliding attention requires an explicit layer schedule."
            )
        else:
            kinds = ["full_attention"] * layers
    if len(kinds) != layers or set(kinds) - {"full_attention", "sliding_attention"}:
        raise MetadataUnavailable("Unsupported attention layer schedule.")
    # Sliding layers need space for retained history plus the current prefill chunk.
    total = 0
    for kind in kinds:
        tokens = context
        if kind == "sliding_attention":
            tokens = min(
                context, positive(config, "sliding_window") - 1 + PREFILL_TOKENS
            )
        total += ceil_div(tokens, CACHE_BLOCK_TOKENS) * CACHE_BLOCK_TOKENS
    return total


def calculate(request, sha, config, tensors):
    maximum = positive(config, "max_position_embeddings")
    context = request.get("contextLength", maximum)
    if context > maximum:
        raise InvalidRequest(
            "contextLength exceeds the checkpoint's configured maximum"
        )
    batch = request.get("batchSize", 1)
    plan, heads, kv, dim = tensor_plan(config, tensors)
    cache_tokens = retained_tokens(config, context)
    hidden = config["hidden_size"]
    inner = config["intermediate_size"]
    active = (
        positive(config, "num_experts_per_tok")
        if config["model_type"] == "gpt_oss"
        else 1
    )
    if active > config.get("num_local_experts", 1):
        raise MetadataUnavailable("Active expert count exceeds the expert inventory.")
    prefill = min(context * batch, PREFILL_TOKENS)
    layouts = []
    for tp in TP_SIZES:
        row = {"tensorParallelSize": tp, "pipelineParallelSize": 1}
        layouts.append(row)
        try:
            if heads % tp:
                raise UnsupportedLayout(
                    f"{heads} query heads cannot split evenly across TP {tp}."
                )
            if max(kv, tp) % min(kv, tp):
                raise UnsupportedLayout(
                    f"{kv} KV heads cannot shard or replicate evenly across TP {tp}."
                )
            if inner % tp:
                raise UnsupportedLayout(
                    f"FFN width {inner} cannot split evenly across TP {tp}."
                )
            weights = rank_weights(plan, tp, kv)
        except UnsupportedLayout as exc:
            row.update(
                status="unavailable", reasonCode="unsupported_layout", reason=str(exc)
            )
            continue
        local_kv = max(1, kv // tp)
        cache = 2 * batch * cache_tokens * local_kv * dim * 2
        local_inner = inner // tp
        if config["model_type"] == "gpt_oss":
            local_inner = ceil_div(local_inner, 32) * 32
        attention_width = (heads // tp + 2 * local_kv) * dim
        # Eager inference reuses scratch between layers. Model the larger of
        # attention, gated FFN (including routed inputs), and sampled logits.
        ffn_width = active * (2 * local_inner + hidden)
        scratch = max(
            prefill * 2 * (2 * hidden + max(attention_width, ffn_width)),
            batch * config["vocab_size"] * 4,
        )
        collective = COLLECTIVE_BYTES if tp > 1 else 0
        subtotal = weights + cache + scratch + RUNTIME_BYTES + collective
        row.update(
            status="estimated",
            weightsBytes=weights,
            kvCacheBytes=cache,
            workspaceBytes=scratch,
            runtimeReserveBytes=RUNTIME_BYTES,
            collectiveReserveBytes=collective,
            minimumGpuMemoryPerDeviceBytes=ceil_div(10 * subtotal, 9),
        )
    return {
        "status": "estimated"
        if any(r["status"] == "estimated" for r in layouts)
        else "unavailable",
        "model": request["model"],
        "revision": sha,
        "estimatorVersion": "runai-tp-v1",
        "runtime": {
            "contextLength": context,
            "batchSize": batch,
            "execution": "eager",
            "kvCacheBytesPerElement": 2,
            "maxNumBatchedTokens": PREFILL_TOKENS,
            "kvBlockTokens": CACHE_BLOCK_TOKENS,
            "gpuMemoryUtilization": 0.9,
            "expertParallelSize": 1,
            "nativeCheckpointPrecision": True,
        },
        "layouts": layouts,
    }


def main():
    request = json.load(sys.stdin)
    try:
        validate(request)
        sha, config, tensors = snapshot(
            request["model"], request.get("revision", "main")
        )
        result = calculate(request, sha, config, tensors)
    except InvalidRequest as exc:
        print(json.dumps({"reasonCode": "invalid_request", "reason": str(exc)}))
        return 2
    except HTTPError as exc:
        if exc.code in (401, 403, 404):
            print(
                json.dumps(
                    {
                        "reasonCode": "model_unavailable",
                        "reason": "Public checkpoint metadata is unavailable.",
                    }
                )
            )
            return 3
        print(
            json.dumps(
                {
                    "reasonCode": "hub_unavailable",
                    "reason": f"Hub returned HTTP {exc.code}.",
                }
            )
        )
        return 4
    except (URLError, TimeoutError, ConnectionError):
        print(
            json.dumps(
                {
                    "reasonCode": "hub_unavailable",
                    "reason": "Could not fetch checkpoint metadata.",
                }
            )
        )
        return 4
    except (
        MetadataUnavailable,
        ValueError,
        AttributeError,
        KeyError,
        TypeError,
        RuntimeError,
    ) as exc:
        result = {
            "status": "unavailable",
            "reasonCode": "unsupported_metadata",
            "reason": str(exc),
        }
    print(json.dumps(result))
    return 0


if __name__ == "__main__":
    sys.exit(main())
