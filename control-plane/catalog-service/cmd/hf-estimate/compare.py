# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Compare a completed Run:ai estimate with two external references for GPT-OSS."""

import json
import sys
from urllib.request import urlopen

import hf_mem

MODEL = "openai/gpt-oss-120b"
TAG = "2.0.13"
NIM_URL = f"https://api.ngc.nvidia.com/v2/nim/{MODEL}/{TAG}/metadata"


def main():
    estimate = json.load(sys.stdin)
    if hf_mem.__version__ != "1.1.2":
        sys.exit("Use hf-mem==1.1.2 for this comparison.")
    if estimate.get("model") != MODEL or estimate.get("status") != "estimated":
        sys.exit(f"Pass a completed estimate for {MODEL} on stdin.")
    with urlopen(NIM_URL, timeout=20) as response:
        profiles = json.load(response)["profiles"]
    runtime = estimate["runtime"]
    rows = []
    for layout in estimate["layouts"]:
        tp = layout["tensorParallelSize"]
        matching = [
            p
            for p in profiles
            if p.get("precision") == "mxfp4"
            and p.get("inference_backend") == "vllm"
            and p.get("feat_lora") is False
            and p.get("pipeline_parallel_size") == 1
            and p.get("tensor_parallel_size") == tp
            and p.get("min_vram_per_device_gb", 0) > 0
        ]
        row = {
            "tp": tp,
            "runaiBytesPerDevice": layout.get("minimumGpuMemoryPerDeviceBytes"),
        }
        rows.append(row)
        if not matching:
            row["comparisonUnavailable"] = "No matching raw NIM profile."
            continue
        gb = min(p["min_vram_per_device_gb"] for p in matching)
        reference = hf_mem.run(
            MODEL,
            revision=estimate["revision"],
            engine="vllm",
            format="safetensors",
            gpu_memory=f"{tp}x{gb:g}GB",
            gpu_memory_utilization=runtime["gpuMemoryUtilization"],
            max_model_len=runtime["contextLength"],
            batch_size=runtime["batchSize"],
            max_num_seqs=runtime["batchSize"],
            max_num_batched_tokens=runtime["maxNumBatchedTokens"],
        )
        if (
            not isinstance(reference, hf_mem.Estimate)
            or not reference.recommended_gpu_memory
        ):
            sys.exit(f"hf-mem did not return a recommended capacity for TP={tp}.")
        row.update(
            nimMinimumGBPerDevice=gb,
            nimProfileIds=[
                p["profile_id"] for p in matching if p["min_vram_per_device_gb"] == gb
            ],
            hfMemRecommendedBytesTotal=reference.recommended_gpu_memory,
            hfMemMeanBytesPerDevice=reference.recommended_gpu_memory / tp,
            hfMemWarnings=reference.warnings,
        )
    print(
        json.dumps(
            {
                "model": MODEL,
                "revision": estimate["revision"],
                "runtime": runtime,
                "nimUrl": NIM_URL,
                "hfMemVersion": hf_mem.__version__,
                "rows": rows,
            },
            indent=2,
        )
    )


if __name__ == "__main__":
    main()
