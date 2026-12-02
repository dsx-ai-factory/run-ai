// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"math"
)

const (
	prefillTokens     = 2048
	cacheBlock        = 16
	runtimeReserve    = 512 << 20
	collectiveReserve = 64 << 20
)

// Checked arithmetic keeps oversized checkpoint metadata from wrapping into a small estimate.
type byteMath struct{ overflow bool }

func (m *byteMath) mul(factors ...int64) int64 {
	result := int64(1)
	for _, x := range factors {
		if x < 0 || (x != 0 && result > math.MaxInt64/x) {
			m.overflow = true
			return 0
		}
		result *= x
	}
	return result
}

func (m *byteMath) add(terms ...int64) int64 {
	var result int64
	for _, x := range terms {
		if x < 0 || result > math.MaxInt64-x {
			m.overflow = true
			return 0
		}
		result += x
	}
	return result
}

func ceilDiv(n, d int64) int64 {
	if n == 0 {
		return 0
	}
	return 1 + (n-1)/d
}

type memoryComponents struct {
	Weights    int64 `json:"weightsBytes"`
	Cache      int64 `json:"kvCacheBytes"`
	Workspace  int64 `json:"workspaceBytes"`
	Runtime    int64 `json:"runtimeReserveBytes"`
	Collective int64 `json:"collectiveReserveBytes"`
	Minimum    int64 `json:"minimumGpuMemoryPerDeviceBytes"`
}

type layout struct {
	TP         int64  `json:"tensorParallelSize"`
	PP         int    `json:"pipelineParallelSize"`
	Status     string `json:"status"`
	ReasonCode string `json:"reasonCode,omitempty"`
	Reason     string `json:"reason,omitempty"`
	*memoryComponents
}

type runtimeAssumptions struct {
	Context         int64   `json:"contextLength"`
	Batch           int64   `json:"batchSize"`
	Execution       string  `json:"execution"`
	KVBytes         int     `json:"kvCacheBytesPerElement"`
	Prefill         int     `json:"maxNumBatchedTokens"`
	Block           int     `json:"kvBlockTokens"`
	Utilization     float64 `json:"gpuMemoryUtilization"`
	ExpertParallel  int     `json:"expertParallelSize"`
	NativePrecision bool    `json:"nativeCheckpointPrecision"`
}

type estimateResult struct {
	Status   string             `json:"status"`
	Model    string             `json:"model"`
	Revision string             `json:"revision"`
	Version  string             `json:"estimatorVersion"`
	Runtime  runtimeAssumptions `json:"runtime"`
	Layouts  []layout           `json:"layouts"`
}

func retainedTokens(c modelConfig, context int64) (int64, error) {
	if c.LayerTypes != nil && int64(len(c.LayerTypes)) != c.Layers {
		return 0, errors.New("unsupported attention layer schedule")
	}
	sliding := int64(0)
	if c.LayerTypes != nil {
		for _, kind := range c.LayerTypes {
			switch kind {
			case "sliding_attention":
				sliding++
			case "full_attention":
			default:
				return 0, errors.New("unsupported attention layer schedule")
			}
		}
	} else if c.Family == "mistral" && c.Window != 0 {
		sliding = c.Layers
	} else if (c.UseWindow != nil && *c.UseWindow) || (c.Window != 0 && c.UseWindow == nil) {
		return 0, errors.New("sliding attention requires an explicit layer schedule")
	}
	full := ceilDiv(context, cacheBlock) * cacheBlock
	if sliding == 0 {
		return full * c.Layers, nil
	}
	if c.Window <= 0 {
		return 0, errors.New("missing sliding attention window")
	}
	// Retain the previous window and the active prefill chunk together.
	window := min(context, min(context, c.Window)-1+prefillTokens)
	return full*(c.Layers-sliding) + ceilDiv(window, cacheBlock)*cacheBlock*sliding, nil
}

func perDevice(c modelConfig, g geometry, plan []weight, tp, context, batch, cacheTokens int64) (*memoryComponents, error) {
	if c.Heads%tp != 0 {
		return nil, fmt.Errorf("%d query heads cannot split evenly across TP %d.", c.Heads, tp)
	}
	if max(g.kv, tp)%min(g.kv, tp) != 0 {
		return nil, fmt.Errorf("%d KV heads cannot shard or replicate evenly across TP %d.", g.kv, tp)
	}
	if c.Inner%tp != 0 {
		return nil, fmt.Errorf("FFN width %d cannot split evenly across TP %d.", c.Inner, tp)
	}
	var calc byteMath
	weights, err := rankWeights(plan, tp, g.kv, &calc)
	if err != nil {
		return nil, err
	}
	localKV := max(1, g.kv/tp)
	cache := calc.mul(2, batch, cacheTokens, localKV, g.headDim, 2)
	localInner := c.Inner / tp
	if c.Family == "gpt_oss" {
		localInner = ceilDiv(localInner, 32) * 32
	}
	attentionWidth := calc.mul(c.Heads/tp+2*localKV, g.headDim)
	ffnWidth := calc.mul(g.active, 2*localInner+c.Hidden)
	prefill := min(context*batch, prefillTokens)
	// Attention and FFN reuse workspace. The logits buffer is a separate peak.
	scratch := max(calc.mul(prefill, 2, calc.add(2*c.Hidden, max(attentionWidth, ffnWidth))), calc.mul(batch, c.Vocab, 4))
	var collective int64
	if tp > 1 {
		collective = collectiveReserve
	}
	subtotal := calc.add(weights, cache, scratch, runtimeReserve, collective)
	minimum := calc.add(subtotal, ceilDiv(subtotal, 9)) // ceil(subtotal / 0.90)
	if calc.overflow {
		return nil, errors.New("estimated memory exceeds the supported byte range")
	}
	return &memoryComponents{weights, cache, scratch, runtimeReserve, collective, minimum}, nil
}

func calculate(req estimateRequest, cp checkpoint) (estimateResult, error) {
	var result estimateResult
	c := cp.config
	g, err := c.geometry()
	if err != nil {
		return result, err
	}
	context := req.Context
	if context == 0 {
		context = c.MaxContext
	}
	if context > c.MaxContext {
		return result, &apiProblem{400, "invalid_request", "contextLength exceeds the checkpoint's configured maximum"}
	}
	plan, err := planWeights(c, g, cp.tensors)
	if err != nil {
		return result, err
	}
	tokens, err := retainedTokens(c, context)
	if err != nil {
		return result, err
	}
	result = estimateResult{Status: "unavailable", Model: req.Model, Revision: cp.revision, Version: "runai-tp-v1",
		Runtime: runtimeAssumptions{Context: context, Batch: req.Batch, Execution: "eager", KVBytes: 2, Prefill: prefillTokens,
			Block: cacheBlock, Utilization: 0.90, ExpertParallel: 1, NativePrecision: true}}
	for _, tp := range []int64{1, 2, 4, 8} {
		components, err := perDevice(c, g, plan, tp, context, req.Batch, tokens)
		r := layout{TP: tp, PP: 1, Status: "estimated", memoryComponents: components}
		if err != nil {
			r.Status = "unavailable"
			r.ReasonCode = "unsupported_layout"
			r.Reason = err.Error()
		} else {
			result.Status = "estimated"
		}
		result.Layouts = append(result.Layouts, r)
	}
	return result, nil
}
