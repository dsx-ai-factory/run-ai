/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package source

import (
	"context"
	"encoding/json"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	karta "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	"github.com/run-ai/karta/pkg/instructions"
	"github.com/run-ai/karta/pkg/resource"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var _ = Describe("KServe LLMInferenceService status", func() {
	DescribeTable("maps the aggregated Ready condition and failure reasons",
		func(conditionsJSON string, expected karta.ResourceStatus) {
			var conditions []any
			Expect(json.Unmarshal([]byte(conditionsJSON), &conditions)).To(Succeed())
			Expect(llmisvcMatchedStatuses(map[string]any{"conditions": conditions})).To(ConsistOf(expected))
		},
		Entry("ready",
			`[{"type":"Ready","status":"True"},{"type":"PresetsCombined","status":"True"},{"type":"WorkloadsReady","status":"True"},{"type":"RouterReady","status":"True"}]`,
			karta.RunningStatus),
		Entry("ready while an independent condition is false",
			`[{"type":"Ready","status":"True"},{"type":"GroupReady","status":"False","reason":"ModelNameMismatch"}]`,
			karta.RunningStatus),
		Entry("new service with unknown readiness",
			`[{"type":"Ready","status":"Unknown"},{"type":"WorkloadsReady","status":"Unknown"},{"type":"RouterReady","status":"Unknown"}]`,
			karta.UndefinedStatus),
		Entry("deployment rolling out",
			`[{"type":"Ready","status":"False","reason":"MinimumReplicasUnavailable"},{"type":"MainWorkloadReady","status":"False","reason":"MinimumReplicasUnavailable"},{"type":"WorkloadsReady","status":"False","reason":"MinimumReplicasUnavailable"}]`,
			karta.InitializingStatus),
		Entry("leaderworkerset progressing",
			`[{"type":"Ready","status":"False","reason":"Progressing"},{"type":"WorkerWorkloadReady","status":"False","reason":"Progressing"}]`,
			karta.InitializingStatus),
		Entry("waiting for gateway",
			`[{"type":"Ready","status":"False","reason":"WaitingForGateway"},{"type":"RouterReady","status":"False","reason":"WaitingForGateway"}]`,
			karta.InitializingStatus),
		Entry("transient reconcile error",
			`[{"type":"Ready","status":"False","reason":"ReconcileSingleNodeWorkloadError"},{"type":"MainWorkloadReady","status":"False","reason":"ReconcileSingleNodeWorkloadError"}]`,
			karta.UndefinedStatus),
		Entry("stopped",
			`[{"type":"Ready","status":"False","reason":"Stopped"},{"type":"MainWorkloadReady","status":"False","reason":"Stopped"},{"type":"RouterReady","status":"False","reason":"Stopped"}]`,
			karta.UndefinedStatus),
		Entry("stopped with a config warning",
			`[{"type":"Ready","status":"False","reason":"Stopped"},{"type":"PresetsCombined","status":"False","reason":"Stopped"}]`,
			karta.UndefinedStatus),
		Entry("referenced config not found",
			`[{"type":"Ready","status":"False","reason":"ConfigNotFound"},{"type":"PresetsCombined","status":"False","reason":"ConfigNotFound"}]`,
			karta.FailedStatus),
		Entry("merged config rejected while Ready is stale",
			`[{"type":"Ready","status":"Unknown"},{"type":"PresetsCombined","status":"False","reason":"InvalidRenderedConfig"}]`,
			karta.FailedStatus),
		Entry("invalid gateway or route refs",
			`[{"type":"Ready","status":"False","reason":"RefsInvalid"},{"type":"GatewaysReady","status":"False","reason":"RefsInvalid"}]`,
			karta.FailedStatus),
		Entry("unsupported scheduler plugin",
			`[{"type":"Ready","status":"False","reason":"UnsupportedSchedulerPlugin"},{"type":"SchedulerWorkloadReady","status":"False","reason":"UnsupportedSchedulerPlugin"}]`,
			karta.FailedStatus),
		Entry("scaling CRD missing",
			`[{"type":"Ready","status":"False","reason":"ScalingCRDNotFound"},{"type":"MainWorkloadReady","status":"False","reason":"ScalingCRDNotFound"}]`,
			karta.FailedStatus),
		Entry("failure takes precedence over pods still rolling out",
			`[{"type":"Ready","status":"False","reason":"RefsInvalid"},{"type":"MainWorkloadReady","status":"False","reason":"MinimumReplicasUnavailable"},{"type":"GatewaysReady","status":"False","reason":"RefsInvalid"}]`,
			karta.FailedStatus),
		Entry("stopped while pods scale down",
			`[{"type":"Ready","status":"False","reason":"Stopped"},{"type":"RouterReady","status":"False","reason":"Stopped"},{"type":"MainWorkloadReady","status":"False","reason":"MinimumReplicasUnavailable"}]`,
			karta.UndefinedStatus),
		Entry("ready takes precedence over a stale failure reason",
			`[{"type":"Ready","status":"True"},{"type":"GatewaysReady","status":"False","reason":"RefsInvalid"}]`,
			karta.RunningStatus),
		Entry("ready takes precedence over a stale rollout reason",
			`[{"type":"Ready","status":"True"},{"type":"MainWorkloadReady","status":"False","reason":"MinimumReplicasUnavailable"}]`,
			karta.RunningStatus),
		Entry("missing conditions", `[]`, karta.UndefinedStatus),
		Entry("unknown readiness alone",
			`[{"type":"Ready","status":"Unknown"}]`,
			karta.UndefinedStatus),
		Entry("router waiting for gateways and routes",
			`[{"type":"Ready","status":"False","reason":"GatewaysNotReady"},{"type":"MainWorkloadReady","status":"True"},{"type":"RouterReady","status":"False","reason":"GatewaysNotReady"},{"type":"HTTPRoutesReady","status":"False","reason":"HTTPRoutesNotReady"},{"type":"GatewaysReady","status":"False","reason":"GatewaysNotReady"}]`,
			karta.InitializingStatus),
		Entry("scheduler deployment exceeded its progress deadline",
			`[{"type":"Ready","status":"False","reason":"ProgressDeadlineExceeded"},{"type":"RouterReady","status":"False","reason":"ProgressDeadlineExceeded"},{"type":"SchedulerWorkloadReady","status":"False","reason":"ProgressDeadlineExceeded"}]`,
			karta.FailedStatus),
		// KServe does not emit this for workloads: it copies the Deployment's Available reason last.
		Entry("workload progress deadline is not a failure",
			`[{"type":"Ready","status":"False","reason":"ProgressDeadlineExceeded"},{"type":"MainWorkloadReady","status":"False","reason":"ProgressDeadlineExceeded"}]`,
			karta.UndefinedStatus),
		Entry("leaderworkerset losing availability",
			`[{"type":"Ready","status":"False","reason":"AllGroupsReady"},{"type":"WorkerWorkloadReady","status":"False","reason":"AllGroupsReady"}]`,
			karta.InitializingStatus),
		Entry("preset merge failure without Ready",
			`[{"type":"PresetsCombined","status":"False","reason":"CombineBaseError"}]`,
			karta.FailedStatus),
		Entry("transient scaling reconcile error",
			`[{"type":"Ready","status":"False","reason":"ReconcileScalingError"},{"type":"MainWorkloadReady","status":"False","reason":"ReconcileScalingError"}]`,
			karta.UndefinedStatus),
	)

	DescribeTable("honors the stop annotation",
		func(stop, conditionsJSON string, expected karta.ResourceStatus) {
			var conditions []any
			Expect(json.Unmarshal([]byte(conditionsJSON), &conditions)).To(Succeed())
			object := llmisvcObject(nil, map[string]any{"conditions": conditions})
			object.SetAnnotations(map[string]string{"serving.kserve.io/stop": stop})
			Expect(llmisvcObjectStatuses(object)).To(ConsistOf(expected))
		},
		Entry("stopping while pods scale down", "true",
			`[{"type":"Ready","status":"False","reason":"MinimumReplicasUnavailable"},{"type":"MainWorkloadReady","status":"False","reason":"MinimumReplicasUnavailable"}]`,
			karta.UndefinedStatus),
		Entry("stopped with a capitalized value", "True",
			`[{"type":"Ready","status":"False","reason":"Stopped"}]`,
			karta.UndefinedStatus),
		Entry("not stopped", "false",
			`[{"type":"Ready","status":"False","reason":"Progressing"},{"type":"MainWorkloadReady","status":"False","reason":"Progressing"}]`,
			karta.InitializingStatus),
	)

	It("leaves a newly created service without status undefined", func() {
		Expect(llmisvcMatchedStatuses(nil)).To(ConsistOf(karta.UndefinedStatus))
	})
})

var _ = Describe("KServe LLMInferenceService scale", func() {
	DescribeTable("reports replicas only for the topology the spec selects",
		func(specJSON string, expected map[string]int32) {
			var spec map[string]any
			Expect(json.Unmarshal([]byte(specJSON), &spec)).To(Succeed())
			Expect(llmisvcReplicas(spec)).To(Equal(expected))
		},
		Entry("single-node defaults to one replica",
			`{"model":{"uri":"hf://m"}}`,
			map[string]int32{"workload": 1}),
		Entry("single-node replicas",
			`{"replicas":3,"template":{"containers":[{"name":"main"}]}}`,
			map[string]int32{"workload": 3}),
		Entry("multi-node pipeline parallel",
			`{"replicas":2,"parallelism":{"pipeline":4},"template":{},"worker":{}}`,
			map[string]int32{"workload-leader": 2, "workload-worker": 6}),
		Entry("multi-node data parallel",
			`{"parallelism":{"data":16,"dataLocal":8},"worker":{}}`,
			map[string]int32{"workload-leader": 1, "workload-worker": 1}),
		Entry("disaggregated single-node prefill and decode",
			`{"replicas":2,"prefill":{"replicas":3}}`,
			map[string]int32{"workload": 2, "prefill": 3}),
		Entry("disaggregated multi-node prefill",
			`{"prefill":{"replicas":2,"parallelism":{"pipeline":2},"worker":{}}}`,
			map[string]int32{"workload": 1, "prefill-leader": 2, "prefill-worker": 2}),
		Entry("managed scheduler",
			`{"router":{"scheduler":{"replicas":2}}}`,
			map[string]int32{"workload": 1, "scheduler": 2}),
		Entry("autoscaled workload starts at its minimum",
			`{"scaling":{"minReplicas":2,"maxReplicas":5}}`,
			map[string]int32{"workload": 2}),
		Entry("autoscaled workload without a minimum",
			`{"scaling":{"maxReplicas":5}}`,
			map[string]int32{"workload": 1}),
		Entry("scaled to zero",
			`{"replicas":0}`,
			map[string]int32{"workload": 0}),
		Entry("managed scheduler defaults to one replica",
			`{"router":{"scheduler":{}}}`,
			map[string]int32{"workload": 1, "scheduler": 1}),
		Entry("scheduler with a referenced pool has no deployment",
			`{"router":{"scheduler":{"replicas":2,"pool":{"ref":{"name":"pool"}}}}}`,
			map[string]int32{"workload": 1}),
		Entry("scheduler with an empty pool reference is managed",
			`{"router":{"scheduler":{"pool":{"ref":{}}}}}`,
			map[string]int32{"workload": 1, "scheduler": 1}),
		Entry("router without a scheduler",
			`{"router":{"route":{}}}`,
			map[string]int32{"workload": 1}),
		Entry("explicit null router and prefill",
			`{"router":null,"prefill":null}`,
			map[string]int32{"workload": 1}),
		Entry("autoscaled multi-node workload",
			`{"scaling":{"minReplicas":2},"parallelism":{"pipeline":3},"worker":{}}`,
			map[string]int32{"workload-leader": 2, "workload-worker": 4}),
	)

	It("reads single-node autoscaling bounds", func() {
		component := llmisvcTestComponent(map[string]any{"scaling": map[string]any{"minReplicas": int64(1), "maxReplicas": int64(4)}}, "workload")
		scale, err := component.GetScale(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(scale).To(HaveLen(1))
		for _, s := range scale {
			Expect(s.MinReplicas).To(HaveValue(BeEquivalentTo(1)))
			Expect(s.MaxReplicas).To(HaveValue(BeEquivalentTo(4)))
		}
	})
})

var _ = Describe("KServe LLMInferenceService definition", func() {
	It("passes Karta validation", func() {
		for _, build := range []func() models.Karta{BuildKServeLLMInferenceServiceV1alpha1, BuildKServeLLMInferenceServiceV1alpha2} {
			definition := karta.Karta(build())
			Expect(karta.NewKartaValidator(&definition).Validate()).To(Succeed())
		}
	})

	It("defines v1alpha1 identically to v1alpha2 apart from the version", func() {
		v1alpha1, v1alpha2 := BuildKServeLLMInferenceServiceV1alpha1(), BuildKServeLLMInferenceServiceV1alpha2()
		Expect(v1alpha1.Spec.StructureDefinition.RootComponent.Kind.Version).To(Equal("v1alpha1"))
		Expect(v1alpha2.Spec.StructureDefinition.RootComponent.Kind.Version).To(Equal("v1alpha2"))
		v1alpha1.Spec.StructureDefinition.RootComponent.Kind.Version = "v1alpha2"
		Expect(v1alpha1).To(Equal(v1alpha2))
	})

	DescribeTable("resolves the pod spec of each active component",
		func(specJSON, componentName, image string, labels map[string]string) {
			var spec map[string]any
			Expect(json.Unmarshal([]byte(specJSON), &spec)).To(Succeed())
			pods, err := llmisvcTestComponent(spec, componentName).GetFragmentedPodSpec(context.Background())
			Expect(err).NotTo(HaveOccurred())
			Expect(pods).To(HaveLen(1))
			for _, pod := range pods {
				Expect(pod.Containers).To(HaveLen(1))
				Expect(pod.Containers[0].Image).To(Equal(image))
				Expect(pod.Labels).To(Equal(labels))
			}
		},
		Entry("single-node main workload",
			`{"labels":{"team":"a"},"template":{"containers":[{"name":"main","image":"vllm:main"}]}}`,
			"workload", "vllm:main", map[string]string{"team": "a"}),
		Entry("multi-node leader",
			`{"labels":{"team":"a"},"template":{"containers":[{"name":"main","image":"vllm:leader"}]},"worker":{"containers":[{"name":"main","image":"vllm:worker"}]}}`,
			"workload-leader", "vllm:leader", map[string]string{"team": "a"}),
		Entry("multi-node worker",
			`{"labels":{"team":"a"},"template":{"containers":[{"name":"main","image":"vllm:leader"}]},"worker":{"containers":[{"name":"main","image":"vllm:worker"}]}}`,
			"workload-worker", "vllm:worker", map[string]string{"team": "a"}),
		Entry("prefill workload",
			`{"prefill":{"labels":{"role":"prefill"},"template":{"containers":[{"name":"main","image":"vllm:prefill"}]}}}`,
			"prefill", "vllm:prefill", map[string]string{"role": "prefill"}),
		Entry("managed scheduler",
			`{"router":{"scheduler":{"labels":{"role":"epp"},"template":{"containers":[{"name":"epp","image":"epp:1"}]}}}}`,
			"scheduler", "epp:1", map[string]string{"role": "epp"}),
	)

	It("reads scheduler name, annotations and GPU limits of the main workload", func() {
		var spec map[string]any
		Expect(json.Unmarshal([]byte(`{"labels":{"team":"a"},"annotations":{"note":"b"},"template":{"schedulerName":"kai-scheduler","containers":[{"name":"main","image":"vllm:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}`), &spec)).To(Succeed())
		pods, err := llmisvcTestComponent(spec, "workload").GetFragmentedPodSpec(context.Background())
		Expect(err).NotTo(HaveOccurred())
		Expect(pods).To(HaveLen(1))
		Expect(pods).To(HaveKey("workload"))
		pod := pods["workload"]
		Expect(pod.SchedulerName).To(Equal("kai-scheduler"))
		Expect(pod.Annotations).To(Equal(map[string]string{"note": "b"}))
		Expect(pod.Containers).To(HaveLen(1))
		gpu := pod.Containers[0].Resources.Limits[corev1.ResourceName("nvidia.com/gpu")]
		Expect(gpu.String()).To(Equal("1"))
	})

	// Run:ai writes every extracted pod instance back (dromos sets schedulerName on each).
	// KServe picks the topology from field presence, so write-back must only touch active
	// components and never create worker, prefill or router.scheduler.
	DescribeTable("writes pod changes back only to active components",
		func(specJSON string, written, absent [][]string) {
			var spec map[string]any
			Expect(json.Unmarshal([]byte(specJSON), &spec)).To(Succeed())
			result := llmisvcWriteBackSchedulerName(spec, "runai-scheduler")
			for _, path := range written {
				name, _, _ := unstructured.NestedString(result, append(path, "schedulerName")...)
				Expect(name).To(Equal("runai-scheduler"), "path %v", path)
			}
			for _, path := range absent {
				_, found, _ := unstructured.NestedFieldNoCopy(result, path...)
				Expect(found).To(BeFalse(), "invented %v", path)
			}
		},
		Entry("preset-only single-node",
			`{"model":{"uri":"hf://m"},"baseRefs":[{"name":"preset"}]}`,
			[][]string{{"spec", "template"}},
			[][]string{{"spec", "worker"}, {"spec", "prefill"}, {"spec", "router"}}),
		Entry("multi-node",
			`{"parallelism":{"pipeline":2},"template":{},"worker":{}}`,
			[][]string{{"spec", "template"}, {"spec", "worker"}},
			[][]string{{"spec", "prefill"}, {"spec", "router"}}),
		Entry("single-node prefill and scheduler from presets",
			`{"prefill":{},"router":{"scheduler":{}}}`,
			[][]string{{"spec", "template"}, {"spec", "prefill", "template"}, {"spec", "router", "scheduler", "template"}},
			[][]string{{"spec", "worker"}, {"spec", "prefill", "worker"}}),
		Entry("scheduler with a referenced pool",
			`{"router":{"scheduler":{"pool":{"ref":{"name":"pool"}}}}}`,
			[][]string{{"spec", "template"}},
			[][]string{{"spec", "router", "scheduler", "template"}, {"spec", "worker"}, {"spec", "prefill"}}),
		Entry("multi-node prefill",
			`{"prefill":{"worker":{}}}`,
			[][]string{{"spec", "template"}, {"spec", "prefill", "template"}, {"spec", "prefill", "worker"}},
			[][]string{{"spec", "worker"}, {"spec", "router"}}),
	)
})

// These specs replay the pod grouper of the KAI scheduler (Karta plugin): every pod must
// resolve to one component and one pod group, and all pods of a group yield one minimum size.
var _ = Describe("KServe LLMInferenceService pod groups", func() {
	const (
		template = `{"containers":[{"name":"main","image":"vllm:test"}]}`
		// Disaggregated single-node decode and prefill with a managed scheduler.
		singleNode = `{"replicas":3,"template":` + template + `,"prefill":{"replicas":2,"template":` + template + `},"router":{"scheduler":{}}}`
		// Multi-node decode and multi-node prefill.
		multiNode = `{"replicas":2,"parallelism":{"pipeline":4},"template":` + template + `,"worker":` + template +
			`,"prefill":{"replicas":2,"parallelism":{"pipeline":3},"template":` + template + `,"worker":` + template + `}}`
	)

	DescribeTable("groups each pod role with the size of its own component",
		func(specJSON, componentLabel, componentName string, minimumSize int32) {
			ctx := context.Background()
			var spec map[string]any
			Expect(json.Unmarshal([]byte(specJSON), &spec)).To(Succeed())
			definition := karta.Karta(BuildKServeLLMInferenceServiceV1alpha2())
			summary, err := instructions.NewStructureSummary(&definition)
			Expect(err).NotTo(HaveOccurred())
			factory := resource.NewComponentFactoryFromObject(&definition, llmisvcObject(spec, nil))
			podQuerier := resource.NewPodQuerier(llmisvcPod(componentLabel))

			podComponent, err := instructions.InferPodComponent(ctx, podQuerier, summary)
			Expect(err).NotTo(HaveOccurred())
			Expect(podComponent).To(Equal(componentName))

			effective, err := instructions.GetPodGroupingEffectiveComponent(ctx, podQuerier, podComponent, summary)
			Expect(err).NotTo(HaveOccurred())
			Expect(effective).NotTo(BeNil())
			Expect(effective.EffectiveComponent).To(Equal(componentName))

			instance, err := instructions.InferPodComponentInstance(ctx, podQuerier, podComponent, factory)
			Expect(err).NotTo(HaveOccurred())
			Expect(instance).To(HaveValue(Equal(componentName)))

			keys, err := podQuerier.ExtractGroupKeys(ctx, effective.MemberDefinition.GroupByKeyPaths)
			Expect(err).NotTo(HaveOccurred())
			Expect(keys).To(Equal([]string{"model", componentLabel}))

			size, err := instructions.CalculateSubtreeScale(ctx, effective.EffectiveComponent, instance, factory, summary)
			Expect(err).NotTo(HaveOccurred())
			Expect(size).To(Equal(minimumSize))
		},
		Entry("single-node decode", singleNode, "llminferenceservice-workload", "workload", int32(3)),
		Entry("single-node prefill", singleNode, "llminferenceservice-workload-prefill", "prefill", int32(2)),
		Entry("managed scheduler", singleNode, "llminferenceservice-router-scheduler", "scheduler", int32(1)),
		Entry("multi-node decode leader", multiNode, "llminferenceservice-workload-leader", "workload-leader", int32(2)),
		Entry("multi-node decode worker", multiNode, "llminferenceservice-workload-worker", "workload-worker", int32(6)),
		Entry("multi-node prefill leader", multiNode, "llminferenceservice-workload-leader-prefill", "prefill-leader", int32(2)),
		Entry("multi-node prefill worker", multiNode, "llminferenceservice-workload-worker-prefill", "prefill-worker", int32(4)),
	)

	DescribeTable("does not claim pods it does not model",
		func(componentLabel string) {
			definition := karta.Karta(BuildKServeLLMInferenceServiceV1alpha2())
			summary, err := instructions.NewStructureSummary(&definition)
			Expect(err).NotTo(HaveOccurred())
			_, err = instructions.InferPodComponent(context.Background(), resource.NewPodQuerier(llmisvcPod(componentLabel)), summary)
			Expect(err).To(HaveOccurred())
		},
		Entry("router", "llminferenceservice-router"),
		Entry("tokenizer", "tokenizer"),
	)
})

// llmisvcWriteBackSchedulerName mirrors dromos MutatePodInstances: extract every instance
// of every component, mutate it, and write it back.
func llmisvcWriteBackSchedulerName(spec map[string]any, schedulerName string) map[string]any {
	GinkgoHelper()
	ctx := context.Background()
	factory := llmisvcFactory(spec, nil)
	children, err := factory.GetChildComponents()
	Expect(err).NotTo(HaveOccurred())
	for _, child := range children {
		instances, err := child.GetExtractedInstances(ctx)
		Expect(err).NotTo(HaveOccurred(), "component %s", child.Name())
		pods := map[string]resource.FragmentedPodSpec{}
		for id, instance := range instances {
			Expect(instance.FragmentedPodSpec).NotTo(BeNil(), "component %s", child.Name())
			instance.FragmentedPodSpec.SchedulerName = schedulerName
			pods[id] = *instance.FragmentedPodSpec
		}
		if len(pods) > 0 {
			Expect(child.UpdateFragmentedPodSpec(ctx, pods)).To(Succeed())
		}
	}
	updated, err := factory.GetResource()
	Expect(err).NotTo(HaveOccurred())
	return updated.(*unstructured.Unstructured).Object
}

func llmisvcObject(spec, status map[string]any) *unstructured.Unstructured {
	gvk := BuildKServeLLMInferenceServiceV1alpha2().Spec.StructureDefinition.RootComponent.Kind
	object := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": gvk.Group + "/" + gvk.Version,
		"kind":       gvk.Kind,
		"metadata":   map[string]any{"name": "model", "namespace": "test"},
	}}
	if spec != nil {
		object.Object["spec"] = spec
	}
	if status != nil {
		object.Object["status"] = status
	}
	return object
}

// llmisvcPod returns a pod with the labels KServe sets on the pods of an LLMInferenceService named model.
func llmisvcPod(componentLabel string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "pod", Namespace: "test", Labels: map[string]string{
		"app.kubernetes.io/name":      "model",
		"app.kubernetes.io/component": componentLabel,
		"app.kubernetes.io/part-of":   "llminferenceservice",
	}}}
}

func llmisvcFactory(spec, status map[string]any) *resource.ComponentFactory {
	definition := karta.Karta(BuildKServeLLMInferenceServiceV1alpha2())
	return resource.NewComponentFactoryFromObject(&definition, llmisvcObject(spec, status))
}

func llmisvcTestComponent(spec map[string]any, name string) *resource.Component {
	GinkgoHelper()
	component, err := llmisvcFactory(spec, nil).GetComponent(name)
	Expect(err).NotTo(HaveOccurred())
	return component
}

// llmisvcReplicas returns the replica count of every child component that reports one.
func llmisvcReplicas(spec map[string]any) map[string]int32 {
	GinkgoHelper()
	children, err := llmisvcFactory(spec, nil).GetChildComponents()
	Expect(err).NotTo(HaveOccurred())
	replicas := map[string]int32{}
	for _, child := range children {
		scale, err := child.GetScale(context.Background())
		Expect(err).NotTo(HaveOccurred(), "component %s", child.Name())
		for _, s := range scale {
			if s.Replicas != nil {
				replicas[child.Name()] = *s.Replicas
			}
		}
	}
	return replicas
}

func llmisvcMatchedStatuses(status map[string]any) []karta.ResourceStatus {
	GinkgoHelper()
	return llmisvcObjectStatuses(llmisvcObject(nil, status))
}

func llmisvcObjectStatuses(object *unstructured.Unstructured) []karta.ResourceStatus {
	GinkgoHelper()
	definition := karta.Karta(BuildKServeLLMInferenceServiceV1alpha2())
	root, err := resource.NewComponentFactoryFromObject(&definition, object).GetRootComponent()
	Expect(err).NotTo(HaveOccurred())
	result, err := root.GetStatus(context.Background())
	Expect(err).NotTo(HaveOccurred())
	Expect(result).NotTo(BeNil())
	return result.MatchedStatuses
}
