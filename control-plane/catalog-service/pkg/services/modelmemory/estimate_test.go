// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package modelmemory

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	cachetesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestEstimate(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Hugging Face memory estimate")
}

const layer0 = "model.layers.0."

func ptr(n int64) *int64 { return &n }

func (cp *checkpoint) fixtureTensor(name, dtype string, dims ...int64) {
	size := int64(map[string]int{"F16": 2, "I32": 4, "U8": 1}[dtype])
	for _, d := range dims {
		size *= d
	}
	cp.tensors[name] = tensor{Dtype: dtype, Shape: dims, Offsets: []int64{0, size}}
}

func tinyCheckpoint() checkpoint {
	cp := checkpoint{revision: strings.Repeat("a", 40), config: modelConfig{
		Family: "llama", Architectures: []string{"LlamaForCausalLM"}, Hidden: 64, Heads: 8, KVHeads: ptr(2),
		Layers: 1, Inner: 128, Vocab: 64, MaxContext: 8192, Tied: true,
	}, tensors: map[string]tensor{}}
	cp.fixtureTensor("model.embed_tokens.weight", "F16", 64, 64)
	cp.fixtureTensor("model.norm.weight", "F16", 64)
	for _, name := range []string{"input_layernorm", "post_attention_layernorm"} {
		cp.fixtureTensor(layer0+name+".weight", "F16", 64)
	}
	for _, p := range []struct {
		name    string
		out, in int64
	}{
		{"self_attn.q_proj", 64, 64}, {"self_attn.k_proj", 16, 64}, {"self_attn.v_proj", 16, 64}, {"self_attn.o_proj", 64, 64},
		{"mlp.gate_proj", 128, 64}, {"mlp.up_proj", 128, 64}, {"mlp.down_proj", 64, 128},
	} {
		cp.fixtureTensor(layer0+p.name+".weight", "F16", p.out, p.in)
	}
	return cp
}

var _ = Describe("Per-device estimates", func() {
	var cp checkpoint
	var req estimateRequest
	BeforeEach(func() {
		cp = tinyCheckpoint()
		req = estimateRequest{Model: "example/tiny", Revision: "main", Batch: 1}
	})

	It("calculates all four ranks from model metadata", func() {
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Runtime.ContextLength).To(Equal(int64(8192)))
		Expect(result.Layouts).To(HaveLen(4))
		for i, r := range result.Layouts {
			Expect(r.TensorParallelSize).To(Equal(int64(1 << i)))
			Expect(r.Status).To(Equal("estimated"))
		}
		Expect(*result.Layouts[0].WeightsBytes).To(Equal(int64(78208)))
		four := result.Layouts[2]
		Expect(*four.WeightsBytes).To(Equal(int64(20864)))
		Expect(*four.KvCacheBytes).To(Equal(int64(262144)))
		Expect(*four.WorkspaceBytes).To(Equal(int64(1048576)))
		Expect(*result.Layouts[3].KvCacheBytes).To(Equal(*four.KvCacheBytes))
		subtotal := int64(20864 + 262144 + 1048576 + (512+64)*(1<<20))
		Expect(*four.MinimumGpuMemoryPerDeviceBytes).To(Equal((10*subtotal + 8) / 9))
	})
	It("keeps supported ranks when heads cannot partition", func() {
		cp.config.Heads = 4
		cp.config.KVHeads = ptr(1)
		cp.config.HeadDim = ptr(16)
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Layouts[2].Status).To(Equal("estimated"))
		Expect(result.Layouts[3].ReasonCode).To(Equal("unsupported_layout"))
		Expect(result.Layouts[3].MinimumGpuMemoryPerDeviceBytes).To(BeNil())
	})
	It("rounds cache blocks across sequences and sliding layers", func() {
		cp.config.LayerTypes = []string{"sliding_attention"}
		cp.config.Window = 128
		req.Context = 17
		req.Batch = 2
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(*result.Layouts[0].KvCacheBytes).To(Equal(int64(2 * 32 * 2 * 2 * 8 * 2)))
		Expect(retainedTokens(cp.config, 8192)).To(Equal(int64(2176)))
		cp.config.LayerTypes = nil
		cp.config.Family = "mistral"
		Expect(retainedTokens(cp.config, 8192)).To(Equal(int64(2176)))
		req.Context = 8193
		_, err = calculate(req, cp)
		Expect(err).To(MatchError(ContainSubstring("configured maximum")))
	})
	It("counts packed AWQ weights, scales, and zeros on their physical axes", func() {
		cp.config.Quant = quantization{Method: "awq", Bits: 4, Version: "gemm", Group: 16, ZeroPoint: true}
		base := layer0 + "mlp.down_proj."
		delete(cp.tensors, base+"weight")
		cp.fixtureTensor(base+"qweight", "I32", 128, 8)
		cp.fixtureTensor(base+"qzeros", "I32", 8, 8)
		cp.fixtureTensor(base+"scales", "F16", 8, 64)
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(*result.Layouts[0].WeightsBytes).To(Equal(int64(78208 - 16384 + 4096 + 256 + 1024)))
		Expect(*result.Layouts[2].WeightsBytes).To(Equal(int64(20864 - 4096 + (4096+256+1024)/4)))
	})
	It("pads native MXFP4 experts and replicates the down projection bias", func() {
		cp.config.Family = "gpt_oss"
		cp.config.Quant.Method = "mxfp4"
		cp.config.Inner = 96
		cp.config.Experts = 8
		cp.config.ActiveExperts = 2
		for _, name := range []string{"gate_proj", "up_proj", "down_proj"} {
			delete(cp.tensors, layer0+"mlp."+name+".weight")
		}
		cp.fixtureTensor(layer0+"self_attn.sinks", "F16", 8)
		cp.fixtureTensor(layer0+"mlp.router.weight", "F16", 8, 64)
		cp.fixtureTensor(layer0+"mlp.router.bias", "F16", 8)
		for _, p := range []struct {
			name         string
			rows, blocks int64
		}{{"gate_up_proj", 192, 2}, {"down_proj", 64, 3}} {
			base := layer0 + "mlp.experts." + p.name
			cp.fixtureTensor(base+"_blocks", "U8", 8, p.rows, p.blocks, 16)
			cp.fixtureTensor(base+"_scales", "U8", 8, p.rows, p.blocks)
			cp.fixtureTensor(base+"_bias", "F16", 8, p.rows)
		}
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		const dense = 20864 - 12288 + 4 + 8*64*2 + 8*2
		const gate = 8*64*2*17 + 8*64*2
		const down = 8*64*17 + 8*64*2
		Expect(*result.Layouts[2].WeightsBytes).To(Equal(int64(dense + gate + down)))
	})
	It("shares tied embeddings and replicates Qwen3 head norms", func() {
		cp.config.Family = "qwen3"
		cp.fixtureTensor("lm_head.weight", "F16", 64, 64)
		cp.fixtureTensor(layer0+"self_attn.q_norm.weight", "F16", 8)
		cp.fixtureTensor(layer0+"self_attn.k_norm.weight", "F16", 8)
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(*result.Layouts[0].WeightsBytes).To(Equal(int64(78208 + 32)))
		Expect(*result.Layouts[2].WeightsBytes).To(Equal(int64(20864 + 32)))
	})
	It("rejects incomplete, unknown or oversized metadata", func() {
		cp.config.Quant.Method = "gptq"
		_, err := calculate(req, cp)
		Expect(err).To(HaveOccurred())
		cp.config.Quant.Method = ""
		cp.config.Family = "unknown"
		_, err = calculate(req, cp)
		Expect(err).To(HaveOccurred())
		cp.config.Family = "llama"
		delete(cp.tensors, "model.norm.weight")
		_, err = calculate(req, cp)
		Expect(err).To(HaveOccurred())
		var checked byteMath
		checked.mul(math.MaxInt64, 2)
		Expect(checked.overflow).To(BeTrue())
		checked = byteMath{}
		checked.add(math.MaxInt64, 1)
		Expect(checked.overflow).To(BeTrue())
	})
})

var _ = Describe("Hub access", func() {
	It("reuses revision-specific estimates and invalidates moving refs", func() {
		cp := tinyCheckpoint()
		files := [2]string{"model-00001-of-00002.safetensors", "model-00002-of-00002.safetensors"}
		index := map[string]string{}
		shards := [2]map[string]tensor{{}, {}}
		var payloads [2]int64
		for name, t := range cp.tensors {
			i := len(index) % 2
			size := t.Offsets[1]
			t.Offsets = []int64{payloads[i], payloads[i] + size}
			payloads[i] += size
			shards[i][name] = t
			index[name] = files[i]
		}
		var headers [2][]byte
		for i, shard := range shards {
			header, err := json.Marshal(shard)
			Expect(err).NotTo(HaveOccurred())
			headers[i] = header
		}
		base := "/example/tiny/resolve/" + cp.revision + "/"
		var shardReads atomic.Int64
		var resolves int
		sha := cp.revision
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/models/example/tiny/revision/main":
				resolves++
				info := map[string]any{"sha": sha, "siblings": []map[string]string{{"rfilename": files[0]}, {"rfilename": files[1]}, {"rfilename": "config.json"}, {"rfilename": "model.safetensors.index.json"}}}
				_ = json.NewEncoder(w).Encode(info)
			case base + "config.json":
				_ = json.NewEncoder(w).Encode(cp.config)
			case base + "model.safetensors.index.json":
				_ = json.NewEncoder(w).Encode(map[string]any{"weight_map": index})
			case base + files[0], base + files[1]:
				i := 0
				if r.URL.Path == base+files[1] {
					i = 1
				}
				header, payload := headers[i], payloads[i]
				n := len(header)
				shardReads.Add(1)
				var data []byte
				interval := strings.TrimPrefix(r.Header.Get("Range"), "bytes=")
				switch interval {
				case "0-7":
					data = binary.LittleEndian.AppendUint64(nil, uint64(n))
				case fmt.Sprintf("8-%d", 7+n):
					data = header
				default:
					http.Error(w, "unexpected request for payload", 400)
					return
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %s/%d", interval, 8+int64(n)+payload))
				w.WriteHeader(206)
				_, _ = w.Write(data)
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()
		cachetesting.EnableCache()
		DeferCleanup(cachetesting.DisableCache)
		s := New(server.URL, server.Client(), time.Minute, time.Second, 2)
		in := api.ModelMemoryRequest{Model: "https://huggingface.co/example/tiny"}
		got, apiErr := s.Calculate(context.Background(), in)
		Expect(apiErr).To(BeNil())
		Expect(got.Layouts).To(HaveLen(4))
		Expect(*got.Layouts[2].WeightsBytes).To(Equal(int64(20864)))
		Expect(got.Revision).To(Equal(cp.revision))
		Expect(shardReads.Load()).To(Equal(int64(4)))
		_, apiErr = s.Calculate(context.Background(), in)
		Expect(apiErr).To(BeNil())
		Expect(resolves).To(Equal(2))
		Expect(shardReads.Load()).To(Equal(int64(4)))
		in.Revision = &cp.revision
		_, apiErr = s.Calculate(context.Background(), in)
		Expect(apiErr).To(BeNil())
		Expect(resolves).To(Equal(2))
		in.Revision = nil
		in.ContextLength = ptr(32)
		short, apiErr := s.Calculate(context.Background(), in)
		Expect(apiErr).To(BeNil())
		Expect(short.Runtime.ContextLength).To(Equal(int64(32)))
		Expect(shardReads.Load()).To(Equal(int64(8)))
		in.ContextLength = nil
		sha = strings.Repeat("b", 40)
		_, apiErr = s.Calculate(context.Background(), in)
		Expect(apiErr.Code).To(Equal(int32(404)))
		_, apiErr = s.Calculate(context.Background(), api.ModelMemoryRequest{Model: "missing/model"})
		Expect(apiErr.Code).To(Equal(int32(404)))

	})
	It("propagates overload, cancellation and temporary upstream failures", func() {
		reached := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/models/example/transient/revision/main" {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			close(reached)
			<-r.Context().Done()
		}))
		defer srv.Close()
		s := New(srv.URL, srv.Client(), time.Minute, 2*time.Second, 1)
		_, apiErr := s.Calculate(context.Background(), api.ModelMemoryRequest{Model: "example/transient"})
		Expect(apiErr.Code).To(Equal(int32(503)))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan *api.Error, 1)
		go func() { _, err := s.Calculate(ctx, api.ModelMemoryRequest{Model: "example/cancel"}); done <- err }()
		Eventually(reached).Should(BeClosed())
		_, apiErr = s.Calculate(context.Background(), api.ModelMemoryRequest{Model: "example/queued"})
		Expect(apiErr.Code).To(Equal(int32(503)))
		cancel()
		Eventually(done).Should(Receive(HaveField("Code", int32(503))))
		_, apiErr = s.Calculate(context.Background(), api.ModelMemoryRequest{Model: "example/transient"})
		Expect(apiErr.Message).To(Equal("hub_unavailable"))
	})

	It("rejects an index mismatch, gaps and trailing payload", func() {
		header := []byte(`{"weight":{"dtype":"F16","shape":[1],"data_offsets":[0,2]}}`)
		Expect(readTensorHeader(header, 2, nil, map[string]tensor{})).To(Succeed())
		Expect(readTensorHeader(header, 2, map[string]bool{"other": false}, map[string]tensor{})).To(HaveOccurred())
		Expect(readTensorHeader(header, 3, nil, map[string]tensor{})).To(HaveOccurred())
		gap := []byte(strings.Replace(string(header), "[0,2]", "[1,2]", 1))
		Expect(readTensorHeader(gap, 2, nil, map[string]tensor{})).To(HaveOccurred())
	})
})
