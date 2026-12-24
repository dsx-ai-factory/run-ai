/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"encoding/json"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apiserver/pkg/authentication/serviceaccount"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

func TestArgoWorkflowAdmission(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Argo Workflow admission")
}

var _ = Describe("Argo Workflow admission", func() {
	const (
		project      = "runai-project"
		workflowName = "example-workflow"
		workflowUID  = "workflow-uid"
		nodeID       = "example-workflow-1"
	)
	var v *validator
	var kube client.Client
	var pod *corev1.Pod
	var req admission.Request
	var ownedResource func(schema.GroupVersionKind, string, map[string]any) *unstructured.Unstructured

	BeforeEach(func() {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		workflow := &unstructured.Unstructured{}
		workflow.SetGroupVersionKind(workflowGVK)
		workflow.SetNamespace(project)
		workflow.SetName(workflowName)
		workflow.SetUID(workflowUID)
		owner := metav1.OwnerReference{
			APIVersion: workflow.GetAPIVersion(), Kind: workflow.GetKind(),
			Name: workflowName, UID: workflowUID,
		}
		podOwner := owner
		podOwner.Controller = ptr.To(true)
		pod = &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: "caller", Namespace: project, UID: "pod-uid",
				Labels:          map[string]string{constants.ArgoWorkflowLabel: workflowName, constants.ArgoSetupWorkflowUIDLabel: workflowUID},
				Annotations:     map[string]string{constants.ArgoWorkflowNodeIDAnnotation: nodeID},
				OwnerReferences: []metav1.OwnerReference{podOwner},
			},
			Spec: corev1.PodSpec{ServiceAccountName: defaultServiceAccount},
		}
		v = &validator{signingKey: []byte("test-only-signing-key")}
		pod.Annotations[constants.ArgoSetupProofAnnotation] = v.podProof(pod)
		kube = fake.NewClientBuilder().WithScheme(scheme).WithObjects(workflow, pod,
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: constants.NamespaceRunAi}},
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: project, Labels: map[string]string{constants.RunaiQueueLabel: "queue"}}},
		).Build()
		v.reader = kube
		req = admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
			Operation: admissionv1.Create, Namespace: project,
			UserInfo: authenticationv1.UserInfo{Extra: map[string]authenticationv1.ExtraValue{
				serviceaccount.PodNameKey: {pod.Name}, serviceaccount.PodUIDKey: {string(pod.UID)},
			}},
		}}
		ownedResource = func(gvk schema.GroupVersionKind, name string, spec map[string]any) *unstructured.Unstructured {
			resource := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
			resource.SetGroupVersionKind(gvk)
			resource.SetNamespace(project)
			resource.SetName(name)
			resource.SetOwnerReferences([]metav1.OwnerReference{owner})
			return resource
		}
	})

	It("allows the trusted controller to label its own Workflow pod", func(ctx SpecContext) {
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeFalse())
		req.UserInfo.Username = defaultControllerUsername
		Expect(v.validatePod(ctx, req).Allowed).To(BeTrue())

		pod.OwnerReferences[0].UID = "another-workflow-uid"
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeFalse())
	})

	It("only attests Pods created by the trusted controller", func(ctx SpecContext) {
		req.Object.Raw = encode(pod)
		req.UserInfo.Username = "system:serviceaccount:kubeflow:argo"
		response := v.attestPod(ctx, req)
		Expect(response.Allowed).To(BeTrue())
		Expect(response.Patches).To(BeEmpty())
		req.UserInfo.Username = "system:serviceaccount:argo:argo"
		response = v.attestPod(ctx, req)
		Expect(response.Allowed).To(BeTrue())
		Expect(response.Patches).To(HaveLen(2))
		Expect(response.Patches[0].Value).To(Equal(workflowUID))
		Expect(response.Patches[1].Value).To(Equal(pod.Annotations[constants.ArgoSetupProofAnnotation]))
	})

	It("uses the administrator annotation when the installer has no override", func(ctx SpecContext) {
		var installation corev1.Namespace
		Expect(kube.Get(ctx, client.ObjectKey{Name: constants.NamespaceRunAi}, &installation)).To(Succeed())
		installation.Annotations = map[string]string{
			constants.ArgoSetupControllerAnnotation: "system:serviceaccount:kubeflow:argo",
		}
		Expect(kube.Update(ctx, &installation)).To(Succeed())

		req.Object.Raw = encode(pod)
		req.UserInfo.Username = "system:serviceaccount:argo:argo"
		Expect(v.attestPod(ctx, req).Patches).To(BeEmpty())
		req.UserInfo.Username = "system:serviceaccount:kubeflow:argo"
		Expect(v.attestPod(ctx, req).Patches).To(HaveLen(2))
	})

	It("prefers the release configuration over the administrator annotation", func(ctx SpecContext) {
		var installation corev1.Namespace
		Expect(kube.Get(ctx, client.ObjectKey{Name: constants.NamespaceRunAi}, &installation)).To(Succeed())
		installation.Annotations = map[string]string{
			constants.ArgoSetupControllerAnnotation: "system:serviceaccount:kubeflow:argo",
		}
		Expect(kube.Update(ctx, &installation)).To(Succeed())
		v.trustedController = "system:serviceaccount:custom-argo:workflow-controller"

		req.Object.Raw = encode(pod)
		req.UserInfo.Username = "system:serviceaccount:kubeflow:argo"
		Expect(v.attestPod(ctx, req).Patches).To(BeEmpty())
		req.UserInfo.Username = v.trustedController
		Expect(v.attestPod(ctx, req).Patches).To(HaveLen(2))
	})

	It("allows independently managed Argo Pods without granting the protected selector", func(ctx SpecContext) {
		delete(pod.Labels, constants.ArgoSetupWorkflowUIDLabel)
		delete(pod.Annotations, constants.ArgoSetupProofAnnotation)
		pod.Spec.ServiceAccountName = "dedicated"
		req.UserInfo.Username = "system:serviceaccount:kubeflow:argo"
		req.Object.Raw = encode(pod)
		Expect(v.attestPod(ctx, req).Patches).To(BeEmpty())
		Expect(v.validatePod(ctx, req).Allowed).To(BeTrue())
		pod.Labels[constants.ArgoSetupWorkflowUIDLabel] = workflowUID
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeFalse())
	})

	It("allows the trusted controller's artifact GC Pod without stamping it", func(ctx SpecContext) {
		delete(pod.Labels, constants.ArgoSetupWorkflowUIDLabel)
		delete(pod.Annotations, constants.ArgoSetupProofAnnotation)
		pod.OwnerReferences[0].Kind = "WorkflowArtifactGCTask"
		req.UserInfo.Username = defaultControllerUsername
		req.Object.Raw = encode(pod)
		response := v.attestPod(ctx, req)
		Expect(response.Allowed).To(BeTrue())
		Expect(response.Patches).To(BeEmpty())
		Expect(v.validatePod(ctx, req).Allowed).To(BeTrue())
	})

	It("rejects an existing Pod with Workflow metadata and no admission proof", func(ctx SpecContext) {
		stored := &corev1.Pod{}
		Expect(kube.Get(ctx, client.ObjectKeyFromObject(pod), stored)).To(Succeed())
		delete(stored.Annotations, constants.ArgoSetupProofAnnotation)
		Expect(kube.Update(ctx, stored)).To(Succeed())
		req.Object.Raw = encode(ownedResource(podGroupGVK, workflowName+"-pair", map[string]any{"queue": "queue"}))
		response := v.validateResource(ctx, req)
		Expect(response.Allowed).To(BeFalse())
		Expect(response.Result.Message).To(ContainSubstring("was not verified at creation"))
	})

	It("rejects an update that puts a proof on a previously unsigned Pod", func(ctx SpecContext) {
		previous := pod.DeepCopy()
		delete(previous.Annotations, constants.ArgoSetupProofAnnotation)
		req.Operation = admissionv1.Update
		req.OldObject.Raw = encode(previous)
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeFalse())
	})

	It("rejects adding a protected Workflow identity to an existing Pod", func(ctx SpecContext) {
		old := pod.DeepCopy()
		old.Labels = nil
		req.Operation = admissionv1.Update
		req.OldObject.Raw = encode(old)
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeFalse())
	})

	It("allows ordinary label updates and protects the Workflow and node identity", func(ctx SpecContext) {
		req.Operation = admissionv1.Update
		req.OldObject.Raw = encode(pod)
		pod.Labels["workflows.argoproj.io/completed"] = "true"
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeTrue())
		pod.Annotations[constants.ArgoWorkflowNodeIDAnnotation] = "unrelated-node"
		req.Object.Raw = encode(pod)
		Expect(v.validatePod(ctx, req).Allowed).To(BeFalse())
	})

	It("allows a Workflow pod to create its own headless Service", func(ctx SpecContext) {
		service := ownedResource(corev1.SchemeGroupVersion.WithKind("Service"), workflowName+"-pair", map[string]any{
			"clusterIP": corev1.ClusterIPNone,
			"selector":  map[string]any{constants.ArgoWorkflowLabel: workflowName, constants.ArgoWorkflowGroupLabel: "pair"},
		})
		req.Object.Raw = encode(service)
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
		response := scopeService(ctx, req)
		Expect(response.Patches).To(HaveLen(1))
		Expect(response.Patches[0].Value).To(Equal(workflowUID))
		Expect(unstructured.SetNestedField(service.Object, response.Patches[0].Value, "spec", "selector", constants.ArgoSetupWorkflowUIDLabel)).To(Succeed())
		req.Object.Raw = encode(service)
		Expect(v.validateResource(ctx, req).Allowed).To(BeTrue())
		Expect(unstructured.SetNestedField(service.Object, "another-workflow", "spec", "selector", constants.ArgoWorkflowLabel)).To(Succeed())
		req.Object.Raw = encode(service)
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
	})

	It("denies a regular pod and a mismatched token UID", func(ctx SpecContext) {
		group := ownedResource(podGroupGVK, workflowName+"-pair", map[string]any{"queue": "queue"})
		req.Object.Raw = encode(group)
		req.UserInfo.Extra[serviceaccount.PodUIDKey] = authenticationv1.ExtraValue{"wrong-pod"}
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
		req.UserInfo.Extra[serviceaccount.PodUIDKey] = authenticationv1.ExtraValue{string(pod.UID)}
		pod.Labels = nil
		Expect(kube.Update(ctx, pod)).To(Succeed())
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
	})

	It("limits PodGroups to the project queue and the Workflow owner", func(ctx SpecContext) {
		group := ownedResource(podGroupGVK, workflowName+"-pair", map[string]any{"queue": "queue"})
		req.Object.Raw = encode(group)
		Expect(v.validateResource(ctx, req).Allowed).To(BeTrue())
		Expect(unstructured.SetNestedField(group.Object, "other-queue", "spec", "queue")).To(Succeed())
		req.Object.Raw = encode(group)
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
		group.SetOwnerReferences(nil)
		req.Object.Raw = encode(group)
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
	})

	It("allows a task result only for the calling Pod's own node", func(ctx SpecContext) {
		result := ownedResource(taskResultGVK, nodeID, nil)
		result.SetLabels(map[string]string{constants.ArgoWorkflowLabel: workflowName})
		req.Operation = admissionv1.Update
		req.Object.Raw = encode(result)
		req.OldObject.Raw = encode(result)
		Expect(v.validateResource(ctx, req).Allowed).To(BeTrue())
		result.SetName("another-node")
		req.Object.Raw = encode(result)
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
	})

	It("rejects an update that reassigns another Workflow's existing task result", func(ctx SpecContext) {
		result := ownedResource(taskResultGVK, nodeID, nil)
		result.SetLabels(map[string]string{constants.ArgoWorkflowLabel: workflowName})
		req.Operation = admissionv1.Update
		req.Object.Raw = encode(result)

		previous := result.DeepCopy()
		owners := previous.GetOwnerReferences()
		owners[0].Name = "other-workflow"
		owners[0].UID = "other-workflow-uid"
		previous.SetOwnerReferences(owners)
		previous.SetLabels(map[string]string{constants.ArgoWorkflowLabel: "other-workflow"})
		req.OldObject.Raw = encode(previous)
		Expect(v.validateResource(ctx, req).Allowed).To(BeFalse())
	})
})

func encode(object any) []byte {
	raw, err := json.Marshal(object)
	Expect(err).NotTo(HaveOccurred())
	return raw
}
