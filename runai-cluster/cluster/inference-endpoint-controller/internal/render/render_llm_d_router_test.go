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

// nestedObjects reads the list of objects at fields. It fails the spec when the
// rendered value has another type, so the spec reports the type and not a panic.
func nestedObjects(obj *unstructured.Unstructured, fields ...string) []map[string]any {
	ExpectWithOffset(1, obj).NotTo(BeNil())
	items, _, err := unstructured.NestedSlice(obj.Object, fields...)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	objects := make([]map[string]any, 0, len(items))
	for _, item := range items {
		object, ok := item.(map[string]any)
		ExpectWithOffset(1, ok).To(BeTrue(), "%v holds an item that is not an object", fields)
		objects = append(objects, object)
	}
	return objects
}

// roleAPIGroups lists the API groups the EPP's non-service-account Role grants.
func roleAPIGroups(role *unstructured.Unstructured) []string {
	var groups []string
	for _, rule := range nestedObjects(role, "rules") {
		ruleGroups, _, err := unstructured.NestedStringSlice(rule, "apiGroups")
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		groups = append(groups, ruleGroups...)
	}
	return groups
}

var _ = Describe("Render for the llm-d-router picker", func() {
	var rendered map[string]*unstructured.Unstructured

	BeforeEach(func() {
		rendered = byKey(must(render.Render(llama3Input())))
	})

	// One entry per setting the control plane can send: the filter on with the
	// measured penalty (also what an endpoint without settings gets), on with the
	// llm-d penalty, and off, which leaves the load score alone.
	DescribeTable("writes the configuration of each prefix-cache affinity setting",
		func(affinity *render.PrefixCacheAffinity, mutate func(*render.Input), want map[string]any) {
			in := llama3Input()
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
			in := llama3Input()
			in.PrefixCacheAffinity = affinity
			hashes[configHash(byKey(must(render.Render(in)))[eppDeploymentKey])] = true
		}
		Expect(hashes).To(HaveLen(3))
		Expect(hashes).To(HaveKey(configHash(rendered[eppDeploymentKey])), "no setting is the 5000 ms filter")
	})

	It("lets the picker read its own API group", func() {
		Expect(roleAPIGroups(rendered[eppRoleKey])).To(Equal([]string{"llm-d.ai", "inference.networking.k8s.io"}))
	})

	It("changes the hash with the metrics engine, so an engine change rolls the EPP Pod", func() {
		in := llama3Input()
		sglang(&in)
		hash := configHash(byKey(must(render.Render(in)))[eppDeploymentKey])
		Expect(hash).NotTo(Equal(configHash(rendered[eppDeploymentKey])))
	})

	It("runs Envoy next to the picker for a protected endpoint", func() {
		in := llama3Input()
		protect(&in)
		protected := byKey(must(render.Render(in)))

		containers := nestedObjects(protected[eppDeploymentKey], "spec", "template", "spec", "containers")
		Expect(containers).To(HaveLen(2))
		Expect(containers[0]["image"]).To(Equal(llama3Input().EppImage))
		Expect(containers[1][keyName]).To(Equal("envoy"))
		Expect(containers[1]["image"]).To(Equal(envoyImage))

		data, _, err := unstructured.NestedStringMap(protected[eppConfigMapKey].Object, "data")
		Expect(err).NotTo(HaveOccurred())
		Expect(data).To(HaveLen(2))
		Expect(data["envoy.yaml"]).To(ContainSubstring("port_value: 9002"), "ext_proc to the picker on localhost")
		Expect(eppConfig(protected[eppConfigMapKey])).To(Equal(eppConfig(rendered[eppConfigMapKey])), "protection does not change the picker configuration")

		ports := nestedObjects(protected["Service/llama3-epp"], "spec", "ports")
		Expect(ports).To(ContainElement(map[string]any{keyName: "http-envoy", "protocol": "TCP", "port": int64(render.EnvoyPort)}))
		rules := nestedObjects(protected["HTTPRoute/llama3-route"], "spec", "rules")
		Expect(rules).NotTo(BeEmpty())
		Expect(rules[0]["backendRefs"]).To(Equal([]any{map[string]any{keyName: authProxyService, "port": int64(80)}}))
	})

	DescribeTable("rejects a penalty the picker would not read as a wait",
		func(mutate func(*render.Input), message string) {
			in := llama3Input()
			mutate(&in)
			_, err := render.Render(in)
			Expect(err).To(MatchError(ContainSubstring(message)))
		},
		Entry("the filter on with a penalty of 0, which the picker reads as never leaving the prefix", func(in *render.Input) {
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: true}
		}, "epp.scheduling.prefixCacheAffinity.maxTTFTPenaltyMs 0 is below 1"),
		Entry("the filter on with a negative penalty", func(in *render.Input) {
			in.PrefixCacheAffinity = &render.PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: -1}
		}, "epp.scheduling.prefixCacheAffinity.maxTTFTPenaltyMs -1 is below 1"),
	)
})
