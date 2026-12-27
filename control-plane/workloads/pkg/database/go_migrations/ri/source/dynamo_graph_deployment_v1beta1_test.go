/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package source

import (
	"context"
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	karta "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	"github.com/run-ai/karta/pkg/instructions"
	"github.com/run-ai/karta/pkg/resource"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var _ = Describe("Dynamo v1beta1 Karta", func() {
	It("reads the complete pod template, including sidecars and init containers", func() {
		component := dynamoV1beta1Component(`[
          {"name":"worker", "replicas":2, "multinode":{"nodeCount":3}, "podTemplate":{
            "metadata":{"labels":{"app":"chatbot"},"annotations":{"example.com/test":"value"}},
            "spec":{
              "schedulerName":"kai-scheduler", "priorityClassName":"inference",
              "nodeSelector":{"pool":"gpu"}, "serviceAccountName":"model-reader",
              "resourceClaims":[{"name":"gpu","resourceClaimTemplateName":"gpu-template"}],
              "containers":[
                {"name":"metrics","image":"metrics:test","resources":{"requests":{"cpu":"100m"}}},
                {"name":"main","image":"dynamo:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}
              ],
              "initContainers":[
                {"name":"download","image":"download:test","resources":{"requests":{"memory":"4Gi"}}},
                {"name":"runtime","image":"dynamo:test","restartPolicy":"Always",
                  "resources":{"requests":{"cpu":"250m"}}}
              ]
            }
          }}
        ]`)
		instances, err := component.GetExtractedInstances(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(instances).To(HaveKey("worker/leader"))
		template := instances["worker/leader"].PodTemplateSpec
		Expect(template).NotTo(BeNil())
		Expect(template.Labels).To(HaveKeyWithValue("app", "chatbot"))
		Expect(template.Annotations).To(HaveKeyWithValue("example.com/test", "value"))
		Expect(template.Spec.SchedulerName).To(Equal("kai-scheduler"))
		Expect(template.Spec.PriorityClassName).To(Equal("inference"))
		Expect(template.Spec.NodeSelector).To(HaveKeyWithValue("pool", "gpu"))
		Expect(template.Spec.ServiceAccountName).To(Equal("model-reader"))
		Expect(template.Spec.ResourceClaims).To(HaveLen(1))
		Expect(template.Spec.Containers).To(HaveLen(2))
		Expect(template.Spec.Containers[0].Resources.Requests.Cpu().String()).To(Equal("100m"))
		Expect(template.Spec.Containers[1].Name).To(Equal("main"))
		Expect(template.Spec.Containers[1].Image).To(Equal("dynamo:test"))
		gpu := template.Spec.Containers[1].Resources.Limits[corev1.ResourceName("nvidia.com/gpu")]
		Expect(gpu.String()).To(Equal("1"))
		Expect(template.Spec.InitContainers).To(HaveLen(2))
		Expect(template.Spec.InitContainers[0].Resources.Requests.Memory().String()).To(Equal("4Gi"))
		Expect(template.Spec.InitContainers[1].RestartPolicy).NotTo(BeNil())
		Expect(*template.Spec.InitContainers[1].RestartPolicy).To(Equal(corev1.ContainerRestartPolicyAlways))
		Expect(*instances["worker/leader"].Scale.Replicas).To(Equal(int32(2)))
		Expect(*instances["worker/worker"].Scale.Replicas).To(Equal(int32(4)))
	})

	It("keeps component identities aligned when a legacy template or main container is absent", func() {
		component := dynamoV1beta1Component(`[
          {"name":"legacy"},
          {"name":"null-template","podTemplate":null},
          {"name":"metadata-only","podTemplate":{"metadata":{"labels":{"app":"frontend"}}}},
          {"name":"sidecar-only","podTemplate":{"spec":{"containers":[{"name":"sidecar","image":"metrics:test"}]}}},
          {"name":"worker","podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test"}]}}}
        ]`)
		instances, err := component.GetExtractedInstances(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(instances).To(HaveLen(5))
		Expect(instances["legacy"].PodTemplateSpec).NotTo(BeNil())
		Expect(instances["legacy"].PodTemplateSpec.Spec.Containers).To(BeEmpty())
		Expect(instances["metadata-only"].PodTemplateSpec.Labels).To(HaveKeyWithValue("app", "frontend"))
		Expect(instances["sidecar-only"].PodTemplateSpec.Spec.Containers[0].Name).To(Equal("sidecar"))
		Expect(instances["worker"].PodTemplateSpec.Spec.Containers[0].Image).To(Equal("worker:test"))
	})

	It("writes pod changes back without dropping sidecars or init containers", func() {
		component := dynamoV1beta1Component(`[
          {"name":"worker","podTemplate":{"spec":{
            "containers":[{"name":"main","image":"worker:test"},{"name":"sidecar","image":"metrics:test"}],
            "initContainers":[{"name":"download","image":"download:test"}]
          }}}
        ]`)
		templates, err := component.GetPodTemplateSpec(context.Background())
		Expect(err).NotTo(HaveOccurred())
		template := templates["worker"]
		template.Spec.NodeSelector = map[string]string{"pool": "gpu"}
		templates["worker"] = template
		Expect(component.UpdatePodTemplateSpec(context.Background(), templates)).To(Succeed())
		updated, err := component.GetPodTemplateSpec(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(updated["worker"]).To(Equal(template))
	})

	It("extracts role templates without counting their component a second time", func() {
		factory := dynamoV1beta1Factory(`[
			{"name":"Frontend","podTemplate":{"spec":{"containers":[{"name":"main","image":"frontend:test"}]}}},
			{"name":"Worker","replicas":2,"multinode":{"nodeCount":4},"roles":[
				{"name":"leader","podTemplate":{"spec":{"containers":[{"name":"main","image":"leader:test"},{"name":"metrics","image":"metrics:test"}]}}},
				{"name":"worker","replicas":3,"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test"}],"initContainers":[{"name":"download","image":"download:test"}]}}}
			]},
			{"name":"Other","multinode":{},"roles":[
				{"name":"leader","podTemplate":{"spec":{"containers":[{"name":"main","image":"other:test"}]}}},
				{"name":"worker","podTemplate":{"spec":{"containers":[{"name":"main","image":"other:test"}]}}}
			]}
		]`)
		component, err := factory.GetComponent("component")
		Expect(err).NotTo(HaveOccurred())
		instances, err := component.GetExtractedInstances(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(instances).To(HaveLen(5))
		Expect(instances).To(HaveKey("Frontend"))
		Expect(instances).NotTo(HaveKey("Worker"))
		Expect(instances).NotTo(HaveKey("Other"))
		Expect(*instances["Worker/leader"].Scale.Replicas).To(Equal(int32(2)))
		Expect(*instances["Worker/worker"].Scale.Replicas).To(Equal(int32(6)))
		Expect(*instances["Other/leader"].Scale.Replicas).To(Equal(int32(1)))
		Expect(*instances["Other/worker"].Scale.Replicas).To(Equal(int32(1)))
		Expect(instances["Worker/leader"].PodTemplateSpec.Spec.Containers).To(HaveLen(2))
		Expect(instances["Worker/worker"].PodTemplateSpec.Spec.InitContainers).To(HaveLen(1))

		templates, err := component.GetPodTemplateSpec(context.Background())
		Expect(err).NotTo(HaveOccurred())
		for id, template := range templates {
			template.Labels = map[string]string{"test-role": id}
			templates[id] = template
		}
		Expect(component.UpdatePodTemplateSpec(context.Background(), templates)).To(Succeed())
		updated, err := component.GetPodTemplateSpec(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(updated).To(Equal(templates))
		object, err := factory.GetResource()
		Expect(err).NotTo(HaveOccurred())
		data, err := json.Marshal(object)
		Expect(err).NotTo(HaveOccurred())
		var result unstructured.Unstructured
		Expect(json.Unmarshal(data, &result.Object)).To(Succeed())
		components, _, err := unstructured.NestedSlice(result.Object, "spec", "components")
		Expect(err).NotTo(HaveOccurred())
		Expect(components[1].(map[string]any)).NotTo(HaveKey("podTemplate"))
		Expect(components[2].(map[string]any)).NotTo(HaveKey("podTemplate"))
	})

	DescribeTable("keeps role replicas aligned with their component",
		func(replicas, multinode, roleReplicas string, leader, worker int32) {
			factory := dynamoV1beta1Factory(`[{"name":"Worker",` + replicas + multinode + `"roles":[
				{"name":"leader","podTemplate":{}},
				{"name":"worker",` + roleReplicas + `"podTemplate":{}}
			]}]`)
			roles, err := factory.GetComponent("component")
			Expect(err).NotTo(HaveOccurred())
			scales, err := roles.GetScale(context.Background())
			Expect(err).NotTo(HaveOccurred())
			Expect(*scales["Worker/leader"].Replicas).To(Equal(leader))
			Expect(*scales["Worker/worker"].Replicas).To(Equal(worker))
		},
		Entry("defaults before admission", "", `"multinode":{},`, "", int32(1), int32(1)),
		Entry("node count before admission", `"replicas":2,`, `"multinode":{"nodeCount":4},`, "", int32(2), int32(6)),
		Entry("explicit role replicas", `"replicas":3,`, `"multinode":{"nodeCount":4},`, `"replicas":3,`, int32(3), int32(9)),
		Entry("zero component replicas", `"replicas":0,`, `"multinode":{"nodeCount":4},`, `"replicas":3,`, int32(0), int32(0)),
	)

	It("partitions the shared template cardinality when roles only configure provider overrides", func() {
		factory := dynamoV1beta1Factory(`[{"name":"Worker","replicas":2,"multinode":{"nodeCount":4},"podTemplate":{},"roles":[{"name":"leader"},{"name":"worker"}]}]`)
		component, err := factory.GetComponent("component")
		Expect(err).NotTo(HaveOccurred())
		instances, err := component.GetExtractedInstances(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(instances).To(HaveLen(2))
		Expect(*instances["Worker/leader"].Scale.Replicas).To(Equal(int32(2)))
		Expect(*instances["Worker/worker"].Scale.Replicas).To(Equal(int32(6)))
	})

	DescribeTable("matches provider pods to their component and role",
		func(labels map[string]string, want string) {
			factory := dynamoV1beta1Factory(`[{"name":"Worker","multinode":{},"roles":[{"name":"leader","podTemplate":{}},{"name":"worker","podTemplate":{}}]}]`)
			roles, err := factory.GetComponent("component")
			Expect(err).NotTo(HaveOccurred())
			ids, err := roles.GetInstanceIds(context.Background())
			Expect(err).NotTo(HaveOccurred())
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: labels}}
			definition := BuildDynamoGraphDeploymentV1beta1()
			summary, err := instructions.NewStructureSummary(&karta.Karta{Spec: definition.Spec})
			Expect(err).NotTo(HaveOccurred())
			componentName, err := instructions.InferPodComponent(context.Background(), resource.NewPodQuerier(pod), summary)
			Expect(err).NotTo(HaveOccurred())
			Expect(componentName).To(Equal("component"))
			id, err := resource.NewPodQuerier(pod).GetMatchingInstanceId(context.Background(), roles.GetPodSelector().ComponentInstanceSelector, ids)
			if want == "" {
				Expect(err).To(HaveOccurred())
			} else {
				Expect(err).NotTo(HaveOccurred())
				Expect(id).To(Equal(want))
			}
		},
		Entry("Grove leader", map[string]string{"nvidia.com/dynamo-component": "Worker", "grove.io/podcliquescalinggroup": "graph-0-worker", "grove.io/podclique": "graph-0-worker-0-worker-ldr"}, "Worker/leader"),
		Entry("Grove worker", map[string]string{"nvidia.com/dynamo-component": "Worker", "grove.io/podcliquescalinggroup": "graph-0-worker", "grove.io/podclique": "graph-0-worker-0-worker-wkr"}, "Worker/worker"),
		Entry("Grove ranked worker", map[string]string{"nvidia.com/dynamo-component": "Worker", "grove.io/podcliquescalinggroup": "graph-0-worker", "grove.io/podclique": "graph-0-worker-0-worker-wkr-2"}, "Worker/worker"),
		Entry("LWS leader", map[string]string{"nvidia.com/dynamo-component": "Worker", "leaderworkerset.sigs.k8s.io/worker-index": "0"}, "Worker/leader"),
		Entry("LWS worker", map[string]string{"nvidia.com/dynamo-component": "Worker", "leaderworkerset.sigs.k8s.io/worker-index": "2"}, "Worker/worker"),
		Entry("unrelated component", map[string]string{"nvidia.com/dynamo-component": "Other", "grove.io/podcliquescalinggroup": "graph-0-worker", "grove.io/podclique": "graph-0-other-0-other-ldr"}, ""),
		Entry("missing labels", nil, ""),
	)

	DescribeTable("keeps single-node component identities with provider names resembling roles",
		func(componentName, clique string, scalingGroup bool) {
			factory := dynamoV1beta1Factory(`[{"name":"` + componentName + `","podTemplate":{}}]`)
			labels := map[string]string{
				"nvidia.com/dynamo-component": componentName,
				"grove.io/podclique":          clique,
			}
			if scalingGroup {
				labels["grove.io/podcliquescalinggroup"] = "graph-0-worker"
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: labels}}
			instance, err := instructions.InferPodComponentInstance(context.Background(), resource.NewPodQuerier(pod), "component", factory)
			Expect(err).NotTo(HaveOccurred())
			Expect(instance).NotTo(BeNil())
			Expect(*instance).To(Equal(componentName))
		},
		Entry("single PodClique with a role suffix", "Worker-ldr", "graph-0-worker-ldr", false),
		Entry("forced scaling group", "Worker", "graph-0-worker-0-worker", true),
		Entry("forced scaling group with a role suffix", "Worker-ldr", "graph-0-worker-ldr-0-worker-ldr", true),
	)

	DescribeTable("reads replicas without inventing autoscaling bounds",
		func(componentJSON string, replicas int32) {
			component := dynamoV1beta1Component("[" + componentJSON + "]")
			scales, err := component.GetScale(context.Background())
			Expect(err).NotTo(HaveOccurred())
			var total int32
			for _, scale := range scales {
				Expect(scale.Replicas).NotTo(BeNil())
				total += *scale.Replicas
				Expect(scale.MinReplicas).To(BeNil())
				Expect(scale.MaxReplicas).To(BeNil())
			}
			Expect(total).To(Equal(replicas))
		},
		Entry("omitted replicas", `{"name":"worker"}`, int32(1)),
		Entry("zero replicas", `{"name":"worker","replicas":0}`, int32(0)),
		Entry("multiple replicas", `{"name":"worker","replicas":3}`, int32(3)),
		Entry("default node count when multinode is enabled", `{"name":"worker","replicas":2,"multinode":{}}`, int32(4)),
		Entry("multiple nodes", `{"name":"worker","replicas":2,"multinode":{"nodeCount":4}}`, int32(8)),
		Entry("zero replicas across multiple nodes", `{"name":"worker","replicas":0,"multinode":{"nodeCount":4}}`, int32(0)),
	)
})

func dynamoV1beta1Component(componentsJSON string) *resource.Component {
	component, err := dynamoV1beta1Factory(componentsJSON).GetComponent("component")
	Expect(err).NotTo(HaveOccurred())
	return component
}

func dynamoV1beta1Factory(componentsJSON string) *resource.ComponentFactory {
	var components []any
	Expect(json.Unmarshal([]byte(componentsJSON), &components)).To(Succeed())
	object := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "nvidia.com/v1beta1", "kind": "DynamoGraphDeployment",
		"metadata": map[string]any{"name": "chatbot"},
		"spec":     map[string]any{"components": components},
	}}
	definition := BuildDynamoGraphDeploymentV1beta1()
	k := &karta.Karta{Spec: definition.Spec}
	Expect(karta.NewKartaValidator(k).Validate()).To(Succeed())
	return resource.NewComponentFactoryFromObject(k, object)
}
