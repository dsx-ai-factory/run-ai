/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package render_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/inference-endpoint-controller/internal/render"
)

// goldenDir holds the hand-written Track A manifests. They are the oracle: the
// renderer must reproduce them exactly for the llama3 input.
const goldenDir = "../../test/testdata/golden"

var (
	goldenStack = []string{"03-inferencepool.yaml", "04-epp.yaml", "05-httproute.yaml", "08-epp-networkpolicy.yaml"}
)

const (
	appLabel     = "app"
	llama3Name   = "llama3"
	llama3Ns     = "model-serving"
	llama3Labels = "vllm-llama3"
	configMapKey = "default-plugins.yaml"
	metricsNs    = "runai"
	// namespaceNameLabel is the label the API server sets on every Namespace.
	namespaceNameLabel = "kubernetes.io/metadata.name"

	pluginQueue   = "queue-scorer"
	pluginKVCache = "kv-cache-utilization-scorer"
	pluginPrefix  = "prefix-cache-scorer"
	// pluginFilter is always rendered: it keeps replicas with stale metrics, a
	// full queue or a full KV cache out of the scorers' candidates.
	pluginFilter = "utilization-detector"
	keyPluginRef = "pluginRef"
	keyType      = "type"
	keyName      = "name"
	keyWeight    = "weight"
)

// llama3Input is the Track A endpoint, the same values as config/samples.
// Scorers are left empty so the defaults (30/20/10) are exercised.
func llama3Input() render.Input {
	return render.Input{
		Name:             llama3Name,
		Namespace:        llama3Ns,
		Selector:         map[string]string{appLabel: llama3Labels},
		Port:             8000,
		GatewayName:      "inference-agw",
		GatewayNamespace: llama3Ns,
		MetricsNamespace: metricsNs,
		Hostnames:        []string{"llama3.test"},
		EppImage:         "registry.k8s.io/gateway-api-inference-extension/epp:v1.5.0",
	}
}

var _ = Describe("Render", func() {
	DescribeTable("keeps YAML document markers inside user-provided strings", func(field string) {
		in := llama3Input()
		payload := "value\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: injected\n  namespace: model-serving\n"
		expectedCount := 11
		switch field {
		case "hostname":
			in.Hostnames = []string{payload}
		case "image":
			in.EppImage = payload
		}
		objects, err := render.Render(in)
		Expect(err).NotTo(HaveOccurred())
		Expect(objects).To(HaveLen(expectedCount))
		for _, object := range objects {
			Expect(object.GetName()).NotTo(Equal("injected"))
			Expect(object.GetNamespace()).To(Equal(in.Namespace))
		}
	}, Entry("hostname", "hostname"), Entry("image", "image"))

	It("preserves scalar-looking strings in routes and images", func() {
		in := llama3Input()
		in.Hostnames = []string{"yes", "123"}
		in.GatewayName = "yes"
		in.EppImage = "123"
		objects, err := render.Render(in)
		Expect(err).NotTo(HaveOccurred())
		indexed := byKey(objects)
		route := indexed["HTTPRoute/llama3-route"]
		hostnames, _, err := unstructured.NestedStringSlice(route.Object, "spec", "hostnames")
		Expect(err).NotTo(HaveOccurred())
		Expect(hostnames).To(Equal(in.Hostnames))
		parents, _, err := unstructured.NestedSlice(route.Object, "spec", "parentRefs")
		Expect(err).NotTo(HaveOccurred())
		Expect(parents[0].(map[string]interface{})["name"]).To(Equal("yes"))
		containers, _, err := unstructured.NestedSlice(indexed["Deployment/llama3-epp"].Object, "spec", "template", "spec", "containers")
		Expect(err).NotTo(HaveOccurred())
		Expect(containers[0].(map[string]interface{})["image"]).To(Equal("123"))
	})

	Context("for the Track A llama3 endpoint", func() {
		var rendered map[string]*unstructured.Unstructured

		BeforeEach(func() {
			objs, err := render.Render(llama3Input())
			Expect(err).NotTo(HaveOccurred())
			rendered = byKey(objs)
		})

		It("reproduces every namespaced golden object exactly", func() {
			golden := loadGolden(goldenStack...)
			Expect(rendered).To(HaveLen(len(golden)), "rendered object count must equal the golden namespaced object count")

			for k, want := range golden {
				got, ok := rendered[k]
				Expect(ok).To(BeTrue(), "missing rendered object %s", k)
				normalizeForGolden(want, got)
				Expect(got.Object).To(Equal(want.Object), "%s differs from golden", k)
			}
			for k := range rendered {
				Expect(golden).To(HaveKey(k), "unexpected rendered object %s", k)
			}
		})

		It("labels every object with the endpoint and keeps it in the endpoint namespace", func() {
			for k, obj := range rendered {
				Expect(obj.GetNamespace()).To(Equal(llama3Ns), k)
				Expect(obj.GetLabels()).To(HaveKeyWithValue(render.EndpointLabel, llama3Name), k)
			}
		})

		It("stamps the EPP Deployment pod template with a hash of the ConfigMap", func() {
			hash := configHash(rendered["Deployment/llama3-epp"])
			Expect(hash).To(HaveLen(64), "sha256 hex")

			again, err := render.Render(llama3Input())
			Expect(err).NotTo(HaveOccurred())
			Expect(configHash(byKey(again)["Deployment/llama3-epp"])).To(Equal(hash), "hash is deterministic")
		})

	})

	DescribeTable("DNSLabel",
		func(in, want string) { Expect(render.DNSLabel(in)).To(Equal(want)) },
		Entry("already a label", "llama3", "llama3"),
		Entry("upper case and separators", "meta/Llama-3.1_8B", "meta-llama-3-1-8b"),
		Entry("leading and trailing separators", "--chat--", "chat"),
		Entry("only separators", "///", ""),
		Entry("truncated to 63 without a trailing dash", strings.Repeat("a", 62)+"-bcd", strings.Repeat("a", 62)),
	)

	Context("scorer weights", func() {
		It("writes the scorers and weights into the EPP config and changes the hash", func() {
			in := llama3Input()
			in.Scorers = []render.Scorer{
				{Plugin: pluginQueue, Weight: 0},
				{Plugin: pluginPrefix, Weight: 100},
			}
			objs, err := render.Render(in)
			Expect(err).NotTo(HaveOccurred())
			rendered := byKey(objs)

			cfg := eppConfig(rendered["ConfigMap/llama3-epp"])
			plugins := cfg["plugins"].([]any)
			Expect(plugins[0]).To(Equal(map[string]any{keyType: pluginQueue}))
			Expect(plugins[1]).To(Equal(map[string]any{keyType: pluginPrefix}))
			Expect(plugins).To(HaveLen(5), "2 scorers + utilization-detector + metrics-data-source + core-metrics-extractor")

			profile := cfg["schedulingProfiles"].([]any)[0].(map[string]any)
			Expect(profile["plugins"]).To(Equal([]any{
				map[string]any{keyPluginRef: pluginFilter},
				map[string]any{keyPluginRef: pluginQueue, keyWeight: float64(0)},
				map[string]any{keyPluginRef: pluginPrefix, keyWeight: float64(100)},
			}))

			defaultHash := configHash(byKey(must(render.Render(llama3Input())))["Deployment/llama3-epp"])
			Expect(configHash(rendered["Deployment/llama3-epp"])).NotTo(Equal(defaultHash), "a weight change must roll the Deployment")
		})

		It("uses queue 30, kvCache 20, prefixCache 10 when no scorers are given", func() {
			cfg := eppConfig(byKey(must(render.Render(llama3Input())))["ConfigMap/llama3-epp"])
			profile := cfg["schedulingProfiles"].([]any)[0].(map[string]any)
			Expect(profile["plugins"]).To(Equal([]any{
				map[string]any{keyPluginRef: pluginFilter},
				map[string]any{keyPluginRef: pluginQueue, keyWeight: float64(30)},
				map[string]any{keyPluginRef: pluginKVCache, keyWeight: float64(20)},
				map[string]any{keyPluginRef: pluginPrefix, keyWeight: float64(10)},
			}))
		})
	})

	Context("utilization-detector filter", func() {
		DescribeTable("is declared once without parameters and referenced by the default profile without a weight",
			func(mutate func(*render.Input)) {
				in := llama3Input()
				mutate(&in)
				cfg := eppConfig(byKey(must(render.Render(in)))["ConfigMap/llama3-epp"])

				// No name and no parameters: the name defaults to the type, which is the
				// name the EPP looks up for its saturation detector, and the thresholds
				// stay the GIE defaults.
				var declared []any
				for _, plugin := range cfg["plugins"].([]any) {
					if plugin.(map[string]any)[keyType] == pluginFilter {
						declared = append(declared, plugin)
					}
				}
				Expect(declared).To(Equal([]any{map[string]any{keyType: pluginFilter}}))

				profiles := cfg["schedulingProfiles"].([]any)
				Expect(profiles).To(HaveLen(1))
				Expect(profiles[0].(map[string]any)["plugins"]).To(ContainElement(map[string]any{keyPluginRef: pluginFilter}))
			},
			Entry("default scorers", func(*render.Input) {}),
			Entry("one custom scorer", func(in *render.Input) {
				in.Scorers = []render.Scorer{{Plugin: pluginPrefix, Weight: 100}}
			}),
			Entry("sglang metrics engine", func(in *render.Input) { in.MetricsEngine = "sglang" }),
			Entry("protected endpoint", protect),
		)
	})

	Context("metrics engine", func() {
		It("sets the core-metrics-extractor default engine and changes the hash", func() {
			in := llama3Input()
			in.MetricsEngine = "sglang"
			rendered := byKey(must(render.Render(in)))

			plugins := eppConfig(rendered["ConfigMap/llama3-epp"])["plugins"].([]any)
			Expect(plugins).To(ContainElement(map[string]any{
				keyType:      "core-metrics-extractor",
				"parameters": map[string]any{"defaultEngine": "sglang"},
			}))

			defaultHash := configHash(byKey(must(render.Render(llama3Input())))["Deployment/llama3-epp"])
			Expect(configHash(rendered["Deployment/llama3-epp"])).NotTo(Equal(defaultHash), "an engine change must roll the Deployment")
		})

		It("gives the core-metrics-extractor no parameters when no engine is given", func() {
			plugins := eppConfig(byKey(must(render.Render(llama3Input())))["ConfigMap/llama3-epp"])["plugins"].([]any)
			Expect(plugins).To(ContainElement(map[string]any{keyType: "core-metrics-extractor"}))
		})
	})

	It("renders one rule that sends every path to the InferencePool", func() {
		objects, err := render.Render(llama3Input())
		Expect(err).NotTo(HaveOccurred())
		rules, _, err := unstructured.NestedSlice(byKey(objects)["HTTPRoute/llama3-route"].Object, "spec", "rules")
		Expect(err).NotTo(HaveOccurred())
		Expect(rules).To(HaveLen(1))
		rule := rules[0].(map[string]interface{})
		match := rule["matches"].([]interface{})[0].(map[string]interface{})["path"].(map[string]interface{})
		Expect(match).To(HaveKeyWithValue("type", "PathPrefix"))
		Expect(match).To(HaveKeyWithValue("value", "/"))
		backend := rule["backendRefs"].([]interface{})[0].(map[string]interface{})
		Expect(backend).To(HaveKeyWithValue("kind", "InferencePool"))
		Expect(backend).To(HaveKeyWithValue("name", "llama3-pool"))
	})

	Context("for a different endpoint", func() {
		in := render.Input{
			Name:             "chat",
			Namespace:        "team-a",
			Selector:         map[string]string{appLabel: "vllm-chat", "tier": "gold"},
			Port:             9000,
			GatewayName:      "public-gw",
			GatewayNamespace: "gateways",
			MetricsNamespace: "observability",
			Hostnames:        []string{"chat.example.com", "chat.internal"},
			EppImage:         "ghcr.io/llm-d/llm-d-inference-scheduler:v0.10.0",
		}
		var rendered map[string]*unstructured.Unstructured

		BeforeEach(func() {
			objs, err := render.Render(in)
			Expect(err).NotTo(HaveOccurred())
			rendered = byKey(objs)
		})

		It("substitutes the selector, port and EPP reference into the pool", func() {
			pool := rendered["InferencePool/chat-pool"]
			Expect(pool).NotTo(BeNil())
			selector, _, _ := unstructured.NestedStringMap(pool.Object, "spec", "selector", "matchLabels")
			Expect(selector).To(Equal(in.Selector))
			ports, _, _ := unstructured.NestedSlice(pool.Object, "spec", "targetPorts")
			Expect(ports).To(ConsistOf(map[string]any{"number": int64(9000)}))
			ref, _, _ := unstructured.NestedString(pool.Object, "spec", "endpointPickerRef", keyName)
			Expect(ref).To(Equal("chat-epp"))
		})

		It("substitutes the gateway, hostnames and pool reference into the route", func() {
			route := rendered["HTTPRoute/chat-route"]
			Expect(route).NotTo(BeNil())
			hosts, _, _ := unstructured.NestedStringSlice(route.Object, "spec", "hostnames")
			Expect(hosts).To(Equal(in.Hostnames))
			parents, _, _ := unstructured.NestedSlice(route.Object, "spec", "parentRefs")
			Expect(parents).To(ConsistOf(map[string]any{keyName: "public-gw", "namespace": "gateways"}))
			rules, _, _ := unstructured.NestedSlice(route.Object, "spec", "rules")
			Expect(rules).To(HaveLen(1))
			path := rules[0].(map[string]any)["matches"].([]any)[0].(map[string]any)["path"].(map[string]any)
			Expect(path["value"]).To(Equal("/"))
			backends := rules[0].(map[string]any)["backendRefs"].([]any)
			Expect(backends[0].(map[string]any)[keyName]).To(Equal("chat-pool"))
		})

		It("substitutes the image, pool flags and service account into the EPP deployment", func() {
			dep := rendered["Deployment/chat-epp"]
			Expect(dep).NotTo(BeNil())
			containers, _, _ := unstructured.NestedSlice(dep.Object, "spec", "template", "spec", "containers")
			c := containers[0].(map[string]any)
			Expect(c["image"]).To(Equal(in.EppImage))
			args := c["args"].([]any)
			Expect(args).To(ContainElements("--pool-name", "chat-pool", "--pool-namespace", "team-a"))
			sa, _, _ := unstructured.NestedString(dep.Object, "spec", "template", "spec", "serviceAccountName")
			Expect(sa).To(Equal("chat-epp"))
		})

		It("names every EPP stack object after the endpoint", func() {
			for _, k := range []string{"ServiceAccount/chat-epp", "ConfigMap/chat-epp", "Service/chat-epp",
				"Role/chat-epp-non-sa", "Role/chat-epp-sa", "RoleBinding/chat-epp-non-sa", "RoleBinding/chat-epp-sa",
				"NetworkPolicy/chat-epp"} {
				Expect(rendered).To(HaveKey(k))
			}
		})

		It("admits ingress to the EPP only from the gateway and metrics namespaces", func() {
			policy := rendered["NetworkPolicy/chat-epp"]
			Expect(policy).NotTo(BeNil())
			podSelector, _, _ := unstructured.NestedStringMap(policy.Object, "spec", "podSelector", "matchLabels")
			dep := rendered["Deployment/chat-epp"]
			podLabels, _, _ := unstructured.NestedStringMap(dep.Object, "spec", "template", "metadata", "labels")
			Expect(podSelector).To(Equal(podLabels), "the policy must select exactly the EPP Pod")
			policyTypes, _, _ := unstructured.NestedStringSlice(policy.Object, "spec", "policyTypes")
			Expect(policyTypes).To(Equal([]string{"Ingress"}), "egress stays open until an allow-list exists")
			Expect(policy.Object["spec"]).NotTo(HaveKey("egress"))

			rules, _, _ := unstructured.NestedSlice(policy.Object, "spec", "ingress")
			Expect(rules).To(HaveLen(2))
			Expect(rules[0]).To(Equal(map[string]any{
				"from": []any{map[string]any{"namespaceSelector": map[string]any{"matchLabels": map[string]any{namespaceNameLabel: "gateways"}}}},
				"ports": []any{
					map[string]any{"protocol": "TCP", "port": int64(9002)},
					map[string]any{"protocol": "TCP", "port": int64(9003)},
				},
			}))
			Expect(rules[1]).To(Equal(map[string]any{
				"from":  []any{map[string]any{"namespaceSelector": map[string]any{"matchLabels": map[string]any{namespaceNameLabel: "observability"}}}},
				"ports": []any{map[string]any{"protocol": "TCP", "port": int64(9090)}},
			}))
		})
	})

	DescribeTable("preserves selector labels as strings",
		func(key, value string) {
			in := llama3Input()
			in.Selector[key] = value
			objs, err := render.Render(in)
			Expect(err).NotTo(HaveOccurred())
			pool := byKey(objs)["InferencePool/llama3-pool"]
			Expect(pool).NotTo(BeNil())
			selector, found, err := unstructured.NestedStringMap(pool.Object, "spec", "selector", "matchLabels")
			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(BeTrue())
			Expect(selector).To(Equal(in.Selector))
		},
		Entry("boolean true", "selected", "true"),
		Entry("boolean false", "selected", "false"),
		Entry("YAML boolean alias", "selected", "yes"),
		Entry("null", "selected", "null"),
		Entry("integer", "selected", "123"),
		Entry("leading zeros", "selected", "001"),
		Entry("scientific notation", "selected", "1e3"),
		Entry("empty value", "selected", ""),
		Entry("numeric key with leading zeros", "001", "target"),
	)

	DescribeTable("rejects incomplete input",
		func(mutate func(*render.Input)) {
			in := llama3Input()
			mutate(&in)
			_, err := render.Render(in)
			Expect(err).To(HaveOccurred())
		},
		Entry("no name", func(in *render.Input) { in.Name = "" }),
		Entry("name too long for the EPP Service", func(in *render.Input) { in.Name = strings.Repeat("a", 60) }),
		Entry("name with a dot", func(in *render.Input) { in.Name = "llama3.1" }),
		Entry("no namespace", func(in *render.Input) { in.Namespace = "" }),
		Entry("no selector", func(in *render.Input) { in.Selector = nil }),
		Entry("no hostnames", func(in *render.Input) { in.Hostnames = nil }),
		Entry("no gateway", func(in *render.Input) { in.GatewayName = "" }),
		Entry("no image", func(in *render.Input) { in.EppImage = "" }),
		Entry("no metrics namespace", func(in *render.Input) { in.MetricsNamespace = "" }),
		Entry("metrics namespace that is not a DNS label", func(in *render.Input) { in.MetricsNamespace = "Monitoring_1" }),
		Entry("zero port", func(in *render.Input) { in.Port = 0 }),
		Entry("scorer without plugin", func(in *render.Input) { in.Scorers = []render.Scorer{{Plugin: "", Weight: 1}} }),
		Entry("auth proxy without a Service name", func(in *render.Input) { protect(in); in.AuthProxy.ServiceName = "" }),
		Entry("auth proxy Service name that is not a DNS label", func(in *render.Input) {
			protect(in)
			in.AuthProxy.ServiceName = "Auth_Proxy"
		}),
		Entry("auth proxy port 0", func(in *render.Input) { protect(in); in.AuthProxy.ServicePort = 0 }),
		Entry("auth proxy without Pod labels", func(in *render.Input) { protect(in); in.AuthProxy.PodLabels = nil }),
		Entry("auth proxy without an Envoy image", func(in *render.Input) { protect(in); in.EnvoyImage = "" }),
	)

	It("accepts a metrics namespace with consecutive dashes", func() {
		in := llama3Input()
		in.MetricsNamespace = "monitoring--prod"
		_, err := render.Render(in)
		Expect(err).NotTo(HaveOccurred())
	})

	Context("for a protected endpoint", func() {
		var rendered map[string]*unstructured.Unstructured

		BeforeEach(func() {
			in := llama3Input()
			protect(&in)
			rendered = byKey(must(render.Render(in)))
		})

		It("renders the same objects as a public endpoint", func() {
			public := byKey(must(render.Render(llama3Input())))
			Expect(rendered).To(HaveLen(len(public)))
			for key := range public {
				Expect(rendered).To(HaveKey(key))
			}
		})

		It("sends every path to the auth proxy Service instead of the InferencePool", func() {
			rules, _, _ := unstructured.NestedSlice(rendered["HTTPRoute/llama3-route"].Object, "spec", "rules")
			Expect(rules).To(HaveLen(1))
			rule := rules[0].(map[string]any)
			Expect(rule["matches"]).To(Equal([]any{map[string]any{"path": map[string]any{keyType: "PathPrefix", "value": "/"}}}))
			Expect(rule["backendRefs"]).To(Equal([]any{map[string]any{keyName: authProxyService, "port": int64(80)}}))
		})

		It("runs Envoy next to the EPP with the GIE standalone configuration", func() {
			dep := rendered["Deployment/llama3-epp"]
			containers, _, _ := unstructured.NestedSlice(dep.Object, "spec", "template", "spec", "containers")
			Expect(containers).To(HaveLen(2))
			envoy := containers[1].(map[string]any)
			Expect(envoy[keyName]).To(Equal("envoy"))
			Expect(envoy["image"]).To(Equal(envoyImage))
			Expect(envoy["args"]).To(ContainElements("-c", "/etc/envoy/envoy.yaml"))
			Expect(envoy["ports"]).To(ContainElement(map[string]any{keyName: "http-envoy", "containerPort": int64(render.EnvoyPort)}))
			Expect(envoy["readinessProbe"]).To(HaveKeyWithValue("httpGet", map[string]any{"path": "/ready", "port": int64(19001)}))
			Expect(envoy["volumeMounts"]).To(Equal([]any{map[string]any{keyName: "plugins-config-volume", "mountPath": "/etc/envoy", "readOnly": true}}))

			data, _, _ := unstructured.NestedStringMap(rendered["ConfigMap/llama3-epp"].Object, "data")
			Expect(data).To(HaveKey(configMapKey))
			Expect(data["envoy.yaml"]).To(ContainSubstring("port_value: 8081"))
			Expect(data["envoy.yaml"]).To(ContainSubstring("port_value: 9002"), "ext_proc to the EPP on localhost")
		})

		It("exposes the Envoy port on the EPP Service", func() {
			ports, _, _ := unstructured.NestedSlice(rendered["Service/llama3-epp"].Object, "spec", "ports")
			Expect(ports).To(ContainElement(map[string]any{keyName: "http-envoy", "protocol": "TCP", "port": int64(render.EnvoyPort)}))
		})

		It("admits the Envoy port only from the auth proxy Pods", func() {
			rules, _, _ := unstructured.NestedSlice(rendered["NetworkPolicy/llama3-epp"].Object, "spec", "ingress")
			Expect(rules).To(HaveLen(3))
			Expect(rules[2]).To(Equal(map[string]any{
				"from":  []any{map[string]any{"podSelector": map[string]any{"matchLabels": map[string]any{appLabel: authProxyService, "run.ai/workload-runner": "llama3"}}}},
				"ports": []any{map[string]any{"protocol": "TCP", "port": int64(render.EnvoyPort)}},
			}))
		})

		It("changes the EPP config hash, so turning protection on rolls the EPP Pod", func() {
			hash := func(objs map[string]*unstructured.Unstructured) string {
				annotations, _, _ := unstructured.NestedStringMap(objs["Deployment/llama3-epp"].Object, "spec", "template", "metadata", "annotations")
				return annotations[render.ConfigHashAnnotation]
			}
			Expect(hash(rendered)).NotTo(Equal(hash(byKey(must(render.Render(llama3Input()))))))
		})
	})

	It("gives a public endpoint no Envoy container, port or rule", func() {
		rendered := byKey(must(render.Render(llama3Input())))
		containers, _, _ := unstructured.NestedSlice(rendered["Deployment/llama3-epp"].Object, "spec", "template", "spec", "containers")
		Expect(containers).To(HaveLen(1))
		data, _, _ := unstructured.NestedStringMap(rendered["ConfigMap/llama3-epp"].Object, "data")
		Expect(data).NotTo(HaveKey("envoy.yaml"))
		ports, _, _ := unstructured.NestedSlice(rendered["Service/llama3-epp"].Object, "spec", "ports")
		Expect(ports).To(HaveLen(2))
		rules, _, _ := unstructured.NestedSlice(rendered["NetworkPolicy/llama3-epp"].Object, "spec", "ingress")
		Expect(rules).To(HaveLen(2))
	})

	It("accepts the longest name whose EPP Service is still a DNS label", func() {
		in := llama3Input()
		in.Name = strings.Repeat("a", 59)
		_, err := render.Render(in)
		Expect(err).NotTo(HaveOccurred())
	})

	It("defaults the gateway namespace to the endpoint namespace", func() {
		in := llama3Input()
		in.GatewayNamespace = ""
		route := byKey(must(render.Render(in)))["HTTPRoute/llama3-route"]
		parents, _, _ := unstructured.NestedSlice(route.Object, "spec", "parentRefs")
		Expect(parents[0].(map[string]any)["namespace"]).To(Equal(llama3Ns))
	})
})

const (
	authProxyService = "llama3-auth-proxy"
	envoyImage       = "docker.io/envoyproxy/envoy:distroless-v1.33.2"
)

// protect turns the input into a protected endpoint behind authProxyService.
func protect(in *render.Input) {
	in.AuthProxy = &render.AuthProxy{
		ServiceName: authProxyService,
		ServicePort: 80,
		PodLabels:   map[string]string{appLabel: authProxyService, "run.ai/workload-runner": "llama3"},
	}
	in.EnvoyImage = envoyImage
}

// loadGolden reads the namespaced objects out of the given Track A files. The
// three cluster-scoped RBAC objects in 04-epp.yaml are metrics-auth helpers the
// controller does not generate in v0, so they are skipped.
func loadGolden(files ...string) map[string]*unstructured.Unstructured {
	out := map[string]*unstructured.Unstructured{}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(goldenDir, name))
		ExpectWithOffset(1, err).NotTo(HaveOccurred(), "read golden %s", name)
		dec := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		for {
			obj := &unstructured.Unstructured{}
			if err := dec.Decode(obj); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				Fail("decode golden " + name + ": " + err.Error())
			}
			if obj.Object == nil || obj.GetKind() == "" {
				continue
			}
			if obj.GetNamespace() == "" {
				continue // cluster-scoped, out of v0 scope
			}
			out[key(obj)] = obj
		}
	}
	return out
}

// normalizeForGolden removes what legitimately differs between a hand-written
// golden object and a rendered one: the lab's tracking label, our endpoint
// label, our config-hash annotation, and comments inside the EPP config
// document (compared semantically instead).
func normalizeForGolden(want, got *unstructured.Unstructured) {
	stripLabel(want, "lab.track")
	stripLabel(got, render.EndpointLabel)
	if got.GetKind() == "Deployment" {
		stripPodTemplateAnnotation(got, render.ConfigHashAnnotation)
	}
	if got.GetKind() == "ConfigMap" {
		wantCfg, gotCfg := eppConfig(want), eppConfig(got)
		ExpectWithOffset(1, gotCfg).To(Equal(wantCfg), "EPP config document differs from golden")
		unstructured.RemoveNestedField(want.Object, "data", configMapKey)
		unstructured.RemoveNestedField(got.Object, "data", configMapKey)
	}
}

// eppConfig parses the EndpointPickerConfig document out of the EPP ConfigMap.
func eppConfig(cm *unstructured.Unstructured) map[string]any {
	text, _, _ := unstructured.NestedString(cm.Object, "data", configMapKey)
	ExpectWithOffset(1, text).NotTo(BeEmpty())
	var out map[string]any
	ExpectWithOffset(1, yaml.Unmarshal([]byte(text), &out)).To(Succeed())
	return out
}

// configHash reads the config-hash annotation off the EPP Deployment's pod template.
func configHash(dep *unstructured.Unstructured) string {
	ExpectWithOffset(1, dep).NotTo(BeNil())
	annotations, _, _ := unstructured.NestedStringMap(dep.Object, "spec", "template", "metadata", "annotations")
	return annotations[render.ConfigHashAnnotation]
}

func stripPodTemplateAnnotation(dep *unstructured.Unstructured, name string) {
	annotations, _, _ := unstructured.NestedStringMap(dep.Object, "spec", "template", "metadata", "annotations")
	delete(annotations, name)
	if len(annotations) == 0 {
		unstructured.RemoveNestedField(dep.Object, "spec", "template", "metadata", "annotations")
		return
	}
	_ = unstructured.SetNestedStringMap(dep.Object, annotations, "spec", "template", "metadata", "annotations")
}

func must(objs []*unstructured.Unstructured, err error) []*unstructured.Unstructured {
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	return objs
}

func key(obj *unstructured.Unstructured) string { return obj.GetKind() + "/" + obj.GetName() }

func byKey(objs []*unstructured.Unstructured) map[string]*unstructured.Unstructured {
	out := map[string]*unstructured.Unstructured{}
	for _, obj := range objs {
		out[key(obj)] = obj
	}
	return out
}

func stripLabel(obj *unstructured.Unstructured, label string) {
	labels := obj.GetLabels()
	delete(labels, label)
	if len(labels) == 0 {
		unstructured.RemoveNestedField(obj.Object, "metadata", "labels")
		return
	}
	obj.SetLabels(labels)
}
