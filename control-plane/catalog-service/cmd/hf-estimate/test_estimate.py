# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

import json
import struct
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import estimate


class EstimateTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        self.sha = "a" * 40
        self.model = "example/tiny"
        self.config = {
            "architectures": ["LlamaForCausalLM"],
            "model_type": "llama",
            "torch_dtype": "float16",
            "num_hidden_layers": 2,
            "hidden_size": 128,
            "num_attention_heads": 4,
            "num_key_value_heads": 2,
            "intermediate_size": 256,
            "max_position_embeddings": 8192,
            "vocab_size": 128,
        }
        self.name = "model-00001-of-00001.safetensors"
        self.files = ["config.json", "model.safetensors.index.json", self.name]
        self.tensors = {
            "model.embed_tokens.weight": {
                "dtype": "F16",
                "shape": [128, 128],
                "data_offsets": [0, 32768],
            }
        }

    def snapshot(self):
        def metadata(url):
            if "/api/models/" in url:
                return {
                    "sha": self.sha,
                    "siblings": [{"rfilename": name} for name in self.files],
                }
            self.assertIn(self.sha, url)
            if url.endswith("config.json"):
                return self.config
            return {"weight_map": {"model.embed_tokens.weight": self.name}}

        def byte_range(url, start, end):
            self.assertIn(self.sha, url)
            header = json.dumps(self.tensors).encode()
            data = struct.pack("<Q", len(header)) + header
            return data[start : end + 1], len(data) + 32768

        with (
            patch.object(estimate, "fetch_json", side_effect=metadata),
            patch.object(estimate, "read_range", side_effect=byte_range),
        ):
            return estimate.snapshot(self.model, "main", self.root)

    def test_real_estimator_reads_headers_and_budget_separately(self):
        sha, config = self.snapshot()
        request = {"model": self.model}
        baseline = estimate.calculate(request, self.root, sha, config)
        self.assertEqual(baseline["weightsBytes"], 32768)
        self.assertEqual(baseline["runtime"]["contextLength"], 8192)
        self.assertEqual(baseline["layouts"], [])
        request.update(
            contextLength=4096,
            layouts=[
                {"tensorParallelSize": 1, "gpuMemoryPerDeviceBytes": 1024},
                {"tensorParallelSize": 2, "gpuMemoryPerDeviceBytes": 46_000_000_000},
            ],
        )
        result = estimate.calculate(request, self.root, sha, config)
        self.assertEqual(result["revision"], self.sha)
        self.assertEqual(result["kvCacheBytes"] * 2, baseline["kvCacheBytes"])
        self.assertEqual(
            [candidate["memoryFits"] for candidate in result["layouts"]], [False, True]
        )
        self.assertGreater(result["layouts"][1]["estimatedTotalGpuMemoryBytes"], 0)

    def test_incomplete_index(self):
        self.files.remove(self.name)
        with self.assertRaises(estimate.MetadataUnavailable):
            self.snapshot()

    def test_missing_indexed_tensor(self):
        self.tensors.clear()
        with self.assertRaises(estimate.MetadataUnavailable):
            self.snapshot()

    def test_invalid_layouts_and_models(self):
        for change in [
            {"model": "../tiny"},
            {"model": "/etc/passwd"},
            {"revision": "invalid"},
            {"batchSize": False},
            {"clusterId": "cluster"},
            {"layouts": [{"tensorParallelSize": 2, "gpuMemoryPerDeviceBytes": 0}]},
        ]:
            with (
                self.subTest(change=change),
                self.assertRaises(estimate.InvalidRequest),
            ):
                estimate.validate({"model": self.model, **change})
        request = {"model": "https://huggingface.co/example/tiny"}
        estimate.validate(request)
        self.assertEqual(request["model"], self.model)

    def test_context_above_model_maximum(self):
        sha, config = self.snapshot()
        with self.assertRaises(estimate.InvalidRequest):
            estimate.calculate(
                {"model": self.model, "contextLength": 8193}, self.root, sha, config
            )
