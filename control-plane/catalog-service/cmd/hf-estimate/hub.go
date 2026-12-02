// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
)

type hubClient struct {
	base string
	http *http.Client
}

type quantization struct {
	Method    string `json:"quant_method"`
	Bits      int    `json:"bits"`
	Group     int64  `json:"group_size"`
	Version   string `json:"version"`
	ZeroPoint bool   `json:"zero_point"`
}

type modelConfig struct {
	Family        string          `json:"model_type"`
	Architectures []string        `json:"architectures"`
	Vision        json.RawMessage `json:"vision_config,omitempty"`
	Text          json.RawMessage `json:"text_config,omitempty"`
	Audio         json.RawMessage `json:"audio_config,omitempty"`
	Layers        int64           `json:"num_hidden_layers"`
	Hidden        int64           `json:"hidden_size"`
	Inner         int64           `json:"intermediate_size"`
	Heads         int64           `json:"num_attention_heads"`
	KVHeads       *int64          `json:"num_key_value_heads,omitempty"`
	HeadDim       *int64          `json:"head_dim,omitempty"`
	Vocab         int64           `json:"vocab_size"`
	MaxContext    int64           `json:"max_position_embeddings"`
	Tied          bool            `json:"tie_word_embeddings"`
	Experts       int64           `json:"num_local_experts"`
	ActiveExperts int64           `json:"num_experts_per_tok"`
	LayerTypes    []string        `json:"layer_types,omitempty"`
	Window        int64           `json:"sliding_window"`
	UseWindow     *bool           `json:"use_sliding_window,omitempty"`
	Quant         quantization    `json:"quantization_config"`
}

type tensor struct {
	Dtype   string  `json:"dtype"`
	Shape   []int64 `json:"shape"`
	Offsets []int64 `json:"data_offsets"`
}

type checkpoint struct {
	revision string
	config   modelConfig
	tensors  map[string]tensor
}

var shardName = regexp.MustCompile(`^model-[0-9]+-of-[0-9]+\.safetensors$`)

func (h hubClient) get(ctx context.Context, url, interval string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if interval != "" {
		req.Header.Set("Range", "bytes="+interval)
		req.Header.Set("Accept-Encoding", "identity")
	}
	resp, err := h.http.Do(req)
	if err != nil {
		return nil, &apiProblem{503, "hub_unavailable", "Could not fetch checkpoint metadata."}
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		switch resp.StatusCode {
		case 401, 403, 404:
			return nil, &apiProblem{404, "model_unavailable", "Public checkpoint metadata is unavailable."}
		default:
			return nil, &apiProblem{503, "hub_unavailable", fmt.Sprintf("Hub returned HTTP %d.", resp.StatusCode)}
		}
	}
	return resp, nil
}

func (h hubClient) readJSON(ctx context.Context, url string, dest any) error {
	resp, err := h.get(ctx, url, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return &apiProblem{503, "hub_unavailable", "Incomplete Hub response."}
	}
	if len(data) > limit {
		return errors.New("metadata JSON exceeds the size limit")
	}
	return json.Unmarshal(data, dest)
}

func (h hubClient) readRange(ctx context.Context, url string, start, end int64) ([]byte, int64, error) {
	interval := fmt.Sprintf("%d-%d", start, end)
	resp, err := h.get(ctx, url+"?range="+interval, interval)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	total, ok := strings.CutPrefix(resp.Header.Get("Content-Range"), "bytes "+interval+"/")
	size, err := strconv.ParseInt(total, 10, 64)
	if resp.StatusCode != http.StatusPartialContent || !ok || err != nil || size <= end {
		return nil, 0, errors.New("Hub did not return the requested header byte range")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, end-start+2))
	if err != nil || int64(len(data)) != end-start+1 {
		return nil, 0, errors.New("incomplete tensor header")
	}
	return data, size, nil
}

func readTensorHeader(data []byte, payload int64, expected datastructs.Set[string], tensors map[string]tensor) error {
	var header map[string]json.RawMessage
	if err := json.Unmarshal(data, &header); err != nil {
		return err
	}
	delete(header, "__metadata__")
	if len(header) == 0 || (expected != nil && len(header) != len(expected)) {
		return errors.New("tensor header does not match its index")
	}
	type span struct{ start, end int64 }
	spans := make([]span, 0, len(header))
	for name, raw := range header {
		if expected != nil && !expected.Has(name) {
			return errors.New("tensor header does not match its index")
		}
		if _, ok := tensors[name]; ok {
			return errors.New("duplicate tensor across shards")
		}
		var t tensor
		if err := json.Unmarshal(raw, &t); err != nil {
			return err
		}
		if len(t.Offsets) != 2 || t.Offsets[0] < 0 || t.Offsets[1] < t.Offsets[0] || t.Offsets[1] > payload {
			return errors.New("invalid tensor offsets")
		}
		spans = append(spans, span{t.Offsets[0], t.Offsets[1]})
		tensors[name] = t
	}
	slices.SortFunc(spans, func(a, b span) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.end, b.end))
	})
	var end int64
	for _, s := range spans {
		if s.start != end {
			return errors.New("overlapping or missing tensor storage")
		}
		end = s.end
	}
	if end != payload {
		return errors.New("tensor storage does not account for the shard size")
	}
	return nil
}

func (h hubClient) snapshot(ctx context.Context, req estimateRequest) (checkpoint, error) {
	var cp checkpoint
	var info struct {
		SHA      string `json:"sha"`
		Siblings []struct {
			Name string `json:"rfilename"`
		} `json:"siblings"`
	}
	err := h.readJSON(ctx, h.base+"/api/models/"+req.Model+"/revision/"+req.Revision, &info)
	if err != nil {
		return cp, err
	}
	if !shaPattern.MatchString(info.SHA) || (req.Revision != "main" && req.Revision != info.SHA) {
		return cp, errors.New("unexpected Hub revision")
	}
	files := datastructs.NewSet[string]()
	for _, s := range info.Siblings {
		files.Add(s.Name)
	}
	if !files.Has("config.json") {
		return cp, errors.New("missing model configuration")
	}
	base := h.base + "/" + req.Model + "/resolve/" + info.SHA + "/"
	cp.revision = info.SHA
	if err := h.readJSON(ctx, base+"config.json", &cp.config); err != nil {
		return cp, err
	}
	c := cp.config
	if !slices.ContainsFunc(c.Architectures, func(s string) bool { return strings.HasSuffix(s, "ForCausalLM") }) || c.Audio != nil || c.Vision != nil || c.Text != nil {
		return cp, errors.New("the prototype supports text-only causal language models")
	}
	shards := map[string]datastructs.Set[string]{}
	const index = "model.safetensors.index.json"
	if files.Has(index) {
		var manifest struct {
			Weights map[string]string `json:"weight_map"`
		}
		if err := h.readJSON(ctx, base+index, &manifest); err != nil {
			return cp, err
		}
		for tensor, file := range manifest.Weights {
			if !shardName.MatchString(file) {
				return cp, errors.New("unsupported shard filename")
			}
			if shards[file] == nil {
				shards[file] = datastructs.NewSet[string]()
			}
			shards[file].Add(tensor)
		}
	} else {
		shards["model.safetensors"] = nil
	}
	if len(shards) == 0 || len(shards) > 256 {
		return cp, errors.New("unsupported shard count")
	}
	cp.tensors = make(map[string]tensor)
	var headerBytes int64
	for file, names := range shards {
		if !files.Has(file) {
			return cp, errors.New("checkpoint shard is missing")
		}
		prefix, size, err := h.readRange(ctx, base+file, 0, 7)
		if err != nil {
			return cp, err
		}
		length := binary.LittleEndian.Uint64(prefix)
		if length < 2 || length > 8<<20 || length > uint64(size-8) {
			return cp, errors.New("invalid tensor header length")
		}
		n := int64(length)
		headerBytes += n
		if headerBytes > 64<<20 {
			return cp, errors.New("total headers exceed size limit")
		}
		header, size2, err := h.readRange(ctx, base+file, 8, 7+n)
		if err != nil {
			return cp, err
		}
		if size != size2 {
			return cp, errors.New("inconsistent shard size")
		}
		if err := readTensorHeader(header, size-n-8, names, cp.tensors); err != nil {
			return cp, err
		}
	}
	return cp, nil
}
