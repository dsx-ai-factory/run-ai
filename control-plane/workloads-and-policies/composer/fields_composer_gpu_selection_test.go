/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"net/http"
	"strings"

	clusterapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	api "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/component-helpers/scheduling/corev1/nodeaffinity"
)

var _ = Describe("GPU selection", func() {
	const customResource = "vendor.example/device"
	const customLabel = "hardware.example.com/model"

	accelerator := func(resourceName, labelKey string) *api.AcceleratorSelection {
		selection := &api.AcceleratorSelection{}
		selection.SetResourceName(resourceName)
		if labelKey != "" {
			selection.SetDeviceLabelKey(labelKey)
		}
		return selection
	}

	nodeMatches := func(pod *corev1.Pod, name string, labels map[string]string) bool {
		GinkgoHelper()
		node := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}}
		matches, err := nodeaffinity.GetRequiredNodeAffinity(pod).Match(&node)
		Expect(err).NotTo(HaveOccurred())
		return matches
	}

	DescribeTable("applies model affinity idempotently in a mixed pool",
		func(model *string, selection *api.AcceleratorSelection, expectedNodes []string) {
			fc := FieldsComposer{Options: FieldsComposerOptions{NodeAffinitySupported: model != nil}}
			var pod corev1.Pod
			target := PodPlacementTarget{Spec: &pod.Spec, Metadata: &pod.ObjectMeta}
			place := fc.ComposeGPUPlacement(model, selection, nil, target, GPUPlacementToK8s, nil)
			Expect(place()).To(BeNil())
			original := pod.DeepCopy()
			Expect(place()).To(BeNil())
			Expect(&pod).To(Equal(original))
			Expect(pod.Spec.NodeSelector).To(BeEmpty())

			nodes := map[string]map[string]string{
				"custom": {customLabel: "Model-X"},
				"h100":   {NvidiaProductLabel: "H100"},
				"a100":   {NvidiaProductLabel: "A100"},
			}
			var matchingNodes []string
			for name, labels := range nodes {
				if nodeMatches(&pod, name, labels) {
					matchingNodes = append(matchingNodes, name)
				}
			}
			Expect(matchingNodes).To(ConsistOf(expectedNodes))
		},
		Entry("NVIDIA model uses the product label", convutils.Ref("H100"), nil, []string{"h100"}),
		Entry("resource alone permits every model", nil, accelerator(customResource, ""), []string{"custom", "h100", "a100"}),
		Entry("custom model uses its configured key", convutils.Ref("Model-X"), accelerator(customResource, customLabel), []string{"custom"}),
		Entry("missing model matches no node", convutils.Ref("Model-Y"), accelerator(customResource, customLabel), []string{}),
	)

	DescribeTable("writes the whole-device quantity to requests and limits",
		func(selection *api.AcceleratorSelection, expectedResource corev1.ResourceName) {
			var fc FieldsComposer
			var compute api.WorkspaceSpecSpecAllOfCompute
			compute.SetGpuDevicesRequest(2)
			var sizing GpuSizingInfo
			var resources corev1.ResourceRequirements
			Expect(fc.ComposeContainerGPUSizing(&compute, selection, &resources, WholeGpusToK8sResources, nil, &sizing)()).To(BeNil())
			Expect(sizing.ResourceName).To(Equal(string(expectedResource)))
			Expect(resources.Requests).To(HaveLen(1))
			Expect(resources.Requests).To(HaveKey(expectedResource))
			quantity := resources.Requests[expectedResource]
			Expect(quantity.Value()).To(Equal(int64(2)))
			Expect(resources.Limits).To(Equal(resources.Requests))
		},
		Entry("default resource", nil, corev1.ResourceName(NvidiaResourceName)),
		Entry("custom resource", accelerator(customResource, ""), corev1.ResourceName(customResource)),
	)

	requirement := func(key, value string) corev1.NodeSelectorRequirement {
		return corev1.NodeSelectorRequirement{Key: key, Operator: corev1.NodeSelectorOpIn, Values: []string{value}}
	}

	DescribeTable("validates the model before passing placement to the setter",
		func(supported bool) {
			fc := FieldsComposer{Options: FieldsComposerOptions{NodeAffinitySupported: supported}}
			pools := []string{"research", "default"}
			var placement *GPUPlacementInfo
			setter := func(src *GPUPlacementInfo, _, _ any) *api.Error {
				placement = src
				return nil
			}
			err := fc.ComposeGPUPlacement(convutils.Ref("Model-X"), accelerator(customResource, customLabel), pools, nil, setter, nil)()
			if !supported {
				Expect(err).NotTo(BeNil())
				Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
				Expect(placement).To(BeNil())
				return
			}
			Expect(err).To(BeNil())
			Expect(placement).To(Equal(&GPUPlacementInfo{ModelRequirement: convutils.Ref(requirement(customLabel, "Model-X")), NodePools: pools}))
		},
		Entry("supported node affinity", true),
		Entry("unsupported node affinity", false),
	)

	DescribeTable("keeps unsatisfiable selectors unschedulable when intersecting node pools",
		func(terms []corev1.NodeSelectorTerm, poolModel string) {
			fc := FieldsComposer{Options: FieldsComposerOptions{NodeAffinitySupported: true}}
			affinity := &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: terms}}
			var pod corev1.Pod
			pod.Spec.Affinity = &corev1.Affinity{NodeAffinity: affinity}
			target := PodPlacementTarget{Spec: &pod.Spec, Metadata: &pod.ObjectMeta}
			Expect(fc.ComposeGPUPlacement(convutils.Ref("A100"), nil, []string{"gpu-pool"}, target, GPUPlacementToK8s, nil)()).To(BeNil())
			intersectNodePools(affinity, []corev1.NodeSelectorRequirement{requirement(NvidiaProductLabel, poolModel)})
			for _, model := range []string{"A100", "H100"} {
				for _, rack := range []string{"north", "south", "other"} {
					labels := map[string]string{"rack": rack, NvidiaProductLabel: model, corev1.LabelHostname: "gpu-node"}
					Expect(nodeMatches(&pod, "gpu-node", labels)).To(BeFalse(), "node labels: %v", labels)
				}
			}
		},
		Entry("empty required selector", []corev1.NodeSelectorTerm(nil), "A100"),
		Entry("empty alternative", []corev1.NodeSelectorTerm{{}}, "A100"),
		Entry("conflicting pool model in both rack alternatives", []corev1.NodeSelectorTerm{
			{MatchExpressions: []corev1.NodeSelectorRequirement{requirement("rack", "north")}},
			{MatchExpressions: []corev1.NodeSelectorRequirement{requirement("rack", "south")}},
		}, "H100"),
	)

	DescribeTable("rejects invalid resource or model selections",
		func(resourceName, labelKey string, model *string) {
			_, _, err := ResolveGPUSelection(model, accelerator(resourceName, labelKey))
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
		},
		Entry("built-in resource", "cpu", "", nil),
		Entry("reserved namespace", "kubernetes.io/fake", "", nil),
		Entry("resource with a requests prefix", "requests.vendor.example/device", "", nil),
		Entry("custom model without a label key", customResource, "", convutils.Ref("Model-X")),
		Entry("malformed custom key", customResource, "invalid key", convutils.Ref("Model-X")),
		Entry("malformed model value", NvidiaResourceName, "", convutils.Ref("bad.model/")),
		Entry("qualified key exceeding 63 characters", customResource, "a/"+strings.Repeat("x", 62), convutils.Ref("Model-X")),
	)

	It("rejects placement when every requested pool is being deleted", func() {
		pool := clusterapi.Nodepool{}
		pool.SetName("retiring")
		pool.SetPhase(clusterapi.NODEPOOLPHASE_DELETING)
		input := &NodePoolsInfo{
			RequestedNodePools:                []string{"retiring"},
			ActualNodePools:                   []clusterapi.Nodepool{pool},
			EnforcePoolAndAffinityConstraints: true,
		}
		var affinity *corev1.NodeAffinity
		err := NodePoolsToK8s(input, &affinity, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
	})
})
