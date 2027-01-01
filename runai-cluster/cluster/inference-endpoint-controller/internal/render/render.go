/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package render turns one InferenceEndpoint into the Kubernetes objects that
// make up its routing stack: an InferencePool, the endpoint-picker (EPP) stack
// and its ingress NetworkPolicy, and an HTTPRoute.
//
// The objects are produced from YAML templates that were derived directly from
// the hand-written Track A lab manifests (test/testdata/golden/03, 04, 05, 08). Keeping
// them as templates rather than typed builders is a deliberate v0 choice: it
// lets the tests assert that the controller emits exactly what the lab applied
// by hand.
package render

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"text/template"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

const (
	// EndpointLabel is set on every generated object and names the owning
	// InferenceEndpoint. It lets humans and tooling find a stack by endpoint name.
	EndpointLabel = "inference.platform.run.ai/endpoint"

	// ConfigHashAnnotation is set on the EPP Deployment's pod template and holds
	// a hash of the EPP ConfigMap content. The EPP reads its configuration once
	// at startup, so a changed hash is what makes Kubernetes roll the pod.
	ConfigHashAnnotation = "inference.platform.run.ai/config-hash"
)

//go:embed templates/*.yaml
var templateFS embed.FS

// envoyConfig is the Envoy configuration of a protected endpoint's EPP Pod.
//
//go:embed envoy/envoy.yaml
var envoyConfig string

var templates = template.Must(
	template.New("").Option("missingkey=error").Funcs(template.FuncMap{
		// JSON strings are valid YAML scalars and cannot introduce another document.
		"toJSON": func(value string) (string, error) {
			encoded, err := json.Marshal(value)
			return string(encoded), err
		},
		"dnsLabel":    DNSLabel,
		"envoyConfig": func() string { return envoyConfig },
		"envoyPort":   func() int { return EnvoyPort },
	}).ParseFS(templateFS, "templates/*.yaml"),
)

// templateOrder is the apply order: the pool first so the EPP can find it, the
// EPP's NetworkPolicy right after the EPP it selects, the route last so the
// Gateway never points at a pool that does not exist yet.
var templateOrder = []string{"pool.yaml", "epp.yaml", "networkpolicy.yaml", "route.yaml"}

// maxDNSLabel is the RFC 1123 label length limit Kubernetes applies to names.
const maxDNSLabel = 63

var notDNSLabelChars = regexp.MustCompile(`[^a-z0-9]+`)

// DNSLabel turns a free-form model name into a DNS-1123 label so it can be
// part of an object name: lower case, non-alphanumerics collapsed to one dash,
// no leading or trailing dash, at most 63 characters.
func DNSLabel(value string) string {
	label := notDNSLabelChars.ReplaceAllString(strings.ToLower(value), "-")
	label = strings.Trim(label, "-")
	if len(label) > maxDNSLabel {
		label = strings.TrimRight(label[:maxDNSLabel], "-")
	}
	return label
}

// Profile names the endpoint-picker configuration the templates render. The
// controller resolves epp.profile to one of these before rendering.
type Profile string

const (
	// ProfileGIE renders the GIE picker configuration: the weighted Scorers.
	ProfileGIE Profile = "gie"
	// ProfileLLMDRouter renders the llm-d-router picker configuration for the
	// filter-then-load method. It has no weights, so it takes no Scorers; it is
	// tuned by PrefixCacheAffinity.
	ProfileLLMDRouter Profile = "llm-d-router"
)

// DefaultMaxTTFTPenaltyMs is the MaxTTFTPenaltyMs rendered when the input sets
// no PrefixCacheAffinity. It is the measured value; the llm-d default is 18000.
const DefaultMaxTTFTPenaltyMs = 5000

// PrefixCacheAffinity is the setting of the llm-d-router picker's
// prefix-cache-affinity filter, the "filter" of filter-then-load.
type PrefixCacheAffinity struct {
	// Enabled renders the filter and the prefix producer it reads. Without them
	// the picker chooses by load alone.
	Enabled bool
	// MaxTTFTPenaltyMs is how many milliseconds later the first token may come
	// from the best pod that holds the prompt prefix than from the best pod
	// without it, before the picker stops preferring the prefix. Read only when
	// Enabled.
	MaxTTFTPenaltyMs int32
}

// Scorer is one GIE scoring plugin and its weight in the default profile.
type Scorer struct {
	// Plugin is the GIE plugin type, for example "queue-scorer".
	Plugin string
	// Weight is the relative weight, 0 to 100.
	Weight int32
}

// DefaultScorers are the Track A weights: queue 30, KV cache 20, prefix cache 10.
func DefaultScorers() []Scorer {
	return []Scorer{
		{Plugin: "queue-scorer", Weight: 30},
		{Plugin: "kv-cache-utilization-scorer", Weight: 20},
		{Plugin: "prefix-cache-scorer", Weight: 10},
	}
}

// Input is everything the templates need. It is a flat projection of the
// InferenceEndpoint spec plus the object's name and namespace.
type Input struct {
	// Name of the InferenceEndpoint. Child objects are named <Name>-pool,
	// <Name>-epp and <Name>-route.
	Name string
	// Namespace of the InferenceEndpoint and of every child object.
	Namespace string
	// Selector is the pod label selector that becomes the InferencePool selector.
	Selector map[string]string
	// Port is the container port the pods serve on.
	Port int32
	// GatewayName is the admin-owned Gateway the HTTPRoute attaches to.
	GatewayName string
	// GatewayNamespace defaults to Namespace when empty.
	GatewayNamespace string
	// MetricsNamespace is the namespace Prometheus scrapes from; the EPP
	// NetworkPolicy admits metrics traffic only from there. The controller
	// supplies the default, so the renderer requires it.
	MetricsNamespace string
	// Hostnames the HTTPRoute matches.
	Hostnames []string
	// EppImage is the endpoint-picker container image. The controller resolves
	// epp.profile to its pinned image before rendering.
	EppImage string
	// Profile is the picker configuration to render. Empty means ProfileGIE.
	Profile Profile
	// Scorers and their weights, for ProfileGIE only. Empty means DefaultScorers.
	Scorers []Scorer
	// PrefixCacheAffinity tunes the filter, for ProfileLLMDRouter only. Nil means
	// the filter is on with DefaultMaxTTFTPenaltyMs.
	PrefixCacheAffinity *PrefixCacheAffinity
	// MetricsEngine is the GIE engine whose metric names the EPP reads, for
	// example "sglang". Empty means the GIE default, vllm.
	MetricsEngine string
	// AuthProxy, when set, makes the endpoint protected: the route sends every
	// request to the auth proxy Service, and the EPP Pod gets an Envoy container
	// on EnvoyPort that only the auth proxy Pods may reach.
	AuthProxy *AuthProxy
	// EnvoyImage is the Envoy container image of a protected endpoint. The
	// controller resolves epp.profile to its pinned image before rendering.
	EnvoyImage string
}

// AuthProxy names the auth proxy of a protected endpoint.
type AuthProxy struct {
	// ServiceName and ServicePort are the route backend.
	ServiceName string
	ServicePort int32
	// PodLabels select the auth proxy Pods in the EPP NetworkPolicy.
	PodLabels map[string]string
}

// EnvoyPort is the EPP Service port that a protected endpoint's auth proxy
// sends allowed requests to. envoy/envoy.yaml listens on it.
const EnvoyPort = 8081

func (in *Input) validate() error {
	var errs []error
	// The longest name that has to be a DNS label is the "<name>-epp" Service, which
	// also becomes a label value. A direct InferenceEndpoint can have a dotted or
	// longer name, so reject it here to report it in status instead of failing the apply.
	const maxEndpointName = maxDNSLabel - len("-epp")
	switch {
	case in.Name == "":
		errs = append(errs, errors.New("name is required"))
	case len(in.Name) > maxEndpointName:
		errs = append(errs, fmt.Errorf("name %q is longer than %d characters", in.Name, maxEndpointName))
	case strings.Contains(in.Name, "."):
		errs = append(errs, fmt.Errorf("name %q must not contain dots", in.Name))
	}
	if in.Namespace == "" {
		errs = append(errs, errors.New("namespace is required"))
	}
	if len(in.Selector) == 0 {
		errs = append(errs, errors.New("workload.selector needs at least one label"))
	}
	if in.Port < 1 || in.Port > 65535 {
		errs = append(errs, fmt.Errorf("workload.port %d is outside 1-65535", in.Port))
	}
	if in.GatewayName == "" {
		errs = append(errs, errors.New("routing.gatewayRef.name is required"))
	}
	if len(in.Hostnames) == 0 {
		errs = append(errs, errors.New("routing.hostnames needs at least one entry"))
	}
	if in.EppImage == "" {
		errs = append(errs, errors.New("epp image is required"))
	}
	if p := in.AuthProxy; p != nil {
		if msgs := validation.IsDNS1123Label(p.ServiceName); len(msgs) > 0 {
			errs = append(errs, fmt.Errorf("routing.authProxy.serviceRef.name %q is not a DNS label: %s", p.ServiceName, strings.Join(msgs, "; ")))
		}
		if p.ServicePort < 1 || p.ServicePort > 65535 {
			errs = append(errs, fmt.Errorf("routing.authProxy.serviceRef.port %d is outside 1-65535", p.ServicePort))
		}
		if len(p.PodLabels) == 0 {
			errs = append(errs, errors.New("routing.authProxy.podSelector needs at least one label"))
		}
		if in.EnvoyImage == "" {
			errs = append(errs, errors.New("envoy image is required for a protected endpoint"))
		}
	}
	// DNSLabel collapses repeated dashes, so it cannot be used to check a namespace such as "a--b".
	if msgs := validation.IsDNS1123Label(in.MetricsNamespace); len(msgs) > 0 {
		errs = append(errs, fmt.Errorf("metrics namespace %q is not a DNS label: %s", in.MetricsNamespace, strings.Join(msgs, "; ")))
	}
	for i, s := range in.Scorers {
		if s.Plugin == "" {
			errs = append(errs, fmt.Errorf("epp.scheduling.scorers[%d] has no plugin", i))
		}
		if s.Weight < 0 || s.Weight > 100 {
			errs = append(errs, fmt.Errorf("epp.scheduling.scorers[%d] weight %d is outside 0-100", i, s.Weight))
		}
	}
	if in.Profile == "" {
		in.Profile = ProfileGIE
	}
	switch in.Profile {
	// A setting of the other picker is rejected, not dropped: dropping it would
	// leave a spec that claims a tuning the picker does not apply.
	case ProfileGIE:
		if in.PrefixCacheAffinity != nil {
			errs = append(errs, fmt.Errorf("epp.scheduling.prefixCacheAffinity cannot be set with the %s picker: only the %s picker has this filter", in.Profile, ProfileLLMDRouter))
		}
		if len(in.Scorers) == 0 {
			in.Scorers = DefaultScorers()
		}
	case ProfileLLMDRouter:
		if len(in.Scorers) > 0 {
			errs = append(errs, fmt.Errorf("epp.scheduling.scorers cannot be set with the %s picker: filter-then-load has no scorer weights", in.Profile))
		}
		if in.PrefixCacheAffinity == nil {
			in.PrefixCacheAffinity = &PrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: DefaultMaxTTFTPenaltyMs}
		}
		// 0 is not a small penalty: the picker reads it as "never leave the prefix".
		if affinity := in.PrefixCacheAffinity; affinity.Enabled && affinity.MaxTTFTPenaltyMs < 1 {
			errs = append(errs, fmt.Errorf("epp.scheduling.prefixCacheAffinity.maxTTFTPenaltyMs %d is below 1", affinity.MaxTTFTPenaltyMs))
		}
	default:
		errs = append(errs, fmt.Errorf("unknown picker profile %q", in.Profile))
	}
	if in.GatewayNamespace == "" {
		in.GatewayNamespace = in.Namespace
	}
	return errors.Join(errs...)
}

// UsesLLMDRouter tells the templates to write the llm-d-router picker's
// configuration and permissions instead of the GIE picker's.
func (in Input) UsesLLMDRouter() bool {
	return in.Profile == ProfileLLMDRouter
}

// Render returns the child objects for the given input in apply order. Every
// object carries EndpointLabel=<Name>, and the EPP Deployment's pod template
// carries ConfigHashAnnotation so that a ConfigMap change rolls the EPP. Owner
// references are the caller's job, because they need the parent's UID.
func Render(in Input) ([]*unstructured.Unstructured, error) {
	if err := in.validate(); err != nil {
		return nil, fmt.Errorf("invalid InferenceEndpoint %s/%s: %w", in.Namespace, in.Name, err)
	}

	var out []*unstructured.Unstructured
	for _, name := range templateOrder {
		var buf bytes.Buffer
		if err := templates.ExecuteTemplate(&buf, name, in); err != nil {
			return nil, fmt.Errorf("render %s: %w", name, err)
		}
		objs, err := decodeAll(buf.Bytes())
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", name, err)
		}
		for _, obj := range objs {
			labels := obj.GetLabels()
			if labels == nil {
				labels = map[string]string{}
			}
			labels[EndpointLabel] = in.Name
			obj.SetLabels(labels)
		}
		out = append(out, objs...)
	}

	if err := stampConfigHash(out); err != nil {
		return nil, err
	}
	return out, nil
}

// stampConfigHash hashes the EPP ConfigMap data and writes it onto the EPP
// Deployment's pod template as an annotation.
func stampConfigHash(objs []*unstructured.Unstructured) error {
	var configMap, deployment *unstructured.Unstructured
	for _, obj := range objs {
		switch obj.GetKind() {
		case "ConfigMap":
			configMap = obj
		case "Deployment":
			deployment = obj
		}
	}
	if configMap == nil || deployment == nil {
		return errors.New("rendered stack has no EPP ConfigMap or Deployment")
	}

	data, _, _ := unstructured.NestedStringMap(configMap.Object, "data")
	canonical, err := json.Marshal(data) // map keys are sorted by encoding/json
	if err != nil {
		return fmt.Errorf("hash EPP config: %w", err)
	}
	sum := sha256.Sum256(canonical)

	annotations, _, _ := unstructured.NestedStringMap(deployment.Object, "spec", "template", "metadata", "annotations")
	if annotations == nil {
		annotations = map[string]string{}
	}
	annotations[ConfigHashAnnotation] = hex.EncodeToString(sum[:])
	return unstructured.SetNestedStringMap(deployment.Object, annotations, "spec", "template", "metadata", "annotations")
}

// decodeAll splits a multi-document YAML stream into unstructured objects,
// skipping empty documents.
func decodeAll(data []byte) ([]*unstructured.Unstructured, error) {
	dec := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	var out []*unstructured.Unstructured
	for {
		obj := &unstructured.Unstructured{}
		if err := dec.Decode(obj); err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return nil, err
		}
		if obj.Object == nil || obj.GetKind() == "" {
			continue
		}
		out = append(out, obj)
	}
}
