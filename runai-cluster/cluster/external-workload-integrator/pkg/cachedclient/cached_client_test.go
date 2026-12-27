/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cachedclient

import (
	"context"
	goruntime "runtime"
	"sync"
	"testing"
	"time"

	dynamov1alpha1 "github.com/ai-dynamo/dynamo/deploy/operator/api/v1alpha1"
	dynamov1beta1 "github.com/ai-dynamo/dynamo/deploy/operator/api/v1beta1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/rs/zerolog"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/endpoints"
	runv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	clientgocache "k8s.io/client-go/tools/cache"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllertest"
)

func TestCachedClient(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "CachedClient Suite")
}

// Minimal fake implementing our local CachedInformer interface only (not controller-runtime's Informer)
type testCachedInformer struct{ synced bool }

func (f *testCachedInformer) AddEventHandler(handler clientgocache.ResourceEventHandler) (clientgocache.ResourceEventHandlerRegistration, error) {
	return nil, nil
}
func (f *testCachedInformer) HasSynced() bool { return f.synced }

func makeGVK(group, version, kind string) schema.GroupVersionKind {
	return schema.GroupVersionKind{Group: group, Version: version, Kind: kind}
}

func makeUnstructured(gvk schema.GroupVersionKind) *unstructuredObj {
	u := &unstructuredObj{}
	u.SetGroupVersionKind(gvk)
	return u
}

// unstructuredObj is a minimal object implementing client.Object with GVK support for testing
type unstructuredObj struct {
	metav1.TypeMeta
	metav1.ObjectMeta
}

func (u *unstructuredObj) DeepCopyObject() runtime.Object { c := *u; return &c }

type unsyncedInformer struct {
	controllertest.FakeInformer
	firstSyncCheck chan struct{}
	observeOnce    sync.Once
}

func (i *unsyncedInformer) HasSynced() bool {
	i.observeOnce.Do(func() { close(i.firstSyncCheck) })
	return false
}

func newCacheWithUnsyncedInformers(scheme *runtime.Scheme, gvks ...schema.GroupVersionKind) cache.Cache {
	mapper := meta.NewDefaultRESTMapper(nil)
	for _, gvk := range gvks {
		if !scheme.Recognizes(gvk) {
			scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
		}
		mapper.Add(gvk, meta.RESTScopeNamespace)
	}

	backingCache, err := cache.New(&rest.Config{Host: "http://localhost"}, cache.Options{
		Scheme: scheme,
		Mapper: mapper,
		NewInformer: func(clientgocache.ListerWatcher, runtime.Object, time.Duration, clientgocache.Indexers) clientgocache.SharedIndexInformer {
			return &unsyncedInformer{firstSyncCheck: make(chan struct{})}
		},
	})
	Expect(err).NotTo(HaveOccurred())
	return backingCache
}

// ---------------------------
// Tests
// ---------------------------

var _ = Describe("ExternalWorkloadsCachedClient", func() {
	var (
		ewc    *ExternalWorkloadsCachedClient
		scheme *runtime.Scheme
	)

	BeforeEach(func() {
		scheme = runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(apiextensionsv1.AddToScheme(scheme)).To(Succeed())
		writer := fake.NewClientBuilder().WithScheme(scheme).Build()
		ewc = &ExternalWorkloadsCachedClient{
			Client:                        writer,
			cachedClient:                  nil, // not used in these tests
			scheme:                        scheme,
			objectInformers:               sync.Map{},
			supportedGroupKinds:           sync.Map{},
			additionalSupportedGroupKinds: sync.Map{},
			supportedGvks:                 sync.Map{},
			unexistingGvks:                sync.Map{},
		}
	})

	Context("Helpers and utilities", func() {
		// Note: tests avoid exercising controller-runtime cache directly to keep them hermetic
		It("RemoveDuplicateInformers removes older versions per group-kind", func() {
			var m sync.Map
			var unexisting sync.Map
			gvkOld := makeGVK("apps", "v1alpha1", "Deployment")
			gvkNew := makeGVK("apps", "v2", "Deployment")
			m.Store(gvkOld, &testCachedInformer{synced: true})
			m.Store(gvkNew, &testCachedInformer{synced: true})

			RemoveDuplicateInformers(&m, &unexisting)

			_, okOld := m.Load(gvkOld)
			_, okNew := m.Load(gvkNew)
			Expect(okOld).To(BeFalse())
			Expect(okNew).To(BeTrue())
		})

		It("GetGvksMapPerGroupKind groups by GK from map and sync.Map", func() {
			gvk1 := makeGVK("apps", "v1", "Deployment")
			gvk2 := makeGVK("apps", "v1beta1", "Deployment")
			gvk3 := makeGVK("batch", "v1", "Job")

			// generic map
			m := map[schema.GroupVersionKind]bool{gvk1: true, gvk2: true, gvk3: true}
			grouped := GetGvksMapPerGroupKind(m)
			Expect(grouped).To(HaveLen(2))
			Expect(grouped[gvk1.GroupKind()]).To(ContainElements(gvk1, gvk2))
			Expect(grouped[gvk3.GroupKind()]).To(ContainElements(gvk3))

			// sync.Map version
			var sm sync.Map
			sm.Store(gvk1, true)
			sm.Store(gvk2, true)
			sm.Store(gvk3, true)
			grouped2 := GetGvksMapPerGroupKindFromMap(&sm)
			Expect(grouped2).To(HaveLen(2))
			Expect(grouped2[gvk1.GroupKind()]).To(ContainElements(gvk1, gvk2))
		})

		It("ExternalWorkloadByOriginalWorkloadUIDIndexer returns UID string", func() {
			ew := &runv1alpha1.ExternalWorkload{}
			ew.Spec.OriginalWorkloadUID = types.UID("abc-123")
			res := ExternalWorkloadByOriginalWorkloadUIDIndexer(ew)
			Expect(res).To(Equal([]string{"abc-123"}))
		})

		It("ShouldDropWorkload returns true for configured run.ai kinds", func() {
			dropKinds := []string{"TrainingWorkload", "InteractiveWorkload", "InferenceWorkload", "DistributedInferenceWorkload", "DistributedWorkload"}
			for _, k := range dropKinds {
				obj := makeUnstructured(makeGVK("run.ai", "v1", k))
				Expect(ShouldDropWorkload(obj)).To(BeTrue())
			}
			obj := makeUnstructured(makeGVK("example.com", "v1", "Foo"))
			Expect(ShouldDropWorkload(obj)).To(BeFalse())
		})

		It("ShouldDropByLabel matches objects labeled by the InferenceEndpoint controller", func() {
			obj := makeUnstructured(makeGVK("apps", "v1", "Deployment"))
			obj.SetLabels(map[string]string{endpoints.InferenceEndpointLabel: "llama3"})
			Expect(ShouldDropByLabel(obj)).To(BeTrue())
		})

		It("ShouldDropByLabel ignores objects without the label", func() {
			plain := makeUnstructured(makeGVK("apps", "v1", "Deployment"))
			Expect(ShouldDropByLabel(plain)).To(BeFalse())

			other := makeUnstructured(makeGVK("apps", "v1", "Deployment"))
			other.SetLabels(map[string]string{"app": "llama3"})
			Expect(ShouldDropByLabel(other)).To(BeFalse())
		})

		It("AdditionalGroupKind counter increments and decrements correctly", func() {
			gk := schema.GroupKind{Group: "apps", Kind: "Deployment"}
			// starts empty
			_, ok := ewc.additionalSupportedGroupKinds.Load(gk)
			Expect(ok).To(BeFalse())

			ewc.AddAdditionalGroupKind(gk)
			v, ok := ewc.additionalSupportedGroupKinds.Load(gk)
			Expect(ok).To(BeTrue())
			Expect(v.(int)).To(Equal(1))

			ewc.AddAdditionalGroupKind(gk)
			v, _ = ewc.additionalSupportedGroupKinds.Load(gk)
			Expect(v.(int)).To(Equal(2))

			ewc.RemoveAdditionalGroupKind(gk)
			v, _ = ewc.additionalSupportedGroupKinds.Load(gk)
			Expect(v.(int)).To(Equal(1))

			ewc.RemoveAdditionalGroupKind(gk)
			_, ok = ewc.additionalSupportedGroupKinds.Load(gk)
			Expect(ok).To(BeFalse())
		})

		It("GetObjectInformers returns a snapshot of current informers", func() {
			gvk := makeGVK("apps", "v1", "Deployment")
			ewc.objectInformers.Store(gvk, &testCachedInformer{synced: true})
			snap := ewc.GetObjectInformers()
			Expect(snap).To(HaveKey(gvk))
		})
	})

	It("watches the same Dynamo cache the handler reads, including after a version change", func(ctx SpecContext) {
		Expect(dynamov1alpha1.AddToScheme(scheme)).To(Succeed())
		Expect(dynamov1beta1.AddToScheme(scheme)).To(Succeed())
		alpha := dynamov1alpha1.GroupVersion.WithKind("DynamoGraphDeployment")
		beta := dynamov1beta1.GroupVersion.WithKind("DynamoGraphDeployment")
		ewc.cachedClient = newCacheWithUnsyncedInformers(scheme, alpha, beta)
		ewc.SetInformers(ctx, []schema.GroupVersionKind{alpha, beta}, nil)

		// A typed event can arrive before the unstructured cache has the latest Ready condition.
		raw := &unstructured.Unstructured{}
		raw.SetGroupVersionKind(beta)
		reader, err := ewc.cachedClient.GetInformer(ctx, raw)
		Expect(err).NotTo(HaveOccurred())
		Expect(ewc.GetObjectInformers()[beta]).To(BeIdenticalTo(reader))

		Expect(ewc.RemoveInformer(ctx, beta)).To(Succeed())
		alphaReader, err := ewc.cachedClient.GetInformer(ctx, &dynamov1alpha1.DynamoGraphDeployment{})
		Expect(err).NotTo(HaveOccurred())
		Expect(ewc.GetObjectInformers()[alpha]).To(BeIdenticalTo(alphaReader))

		ewc.SetInformers(ctx, []schema.GroupVersionKind{beta}, nil)
		recreated, err := ewc.cachedClient.GetInformer(ctx, raw)
		Expect(err).NotTo(HaveOccurred())
		Expect(recreated).NotTo(BeIdenticalTo(reader))
		Expect(ewc.GetObjectInformers()[beta]).To(BeIdenticalTo(recreated))
	})

	It("reports unsynced startup informers for workload, reference, and indexed resources", func(ctx SpecContext) {
		workloadGVK := makeGVK("startup.test", "v1", "KartaWorkload")
		referenceGVK := workloadGVK.GroupVersion().WithKind("Reference")
		indexedGVK := runv1alpha1.GroupVersion.WithKind(runv1alpha1.ExternalWorkloadKind)
		Expect(runv1alpha1.AddToScheme(scheme)).To(Succeed())
		ewc.cachedClient = newCacheWithUnsyncedInformers(scheme, workloadGVK, referenceGVK, indexedGVK)

		ewc.SetInformers(ctx, []schema.GroupVersionKind{workloadGVK}, nil)
		_, err := ewc.SetInformerForKind(ctx, referenceGVK)
		Expect(err).NotTo(HaveOccurred())
		addIndexers(ctx, ewc.cachedClient)
		ewc.trackIndexedExternalWorkload(ctx)
		ewc.trackedInformers.Store(workloadGVK.GroupVersion().WithKind("Synced"), &testCachedInformer{synced: true})
		Expect(ewc.unsyncedStartupInformers()).To(Equal([]string{
			indexedGVK.String(), workloadGVK.String(), referenceGVK.String(),
		}))

		Expect(ewc.RemoveInformer(ctx, workloadGVK)).To(Succeed())
		Expect(ewc.unsyncedStartupInformers()).To(Equal([]string{indexedGVK.String(), referenceGVK.String()}))
	})

	Context("WaitForCachesToSync", Serial, func() {
		workloadGVK := makeGVK("startup.test", "v1", "KartaWorkload")
		secondGVK := workloadGVK.GroupVersion().WithKind("SecondResource")
		var (
			ctx        context.Context
			syncResult chan bool
			stopCh     chan struct{}
		)

		BeforeEach(func() {
			ewc.cachedClient = newCacheWithUnsyncedInformers(scheme, workloadGVK, secondGVK)
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(context.Background())
			ewc.SetInformers(ctx, nil, []schema.GroupVersionKind{workloadGVK})
			informer := ewc.GetObjectInformers()[workloadGVK].(*unsyncedInformer)

			syncResult, stopCh = make(chan bool, 1), make(chan struct{})
			originalFatalExit := zerolog.FatalExitFunc
			// Keep a fatal cache wait confined to its goroutine.
			zerolog.FatalExitFunc = goruntime.Goexit
			DeferCleanup(func() {
				defer func() { zerolog.FatalExitFunc = originalFatalExit }()
				cancel()
				Eventually(syncResult).Should(BeClosed())
			})
			ewc.StartInformers(ctx)
			go func() {
				defer close(syncResult)
				synced := false
				defer func() { syncResult <- synced }()
				ewc.WaitForCachesToSync(ctx, stopCh)
				synced = true
			}()
			Eventually(informer.firstSyncCheck).Should(BeClosed())
		})

		It("completes after removing an informer that hasn't synced", func() {
			Expect(ewc.RemoveInformer(ctx, workloadGVK)).To(Succeed())
			Eventually(syncResult).Should(Receive(BeTrue()))
		})

		It("keeps waiting for the second informer until shutdown", func() {
			// Add the second informer after the cache starts waiting for the first.
			secondInformer, err := ewc.cachedClient.GetInformerForKind(ctx, secondGVK, cache.BlockUntilSynced(false))
			Expect(err).NotTo(HaveOccurred())
			Expect(ewc.RemoveInformer(ctx, workloadGVK)).To(Succeed())
			Eventually(secondInformer.(*unsyncedInformer).firstSyncCheck).Should(BeClosed())

			close(stopCh)
			Eventually(syncResult).Should(Receive(BeFalse()))
		})
	})
})
