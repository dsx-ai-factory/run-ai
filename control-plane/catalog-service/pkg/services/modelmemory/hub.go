// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package modelmemory

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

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
		return nil, &apiProblem{503, hubUnavailable, "Could not fetch checkpoint metadata."}
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		switch resp.StatusCode {
		case 401, 403, 404:
			return nil, &apiProblem{404, "model_unavailable", "Public checkpoint metadata is unavailable."}
		default:
			return nil, &apiProblem{503, hubUnavailable, fmt.Sprintf("Hub returned HTTP %d.", resp.StatusCode)}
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
		return &apiProblem{503, hubUnavailable, "Incomplete Hub response."}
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
		return nil, 0, errors.New("expected a partial Hub response for the requested header range")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, end-start+2))
	if err != nil || int64(len(data)) != end-start+1 {
		return nil, 0, &apiProblem{503, hubUnavailable, "Incomplete tensor header response."}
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

type revisionInfo struct {
	SHA      string `json:"sha"`
	Siblings []struct {
		Name string `json:"rfilename"`
	} `json:"siblings"`
}

func (h hubClient) resolve(ctx context.Context, req estimateRequest) (revisionInfo, error) {
	var info revisionInfo
	err := h.readJSON(ctx, h.base+"/api/models/"+req.Model+"/revision/"+req.Revision, &info)
	if err == nil && (!shaPattern.MatchString(info.SHA) || (req.Revision != defaultRevision && req.Revision != info.SHA)) {
		err = errors.New("unexpected Hub revision")
	}
	return info, err
}

func (h hubClient) snapshot(ctx context.Context, req estimateRequest, info revisionInfo) (checkpoint, error) {
	cp := checkpoint{revision: info.SHA}
	files := datastructs.NewSet[string]()
	for _, s := range info.Siblings {
		files.Add(s.Name)
	}
	if !files.Has("config.json") {
		return cp, errors.New("missing model configuration")
	}
	base := h.base + "/" + req.Model + "/resolve/" + info.SHA + "/"
	if err := h.readJSON(ctx, base+"config.json", &cp.config); err != nil {
		return cp, err
	}
	c := cp.config
	if !slices.ContainsFunc(c.Architectures, func(s string) bool { return strings.HasSuffix(s, "ForCausalLM") }) || c.Audio != nil || c.Vision != nil || c.Text != nil {
		return cp, errors.New("supported checkpoints must be text-only causal language models")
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
	// Each shard is independent after resolving the manifest. Limit parallel
	// transfers and charge each declared header against a shared byte budget
	// before issuing its range request.
	type shard struct {
		file  string
		names datastructs.Set[string]
	}
	jobs := make(chan shard, len(shards))
	for file, names := range shards {
		if !files.Has(file) {
			return cp, errors.New("checkpoint shard is missing")
		}
		jobs <- shard{file, names}
	}
	close(jobs)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var workers sync.WaitGroup
	var headerBytes atomic.Int64
	var merge sync.Mutex
	cp.tensors = make(map[string]tensor)
	for range min(4, len(shards)) {
		workers.Go(func() {
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				tensors, err := h.readShard(ctx, base+job.file, job.names, &headerBytes)
				if err != nil {
					cancel(err)
					return
				}
				// The index assigns each name to one shard and readShard checks that exact set.
				merge.Lock()
				maps.Copy(cp.tensors, tensors)
				merge.Unlock()
			}
		})
	}
	workers.Wait()
	return cp, context.Cause(ctx)
}

func (h hubClient) readShard(ctx context.Context, url string, names datastructs.Set[string], headerBytes *atomic.Int64) (map[string]tensor, error) {
	prefix, size, err := h.readRange(ctx, url, 0, 7)
	if err != nil {
		return nil, err
	}
	length := binary.LittleEndian.Uint64(prefix)
	if length < 2 || length > 8<<20 || length > uint64(size-8) {
		return nil, errors.New("invalid tensor header length")
	}
	n := int64(length)
	if headerBytes.Add(n) > 64<<20 {
		return nil, errors.New("total headers exceed size limit")
	}
	header, checkedSize, err := h.readRange(ctx, url, 8, 7+n)
	if err != nil {
		return nil, err
	}
	if size != checkedSize {
		return nil, errors.New("inconsistent shard size")
	}
	tensors := make(map[string]tensor)
	if err := readTensorHeader(header, size-n-8, names, tensors); err != nil {
		return nil, err
	}
	return tensors, nil
}
