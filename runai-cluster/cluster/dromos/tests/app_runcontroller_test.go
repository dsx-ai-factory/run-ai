/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"

	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/app"
	dromosconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/config"
	kartautils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/utils/karta"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	kartav1alpha1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

var _ = Describe("RunController", Serial, Ordered, func() {
	const updateCountAnnotation = "example.com/update-count"
	var (
		managerCtx        context.Context
		managerCancel     context.CancelFunc
		runControllerDone chan error
		k8sClient         client.Client
		reconciledNames   sync.Map
		setupWebhookURL   string
		setupNamespace    = "runai-app-setup-test"
		setupWebhookPath  = "/setup-registered-path"
	)

	BeforeAll(func() {
		managerCtx, managerCancel = context.WithCancel(ctx)
		setupWebhookURL = fmt.Sprintf("https://127.0.0.1:%d%s", webhookPort, setupWebhookPath)

		absCertDir, err := filepath.Abs(webhookCertDir)
		Expect(err).NotTo(HaveOccurred())

		testConfig := &dromosconfig.DromosConfig{
			WebhookPort:       webhookPort,
			CertDir:           absCertDir,
			MetricsPort:       0,
			MaxMutationRounds: 5,
		}

		setup := func(_ context.Context, mgr ctrl.Manager) error {
			// add extra webhook path
			mgr.GetWebhookServer().Register(setupWebhookPath,
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				}))

			// add extra reconciler
			return ctrl.NewControllerManagedBy(mgr).
				Named("setup-noop-reconciler").
				For(&dromosv1alpha1.WorkloadRunner{}).
				Complete(reconcile.Func(func(_ context.Context, req reconcile.Request) (reconcile.Result, error) {
					reconciledNames.Store(req.Name, true)
					return reconcile.Result{}, nil
				}))
		}

		runControllerDone = make(chan error, 1)
		go func() {
			defer GinkgoRecover()
			runControllerDone <- app.RunController(managerCtx,
				app.WithRestConfig(cfg),
				app.WithConfig(testConfig),
				app.WithUpdateCountAnnotation(updateCountAnnotation),
				app.WithManagerSetup(setup),
			)
		}()

		k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
		Expect(err).NotTo(HaveOccurred())

		ns := &v1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: setupNamespace}}
		_ = k8sClient.Create(managerCtx, ns)

		waitForSetupToComplete(k8sClient, managerCtx, webhookPort)
	})

	AfterAll(func() {
		deleteAllTestResources(managerCtx, k8sClient)
		managerCancel()
		Eventually(runControllerDone, timeout, interval).Should(Receive(BeNil()))
		waitForWebhookToBeClosed(webhookUrlValidate)
	})

	It("serves a webhook path registered by a manager setup function", func() {
		httpClient := &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
			},
		}
		Eventually(func() (int, error) {
			req, err := http.NewRequestWithContext(managerCtx, http.MethodGet, setupWebhookURL, nil)
			if err != nil {
				return 0, err
			}
			resp, err := httpClient.Do(req)
			if err != nil {
				return 0, err
			}
			defer func() { _ = resp.Body.Close() }()
			return resp.StatusCode, nil
		}, timeout, interval).Should(Equal(http.StatusOK))
	})

	It("delivers events to a setup-registered reconciler via the injected rest config", func() {
		runnerName := "setup-test-runner-" + rand.String(4)
		pod := newTestPod(runnerName+"-pod", setupNamespace)
		createWorkloadRunner(managerCtx, k8sClient, runnerName, setupNamespace, pod, nil)

		Eventually(func() bool {
			_, ok := reconciledNames.Load(runnerName)
			return ok
		}, timeout, interval).Should(BeTrue())
	})

	It("keeps the built-in controller and webhook wiring intact", func() {
		runnerName := "setup-test-builtin-" + rand.String(4)
		pod := newTestPod(runnerName+"-pod", setupNamespace)
		// Simple pass, admission still works with setup functions present
		createWorkloadRunner(managerCtx, k8sClient, runnerName, setupNamespace, pod, nil)

		// No Karta exists, the built-in WorkloadRunner reports Unknown
		updated := &dromosv1alpha1.WorkloadRunner{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(managerCtx, types.NamespacedName{
				Name:      runnerName,
				Namespace: setupNamespace,
			}, updated)).To(Succeed())
			g.Expect(updated.Status.Phase).To(Equal(dromosv1alpha1.WorkloadRunnerPhaseUnknown))
		}, timeout, interval).Should(Succeed())
	})

	Context("WorkloadRunner update results", func() {
		var runner *dromosv1alpha1.WorkloadRunner
		var deployment *appsv1.Deployment

		BeforeAll(func() {
			karta := &kartav1alpha1.Karta{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment-update-results",
					Labels: map[string]string{
						kartautils.KartaGroupLabel:   "apps",
						kartautils.KartaVersionLabel: "v1",
						kartautils.KartaKindLabel:    "Deployment",
					},
				},
				Spec: kartav1alpha1.KartaSpec{StructureDefinition: kartav1alpha1.StructureDefinition{
					RootComponent: kartav1alpha1.ComponentDefinition{
						Name: "deployment",
						Kind: &kartav1alpha1.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
						StatusDefinition: &kartav1alpha1.StatusDefinition{
							ConditionsDefinition: &kartav1alpha1.ConditionsDefinition{Path: ".status.conditions", TypeFieldName: "type", StatusFieldName: "status"},
						},
					},
				}},
			}
			createKartaWithStatus(managerCtx, k8sClient, newKartaWithValidStatus(karta))
		})

		BeforeEach(func() {
			name := "update-results-" + rand.String(6)
			deployment = &appsv1.Deployment{
				TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: setupNamespace},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": name}},
					Template: v1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": name}},
						Spec:       v1.PodSpec{Containers: []v1.Container{{Name: "main", Image: "nginx"}}},
					},
				},
			}
			runner = &dromosv1alpha1.WorkloadRunner{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: setupNamespace, Annotations: map[string]string{updateCountAnnotation: "120"}},
				Spec:       dromosv1alpha1.WorkloadRunnerSpec{Template: marshalRawExtension(deployment)},
			}
			Expect(k8sClient.Create(managerCtx, runner)).To(Succeed())
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(managerCtx, client.ObjectKeyFromObject(runner), runner)).To(Succeed())
				g.Expect(runner.Status.UpdateResult).To(HaveValue(Equal(dromosv1alpha1.WorkloadRunnerUpdateResult{
					UpdateCount: 120, State: dromosv1alpha1.UpdateStateAccepted, Stage: dromosv1alpha1.UpdateStageResourceWrite,
					SuccessfulResourceWriteUpdateCount: ptr.To(int64(120)),
				})))
			}, timeout, interval).Should(Succeed())
		})

		AfterEach(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(managerCtx, runner))).To(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(managerCtx, deployment))).To(Succeed())
		})

		It("reports the rejected selector at 130 and keeps 120 as the last accepted count", func() {
			previous := runner.DeepCopy()
			deployment.Spec.Selector.MatchLabels["app"] = "replacement"
			deployment.Spec.Template.Labels["app"] = "replacement"
			runner.Spec.Template = marshalRawExtension(deployment)
			runner.Annotations[updateCountAnnotation] = "130"
			Expect(k8sClient.Patch(managerCtx, runner, client.MergeFrom(previous))).To(Succeed())

			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(managerCtx, client.ObjectKeyFromObject(runner), runner)).To(Succeed())
				g.Expect(runner.Status.UpdateResult).NotTo(BeNil())
				g.Expect(runner.Status.UpdateResult.UpdateCount).To(Equal(int64(130)))
				g.Expect(runner.Status.UpdateResult.State).To(Equal(dromosv1alpha1.UpdateStateFailed))
				g.Expect(runner.Status.UpdateResult.Stage).To(Equal(dromosv1alpha1.UpdateStageResourceWrite))
				g.Expect(runner.Status.UpdateResult.Reason).To(Equal(string(metav1.StatusReasonInvalid)))
				g.Expect(runner.Status.UpdateResult.Message).To(ContainSubstring("field is immutable"))
				g.Expect(runner.Status.UpdateResult.SuccessfulResourceWriteUpdateCount).To(HaveValue(Equal(int64(120))))
			}, timeout, interval).Should(Succeed())
			actual := &appsv1.Deployment{}
			Expect(k8sClient.Get(managerCtx, client.ObjectKeyFromObject(deployment), actual)).To(Succeed())
			Expect(actual.Spec.Selector.MatchLabels).To(HaveKeyWithValue("app", runner.Name))
		})

		It("accepts a new count when only the counter annotation changes", func() {
			previous := runner.DeepCopy()
			runner.Annotations[updateCountAnnotation] = "130"
			Expect(k8sClient.Patch(managerCtx, runner, client.MergeFrom(previous))).To(Succeed())
			Expect(runner.Generation).To(Equal(previous.Generation))

			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(managerCtx, client.ObjectKeyFromObject(runner), runner)).To(Succeed())
				g.Expect(runner.Status.UpdateResult).To(HaveValue(Equal(dromosv1alpha1.WorkloadRunnerUpdateResult{
					UpdateCount: 130, State: dromosv1alpha1.UpdateStateAccepted, Stage: dromosv1alpha1.UpdateStageResourceWrite,
					SuccessfulResourceWriteUpdateCount: ptr.To(int64(130)),
				})))
			}, timeout, interval).Should(Succeed())
		})
	})
})
