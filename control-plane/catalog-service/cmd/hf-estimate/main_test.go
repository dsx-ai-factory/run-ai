// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
		Expect(result.Runtime.Context).To(Equal(int64(8192)))
		Expect(result.Layouts).To(HaveLen(4))
		for i, r := range result.Layouts {
			Expect(r.TP).To(Equal(int64(1 << i)))
			Expect(r.Status).To(Equal("estimated"))
		}
		Expect(result.Layouts[0].Weights).To(Equal(int64(78208)))
		four := result.Layouts[2]
		Expect(four.Weights).To(Equal(int64(20864)))
		Expect(four.Cache).To(Equal(int64(262144)))
		Expect(four.Workspace).To(Equal(int64(1048576)))
		Expect(result.Layouts[3].Cache).To(Equal(four.Cache))
		subtotal := int64(20864 + 262144 + 1048576 + (512+64)*(1<<20))
		Expect(four.Minimum).To(Equal((10*subtotal + 8) / 9))
	})
	It("keeps supported ranks when heads cannot partition", func() {
		cp.config.Heads = 4
		cp.config.KVHeads = ptr(1)
		cp.config.HeadDim = ptr(16)
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Layouts[2].Status).To(Equal("estimated"))
		Expect(result.Layouts[3].ReasonCode).To(Equal("unsupported_layout"))
		Expect(result.Layouts[3].memoryComponents).To(BeNil())
	})
	It("rounds cache blocks across sequences and sliding layers", func() {
		cp.config.LayerTypes = []string{"sliding_attention"}
		cp.config.Window = 128
		req.Context = 17
		req.Batch = 2
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Layouts[0].Cache).To(Equal(int64(2 * 32 * 2 * 2 * 8 * 2)))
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
		Expect(result.Layouts[0].Weights).To(Equal(int64(78208 - 16384 + 4096 + 256 + 1024)))
		Expect(result.Layouts[2].Weights).To(Equal(int64(20864 - 4096 + (4096+256+1024)/4)))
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
		Expect(result.Layouts[2].Weights).To(Equal(int64(dense + gate + down)))
	})
	It("shares tied embeddings and replicates Qwen3 head norms", func() {
		cp.config.Family = "qwen3"
		cp.fixtureTensor("lm_head.weight", "F16", 64, 64)
		cp.fixtureTensor(layer0+"self_attn.q_norm.weight", "F16", 8)
		cp.fixtureTensor(layer0+"self_attn.k_norm.weight", "F16", 8)
		result, err := calculate(req, cp)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.Layouts[0].Weights).To(Equal(int64(78208 + 32)))
		Expect(result.Layouts[2].Weights).To(Equal(int64(20864 + 32)))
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

func send(h http.Handler, media, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", media)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

var _ = Describe("Model-only API", func() {
	DescribeTable("rejects malformed requests", func(media, body string, status int) {
		Expect(send(handler(hubClient{}), media, body).Code).To(Equal(status))
	}, Entry("wrong media type", "text/plain", "{}", 415), Entry("invalid JSON", "application/json", "{", 400),
		Entry("oversize body", "application/json", strings.Repeat(" ", limit)+"{}", 400),
		Entry("unsafe model ID", "application/json", `{"model":"../tiny"}`, 400),
		Entry("unknown fields", "application/json", `{"model":"example/tiny","layouts":[]}`, 400),
		Entry("null batch", "application/json", `{"model":"example/tiny","batchSize":null}`, 400),
		Entry("zero context", "application/json", `{"model":"example/tiny","contextLength":0}`, 400))

	It("reads pinned JSON and two header ranges, exercising the full HTTP calculation", func() {
		cp := tinyCheckpoint()
		filename := "model-00001-of-00001.safetensors"
		index := map[string]string{}
		var payload int64
		for name, t := range cp.tensors {
			size := t.Offsets[1]
			t.Offsets = []int64{payload, payload + size}
			payload += size
			cp.tensors[name] = t
			index[name] = filename
		}
		header, err := json.Marshal(cp.tensors)
		Expect(err).NotTo(HaveOccurred())
		n := len(header)
		base := "/example/tiny/resolve/" + cp.revision + "/"
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/models/example/tiny/revision/main":
				info := map[string]any{"sha": cp.revision, "siblings": []map[string]string{{"rfilename": filename}, {"rfilename": "config.json"}, {"rfilename": "model.safetensors.index.json"}}}
				_ = json.NewEncoder(w).Encode(info)
			case base + "config.json":
				_ = json.NewEncoder(w).Encode(cp.config)
			case base + "model.safetensors.index.json":
				_ = json.NewEncoder(w).Encode(map[string]any{"weight_map": index})
			case base + filename:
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
		h := handler(hubClient{server.URL, server.Client()})
		got := send(h, "application/json", `{"model":"https://huggingface.co/example/tiny"}`)
		Expect(got.Code).To(Equal(200))
		Expect(got.Body.String()).To(ContainSubstring(`"weightsBytes":20864`))
		Expect(got.Body.String()).To(ContainSubstring(cp.revision))
		var result struct {
			Layouts []json.RawMessage `json:"layouts"`
		}
		Expect(json.Unmarshal(got.Body.Bytes(), &result)).To(Succeed())
		Expect(result.Layouts).To(HaveLen(4))
		Expect(send(h, "application/json", `{"model":"missing/model"}`).Code).To(Equal(404))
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
