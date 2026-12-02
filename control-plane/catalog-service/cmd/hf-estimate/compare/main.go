// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command compare reads a completed Run:ai GPT-OSS estimate on stdin and compares
// it with published NIM profiles and the external hf-mem reference executable.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

const model = "openai/gpt-oss-120b"
const nimURL = "https://api.ngc.nvidia.com/v2/nim/" + model + "/2.0.13/metadata"
const hfVersion = "1.1.2"

type estimate struct {
	Model    string          `json:"model"`
	Revision string          `json:"revision"`
	Status   string          `json:"status"`
	Runtime  json.RawMessage `json:"runtime"`
	Layouts  []struct {
		TP    int    `json:"tensorParallelSize"`
		Bytes *int64 `json:"minimumGpuMemoryPerDeviceBytes"`
	} `json:"layouts"`
}

type runtimeConfig struct {
	Context     int     `json:"contextLength"`
	Batch       int     `json:"batchSize"`
	Prefill     int     `json:"maxNumBatchedTokens"`
	Utilization float64 `json:"gpuMemoryUtilization"`
}

type profile struct {
	TP        int     `json:"tensor_parallel_size"`
	PP        int     `json:"pipeline_parallel_size"`
	Backend   string  `json:"inference_backend"`
	Precision string  `json:"precision"`
	LoRA      *bool   `json:"feat_lora"`
	GB        float64 `json:"min_vram_per_device_gb"`
	ID        string  `json:"profile_id"`
}

func nimProfiles(ctx context.Context) (map[int][]profile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nimURL, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("NIM returned %s", resp.Status)
	}
	var metadata struct {
		Profiles []profile `json:"profiles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&metadata); err != nil {
		return nil, err
	}
	lowest := map[int][]profile{}
	for _, p := range metadata.Profiles {
		if p.Precision != "mxfp4" || p.Backend != "vllm" || p.PP != 1 || p.LoRA == nil || *p.LoRA || p.GB <= 0 {
			continue
		}
		options := lowest[p.TP]
		switch {
		case len(options) == 0 || p.GB < options[0].GB:
			lowest[p.TP] = []profile{p}
		case p.GB == options[0].GB:
			lowest[p.TP] = append(options, p)
		}
	}
	return lowest, nil
}

type reference struct {
	Total    int64    `json:"recommended_gpu_memory"`
	Warnings []string `json:"warnings"`
}

func hfReference(ctx context.Context, revision string, cfg runtimeConfig, tp int, gb float64) (reference, error) {
	var ref reference
	cmd := exec.CommandContext(ctx, "hf-mem", model, "--revision", revision, "--engine", "vllm", "--format", "safetensors", "-o", "json",
		"--gpu-memory", fmt.Sprintf("%dx%gGB", tp, gb), "--gpu-memory-utilization", strconv.FormatFloat(cfg.Utilization, 'g', -1, 64),
		"--max-model-len", strconv.Itoa(cfg.Context), "--batch-size", strconv.Itoa(cfg.Batch), "--max-num-seqs", strconv.Itoa(cfg.Batch),
		"--max-num-batched-tokens", strconv.Itoa(cfg.Prefill))
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return ref, err
	}
	if err := json.Unmarshal(data, &ref); err != nil {
		return ref, err
	}
	if ref.Total <= 0 {
		return ref, errors.New("missing hf-mem recommended capacity")
	}
	return ref, nil
}

func compare(ctx context.Context, input io.Reader, output io.Writer) error {
	var e estimate
	if err := json.NewDecoder(input).Decode(&e); err != nil {
		return err
	}
	if e.Model != model || e.Status != "estimated" {
		return fmt.Errorf("pass a completed estimate for %s", model)
	}
	var cfg runtimeConfig
	if err := json.Unmarshal(e.Runtime, &cfg); err != nil {
		return err
	}
	version, err := exec.CommandContext(ctx, "hf-mem", "--version").Output()
	if err != nil || strings.TrimSpace(string(version)) != "hf-mem "+hfVersion {
		return errors.New("install hf-mem " + hfVersion + " on PATH to run the reference comparison")
	}
	profiles, err := nimProfiles(ctx)
	if err != nil {
		return err
	}
	var rows []map[string]any
	for _, layout := range e.Layouts {
		row := map[string]any{"tp": layout.TP, "runaiBytesPerDevice": layout.Bytes}
		rows = append(rows, row)
		options := profiles[layout.TP]
		if len(options) == 0 {
			row["comparisonUnavailable"] = "No matching raw NIM profile."
			continue
		}
		gb := options[0].GB
		ref, err := hfReference(ctx, e.Revision, cfg, layout.TP, gb)
		if err != nil {
			return fmt.Errorf("hf-mem TP %d: %w", layout.TP, err)
		}
		var ids []string
		for _, p := range options {
			ids = append(ids, p.ID)
		}
		sort.Strings(ids)
		row["nimMinimumGBPerDevice"] = gb
		row["nimProfileIds"] = ids
		row["hfMemRecommendedBytesTotal"] = ref.Total
		row["hfMemMeanBytesPerDevice"] = float64(ref.Total) / float64(layout.TP)
		row["hfMemWarnings"] = ref.Warnings
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(map[string]any{"model": model, "revision": e.Revision, "runtime": e.Runtime, "nimUrl": nimURL, "hfMemVersion": hfVersion, "rows": rows})
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := compare(ctx, os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}
