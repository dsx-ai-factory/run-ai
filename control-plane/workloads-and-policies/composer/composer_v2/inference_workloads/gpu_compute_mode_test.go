/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inference_workloads

import (
	"context"
	"encoding/json"

	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/component-helpers/scheduling/corev1/nodeaffinity"
	"knative.dev/pkg/apis"
	"knative.dev/serving/pkg/apis/config"
	"knative.dev/serving/pkg/apis/serving"
)

var _ = Describe("GPU mode annotation projection", func() {
	It("targets the GPU container and preserves the memory request", func() {
		const mode = "sm-sharing"
		options := composer.FieldsComposerOptions{GpuComputeModeSupported: true}
		var src workloadsApi.WorkspaceSpecSpecAllOfCompute
		Expect(json.Unmarshal([]byte(`{"gpuMemoryPortionRequest":0.25,"gpuComputeMode":"sm-sharing"}`), &src)).To(Succeed())
		c := NewInferenceToKnativeComposer("example", "p1", "runai-p1", "user", nil, options)
		target := NewMinimalKnativeServiceTarget()
		target.Service.Spec.Template.Spec.Containers = []corev1.Container{{Name: "inference-main"}, {Name: "auth-proxy"}}
		Expect(c.processComputeFields(context.Background(), &src, nil, target)()).To(BeNil())
		Expect(target.Service.Spec.Template.Annotations).To(HaveKeyWithValue("nvidia.com/container.inference-main.gpu-compute.mode", mode))
		Expect(target.Service.Spec.Template.Annotations).NotTo(HaveKey("nvidia.com/container.auth-proxy.gpu-compute.mode"))
		Expect(target.Service.Spec.Template.Annotations).To(HaveKeyWithValue(composer.GpuFractionAnnotation, "0.25"))
	})
})

var _ = Describe("GPU selection in Knative inference", func() {
	It("rejects a duplicate GPU count in extended resources for a model-only request", func() {
		var spec workloadsApi.InferenceSpecSpec
		Expect(json.Unmarshal([]byte(`{"gpuType":"H100","compute":{"gpuDevicesRequest":2,
			"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}}`), &spec)).To(Succeed())
		c := NewInferenceToKnativeComposer("infer", "p1", "runai-p1", "user", nil, composer.FieldsComposerOptions{})
		target := NewMinimalKnativeServiceTarget()
		err := c.processComputeFields(context.Background(), spec.Compute.Get(),
			composer.RequestedAccelerator(spec.GpuType.Get(), spec.Accelerator.Get()), target)()
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(400)))
		Expect(err.Message).To(ContainSubstring("duplicates"))
	})

	It("preserves the nodeType selector when requiring a GPU model", func() {
		cfg := config.FromContextOrDefaults(context.Background())
		cfg.Features.PodSpecNodeSelector = config.Enabled
		cfg.Features.PodSpecAffinity = config.Enabled
		ctx := config.ToContext(context.Background(), cfg)

		c := NewInferenceToKnativeComposer("infer", "p1", "runai-p1", "user", nil, composer.FieldsComposerOptions{NodeAffinitySupported: true})
		var spec workloadsApi.InferenceSpecSpec
		Expect(json.Unmarshal([]byte(`{"nodeType":"research","gpuType":"H100"}`), &spec)).To(Succeed())
		target := NewMinimalKnativeServiceTarget()
		podSpec := &target.Service.Spec.Template.Spec.PodSpec
		podSpec.Containers = []corev1.Container{{Name: "main", Image: "example.com/test:latest"}}
		Expect(c.processPlacementFields(ctx, &spec, target)()).To(BeNil())
		Expect(serving.ValidatePodSpec(ctx, *podSpec).Filter(apis.ErrorLevel)).To(BeNil())

		const nodeTypeLabel = "run.ai/node-type"
		Expect(podSpec.NodeSelector).To(Equal(map[string]string{nodeTypeLabel: "research"}))
		terms := podSpec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
		Expect(terms).To(HaveLen(1))
		Expect(terms[0].MatchExpressions).To(ConsistOf(corev1.NodeSelectorRequirement{
			Key: composer.NvidiaProductLabel, Operator: corev1.NodeSelectorOpIn, Values: []string{"H100"},
		}))

		placement := nodeaffinity.GetRequiredNodeAffinity(&corev1.Pod{Spec: *podSpec})
		for _, tc := range []struct {
			labels  map[string]string
			matches bool
		}{
			{map[string]string{nodeTypeLabel: "research", composer.NvidiaProductLabel: "H100"}, true},
			{map[string]string{nodeTypeLabel: "research"}, false},
			{map[string]string{composer.NvidiaProductLabel: "H100"}, false},
		} {
			node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Labels: tc.labels}}
			matches, err := placement.Match(node)
			Expect(err).NotTo(HaveOccurred())
			Expect(matches).To(Equal(tc.matches), "node labels: %v", tc.labels)
		}
	})

	It("admits the Pod with nodeSelector disabled and requires the selected pool and model", func() {
		options := composer.FieldsComposerOptions{NodeAffinitySupported: true}
		c := NewInferenceToKnativeComposer("infer", "p1", "runai-p1", "user", nil, options)
		var spec workloadsApi.InferenceSpecSpec
		Expect(json.Unmarshal([]byte(`{
			"gpuType":"Model-X","accelerator":{"resourceName":"vendor.example/device","deviceLabelKey":"hardware.example.com/model"},
			"nodePools":["default","research"]
		}`), &spec)).To(Succeed())
		c.ActualNodePools = []clusterapi.Nodepool{{Name: "research", LabelKey: composer.NodePoolNameLabel, LabelValue: "research"}}
		target := NewMinimalKnativeServiceTarget()
		template := &target.Service.Spec.Template
		template.Spec.Containers = []corev1.Container{{Name: "main", Image: "example.com/test:latest"}}
		Expect(c.processPlacementFields(context.Background(), &spec, target)()).To(BeNil())
		cfg := config.FromContextOrDefaults(context.Background())
		cfg.Features.PodSpecAffinity = config.Enabled
		Expect(cfg.Features.PodSpecNodeSelector).To(Equal(config.Disabled))
		ctx := config.ToContext(context.Background(), cfg)
		Expect(serving.ValidatePodSpec(ctx, template.Spec.PodSpec).Filter(apis.ErrorLevel)).To(BeNil())
		Expect(template.Spec.NodeSelector).To(BeEmpty())
		Expect(template.Annotations).To(HaveKeyWithValue("runai-nodepools", "default research"))
		pod := &corev1.Pod{Spec: template.Spec.PodSpec}
		terms := pod.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
		Expect(terms).To(HaveLen(2))
		for _, term := range terms {
			Expect(term.MatchFields).To(BeEmpty())
		}
		for _, tc := range []struct {
			labels  map[string]string
			matches bool
		}{
			{map[string]string{"hardware.example.com/model": "Model-X", composer.NodePoolNameLabel: "research"}, true},
			{map[string]string{"hardware.example.com/model": "Model-Y", composer.NodePoolNameLabel: "research"}, false},
			{map[string]string{composer.NodePoolNameLabel: "research"}, false},
			{map[string]string{"hardware.example.com/model": "Model-X"}, true},
			{map[string]string{}, false},
			{map[string]string{"hardware.example.com/model": "Model-Y"}, false},
			{map[string]string{"hardware.example.com/model": "Model-X", composer.NodePoolNameLabel: "other"}, false},
		} {
			node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "gpu-node", Labels: tc.labels}}
			matches, err := nodeaffinity.GetRequiredNodeAffinity(pod).Match(node)
			Expect(err).NotTo(HaveOccurred())
			Expect(matches).To(Equal(tc.matches))
		}
	})
})
