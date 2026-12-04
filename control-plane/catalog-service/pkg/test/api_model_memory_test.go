// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"time"

	authorizationclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	catalogconfig "github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/router"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const calculationPath = "/api/v1/catalog/right-sizing/estimate"

var _ = Describe("Catalog model memory calculation API", func() {
	var app http.Handler
	var hubCalls atomic.Int64
	var authStatus atomic.Int64
	BeforeEach(func() {
		hubCalls.Store(0)
		authStatus.Store(204)
		auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			var permission struct {
				ResourceType string `json:"resourceType"`
				Action       string `json:"requestAction"`
			}
			Expect(json.NewDecoder(r.Body).Decode(&permission)).To(Succeed())
			Expect(permission.ResourceType).To(Equal("inferences"))
			Expect(permission.Action).To(Equal("read"))
			w.WriteHeader(int(authStatus.Load()))
		}))
		DeferCleanup(auth.Close)
		authCfg := config.Get[*authorizationclient.Config]()
		config.Set(&authorizationclient.Config{Url: auth.URL})
		DeferCleanup(func() { config.Set(authCfg) })

		// A complete one-layer checkpoint small enough to serve in memory.
		shapes := map[string][]int{"model.embed_tokens.weight": {64, 64}, "model.norm.weight": {64}}
		for name, shape := range map[string][]int{
			"input_layernorm.weight": {64}, "post_attention_layernorm.weight": {64},
			"self_attn.q_proj.weight": {64, 64}, "self_attn.k_proj.weight": {16, 64},
			"self_attn.v_proj.weight": {16, 64}, "self_attn.o_proj.weight": {64, 64},
			"mlp.gate_proj.weight": {128, 64}, "mlp.up_proj.weight": {128, 64}, "mlp.down_proj.weight": {64, 128},
		} {
			shapes["model.layers.0."+name] = shape
		}
		header := map[string]any{}
		offset := 0
		for name, shape := range shapes {
			size := 2
			for _, n := range shape {
				size *= n
			}
			header[name] = map[string]any{"dtype": "F16", "shape": shape, "data_offsets": []int{offset, offset + size}}
			offset += size
		}
		data, err := json.Marshal(header)
		Expect(err).NotTo(HaveOccurred())
		shard := binary.LittleEndian.AppendUint64(nil, uint64(len(data)))
		shard = append(shard, data...)
		shard = append(shard, make([]byte, offset)...)
		sha := strings.Repeat("a", 40)
		hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer GinkgoRecover()
			hubCalls.Add(1)
			Expect(r.Header.Get("Authorization")).To(BeEmpty())
			switch r.URL.Path {
			case "/api/models/example/tiny/revision/main":
				Expect(json.NewEncoder(w).Encode(map[string]any{"sha": sha, "siblings": []map[string]string{{"rfilename": "config.json"}, {"rfilename": "model.safetensors"}}})).To(Succeed())
			case "/example/tiny/resolve/" + sha + "/config.json":
				_, err := w.Write([]byte(`{"model_type":"llama","architectures":["LlamaForCausalLM"],"hidden_size":64,"num_attention_heads":8,"num_key_value_heads":2,"num_hidden_layers":1,"intermediate_size":128,"vocab_size":64,"max_position_embeddings":8192,"tie_word_embeddings":true}`))
				Expect(err).NotTo(HaveOccurred())
			case "/example/tiny/resolve/" + sha + "/model.safetensors":
				Expect(r.Header.Get("Range")).NotTo(BeEmpty())
				http.ServeContent(w, r, "model.safetensors", time.Time{}, bytes.NewReader(shard))
			default:
				http.NotFound(w, r)
			}
		}))
		DeferCleanup(hub.Close)
		prev := config.Get[*catalogconfig.ModelMemory]()
		settings := &catalogconfig.ModelMemory{}
		settings.SetDefaults()
		settings.HubBaseURL = hub.URL
		config.Set(settings)
		DeferCleanup(func() { config.Set(prev) })
		app = router.CreateRouter()
	})
	request := func(media, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, calculationPath, strings.NewReader(body))
		r.Header.Set("Content-Type", media)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	It("returns four calculated capacities for one model ID through the normal router", func() {
		w := request("application/json", `{"model":"example/tiny"}`)
		Expect(w.Code).To(Equal(200), w.Body.String())
		var result api.ModelMemoryResponse
		Expect(json.Unmarshal(w.Body.Bytes(), &result)).To(Succeed())
		Expect(result.Status).To(Equal("estimated"))
		Expect(result.Layouts).To(HaveLen(4))
		for i, layout := range result.Layouts {
			Expect(layout.TensorParallelSize).To(Equal(int64(1 << i)))
			Expect(layout.MinimumGpuMemoryPerDeviceBytes).NotTo(BeNil())
		}
		Expect(result.Runtime.ContextLength).To(Equal(int64(8192)))
		Expect(*result.Layouts[2].WeightsBytes).To(Equal(int64(20864)))
		Expect(hubCalls.Load()).To(Equal(int64(4)))
	})
	It("denies the calculation before contacting the Hub", func() {
		authStatus.Store(403)
		Expect(request("application/json", `{"model":"example/tiny"}`).Code).To(Equal(403))
		Expect(hubCalls.Load()).To(BeZero())
	})
	DescribeTable("rejects invalid calculation input", func(media, body string, code int) {
		Expect(request(media, body).Code).To(Equal(code))
		Expect(hubCalls.Load()).To(BeZero())
	}, Entry("cluster field", "application/json", `{"model":"example/tiny","clusterId":"x"}`, 400),
		Entry("nonpositive context", "application/json", `{"model":"example/tiny","contextLength":0}`, 400),
		Entry("invalid revision", "application/json", `{"model":"example/tiny","revision":"../x"}`, 400),
		Entry("trailing JSON", "application/json", `{"model":"example/tiny"}{}`, 400),
		Entry("oversized body", "application/json", strings.Repeat(" ", 16385), 413),
		Entry("unsupported media", "text/plain", "{}", 415))
})
