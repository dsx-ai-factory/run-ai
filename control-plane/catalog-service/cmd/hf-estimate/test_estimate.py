# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

import json
from math import prod
import struct
import unittest
from unittest.mock import patch

import estimate


class EstimateTests(unittest.TestCase):
    model = "example/tiny"
    sha = "a" * 40
    shard = "model-00001-of-00001.safetensors"

    def setUp(self):
        self.config = dict(
            model_type="llama",
            architectures=["LlamaForCausalLM"],
            hidden_size=64,
            num_attention_heads=8,
            num_key_value_heads=2,
            num_hidden_layers=1,
            intermediate_size=128,
            vocab_size=64,
            max_position_embeddings=8192,
            tie_word_embeddings=True,
        )
        self.tensors = {}
        self.offset = 0
        self.add("model.embed_tokens.weight", [64, 64])
        self.add("model.norm.weight", [64])
        self.prefix = "model.layers.0."
        for name in ("input_layernorm", "post_attention_layernorm"):
            self.add(self.prefix + name + ".weight", [64])
        for name, width in (("q", 64), ("k", 16), ("v", 16), ("o", 64)):
            self.add(self.prefix + f"self_attn.{name}_proj.weight", [width, 64])
        for name in ("gate_proj", "up_proj", "down_proj"):
            self.add(
                self.prefix + "mlp." + name + ".weight",
                [64, 128] if name == "down_proj" else [128, 64],
            )

    def add(self, name, shape, dtype="F16"):
        start = self.offset
        self.offset += prod(shape) * {"F16": 2, "I32": 4, "U8": 1}[dtype]
        self.tensors[name] = dict(
            dtype=dtype, shape=shape, data_offsets=[start, self.offset]
        )

    def run_estimate(self, **options):
        return estimate.calculate(
            {"model": self.model, **options}, self.sha, self.config, self.tensors
        )

    def test_model_only_four_rank_estimates(self):
        result = self.run_estimate()
        self.assertEqual(result["runtime"]["contextLength"], 8192)
        self.assertEqual(result["runtime"]["batchSize"], 1)
        self.assertEqual(
            [r["tensorParallelSize"] for r in result["layouts"]], [1, 2, 4, 8]
        )
        one, _, four, eight = result["layouts"]
        self.assertEqual(one["weightsBytes"], 78208)
        # TP4: replicated norms + sharded embedding/Q/O/MLP + two replicated KV heads.
        self.assertEqual(four["weightsBytes"], 384 + 2048 + 2048 + 2048 + 12288 + 2048)
        self.assertEqual(four["kvCacheBytes"], 262144)
        self.assertEqual(eight["kvCacheBytes"], four["kvCacheBytes"])
        self.assertEqual(four["workspaceBytes"], 1048576)
        subtotal = 20864 + 262144 + 1048576 + (512 + 64) * 2**20
        self.assertEqual(
            four["minimumGpuMemoryPerDeviceBytes"], (subtotal * 10 + 8) // 9
        )

    def test_context_batch_block_rounding_and_sliding_prefill(self):
        self.config["layer_types"] = ["sliding_attention"]
        self.config["sliding_window"] = 128
        row = self.run_estimate(contextLength=17, batchSize=2)["layouts"][0]
        self.assertEqual(row["kvCacheBytes"], 2 * 32 * 2 * 2 * 8 * 2)
        self.assertEqual(estimate.retained_tokens(self.config, 8192), 2176)
        with self.assertRaises(estimate.InvalidRequest):
            self.run_estimate(contextLength=8193)

    def test_incompatible_heads_keep_other_layouts(self):
        self.config.update(num_attention_heads=4, head_dim=16, num_key_value_heads=1)
        rows = self.run_estimate()["layouts"]
        self.assertEqual(
            [r["status"] for r in rows], ["estimated"] * 3 + ["unavailable"]
        )
        self.assertEqual(rows[-1]["reasonCode"], "unsupported_layout")
        self.assertNotIn("minimumGpuMemoryPerDeviceBytes", rows[-1])

    def test_native_awq_counts_packed_weights_zeros_and_scales(self):
        self.config["quantization_config"] = dict(
            quant_method="awq", bits=4, group_size=16, zero_point=True, version="gemm"
        )
        base = self.prefix + "mlp.down_proj."
        del self.tensors[base + "weight"]
        self.add(base + "qweight", [128, 8], "I32")
        self.add(base + "qzeros", [8, 8], "I32")
        self.add(base + "scales", [8, 64])
        rows = self.run_estimate()["layouts"]
        self.assertEqual(rows[0]["weightsBytes"], 78208 - 16384 + 4096 + 256 + 1024)
        self.assertEqual(
            rows[2]["weightsBytes"], 20864 - 4096 + (4096 + 256 + 1024) // 4
        )

    def test_native_mxfp4_pads_blocks_and_replicates_down_bias(self):
        self.config.update(
            model_type="gpt_oss",
            intermediate_size=96,
            num_local_experts=8,
            num_experts_per_tok=2,
            quantization_config={"quant_method": "mxfp4"},
        )
        for name in ("gate_proj", "up_proj", "down_proj"):
            del self.tensors[self.prefix + "mlp." + name + ".weight"]
        self.add(self.prefix + "self_attn.sinks", [8])
        self.add(self.prefix + "mlp.router.weight", [8, 64])
        self.add(self.prefix + "mlp.router.bias", [8])
        for name, shape in (("gate_up_proj", [8, 192, 2]), ("down_proj", [8, 64, 3])):
            base = self.prefix + "mlp.experts." + name
            self.add(base + "_blocks", [*shape, 16], "U8")
            self.add(base + "_scales", shape, "U8")
            self.add(base + "_bias", shape[:2])
        row = self.run_estimate()["layouts"][2]
        dense = 20864 - 12288 + 4 + 8 * 64 * 2 + 8 * 2
        # TP4 stores 32 intermediate channels per rank (24 logical).
        gate = 8 * 64 * 2 * 17 + 8 * 64 * 2
        down = 8 * 64 * 1 * 17 + 8 * 64 * 2
        self.assertEqual(row["weightsBytes"], dense + gate + down)

    def test_tied_output_and_qwen3_head_norms(self):
        self.config["model_type"] = "qwen3"
        self.add("lm_head.weight", [64, 64])
        for name in ("q_norm", "k_norm"):
            self.add(self.prefix + f"self_attn.{name}.weight", [8])
        rows = self.run_estimate()["layouts"]
        self.assertEqual(rows[0]["weightsBytes"], 78208 + 32)
        self.assertEqual(rows[2]["weightsBytes"], 20864 + 32)

    def test_mistral_sliding_cache(self):
        self.config.update(model_type="mistral", sliding_window=128)
        self.assertEqual(estimate.retained_tokens(self.config, 8192), 2176)

    def test_rejects_partial_or_unsupported_checkpoints(self):
        with (
            patch.dict(self.config, {"model_type": "unknown"}),
            self.assertRaises(estimate.MetadataUnavailable),
        ):
            self.run_estimate()
        with (
            patch.dict(self.config, {"quantization_config": {"quant_method": "gptq"}}),
            self.assertRaises(estimate.MetadataUnavailable),
        ):
            self.run_estimate()
        del self.tensors["model.norm.weight"]
        with self.assertRaises(estimate.MetadataUnavailable):
            self.run_estimate()

    def snapshot(self, indexed):
        base = f"https://huggingface.co/{self.model}/resolve/{self.sha}"
        metadata = {
            f"https://huggingface.co/api/models/{self.model}/revision/main": {
                "sha": self.sha,
                "siblings": [
                    {"rfilename": n}
                    for n in ("config.json", "model.safetensors.index.json", self.shard)
                ],
            },
            base + "/config.json": self.config,
            base + "/model.safetensors.index.json": {
                "weight_map": {k: self.shard for k in indexed}
            },
        }
        header = json.dumps(self.tensors).encode()
        ranges = {(0, 7): struct.pack("<Q", len(header)), (8, 7 + len(header)): header}

        def read(url, start, end):
            self.assertEqual(url, base + "/" + self.shard)
            return ranges.pop((start, end)), 8 + len(header) + self.offset

        with (
            patch.object(estimate, "fetch_json", side_effect=metadata.__getitem__),
            patch.object(estimate, "read_range", side_effect=read),
        ):
            result = estimate.snapshot(self.model, "main")
        self.assertFalse(ranges)
        return result

    def test_reads_only_pinned_metadata_and_rejects_incomplete_index(self):
        self.assertEqual(
            self.snapshot(self.tensors), (self.sha, self.config, self.tensors)
        )
        with self.assertRaises(estimate.MetadataUnavailable):
            self.snapshot(["missing.weight"])

    def test_model_is_only_required_input(self):
        for model in ("example/tiny", "tiny", "https://huggingface.co/example/tiny"):
            estimate.validate({"model": model})
        for extra in (
            {"model": "../tiny"},
            {"clusterId": "cluster"},
            {"layouts": []},
            {"batchSize": False},
        ):
            with self.subTest(extra=extra), self.assertRaises(estimate.InvalidRequest):
                estimate.validate({"model": self.model, **extra})
