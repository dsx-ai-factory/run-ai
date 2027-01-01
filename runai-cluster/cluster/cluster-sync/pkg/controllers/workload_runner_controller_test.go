/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controllers

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/endpoints"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestControllers(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Controllers Suite")
}

const (
	inferenceEndpoints        = `{"schemaVersion":"v1","endpoints":[{"services":[{"ref":{"name":"model","port":8000}}],"externalAccess":{"httpRoute":{},"inference":{"epp":{"profile":"llm-d-router-v1.1"}}}}]}`
	endpointsWithoutInference = `{"schemaVersion":"v1","endpoints":[{"services":[{"ref":{"name":"model","port":8000}}],"externalAccess":{"httpRoute":{}}}]}`
)

var _ = Describe("wlrSyncFieldsChanged", func() {
	It("syncs inference block removal before stale plugin status is replaced", func() {
		oldWlr := wlrWithPluginDetails(networkingPluginName, nil)
		oldWlr.Annotations = map[string]string{endpoints.Annotation: inferenceEndpoints}
		newWlr := oldWlr.DeepCopy()
		newWlr.Annotations = map[string]string{endpoints.Annotation: endpointsWithoutInference}
		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeTrue())
	})

	It("syncs an endpoints change while inference is requested", func() {
		oldWlr := wlrWithPluginDetails(networkingPluginName, nil)
		oldWlr.Annotations = map[string]string{endpoints.Annotation: inferenceEndpoints}
		newWlr := oldWlr.DeepCopy()
		newWlr.Annotations[endpoints.Annotation] = strings.Replace(inferenceEndpoints, "llm-d-router-v1.1", "llm-d-router-v1.2", 1)
		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeTrue())
	})

	It("syncs a new runner generation to invalidate old routing readiness", func() {
		oldWlr := wlrWithPluginDetails(networkingPluginName, nil)
		oldWlr.Annotations = map[string]string{endpoints.Annotation: inferenceEndpoints}
		newWlr := oldWlr.DeepCopy()
		newWlr.Generation++
		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeTrue())
	})

	It("does not sync a generation change for endpoints without inference", func() {
		oldWlr := wlrWithPluginDetails(networkingPluginName, nil)
		oldWlr.Annotations = map[string]string{endpoints.Annotation: endpointsWithoutInference}
		newWlr := oldWlr.DeepCopy()
		newWlr.Generation++
		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeFalse())
	})

	DescribeTable("detects inference routing updates while the workload phase stays unchanged",
		func(change func(*dromosv1alpha1.PluginStatus), expected bool) {
			oldWlr := wlrWithPluginDetails(networkingPluginName, []byte(`{"schemaVersion":"v1","endpoints":[{"phase":"Initializing"}]}`))
			oldWlr.Status.Phase = dromosv1alpha1.WorkloadRunnerPhaseRunning
			oldWlr.Status.Plugins[networkingPluginName].Phase = dromosv1alpha1.PluginPhaseInitializing
			oldWlr.Status.Plugins[networkingPluginName].Conditions = []metav1.Condition{{
				Type: endpoints.InferenceEndpointReadyCondition, Status: metav1.ConditionFalse,
				Reason: "EndpointNotReady", Message: "waiting for route", ObservedGeneration: 1,
				LastTransitionTime: metav1.NewTime(time.Unix(1, 0)),
			}}
			newWlr := oldWlr.DeepCopy()
			change(newWlr.Status.Plugins[networkingPluginName])
			Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(Equal(expected))
		},
		Entry("readiness changes", func(p *dromosv1alpha1.PluginStatus) { p.Conditions[0].Status = metav1.ConditionTrue }, true),
		Entry("reason changes", func(p *dromosv1alpha1.PluginStatus) { p.Conditions[0].Reason = "ReconcileFailed" }, true),
		Entry("message changes", func(p *dromosv1alpha1.PluginStatus) { p.Conditions[0].Message = "Gateway rejected route" }, true),
		Entry("observed generation changes", func(p *dromosv1alpha1.PluginStatus) { p.Conditions[0].ObservedGeneration++ }, true),
		Entry("condition is removed", func(p *dromosv1alpha1.PluginStatus) { p.Conditions = nil }, true),
		Entry("networking details change", func(p *dromosv1alpha1.PluginStatus) {
			p.AdditionalInfo.Raw = []byte(`{"schemaVersion":"v1","endpoints":[{"phase":"Ready"}]}`)
		}, true),
		Entry("networking details are removed", func(p *dromosv1alpha1.PluginStatus) { p.AdditionalInfo = nil }, true),
		Entry("transition timestamp alone changes", func(p *dromosv1alpha1.PluginStatus) {
			p.Conditions[0].LastTransitionTime = metav1.NewTime(time.Unix(2, 0))
		}, false),
		Entry("unrelated condition changes", func(p *dromosv1alpha1.PluginStatus) {
			p.Conditions = append(p.Conditions, metav1.Condition{Type: "Other", Status: metav1.ConditionTrue})
		}, false),
		Entry("no status change", func(_ *dromosv1alpha1.PluginStatus) {}, false),
	)

	It("returns true when networking plugin details change", func() {
		oldWlr := wlrWithPluginDetails(networkingPluginName, []byte(`{"schemaVersion":"v1","endpoints":[]}`))
		newWlr := wlrWithPluginDetails(networkingPluginName, []byte(`{"schemaVersion":"v1","endpoints":[{"phase":"Ready"}]}`))

		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeTrue())
	})

	It("returns false when non-networking plugin details change", func() {
		oldWlr := wlrWithPluginDetails("storage-plugin", []byte(`{"phase":"Pending"}`))
		newWlr := wlrWithPluginDetails("storage-plugin", []byte(`{"phase":"Ready"}`))

		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeFalse())
	})

	It("returns true when the workload template changes", func() {
		oldWlr := wlrWithTemplate([]byte(`{"spec":{"replicas":1}}`))
		newWlr := wlrWithTemplate([]byte(`{"spec":{"replicas":2}}`))

		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeTrue())
	})

	It("returns false when the workload template is unchanged", func() {
		oldWlr := wlrWithTemplate([]byte(`{"spec":{"replicas":1}}`))
		newWlr := wlrWithTemplate([]byte(`{"spec":{"replicas":1}}`))

		Expect(wlrSyncFieldsChanged(oldWlr, newWlr)).To(BeFalse())
	})
})

func wlrWithPluginDetails(pluginName string, details []byte) *dromosv1alpha1.WorkloadRunner {
	return &dromosv1alpha1.WorkloadRunner{
		Status: dromosv1alpha1.WorkloadRunnerStatus{
			Plugins: map[string]*dromosv1alpha1.PluginStatus{
				pluginName: {
					AdditionalInfo: &runtime.RawExtension{Raw: details},
				},
			},
		},
	}
}

func wlrWithTemplate(template []byte) *dromosv1alpha1.WorkloadRunner {
	return &dromosv1alpha1.WorkloadRunner{
		Spec: dromosv1alpha1.WorkloadRunnerSpec{
			Template: runtime.RawExtension{Raw: template},
		},
	}
}

type runnerObservationInformer struct {
	cachedclient.CachedInformer
	handler cache.ResourceEventHandler
}

func (i *runnerObservationInformer) AddEventHandler(h cache.ResourceEventHandler) (cache.ResourceEventHandlerRegistration, error) {
	i.handler = h
	return nil, nil
}

type runnerObservationCache struct {
	cachedclient.CachedClient
	informer runnerObservationInformer
	lookups  int
}

func (c *runnerObservationCache) GetInformer(cachedclient.SupportedType) cachedclient.CachedInformer {
	return &c.informer
}

func (c *runnerObservationCache) List(context.Context, client.ObjectList, ...client.ListOption) error {
	c.lookups++
	return nil
}

var _ = Describe("WorkloadRunner update observations", func() {
	It("skips the initial list and syncs changes to the reported count or reconcile outcome", func() {
		watch := &runnerObservationCache{}
		AddWorkloadRunnerHandlerToCache(watch, nil)
		runner := &dromosv1alpha1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{
			Name: "model", Namespace: "project", UID: "runner-uid", Generation: 12,
			Labels: map[string]string{commonconstants.ControlPlaneManagedLabel: "true"},
			Annotations: map[string]string{
				commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload: "workload-id",
				clusterconstants.AnnotationsBackendWorkloadCounter:          "120",
				clusterconstants.AnnotationsBackendWorkloadBaseGeneration:   "11",
			},
		}}
		runner.Status.Conditions = []metav1.Condition{{Type: dromosv1alpha1.LastReconcileSucceeded,
			Status: metav1.ConditionTrue, ObservedGeneration: 12}}
		watch.informer.handler.OnAdd(runner, true)
		Expect(watch.lookups).To(Equal(0))
		watch.informer.handler.OnAdd(runner, false)
		Expect(watch.lookups).To(Equal(1))

		countOnly := runner.DeepCopy()
		countOnly.Annotations[clusterconstants.AnnotationsBackendWorkloadCounter] = "130"
		countOnly.Annotations[clusterconstants.AnnotationsBackendWorkloadBaseGeneration] = "12"
		watch.informer.handler.OnUpdate(runner, countOnly)
		Expect(watch.lookups).To(Equal(2))

		rejected := countOnly.DeepCopy()
		rejected.Generation++
		rejected.Status.Conditions[0] = metav1.Condition{Type: dromosv1alpha1.LastReconcileSucceeded,
			Status: metav1.ConditionFalse, ObservedGeneration: rejected.Generation, Message: "selector is immutable"}
		watch.informer.handler.OnUpdate(countOnly, rejected)
		Expect(watch.lookups).To(Equal(3))

		diagnostic := rejected.DeepCopy()
		diagnostic.Status.Conditions[0].Message = "invalid selector"
		watch.informer.handler.OnUpdate(rejected, diagnostic)
		Expect(watch.lookups).To(Equal(4))
		later := diagnostic.DeepCopy()
		later.Status.Conditions[0].LastTransitionTime = metav1.Now()
		watch.informer.handler.OnUpdate(diagnostic, later)
		Expect(watch.lookups).To(Equal(4))
	})
})
