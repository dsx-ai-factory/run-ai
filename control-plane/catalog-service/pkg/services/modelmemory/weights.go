// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package modelmemory

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

type placement uint8

const (
	replicated placement = iota
	column
	row
	kvProjection
	vocabulary
	expertGate
	expertDown
	tiedAlias
)

type weight struct {
	bytes, width int64
	placement    placement
}

// inventory verifies the checkpoint while translating physical tensor axes into
// per-rank placement. The first mismatch invalidates the entire inventory.
type inventory struct {
	tensors map[string]tensor
	weights []weight
	seen    int
	err     error
}

func (p *inventory) has(name string) bool {
	_, ok := p.tensors[name]
	return ok
}

func (p *inventory) take(name, dtype string, split placement, axis int, shape ...int64) {
	if p.err != nil {
		return
	}
	t, ok := p.tensors[name]
	if !ok {
		p.err = fmt.Errorf("missing tensor %s", name)
		return
	}
	var elementBytes int64
	switch {
	case dtype == "" && (t.Dtype == "BF16" || t.Dtype == "F16"):
		elementBytes = 2
	case dtype == "I32" && t.Dtype == dtype:
		elementBytes = 4
	case dtype == "U8" && t.Dtype == dtype:
		elementBytes = 1
	default:
		p.err = fmt.Errorf("unsupported dtype for %s", name)
		return
	}
	if !slices.Equal(t.Shape, shape) || len(t.Offsets) != 2 || t.Offsets[0] < 0 || t.Offsets[1] < t.Offsets[0] {
		p.err = fmt.Errorf("invalid shape or offsets for %s", name)
		return
	}
	size := elementBytes
	for _, dim := range shape {
		if dim <= 0 || size > math.MaxInt64/dim {
			p.err = fmt.Errorf("invalid tensor dimensions for %s", name)
			return
		}
		size *= dim
	}
	if size != t.Offsets[1]-t.Offsets[0] {
		p.err = fmt.Errorf("inconsistent storage length for %s", name)
		return
	}
	p.seen++
	if split != tiedAlias {
		p.weights = append(p.weights, weight{size, shape[axis], split})
	}
}

func (p *inventory) projection(base string, out, in int64, split placement, quant quantization) {
	if quant.Method == "awq" && p.has(base+".qweight") {
		if quant.Group <= 0 || in%quant.Group != 0 || out%8 != 0 {
			p.err = fmt.Errorf("unsupported AWQ packing for %s", base)
			return
		}
		axis := 1
		if split == row {
			axis = 0
		}
		p.take(base+".qweight", "I32", split, axis, in, out/8)
		p.take(base+".qzeros", "I32", split, axis, in/quant.Group, out/8)
		p.take(base+".scales", "", split, axis, in/quant.Group, out)
	} else {
		axis := 0
		if split == row {
			axis = 1
		}
		p.take(base+".weight", "", split, axis, out, in)
	}
	if p.has(base + ".bias") {
		if split == row {
			split = replicated
		}
		p.take(base+".bias", "", split, 0, out)
	}
}

func (p *inventory) experts(prefix string, c modelConfig) {
	e, h, i := c.Experts, c.Hidden, c.Inner
	p.take(prefix+"self_attn.sinks", "", column, 0, c.Heads)
	p.take(prefix+"mlp.router.weight", "", replicated, 0, e, h)
	p.take(prefix+"mlp.router.bias", "", replicated, 0, e)
	gate := prefix + "mlp.experts.gate_up_proj"
	p.take(gate+"_blocks", "U8", expertGate, 1, e, 2*i, h/32, 16)
	p.take(gate+"_scales", "U8", expertGate, 1, e, 2*i, h/32)
	p.take(gate+"_bias", "", expertGate, 1, e, 2*i)
	down := prefix + "mlp.experts.down_proj"
	p.take(down+"_blocks", "U8", expertDown, 2, e, h, i/32, 16)
	p.take(down+"_scales", "U8", expertDown, 2, e, h, i/32)
	p.take(down+"_bias", "", replicated, 1, e, h)
}

type geometry struct{ kv, headDim, active int64 }

func (c modelConfig) geometry() (geometry, error) {
	g := geometry{kv: c.Heads, active: 1}
	for _, n := range []int64{c.Hidden, c.Inner, c.Heads, c.Vocab, c.MaxContext, c.Layers} {
		if n <= 0 || n > math.MaxInt32 {
			return g, errors.New("invalid model dimensions or context")
		}
	}
	if c.Layers > 1024 {
		return g, errors.New("unsupported layer count")
	}
	if c.KVHeads != nil {
		g.kv = *c.KVHeads
	}
	g.headDim = c.Hidden / c.Heads
	if c.HeadDim != nil {
		g.headDim = *c.HeadDim
	} else if c.Hidden%c.Heads != 0 {
		return g, errors.New("inconsistent attention head geometry")
	}
	if g.kv <= 0 || c.Heads%g.kv != 0 || g.headDim <= 0 || g.headDim > math.MaxInt32 {
		return g, errors.New("inconsistent attention head geometry")
	}
	switch c.Family {
	case "llama", "mistral", "qwen2", "qwen3":
		q := c.Quant
		packedAWQ := q.Method == "awq" && q.Bits == 4 && strings.EqualFold(q.Version, "gemm") && q.ZeroPoint
		if q.Method != "" && !packedAWQ {
			return g, fmt.Errorf("unsupported checkpoint quantization: %s", q.Method)
		}
	case familyGPTOss:
		if c.Quant.Method != "mxfp4" || c.Inner%32 != 0 || c.Hidden%32 != 0 {
			return g, errors.New("GPT-OSS requires native 32-value MXFP4 blocks")
		}
		if c.ActiveExperts <= 0 || c.ActiveExperts > c.Experts || c.Experts > math.MaxInt32 {
			return g, errors.New("invalid expert configuration")
		}
		g.active = c.ActiveExperts
	default:
		return g, fmt.Errorf("unsupported text model family: %s", c.Family)
	}
	return g, nil
}

func planWeights(c modelConfig, g geometry, tensors map[string]tensor) ([]weight, error) {
	p := inventory{tensors: tensors}
	p.take("model.embed_tokens.weight", "", vocabulary, 0, c.Vocab, c.Hidden)
	if !c.Tied {
		p.take("lm_head.weight", "", vocabulary, 0, c.Vocab, c.Hidden)
	} else if p.has("lm_head.weight") {
		p.take("lm_head.weight", "", tiedAlias, 0, c.Vocab, c.Hidden)
	}
	p.take("model.norm.weight", "", replicated, 0, c.Hidden)
	for i := int64(0); i < c.Layers && p.err == nil; i++ {
		base := fmt.Sprintf("model.layers.%d.", i)
		p.take(base+"input_layernorm.weight", "", replicated, 0, c.Hidden)
		p.take(base+"post_attention_layernorm.weight", "", replicated, 0, c.Hidden)
		if c.Family == "qwen3" {
			p.take(base+"self_attn.q_norm.weight", "", replicated, 0, g.headDim)
			p.take(base+"self_attn.k_norm.weight", "", replicated, 0, g.headDim)
		}
		p.projection(base+"self_attn.q_proj", c.Heads*g.headDim, c.Hidden, column, c.Quant)
		p.projection(base+"self_attn.k_proj", g.kv*g.headDim, c.Hidden, kvProjection, c.Quant)
		p.projection(base+"self_attn.v_proj", g.kv*g.headDim, c.Hidden, kvProjection, c.Quant)
		p.projection(base+"self_attn.o_proj", c.Hidden, c.Heads*g.headDim, row, c.Quant)
		if c.Family == familyGPTOss {
			p.experts(base, c)
		} else {
			p.projection(base+"mlp.gate_proj", c.Inner, c.Hidden, column, c.Quant)
			p.projection(base+"mlp.up_proj", c.Inner, c.Hidden, column, c.Quant)
			p.projection(base+"mlp.down_proj", c.Hidden, c.Inner, row, c.Quant)
		}
	}
	if p.err != nil {
		return nil, p.err
	}
	if p.seen != len(tensors) {
		return nil, errors.New("checkpoint contains unrecognized tensors")
	}
	return p.weights, nil
}

func rankWeights(plan []weight, tp, kv int64, calc *byteMath) (int64, error) {
	var total int64
	for _, w := range plan {
		width := w.width
		switch w.placement {
		case replicated:
		case vocabulary:
			width = ceilDiv(ceilDiv(width, 64)*64, tp)
		case expertGate:
			width = 64 * ceilDiv(width, 64*tp) // gate/up pair uses the padded down-projection width.
		case expertDown:
			width = ceilDiv(width, tp)
		default:
			parts := tp
			if w.placement == kvProjection {
				parts = min(kv, tp)
			}
			if width%parts != 0 {
				return 0, errors.New("tensor-parallel split crosses a head, packed word or quantization group")
			}
			width /= parts
		}
		total = calc.add(total, calc.mul(w.bytes/w.width, width))
	}
	return total, nil
}
