/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package render_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/inference-endpoint-controller/internal/render"
)

const (
	llmDRouterImage  = "ghcr.io/llm-d/llm-d-router-endpoint-picker:v1.1.0"
	llmDRouterGolden = "04-epp-llm-d-router.yaml"

	pluginPrefixProducer = "approx-prefix-cache-producer"
	pluginLoadProducer   = "inflight-load-producer"
	pluginAffinityFilter = "prefix-cache-affinity-filter"
	pluginTokenLoad      = "token-load-scorer"
	pluginMetricsSource  = "metrics-data-source"
	pluginMetricsExtract = "core-metrics-extractor"
	pluginUtilization    = "utilization-detector"
	keyParameters        = "parameters"

	sglangEngine = "sglang"

	eppConfigMapKey  = "ConfigMap/llama3-epp"
	eppDeploymentKey = "Deployment/llama3-epp"
	eppRoleKey       = "Role/llama3-epp-non-sa"
)

// llmDRouterInput is the Track A endpoint on the llm-d-router picker.
func llmDRouterInput() render.Input {
	in := llama3Input()
	in.Profile = render.ProfileLLMDRouter
	in.EppImage = llmDRouterImage
	return in
}

// unchanged and sglang are input mutations of the table entries, next to protect.
func unchanged(*render.Input) {}

func sglang(in *render.Input) { in.MetricsEngine = sglangEngine }

// llmDRouterConfig is the EndpointPickerConfig the llm-d-router picker must get.
// filter says whether the prefix-cache affinity filter is on, penaltyMs is its
// maxTTFTPenaltyMs, and engine is the core-metrics-extractor default engine
// ("" for the picker's own default).
func llmDRouterConfig(filter bool, penaltyMs int, engine string) map[string]any {
	extractor := map[string]any{keyType: pluginMetricsExtract}
	if engine != "" {
		extractor[keyParameters] = map[string]any{"defaultEngine": engine}
	}
	var plugins, refs []any
	if filter {
		plugins = append(plugins, map[string]any{keyType: pluginPrefixProducer})
	}
	plugins = append(plugins, map[string]any{keyType: pluginLoadProducer})
	if filter {
		plugins = append(plugins, map[string]any{
			keyType:       pluginAffinityFilter,
			keyParameters: map[string]any{"maxTTFTPenaltyMs": float64(penaltyMs)},
		})
		refs = append(refs, map[string]any{keyPluginRef: pluginAffinityFilter})
	}
	plugins = append(plugins,
		map[string]any{keyType: pluginTokenLoad},
		map[string]any{keyType: pluginMetricsSource, keyParameters: map[string]any{
			"scheme": "http", "path": "/metrics", "insecureSkipVerify": true,
		}},
		extractor,
		map[string]any{keyType: pluginUtilization},
	)
	refs = append(refs,
		map[string]any{keyPluginRef: pluginTokenLoad, keyWeight: float64(1)},
		map[string]any{keyPluginRef: pluginUtilization},
	)
	return map[string]any{
		"apiVersion":         "llm-d.ai/v1",
		"kind":               "EndpointPickerConfig",
		"plugins":            plugins,
		"schedulingProfiles": []any{map[string]any{keyName: "default", "plugins": refs}},
	}
}

// roleAPIGroups lists the API groups the EPP's non-service-account Role grants.
func roleAPIGroups(role *unstructured.Unstructured) []string {
	ExpectWithOffset(1, role).NotTo(BeNil())
	rules, _, err := unstructured.NestedSlice(role.Object, "rules")
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	var groups []string
	for _, rule := range rules {
		ruleGroups, _, err := unstructured.NestedStringSlice(rule.(map[string]any), "apiGroups")
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		groups = append(groups, ruleGroups...)
	}
	return groups
}

var _ = Describe("Render for the llm-d-router picker", func() {
	var rendered map[string]*unstructured.Unstructured

	BeforeEach(func() {
		rendered = byKey(must(render.Render(llmDRouterInput())))
	})

	It("reproduces the golden ConfigMap and Role exactly", func() {
		golden := loadGolden(llmDRouterGolden)
		Expect(golden).To(HaveLen(2))
		for k, want := range golden {
			got, ok := rendered[k]
			Expect(ok).To(BeTrue(), "missing rendered object %s", k)
			normalizeForGolden(want, got)
			Expect(got.Object).To(Equal(want.Object), "%s differs from golden", k)
		}
	})

	It("changes nothing else in the stack but the picker image", func() {
		gie := byKey(must(render.Render(llama3Input())))
		Expect(rendered).To(HaveLen(len(gie)))

		for k, want := range gie {
			got, ok := rendered[k]
			Expect(ok).To(BeTrue(), "missing rendered object %s", k)
			switch k {
			case eppConfigMapKey, eppRoleKey:
				continue // compared with the golden file
			case eppDeploymentKey:
				// The hash follows the ConfigMap, so only the image is expected to differ.
				stripPodTemplateAnnotation(want, render.ConfigHashAnnotation)
				stripPodTemplateAnnotation(got, render.ConfigHashAnnotation)
				containers, _, err := unstructured.NestedSlice(got.Object, "spec", "template", "spec", "containers")
				Expect(err).NotTo(HaveOccurred())
				Expect(containers).To(HaveLen(1))
				Expect(containers[0].(map[string]any)["image"]).To(Equal(llmDRouterImage))
				containers[0].(map[string]any)["image"] = llama3Input().EppImage
				Expect(unstructured.SetNestedSlice(got.Object, containers, "spec", "template", "spec", "containers")).To(Succeed())
			}
			Expect(got.Object).To(Equal(want.Object), "%s differs from the GIE stack", k)
		}
	})

	// One entry per setting the control plane can send: the filter on with the
	// measured penalty (also what an endpoint without settings gets), on with the
	// llm-d penalty, and off, which leaves the load score alone.
	DescribeTable("writes the configuration of each prefix-cache affinity setting",
		func(affinity *render.PrefixCacheAffinity, mutate func(*render.Input), want map[string]any) {
			in := llmDRouterInput()
			in.PrefixCacheAffinity = affinity
			mutate(&in)
			objs := byKey(must(render.Render(in)))
			Expect(eppConfig(objs[eppConfigMapKey])).To(Equal(want))
			Expect(roleAPIGroups(objs[eppRoleKey])).To(ContainElement("llm-d.ai"))
		},
		Entry("nothing set: filter on, 5000 ms", nil, unchanged, llmDRouterConfig(true, 5000, "")),
		Entry("nothing set, SGLang", nil, sglang, llmDRouterConfig(true, 5000, sglangEngine)),
		Entry("nothing set, protected endpoint", nil, protect, llmDRouterConfig(true, 5000, "")),
		Entry("filter on, 5000 ms", &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: 5000}, unchanged, llmDRouterConfig(true, 5000, "")),
		Entry("filter on, 18000 ms", &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: 18000}, unchanged, llmDRouterConfig(true, 18000, "")),
		Entry("filter on, 18000 ms, SGLang", &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: 18000}, sglang, llmDRouterConfig(true, 18000, sglangEngine)),
		Entry("filter on, 18000 ms, protected endpoint", &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: 18000}, protect, llmDRouterConfig(true, 18000, "")),
		Entry("filter off", &render.PrefixCacheAffinity{Enabled: false, MaxTTFTPenaltyMs: 5000}, unchanged, llmDRouterConfig(false, 0, "")),
		Entry("filter off, SGLang", &render.PrefixCacheAffinity{Enabled: false, MaxTTFTPenaltyMs: 5000}, sglang, llmDRouterConfig(false, 0, sglangEngine)),
		Entry("filter off, protected endpoint", &render.PrefixCacheAffinity{Enabled: false, MaxTTFTPenaltyMs: 5000}, protect, llmDRouterConfig(false, 0, "")),
		Entry("filter off without a penalty", &render.PrefixCacheAffinity{}, unchanged, llmDRouterConfig(false, 0, "")),
	)

	It("gives every prefix-cache affinity setting its own config hash, so a change rolls the EPP Pod", func() {
		hashes := map[string]bool{}
		for _, affinity := range []*render.PrefixCacheAffinity{
			{Enabled: true, MaxTTFTPenaltyMs: render.DefaultMaxTTFTPenaltyMs},
			{Enabled: true, MaxTTFTPenaltyMs: 18000},
			{Enabled: false},
		} {
			in := llmDRouterInput()
			in.PrefixCacheAffinity = affinity
			hashes[configHash(byKey(must(render.Render(in)))[eppDeploymentKey])] = true
		}
		Expect(hashes).To(HaveLen(3))
		Expect(hashes).To(HaveKey(configHash(rendered[eppDeploymentKey])), "no setting is the 5000 ms filter")
	})

	It("renders none of the GIE scorers", func() {
		data, _, _ := unstructured.NestedStringMap(rendered[eppConfigMapKey].Object, "data")
		for _, scorer := range []string{pluginQueue, pluginKVCache, pluginPrefix} {
			Expect(data[configMapKey]).NotTo(ContainSubstring(scorer))
		}
	})

	It("lets the picker read its own API group instead of the GIE one", func() {
		Expect(roleAPIGroups(rendered[eppRoleKey])).To(Equal([]string{"llm-d.ai", "inference.networking.k8s.io"}))

		gie := byKey(must(render.Render(llama3Input())))
		Expect(roleAPIGroups(gie[eppRoleKey])).To(Equal([]string{"inference.networking.x-k8s.io", "inference.networking.k8s.io"}))
	})

	It("has another config hash than the GIE picker, so changing the profile rolls the EPP Pod", func() {
		gie := byKey(must(render.Render(llama3Input())))
		Expect(configHash(rendered[eppDeploymentKey])).To(HaveLen(64), "sha256 hex")
		Expect(configHash(rendered[eppDeploymentKey])).NotTo(Equal(configHash(gie[eppDeploymentKey])))
	})

	It("changes the hash with the metrics engine, so an engine change rolls the EPP Pod", func() {
		in := llmDRouterInput()
		sglang(&in)
		hash := configHash(byKey(must(render.Render(in)))[eppDeploymentKey])
		Expect(hash).NotTo(Equal(configHash(rendered[eppDeploymentKey])))
	})

	It("runs Envoy next to the picker for a protected endpoint", func() {
		in := llmDRouterInput()
		protect(&in)
		protected := byKey(must(render.Render(in)))

		containers, _, _ := unstructured.NestedSlice(protected[eppDeploymentKey].Object, "spec", "template", "spec", "containers")
		Expect(containers).To(HaveLen(2))
		Expect(containers[0].(map[string]any)["image"]).To(Equal(llmDRouterImage))
		Expect(containers[1].(map[string]any)[keyName]).To(Equal("envoy"))
		Expect(containers[1].(map[string]any)["image"]).To(Equal(envoyImage))

		data, _, _ := unstructured.NestedStringMap(protected[eppConfigMapKey].Object, "data")
		Expect(data).To(HaveLen(2))
		Expect(data["envoy.yaml"]).To(ContainSubstring("port_value: 9002"), "ext_proc to the picker on localhost")
		Expect(eppConfig(protected[eppConfigMapKey])).To(Equal(eppConfig(rendered[eppConfigMapKey])), "protection does not change the picker configuration")

		ports, _, _ := unstructured.NestedSlice(protected["Service/llama3-epp"].Object, "spec", "ports")
		Expect(ports).To(ContainElement(map[string]any{keyName: "http-envoy", "protocol": "TCP", "port": int64(render.EnvoyPort)}))
		rules, _, _ := unstructured.NestedSlice(protected["HTTPRoute/llama3-route"].Object, "spec", "rules")
		Expect(rules[0].(map[string]any)["backendRefs"]).To(Equal([]any{map[string]any{keyName: authProxyService, "port": int64(80)}}))
	})

	DescribeTable("rejects a setting the picker does not apply",
		func(mutate func(*render.Input), message string) {
			in := llmDRouterInput()
			mutate(&in)
			_, err := render.Render(in)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("scorers with the llm-d-router picker", func(in *render.Input) {
			in.Scorers = []render.Scorer{{Plugin: pluginQueue, Weight: 30}}
		}, "epp.scheduling.scorers cannot be set with the llm-d-router picker"),
		Entry("scorers and a filter setting with the llm-d-router picker", func(in *render.Input) {
			in.Scorers = []render.Scorer{{Plugin: pluginQueue, Weight: 30}}
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: false}
		}, "epp.scheduling.scorers cannot be set with the llm-d-router picker"),
		Entry("the filter with the GIE picker", func(in *render.Input) {
			in.Profile = render.ProfileGIE
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: 5000}
		}, "epp.scheduling.prefixCacheAffinity cannot be set with the gie picker"),
		Entry("the filter turned off with the GIE picker", func(in *render.Input) {
			in.Profile = ""
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: false}
		}, "epp.scheduling.prefixCacheAffinity cannot be set with the gie picker"),
		Entry("the filter on with a penalty of 0, which the picker reads as never leaving the prefix", func(in *render.Input) {
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: true}
		}, "epp.scheduling.prefixCacheAffinity.maxTTFTPenaltyMs 0 is below 1"),
		Entry("the filter on with a negative penalty", func(in *render.Input) {
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: -1}
		}, "epp.scheduling.prefixCacheAffinity.maxTTFTPenaltyMs -1 is below 1"),
	)

	It("rejects a profile it has no configuration for", func() {
		in := llama3Input()
		in.Profile = "llm-d-v0.10"
		_, err := render.Render(in)
		Expect(err).To(MatchError(ContainSubstring(`unknown picker profile "llm-d-v0.10"`)))
	})

	It("renders the GIE configuration when no profile is given", func() {
		in := llama3Input()
		in.Profile = render.ProfileGIE
		explicit := byKey(must(render.Render(in)))
		implicit := byKey(must(render.Render(llama3Input())))
		Expect(explicit[eppConfigMapKey].Object).To(Equal(implicit[eppConfigMapKey].Object))
		Expect(eppConfig(implicit[eppConfigMapKey])["apiVersion"]).To(Equal("inference.networking.x-k8s.io/v1alpha1"))
	})
})
