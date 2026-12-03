/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package networking

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	endpoints "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/endpoints"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/testutil"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const (
	testLeaderWorkerSetName = "llama-chat"
	testLeaderServiceName   = "llama-chat-leader"
	testAuthProxyName       = testLeaderServiceName + AuthProxySuffix
	testQueue               = "team-a"
	testNodePoolQueue       = testQueue + "-gpu-pool-a"
)

var leaderWorkerSetGVK = schema.GroupVersionKind{
	Group: constants.LwsGroup, Version: constants.LwsVersion, Kind: constants.LwsKind,
}

func podGroupTestScheme() *runtime.Scheme {
	s := newTestScheme()
	for _, gvk := range []schema.GroupVersionKind{podGroupGVK, leaderWorkerSetGVK} {
		s.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		s.AddKnownTypeWithName(gvk.GroupVersion().WithKind(gvk.Kind+"List"), &unstructured.UnstructuredList{})
	}
	return s
}

// primaryResource is the runner's primary resource as it exists in the cluster:
// controlled by the runner, with the scheduling labels of the workload.
func primaryResource(
	runner *dromosv1alpha1.WorkloadRunner,
	gvk schema.GroupVersionKind,
	labels map[string]string,
) *unstructured.Unstructured {
	resource := &unstructured.Unstructured{}
	resource.SetGroupVersionKind(gvk)
	resource.SetNamespace(runner.Namespace)
	resource.SetName(testLeaderWorkerSetName)
	resource.SetUID(types.UID(gvk.Kind + "-uid"))
	resource.SetLabels(labels)
	ownerRef := newOwnershipRunnerRef(runner)
	ownerRef.Controller = ptr.To(true)
	resource.SetOwnerReferences([]metav1.OwnerReference{ownerRef})
	return resource
}

// podTemplateWithPriority is a LeaderWorkerSet Pod template with the given
// priority label and priority class; an empty value leaves the field unset.
func podTemplateWithPriority(priorityLabel, priorityClassName string) map[string]any {
	template := map[string]any{}
	if priorityLabel != "" {
		template["metadata"] = map[string]any{
			"labels": map[string]any{constants.LabelPriorityClassName: priorityLabel},
		}
	}
	if priorityClassName != "" {
		template["spec"] = map[string]any{"priorityClassName": priorityClassName}
	}
	return template
}

// nodePoolRequirement is the node affinity expression of one node pool: the
// pool's own node label, as the control plane writes it.
func nodePoolRequirement(nodePool string) map[string]any {
	return map[string]any{"key": "run.ai/node-pool", "operator": "In", "values": []any{nodePool}}
}

// podTemplateWithNodePools is a LeaderWorkerSet Pod template that requests
// node pools in each way a Pod can: the node pools annotation, the node pool
// label and required node affinity. It tolerates the taint of its nodes.
func podTemplateWithNodePools() map[string]any {
	return map[string]any{
		"metadata": map[string]any{
			"annotations": map[string]any{commonconstants.AnnotationNodepools: "gpu-pool-a gpu-pool-b"},
			"labels":      map[string]any{constants.NodePoolNameLabel: "gpu-pool-a"},
		},
		"spec": map[string]any{
			"affinity": map[string]any{"nodeAffinity": map[string]any{
				"requiredDuringSchedulingIgnoredDuringExecution": map[string]any{"nodeSelectorTerms": []any{
					map[string]any{"matchExpressions": []any{nodePoolRequirement("gpu-pool-a")}},
					map[string]any{"matchExpressions": []any{nodePoolRequirement("gpu-pool-b")}},
				}},
			}},
			"tolerations": []any{
				map[string]any{"key": "nvidia.com/gpu", "operator": "Exists", "effect": "NoSchedule"},
			},
		},
	}
}

func projectNamespace(queue string) *corev1.Namespace {
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}}
	if queue != "" {
		namespace.Labels = map[string]string{constants.RunaiQueueLabel: queue}
	}
	return namespace
}

func protectedLeaderEndpoint() *endpoints.Config {
	return &endpoints.Config{Endpoints: []endpoints.Endpoint{{
		Services: []endpoints.Service{{
			Create: newTestService(testLeaderServiceName, 8000),
			Auth:   &endpoints.AuthConfig{AuthorizationType: endpoints.AuthorizationTypeAuthenticatedUsers},
		}},
		ExternalAccess: &endpoints.ExternalAccess{
			Ingress: newTestIngress(testLeaderWorkerSetName, "llama-chat.example.com", "/"),
		},
	}}}
}

// podGroupConflictClient fails every PodGroup apply the way the API server does
// when the PodGroup changed after it was read.
type podGroupConflictClient struct {
	client.Client
}

func (c podGroupConflictClient) Patch(
	ctx context.Context,
	obj client.Object,
	patch client.Patch,
	opts ...client.PatchOption,
) error {
	if obj.GetObjectKind().GroupVersionKind() == podGroupGVK {
		return apierrors.NewConflict(
			schema.GroupResource{Group: podGroupGVK.Group, Resource: "podgroups"}, obj.GetName(), nil,
		)
	}
	return c.Client.Patch(ctx, obj, patch, opts...)
}

// noPodGroupAPIReader reads like a cluster where the PodGroup API is not installed.
type noPodGroupAPIReader struct {
	client.Reader
}

func (r noPodGroupAPIReader) Get(
	ctx context.Context,
	key client.ObjectKey,
	object client.Object,
	options ...client.GetOption,
) error {
	if object.GetObjectKind().GroupVersionKind() == podGroupGVK {
		return &meta.NoKindMatchError{
			GroupKind: podGroupGVK.GroupKind(), SearchedVersions: []string{podGroupGVK.Version},
		}
	}
	return r.Reader.Get(ctx, key, object, options...)
}

var _ = Describe("Auth proxy PodGroup (endpoints path)", func() {
	var (
		ctx       context.Context
		k8sClient client.Client
		plugin    *Plugin
		state     *reconcile.State
		runner    *dromosv1alpha1.WorkloadRunner
		workload  *unstructured.Unstructured
	)

	BeforeEach(func() {
		ctx = context.Background()
		k8sClient = testutil.WithSSASupport(fake.NewClientBuilder().WithScheme(podGroupTestScheme()).Build())
		plugin = newOwnershipTestPlugin(k8sClient)
		state = reconcile.New()
		runner = runnerFromEndpoints(protectedLeaderEndpoint())
		workload = primaryResource(runner, leaderWorkerSetGVK, map[string]string{
			constants.LabelPriorityClassName:  "very-high",
			constants.LabelPreemptibilityName: "non-preemptible",
		})
	})

	reconcileRunner := func() error {
		return plugin.HandleAdditionalResources(ctx, runner, workload, nil, k8sClient, state)
	}
	getPodGroup := func() (*unstructured.Unstructured, error) {
		podGroup := &unstructured.Unstructured{}
		podGroup.SetGroupVersionKind(podGroupGVK)
		err := k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: testAuthProxyName}, podGroup)
		return podGroup, err
	}
	getAuthProxy := func() (*appsv1.Deployment, error) {
		deployment := &appsv1.Deployment{}
		err := k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: testAuthProxyName}, deployment)
		return deployment, err
	}
	expectJoinsPodGroup := func(deployment *appsv1.Deployment) {
		ExpectWithOffset(1, deployment.Spec.Template.Annotations).To(And(
			HaveKeyWithValue(skipPodGrouperAnnotation, "true"),
			HaveKeyWithValue(commonconstants.PodGroupAnnotationForPod, testAuthProxyName),
		))
	}

	Context("when the primary resource is a LeaderWorkerSet", func() {
		BeforeEach(func() {
			Expect(k8sClient.Create(ctx, projectNamespace(testQueue))).To(Succeed())
			Expect(k8sClient.Create(ctx, workload.DeepCopy())).To(Succeed())
		})

		It("creates a PodGroup for the auth proxy and makes the proxy Pods join it", func() {
			Expect(reconcileRunner()).To(Succeed())
			Expect(state.PluginIssues(plugin)).To(BeEmpty())

			podGroup, err := getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			Expect(isOwnedBy(podGroup, workload)).To(BeTrue(), "the LeaderWorkerSet owns the PodGroup")
			Expect(podGroup.Object["spec"]).To(Equal(map[string]any{
				"minMember":         int64(1),
				"queue":             testQueue,
				"priorityClassName": "very-high",
				"preemptibility":    "non-preemptible",
			}))

			deployment, err := getAuthProxy()
			Expect(err).NotTo(HaveOccurred())
			expectJoinsPodGroup(deployment)
			Expect(deployment.OwnerReferences).To(HaveLen(1))
			Expect(isOwnedBy(deployment, workload)).To(BeTrue(), "the LeaderWorkerSet still owns the auth proxy")
		})

		It("leaves priority and preemptibility to the scheduler when the LeaderWorkerSet has no labels for them", func() {
			live := workload.DeepCopy()
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(workload), live)).To(Succeed())
			live.SetLabels(nil)
			Expect(k8sClient.Update(ctx, live)).To(Succeed())

			Expect(reconcileRunner()).To(Succeed())

			podGroup, err := getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			Expect(podGroup.Object["spec"]).To(Equal(map[string]any{"minMember": int64(1), "queue": testQueue}))
		})

		DescribeTable("resolves the priority class in the pod-grouper's order",
			func(labels map[string]string, leaderWorkerTemplate map[string]any, expected string) {
				live := workload.DeepCopy()
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(workload), live)).To(Succeed())
				live.SetLabels(labels)
				Expect(unstructured.SetNestedMap(live.Object, leaderWorkerTemplate, "spec", "leaderWorkerTemplate")).To(Succeed())
				Expect(k8sClient.Update(ctx, live)).To(Succeed())

				Expect(reconcileRunner()).To(Succeed())

				podGroup, err := getPodGroup()
				Expect(err).NotTo(HaveOccurred())
				Expect(podGroup.Object["spec"]).To(Equal(map[string]any{
					"minMember":         int64(1),
					"queue":             testQueue,
					"priorityClassName": expected,
				}))
			},
			Entry("the LeaderWorkerSet label wins over the leader Pod template",
				map[string]string{constants.LabelPriorityClassName: "very-high"},
				map[string]any{"leaderTemplate": podTemplateWithPriority("low", "medium")},
				"very-high"),
			Entry("the leader Pod template label when the LeaderWorkerSet has no label",
				nil,
				map[string]any{"leaderTemplate": podTemplateWithPriority("high", "medium")},
				"high"),
			Entry("the leader Pod template priority class when no label is set",
				nil,
				map[string]any{
					"leaderTemplate": podTemplateWithPriority("", "medium"),
					"workerTemplate": podTemplateWithPriority("", "low"),
				},
				"medium"),
			Entry("the worker Pod template when the LeaderWorkerSet has no leader template",
				nil,
				map[string]any{"workerTemplate": podTemplateWithPriority("", "low")},
				"low"),
		)

		It("keeps the queue the scheduler assigned to the PodGroup", func() {
			Expect(reconcileRunner()).To(Succeed())
			// What the scheduler's pod-group-assigner does when it assigns the
			// PodGroup to a node pool other than the default one.
			podGroup, err := getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			assigned := podGroup.DeepCopy()
			Expect(unstructured.SetNestedField(assigned.Object, testNodePoolQueue, "spec", "queue")).To(Succeed())
			Expect(k8sClient.Patch(ctx, assigned, client.MergeFrom(podGroup))).To(Succeed())

			Expect(reconcileRunner()).To(Succeed())
			Expect(state.PluginIssues(plugin)).To(BeEmpty())

			podGroup, err = getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			Expect(podGroup.Object["spec"]).To(Equal(map[string]any{
				"minMember":         int64(1),
				"queue":             testNodePoolQueue,
				"priorityClassName": "very-high",
				"preemptibility":    "non-preemptible",
			}))
		})

		DescribeTable("makes the proxy Pods request the node pools of the leader Pods",
			func(leaderWorkerTemplate map[string]any) {
				live := workload.DeepCopy()
				Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(workload), live)).To(Succeed())
				Expect(unstructured.SetNestedMap(live.Object, leaderWorkerTemplate, "spec", "leaderWorkerTemplate")).To(Succeed())
				Expect(k8sClient.Update(ctx, live)).To(Succeed())

				Expect(reconcileRunner()).To(Succeed())
				Expect(state.PluginIssues(plugin)).To(BeEmpty())

				deployment, err := getAuthProxy()
				Expect(err).NotTo(HaveOccurred())
				template := deployment.Spec.Template
				expectJoinsPodGroup(deployment)
				Expect(template.Annotations).To(HaveKeyWithValue(commonconstants.AnnotationNodepools, "gpu-pool-a gpu-pool-b"))
				Expect(template.Labels).To(HaveKeyWithValue(constants.NodePoolNameLabel, "gpu-pool-a"))
				nodePoolTerm := func(nodePool string) corev1.NodeSelectorTerm {
					return corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{{
						Key: "run.ai/node-pool", Operator: corev1.NodeSelectorOpIn, Values: []string{nodePool},
					}}}
				}
				Expect(template.Spec.Affinity).To(Equal(&corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
					RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
						NodeSelectorTerms: []corev1.NodeSelectorTerm{nodePoolTerm("gpu-pool-a"), nodePoolTerm("gpu-pool-b")},
					},
				}}))
				Expect(template.Spec.Tolerations).To(Equal([]corev1.Toleration{{
					Key: "nvidia.com/gpu", Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoSchedule,
				}}))
			},
			Entry("from the leader Pod template",
				map[string]any{
					"leaderTemplate": podTemplateWithNodePools(),
					"workerTemplate": map[string]any{},
				}),
			Entry("from the worker Pod template when the LeaderWorkerSet has no leader template",
				map[string]any{"workerTemplate": podTemplateWithNodePools()}),
		)

		It("leaves the node pool of the proxy Pods to the project when the leader Pods request none", func() {
			Expect(reconcileRunner()).To(Succeed())

			deployment, err := getAuthProxy()
			Expect(err).NotTo(HaveOccurred())
			template := deployment.Spec.Template
			Expect(template.Annotations).NotTo(HaveKey(commonconstants.AnnotationNodepools))
			Expect(template.Labels).NotTo(HaveKey(constants.NodePoolNameLabel))
			Expect(template.Spec.Affinity).To(BeNil())
			Expect(template.Spec.Tolerations).To(BeEmpty())
		})

		It("moves an existing auth proxy without a PodGroup into its PodGroup", func() {
			Expect(reconcileRunner()).To(Succeed())
			// The state an earlier controller version left behind: the Deployment is
			// owned by the LeaderWorkerSet, has no PodGroup, and its Pod stays Pending.
			podGroup, err := getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Delete(ctx, podGroup)).To(Succeed())
			deployment, err := getAuthProxy()
			Expect(err).NotTo(HaveOccurred())
			deployment.Spec.Template.Annotations = nil
			Expect(k8sClient.Update(ctx, deployment)).To(Succeed())

			Expect(reconcileRunner()).To(Succeed())

			_, err = getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			deployment, err = getAuthProxy()
			Expect(err).NotTo(HaveOccurred())
			expectJoinsPodGroup(deployment)
		})

		It("deletes the PodGroup with the auth proxy", func() {
			Expect(reconcileRunner()).To(Succeed())
			foreignPod := enforcementPod(runner, "foreign-pod", "foreign-runner-uid")
			foreignPod.Labels = map[string]string{"app": "test"}
			Expect(k8sClient.Create(ctx, foreignPod)).To(Succeed())

			Expect(reconcileRunner()).To(Succeed())

			_, err := getAuthProxy()
			Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy Deployment: %v", err)
			_, err = getPodGroup()
			Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy PodGroup: %v", err)
		})

		It("refuses a same-name PodGroup the runner does not own", func() {
			foreignRef := newOwnershipRunnerRef(runner)
			foreignRef.UID = "foreign-runner-uid"
			foreign := newAuthProxyPodGroup(testNamespace, testAuthProxyName)
			foreign.SetUID("foreign-pod-group-uid")
			foreign.SetOwnerReferences([]metav1.OwnerReference{foreignRef})
			foreign.Object["spec"] = map[string]any{"queue": "another-team"}
			Expect(k8sClient.Create(ctx, foreign)).To(Succeed())

			Expect(reconcileRunner()).To(Succeed())

			issues := state.PluginIssues(plugin)
			Expect(issues).To(HaveLen(1))
			Expect(issues[0].IsCritical).To(BeTrue())
			Expect(issues[0].Description).To(Equal("endpoint[0] ownership validation"))
			podGroup, err := getPodGroup()
			Expect(err).NotTo(HaveOccurred())
			Expect(podGroup.GetUID()).To(Equal(types.UID("foreign-pod-group-uid")))
			Expect(podGroup.GetOwnerReferences()).To(Equal([]metav1.OwnerReference{foreignRef}))
			Expect(podGroup.Object["spec"]).To(Equal(map[string]any{"queue": "another-team"}))
			_, err = getAuthProxy()
			Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy Deployment: %v", err)
		})

		It("retries when the PodGroup changes between the read and the apply", func() {
			Expect(reconcileRunner()).To(Succeed())

			err := plugin.HandleAdditionalResources(
				ctx, runner, workload, nil, podGroupConflictClient{Client: k8sClient}, state,
			)

			Expect(apierrors.IsConflict(err)).To(BeTrue(), "error: %v", err)
			Expect(err).To(MatchError(errOwnershipOperational))
		})
	})

	It("fails without creating the auth proxy when the namespace has no queue", func() {
		Expect(k8sClient.Create(ctx, projectNamespace(""))).To(Succeed())
		Expect(k8sClient.Create(ctx, workload.DeepCopy())).To(Succeed())

		Expect(reconcileRunner()).To(MatchError(errAuthProxyQueueNotFound))

		_, err := getPodGroup()
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy PodGroup: %v", err)
		_, err = getAuthProxy()
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy Deployment: %v", err)
	})

	It("creates no PodGroup when the primary resource is not a LeaderWorkerSet", func() {
		workload = primaryResource(runner, appsv1.SchemeGroupVersion.WithKind(constants.KindDeployment), nil)
		Expect(k8sClient.Create(ctx, workload.DeepCopy())).To(Succeed())

		Expect(reconcileRunner()).To(Succeed())
		Expect(state.PluginIssues(plugin)).To(BeEmpty())

		_, err := getPodGroup()
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy PodGroup: %v", err)
		deployment, err := getAuthProxy()
		Expect(err).NotTo(HaveOccurred())
		Expect(isOwnedBy(deployment, workload)).To(BeTrue())
		Expect(deployment.Spec.Template.Annotations).NotTo(HaveKey(skipPodGrouperAnnotation))
		Expect(deployment.Spec.Template.Annotations).NotTo(HaveKey(commonconstants.PodGroupAnnotationForPod))
	})

	It("deletes the auth proxy on a cluster without the PodGroup API", func() {
		workload = primaryResource(runner, appsv1.SchemeGroupVersion.WithKind(constants.KindDeployment), nil)
		Expect(k8sClient.Create(ctx, workload.DeepCopy())).To(Succeed())
		Expect(reconcileRunner()).To(Succeed())
		_, err := getAuthProxy()
		Expect(err).NotTo(HaveOccurred())
		plugin = newPlugin(k8sClient, noPodGroupAPIReader{Reader: uidDefaultingReader{Reader: k8sClient}})

		Expect(plugin.deleteAuthProxy(ctx, runner, testAuthProxyName, k8sClient)).To(Succeed())

		_, err = getAuthProxy()
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "auth proxy Deployment: %v", err)
	})
})
