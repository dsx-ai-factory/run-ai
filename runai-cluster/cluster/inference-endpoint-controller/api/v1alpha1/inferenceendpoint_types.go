/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// Condition types reported in InferenceEndpointStatus.Conditions.
const (
	// ConditionReady is True when every child object exists, the HTTPRoute is
	// accepted by its Gateway, and the current EPP Deployment rollout is complete.
	ConditionReady = "Ready"
	// ConditionRouteAccepted mirrors the Accepted and ResolvedRefs conditions the
	// Gateway reports on the generated HTTPRoute.
	ConditionRouteAccepted = "RouteAccepted"
)

// Condition reasons used with the condition types above.
const (
	ReasonRouteAccepted    = "RouteAccepted"
	ReasonRouteNotAccepted = "RouteNotAccepted"
	ReasonApplyFailed      = "ApplyFailed"
	ReasonEppNotAvailable  = "EppNotAvailable"
)

// WorkloadSelector picks pods by label, in the same shape the InferencePool uses.
type WorkloadSelector struct {
	// matchLabels must all be present on a pod for it to be selected.
	// +required
	// +kubebuilder:validation:MinProperties=1
	MatchLabels map[string]string `json:"matchLabels"`
}

// WorkloadSpec identifies the model-serving pods. The label selector is the only
// contract between the endpoint and the pods; the controller never creates or
// modifies pods.
type WorkloadSpec struct {
	// selector picks the pods that serve this endpoint. It becomes the
	// InferencePool selector.
	// +required
	Selector WorkloadSelector `json:"selector"`

	// port is the container port the pods listen on. The EPP returns
	// podIP:port to the Gateway.
	// +required
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port"`
}

// GatewayReference names an existing Gateway. The controller attaches an
// HTTPRoute to it and never creates or modifies the Gateway itself.
type GatewayReference struct {
	// name of the Gateway.
	// +required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// namespace of the Gateway. Defaults to the namespace of the
	// InferenceEndpoint.
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

// RoutingSpec describes how requests reach the endpoint.
type RoutingSpec struct {
	// gatewayRef is the Gateway the generated HTTPRoute attaches to.
	// +required
	GatewayRef GatewayReference `json:"gatewayRef"`

	// hostnames the HTTPRoute matches. At least one is required so that two
	// endpoints on the same Gateway never collide: each route matches every path.
	// +required
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:items:MaxLength=253
	// +kubebuilder:validation:items:Pattern=`^(\*\.)?[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`
	// +listType=set
	Hostnames []string `json:"hostnames"`

	// authProxy protects the endpoint with an auth proxy. The route sends every
	// request to the proxy, and the proxy forwards allowed requests to an Envoy
	// container in the EPP Pod, which asks the EPP for a Pod. Omitted means the
	// route sends requests to the InferencePool directly.
	// +optional
	AuthProxy *AuthProxySpec `json:"authProxy,omitempty"`
}

// AuthProxySpec names the auth proxy in front of a protected endpoint. The
// creator of the endpoint runs the proxy and points its upstream at the EPP
// Service on EnvoyPort.
type AuthProxySpec struct {
	// serviceRef is the auth proxy Service, in the endpoint namespace. The
	// route sends every request to it.
	// +required
	ServiceRef ServiceReference `json:"serviceRef"`

	// podSelector selects the auth proxy Pods. Only they may reach the EPP's
	// Envoy container.
	// +required
	PodSelector WorkloadSelector `json:"podSelector"`
}

// ServiceReference names a Service port in the endpoint namespace.
type ServiceReference struct {
	// name of the Service.
	// +required
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// port of the Service.
	// +required
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port"`
}

// ScorerType names one of the endpoint picker's scoring signals.
// +kubebuilder:validation:Enum=queue;kvCache;prefixCache
type ScorerType string

const (
	// ScorerQueue prefers pods with fewer queued requests (GIE queue-scorer).
	ScorerQueue ScorerType = "queue"
	// ScorerKVCache prefers pods with more free KV cache (GIE kv-cache-utilization-scorer).
	ScorerKVCache ScorerType = "kvCache"
	// ScorerPrefixCache prefers pods that already hold the prompt prefix (GIE prefix-cache-scorer).
	ScorerPrefixCache ScorerType = "prefixCache"
)

// ScorerSpec is one scoring signal and how much it counts.
type ScorerSpec struct {
	// type of the scorer.
	// +required
	Type ScorerType `json:"type"`

	// weight of this scorer relative to the others. 0 keeps the scorer loaded
	// but ignores its opinion.
	// +required
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=100
	Weight int32 `json:"weight"`
}

// DefaultMaxTTFTPenaltyMs is the maxTTFTPenaltyMs of an endpoint that does not
// set it. It is the measured value; the llm-d default is 18000.
const DefaultMaxTTFTPenaltyMs = 5000

// PrefixCacheAffinitySpec tunes the llm-d-router filter that keeps a request on
// the pods that already hold its prompt prefix.
type PrefixCacheAffinitySpec struct {
	// enabled turns the filter on. When it is off the picker chooses by load
	// alone. Defaults to true.
	// +optional
	// +kubebuilder:default=true
	Enabled *bool `json:"enabled,omitempty"`

	// maxTTFTPenaltyMs is how many milliseconds later the first token may come
	// from the best pod that holds the prefix than from the best pod without it.
	// Above it the picker stops preferring the prefix for that request. It has no
	// effect when the filter is off. Defaults to 5000.
	// +optional
	// +kubebuilder:default=5000
	// +kubebuilder:validation:Minimum=1
	MaxTTFTPenaltyMs *int32 `json:"maxTTFTPenaltyMs,omitempty"`
}

// SchedulingSpec tunes pod selection. Each setting belongs to one profile, and
// the controller rejects an endpoint that sets it with the other one.
type SchedulingSpec struct {
	// scorers and their weights, for the gie-v1.5 profile. Defaults to queue 30,
	// kvCache 20, prefixCache 10.
	// +optional
	// +listType=map
	// +listMapKey=type
	Scorers []ScorerSpec `json:"scorers,omitempty"`

	// prefixCacheAffinity tunes the prefix-cache affinity filter, for the
	// llm-d-router-v1.1 profile. Omitted means the filter is on with
	// maxTTFTPenaltyMs 5000.
	// +optional
	PrefixCacheAffinity *PrefixCacheAffinitySpec `json:"prefixCacheAffinity,omitempty"`
}

// EppProfile identifies a supported endpoint-picker configuration contract.
// +kubebuilder:validation:Enum=gie-v1.5;llm-d-router-v1.1
type EppProfile string

const (
	// EppProfileGIEV15 selects the GIE v1.5.0 endpoint picker, which ranks pods
	// by the weighted scheduling.scorers.
	EppProfileGIEV15 EppProfile = "gie-v1.5"
	// EppImageGIEV15 is the image pinned by EppProfileGIEV15.
	EppImageGIEV15 = "registry.k8s.io/gateway-api-inference-extension/epp:v1.5.0"
	// EppProfileLLMDRouterV11 selects the llm-d-router v1.1.0 endpoint picker
	// with the filter-then-load method: keep the pods that hold the prompt
	// prefix, then pick the least loaded one. scheduling.prefixCacheAffinity
	// tunes the first part. The GIE v1.5.0 picker cannot load the plugins this
	// method needs.
	EppProfileLLMDRouterV11 EppProfile = "llm-d-router-v1.1"
	// EppImageLLMDRouterV11 is the image pinned by EppProfileLLMDRouterV11.
	EppImageLLMDRouterV11 = "ghcr.io/llm-d/llm-d-router-endpoint-picker:v1.1.0"
	// EnvoyImageGIEV15 is the Envoy image of the GIE v1.5.0 standalone chart. A
	// protected endpoint runs it next to the EPP, whichever profile it has.
	EnvoyImageGIEV15 = "docker.io/envoyproxy/envoy:distroless-v1.33.2"
	// EnvoyPort is the port of the EPP Service that a protected endpoint's auth
	// proxy sends allowed requests to.
	EnvoyPort = 8081
)

// ModelServer names the engine that serves the model. The endpoint picker reads
// the load and cache metrics under that engine's names.
// +kubebuilder:validation:Enum=vllm;sglang
type ModelServer string

const (
	// ModelServerVLLM reads vLLM metrics (vllm:*), the endpoint picker default.
	ModelServerVLLM ModelServer = "vllm"
	// ModelServerSGLang reads SGLang metrics (sglang:*). The server must run with --enable-metrics.
	ModelServerSGLang ModelServer = "sglang"
)

// EppSpec configures the endpoint picker the controller deploys.
type EppSpec struct {
	// profile selects a versioned configuration, image, startup flags and ports.
	// +required
	Profile EppProfile `json:"profile"`

	// modelServer is the engine that serves the model. Omitted means vllm.
	// +optional
	ModelServer ModelServer `json:"modelServer,omitempty"`

	// scheduling tunes pod selection.
	// +optional
	Scheduling *SchedulingSpec `json:"scheduling,omitempty"`
}

// InferenceEndpointSpec defines the desired state of InferenceEndpoint.
type InferenceEndpointSpec struct {
	// workload identifies the serving pods.
	// +required
	Workload WorkloadSpec `json:"workload"`

	// routing describes the Gateway attachment.
	// +required
	Routing RoutingSpec `json:"routing"`

	// epp configures the endpoint picker.
	// +required
	Epp EppSpec `json:"epp"`
}

// InferenceEndpointStatus defines the observed state of InferenceEndpoint.
type InferenceEndpointStatus struct {
	// conditions represent the current state of the InferenceEndpoint.
	// Types: Ready, RouteAccepted.
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// observedGeneration is the spec generation the conditions describe.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Gateway",type=string,JSONPath=`.spec.routing.gatewayRef.name`
// +kubebuilder:printcolumn:name="Hostnames",type=string,JSONPath=`.spec.routing.hostnames`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Reason",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].reason`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// InferenceEndpoint is the Schema for the inferenceendpoints API.
// One InferenceEndpoint produces one routing stack: an InferencePool selecting
// the workload pods, an endpoint picker deployment, and an HTTPRoute on an
// existing Gateway.
type InferenceEndpoint struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of InferenceEndpoint
	// +required
	Spec InferenceEndpointSpec `json:"spec"`

	// status defines the observed state of InferenceEndpoint
	// +optional
	Status InferenceEndpointStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// InferenceEndpointList contains a list of InferenceEndpoint
type InferenceEndpointList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []InferenceEndpoint `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &InferenceEndpoint{}, &InferenceEndpointList{})
		return nil
	})
}
