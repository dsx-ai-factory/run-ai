/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package externalworkloads

import (
	"context"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/handlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("managed workflow cancellation before the first pod", func() {
	It("creates a status record on add and updates it when Argo terminates without any pods", func() {
		ctx := context.Background()
		gvk := schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Workflow"}
		wf := &unstructured.Unstructured{Object: map[string]interface{}{
			"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
			"metadata": map[string]interface{}{"name": testJobName, "namespace": testNamespace},
			"spec":     map[string]interface{}{"entrypoint": "main"},
			"status":   map[string]interface{}{"phase": "Running"},
		}}
		wf.SetUID("workflow-before-first-pod")
		wf.SetLabels(map[string]string{commonconstants.ConvertedFromNativeLabel: "true"})
		wf.SetOwnerReferences([]metav1.OwnerReference{wlrOwnerRefWithUID(testWlrName, testWlrUID)})
		runner := pytorchRunner(testNamespace)
		runner.Spec.Template = runnerTemplate(testJobName, gvk.GroupVersion().String(), gvk.Kind, nil)
		handler, c := kindHandler(append(projectObjects(testNamespace), runner)...)
		handler.supportedGVKsHandlers[gvk] = handlers.NewArgoWorkflowTopOwnerHandler(c)

		Expect(handler.HandleWorkloadAddUpdateEvent(ctx, wf, gvk, utils.AddOperation)).To(Succeed())
		ew := onlyExternalWorkloadIn(ctx, c)
		Expect(ew.Spec.OriginalWorkloadUID).To(Equal(wf.GetUID()))
		Expect(ew.Labels).To(HaveKeyWithValue(commonconstants.WorkloadRunnerNameLabel, testWlrName))
		Expect(ew.Status.ObservedStatus.Phase).To(Equal(v1alpha1.ExWCreatingPhase))

		Expect(unstructured.SetNestedField(wf.Object, "Terminate", "spec", "shutdown")).To(Succeed())
		Expect(unstructured.SetNestedField(wf.Object, "Failed", "status", "phase")).To(Succeed())
		runner.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseSuspended
		Expect(c.Update(ctx, runner)).To(Succeed())
		Expect(handler.HandleWorkloadAddUpdateEvent(ctx, wf, gvk, utils.UpdateOperation)).To(Succeed())
		updated := onlyExternalWorkloadIn(ctx, c)
		Expect(updated.Name).To(Equal(ew.Name))
		Expect(updated.Status.ObservedStatus.K8sStatus).To(Equal("Failed"))
		Expect(updated.Status.ObservedStatus.Phase).To(Equal(v1alpha1.ExWStoppedPhase))
		Expect(updated.Labels).To(HaveKeyWithValue(commonconstants.WorkloadRunnerNameLabel, testWlrName))
		pods := &unstructured.UnstructuredList{}
		pods.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "PodList"})
		Expect(c.List(ctx, pods, client.InNamespace(testNamespace))).To(Succeed())
		Expect(pods.Items).To(BeEmpty())
	})
})
