# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Private CPU worker for the model-only sizing PoC."""

import json
import re
import struct
import sys
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

import hf_mem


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
    fields(request, {"model", "revision", "contextLength", "batchSize", "layouts"})
    model = request.get("model")
    if isinstance(model, str):
        model = model.removeprefix("https://huggingface.co/").removesuffix("/")
    part = r"[a-zA-Z0-9_][a-zA-Z0-9._-]{0,95}"
    if (
        not isinstance(model, str)
        or not re.fullmatch(f"{part}/{part}", model)
        or ".." in model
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
    layouts = request.get("layouts", [])
    if not isinstance(layouts, list) or len(layouts) > 8:
        raise InvalidRequest("layouts must be an array with at most eight entries")
    for layout in layouts:
        fields(layout, {"tensorParallelSize", "gpuMemoryPerDeviceBytes"})
        count = integer(layout.get("tensorParallelSize"), "tensorParallelSize", 8)
        if count not in (1, 2, 4, 8):
            raise InvalidRequest(
                "supported tensorParallelSize values are 1, 2, 4 and 8"
            )
        integer(layout.get("gpuMemoryPerDeviceBytes"), "gpuMemoryPerDeviceBytes", 2**50)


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


def snapshot(model, revision, directory):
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
    (directory / "config.json").write_text(json.dumps(config))
    for name in (
        "hf_quant_config.json",
        "quantize_config.json",
        "quant_config.json",
        "generation_config.json",
    ):
        if name in files:
            (directory / name).write_text(json.dumps(fetch_json(f"{base}/{name}")))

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
        (directory / index).write_text(json.dumps(manifest))
    else:
        expected["model.safetensors"] = None
    if not expected or len(expected) > 256 or not expected.keys() <= files:
        raise MetadataUnavailable(
            "The selected checkpoint has an incomplete or unsupported shard set."
        )

    # Keep only headers on disk. Verify each tensor belongs to the pinned shard
    # before giving hf-mem a local snapshot to reuse for every candidate layout.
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
        for tensor in tensors.values():
            start, end = tensor["data_offsets"]
            if not (
                type(start) is int
                and type(end) is int
                and 0 <= start <= end <= size - length - 8
            ):
                raise MetadataUnavailable("Tensor offsets exceed the shard size.")
        (directory / name).write_bytes(prefix + header)
    return sha, config


def calculate(request, directory, sha, config):
    context = request.get("contextLength", config.get("max_position_embeddings"))
    if not isinstance(context, int) or context <= 0:
        raise MetadataUnavailable("Missing a usable model context length.")
    if context > config.get("max_position_embeddings", context):
        raise InvalidRequest(
            "contextLength exceeds the checkpoint's configured maximum"
        )
    batch = request.get("batchSize", 1)
    options = dict(
        engine="vllm",
        format="safetensors",
        max_model_len=context,
        batch_size=batch,
        max_num_seqs=batch,
        max_num_batched_tokens=2048,
        gpu_memory_utilization=0.90,
    )
    baseline = hf_mem.run(str(directory), **options)
    if (
        not isinstance(baseline, hf_mem.Estimate)
        or not baseline.recommended_gpu_memory
        or baseline.kv_cache is None
    ):
        raise MetadataUnavailable(
            "The estimator could not size this serving configuration."
        )
    result = {
        "status": "estimated",
        "model": request["model"],
        "revision": sha,
        "estimatorVersion": "hf-mem@" + hf_mem.__version__,
        "runtime": {
            "engine": "vllm",
            "contextLength": context,
            "batchSize": batch,
            "maxNumSeqs": batch,
            "maxNumBatchedTokens": 2048,
            "gpuMemoryUtilization": 0.90,
            "kvCacheDtype": baseline.kv_cache.dtype,
        },
        "singleGpuEstimateBytes": baseline.recommended_gpu_memory,
        "weightsBytes": baseline.weights.bytes,
        "kvCacheBytes": baseline.kv_cache.bytes,
        "warnings": baseline.warnings,
        "layouts": [],
    }
    for layout in request.get("layouts", []):
        count = layout["tensorParallelSize"]
        capacity = layout["gpuMemoryPerDeviceBytes"]
        # GiB is binary, so converting these bounded integer bytes round-trips exactly.
        budget = f"{count}x{capacity / 2**30}GiB"
        candidate = hf_mem.run(str(directory), gpu_memory=budget, **options)
        if (
            candidate.fit is None
            or candidate.fit.gpus != count
            or candidate.recommended_gpu_memory is None
        ):
            raise MetadataUnavailable(
                "The estimator could not evaluate the requested layout."
            )
        result["layouts"].append(
            {
                **layout,
                "pipelineParallelSize": 1,
                "memoryFits": candidate.fit.fits
                and candidate.recommended_gpu_memory <= count * capacity,
                "estimatedTotalGpuMemoryBytes": candidate.recommended_gpu_memory,
                "warnings": candidate.warnings,
            }
        )
    return result


def main():
    if hf_mem.__version__ != "1.1.2":
        raise RuntimeError("Install the pinned hf-mem requirements.")
    request = json.load(sys.stdin)
    try:
        validate(request)
        with TemporaryDirectory(prefix="runai-hf-estimate-") as tmp:
            directory = Path(tmp)
            sha, config = snapshot(
                request["model"], request.get("revision", "main"), directory
            )
            result = calculate(request, directory, sha, config)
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
