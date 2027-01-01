/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package networking

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	endpoints "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/endpoints"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile/issue"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/testutil"
	workloadconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/config"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
)

const (
	testInferenceHost       = "llama-chat-team-a.runai.example.com"
	testInferenceEndpointID = "inference-test-uid-12345"
	testInferenceBlock      = `{"epp":{"profile":"llm-d-router-v1.1"}}`
)

func inferenceTestScheme() *runtime.Scheme {
	s := newTestScheme()
	s.AddKnownTypeWithName(endpoints.InferenceEndpointGVK, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(
		endpoints.InferenceEndpointGVK.GroupVersion().WithKind("InferenceEndpointList"),
		&unstructured.UnstructuredList{},
	)
	return s
}

func inferenceTestMapper(installed bool) meta.RESTMapper {
	mapper := meta.NewDefaultRESTMapper(nil)
	if installed {
		mapper.Add(endpoints.InferenceEndpointGVK, meta.RESTScopeNamespace)
	}
	return mapper
}

func inferenceTestBlock() *endpoints.InferenceConfig {
	cfg := &endpoints.InferenceConfig{}
	Expect(json.Unmarshal([]byte(testInferenceBlock), cfg)).To(Succeed())
	return cfg
}

func llamaLeaderService(targetPort int32) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: "llama-chat-leader"},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{
				"leaderworkerset.sigs.k8s.io/name":         "llama-chat",
				"leaderworkerset.sigs.k8s.io/worker-index": "0",
			},
			Ports: []corev1.ServicePort{{Port: 8000, TargetPort: intstr.FromInt32(targetPort)}},
		},
	}
}

func llamaHTTPRoute() *gatewayv1.HTTPRoute {
	route := newTestHTTPRouteWithPath("llama-chat", testInferenceHost, "/", "llama-chat-leader", 8000)
	namespace := gatewayv1.Namespace("runai")
	route.Spec.ParentRefs = []gatewayv1.ParentReference{{Name: "runai-gateway", Namespace: &namespace}}
	return route
}

func inferenceEndpointConfig(auth bool, targetPort int32, inference *endpoints.InferenceConfig) *endpoints.Config {
	service := endpoints.Service{Create: llamaLeaderService(targetPort)}
	if auth {
		service.Auth = &endpoints.AuthConfig{AuthorizationType: endpoints.AuthorizationTypeAuthenticatedUsers}
	}
	return &endpoints.Config{Endpoints: []endpoints.Endpoint{{
		Services: []endpoints.Service{service},
		ExternalAccess: &endpoints.ExternalAccess{
			HTTPRoute: llamaHTTPRoute(),
			Inference: inference,
		},
	}}}
}

const testNIMServiceName = "llama-nim"

// nimEndpointConfig is the endpoint the control plane sends for a public NIMService:
// it references the Service the NIM operator creates later.
func nimEndpointConfig(auth *endpoints.AuthConfig, inference *endpoints.InferenceConfig) *endpoints.Config {
	route := llamaHTTPRoute()
	route.Spec.Rules[0].BackendRefs[0].Name = testNIMServiceName
	return &endpoints.Config{Endpoints: []endpoints.Endpoint{{
		Services: []endpoints.Service{{
			Ref:  &endpoints.ServiceRef{Name: testNIMServiceName, Port: 8000},
			Auth: auth,
		}},
		ExternalAccess: &endpoints.ExternalAccess{HTTPRoute: route, Inference: inference},
	}}}
}

func setRunnerEndpoints(runner *dromosv1alpha1.WorkloadRunner, cfg *endpoints.Config) {
	cfg.SchemaVersion = endpoints.SchemaVersionV1
	raw, err := json.Marshal(cfg)
	Expect(err).NotTo(HaveOccurred())
	runner.Annotations[endpoints.Annotation] = string(raw)
}

func specJSON(obj *unstructured.Unstructured) string {
	raw, err := json.Marshal(obj.Object["spec"])
	Expect(err).NotTo(HaveOccurred())
	return string(raw)
}

var _ = Describe("Inference routing (endpoints path)", func() {
	var (
		ctx       context.Context
		k8sClient client.Client
		plugin    *Plugin
		state     *reconcile.State
		runner    *dromosv1alpha1.WorkloadRunner
	)

	BeforeEach(func() {
		ctx = context.Background()
		for key, value := range map[string]string{
			workloadconfig.EnvVarGatewayName:      "runai-gateway",
			workloadconfig.EnvVarGatewayNamespace: "runai",
		} {
			previous, found := os.LookupEnv(key)
			Expect(os.Setenv(key, value)).To(Succeed())
			DeferCleanup(func() {
				if found {
					Expect(os.Setenv(key, previous)).To(Succeed())
				} else {
					Expect(os.Unsetenv(key)).To(Succeed())
				}
			})
		}
		k8sClient = testutil.WithSSASupport(fake.NewClientBuilder().
			WithScheme(inferenceTestScheme()).
			WithRESTMapper(inferenceTestMapper(true)).
			WithInterceptorFuncs(interceptor.Funcs{Create: createWithUID}).
			Build())
		plugin = newOwnershipTestPlugin(k8sClient)
		state = reconcile.New()
		runner = runnerFromEndpoints(inferenceEndpointConfig(false, 8000, inferenceTestBlock()))
		runner.Generation = 2
	})

	reconcileRunner := func() error {
		return plugin.HandleAdditionalResources(ctx, runner, nil, nil, k8sClient, state)
	}
	getInferenceEndpoint := func() (*unstructured.Unstructured, error) {
		obj := &unstructured.Unstructured{}
		obj.SetGroupVersionKind(endpoints.InferenceEndpointGVK)
		err := k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: testInferenceEndpointID}, obj)
		return obj, err
	}
	// reportInferenceStatus records what the status pass writes to the runner after it
	// created an endpoint; the delete path only looks for an endpoint after that.
	reportInferenceStatus := func() {
		status := newPluginStatus()
		status.SetCondition(metav1.Condition{
			Type: endpoints.InferenceEndpointReadyCondition, Status: metav1.ConditionFalse, Reason: "RouteNotAccepted",
		})
		runner.Status.Plugins = map[string]*dromosv1alpha1.PluginStatus{PluginName: status}
	}
	httpRoutes := func() []gatewayv1.HTTPRoute {
		list := &gatewayv1.HTTPRouteList{}
		Expect(k8sClient.List(ctx, list)).To(Succeed())
		return list.Items
	}
	// expectInferenceAuthProxy checks that the auth proxy named name sends allowed
	// requests to the EPP's Envoy, that the InferenceEndpoint routes through it, and
	// that the InferenceEndpoint owns it, so its Pod is not scheduled with the workload.
	// The endpoint label keeps it from being reported as a workload of its own.
	expectInferenceAuthProxy := func(name string) {
		obj, err := getInferenceEndpoint()
		ExpectWithOffset(1, err).NotTo(HaveOccurred())

		proxy := &appsv1.Deployment{}
		ExpectWithOffset(1, k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: name}, proxy)).To(Succeed())
		ExpectWithOffset(1, proxy.Spec.Template.Spec.Containers[0].Args).To(ContainElements(
			"--upstream=http://"+testInferenceEndpointID+"-epp."+testNamespace+".svc.cluster.local:8081",
			"--upstream-timeout=300s",
		))
		ExpectWithOffset(1, isOwnedBy(proxy, obj)).To(BeTrue(), "the InferenceEndpoint owns the auth proxy Deployment")
		ExpectWithOffset(1, proxy.Labels).To(HaveKeyWithValue(endpoints.InferenceEndpointLabel, obj.GetName()))
		proxyService := &corev1.Service{}
		ExpectWithOffset(1, k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: name}, proxyService)).To(Succeed())
		ExpectWithOffset(1, isOwnedBy(proxyService, obj)).To(BeTrue(), "the InferenceEndpoint owns the auth proxy Service")

		authProxy, _, err := unstructured.NestedMap(obj.Object, "spec", "routing", "authProxy")
		ExpectWithOffset(1, err).NotTo(HaveOccurred())
		ExpectWithOffset(1, authProxy).To(Equal(map[string]any{
			"serviceRef":  map[string]any{"name": name, "port": int64(AuthProxyServicePort)},
			"podSelector": map[string]any{"matchLabels": map[string]any{LabelApp: name, LabelWorkloadRunner: runner.Name}},
		}))
	}
	markReadyWithReason := func(status metav1.ConditionStatus, reason, message string) {
		obj, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		obj.SetGeneration(1)
		obj.Object["status"] = map[string]any{
			"observedGeneration": int64(1),
			"conditions": []any{map[string]any{
				"type": "Ready", "status": string(status), "observedGeneration": int64(1),
				"reason": reason, "message": message, "lastTransitionTime": "2026-11-02T00:00:00Z",
			}},
		}
		Expect(k8sClient.Update(ctx, obj)).To(Succeed())
	}
	markReady := func(status metav1.ConditionStatus) {
		markReadyWithReason(status, "RouteAccepted", "routing ready")
	}

	It("creates an InferenceEndpoint with the derived spec instead of the HTTPRoute", func() {
		Expect(reconcileRunner()).To(Succeed())

		obj, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		Expect(metav1.IsControlledBy(obj, runner)).To(BeTrue())
		Expect(specJSON(obj)).To(MatchJSON(`{
			"workload":{"selector":{"matchLabels":{"leaderworkerset.sigs.k8s.io/name":"llama-chat","leaderworkerset.sigs.k8s.io/worker-index":"0"}},"port":8000},
			"routing":{"gatewayRef":{"name":"runai-gateway","namespace":"runai"},"hostnames":["` + testInferenceHost + `"]},
			"epp":{"profile":"llm-d-router-v1.1"}}`))
		Expect(httpRoutes()).To(BeEmpty())
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: "llama-chat-leader"}, &corev1.Service{})).To(Succeed())

		rv := obj.GetResourceVersion()
		Expect(reconcileRunner()).To(Succeed())
		again, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		Expect(again.GetResourceVersion()).To(Equal(rv))
	})

	It("puts the auth proxy in front of the EPP's Envoy for a protected endpoint", func() {
		runner = runnerFromEndpoints(inferenceEndpointConfig(true, 8000, inferenceTestBlock()))
		runner.Generation = 2
		_, errs := plugin.WebhookValidate(ctx, nil, runner)
		Expect(errs).To(BeEmpty())
		Expect(reconcileRunner()).To(Succeed())

		expectInferenceAuthProxy("llama-chat-leader-auth-proxy")
		Expect(httpRoutes()).To(BeEmpty())
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: "llama-chat-leader"}, &corev1.Service{})).To(Succeed())

		// The status pass builds the same desired spec, auth proxy included, so a
		// Ready endpoint makes the workload Ready and reports its URL.
		markReady(metav1.ConditionTrue)
		status := newPluginStatus()
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		Expect(findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition).Status).To(Equal(metav1.ConditionTrue))
		access := findEndpointsCondition(status, ExternalAccessReadyConditionName)
		Expect(access.Status).To(Equal(metav1.ConditionTrue))
		Expect(access.Message).To(HaveSuffix(", url: https://" + testInferenceHost + "/"))
	})

	It("keeps a protected endpoint unchanged on the next reconcile", func() {
		runner = runnerFromEndpoints(inferenceEndpointConfig(true, 8000, inferenceTestBlock()))
		runner.Generation = 2
		Expect(reconcileRunner()).To(Succeed())
		obj, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		rv := obj.GetResourceVersion()

		// The proxy's ownership check now passes through the InferenceEndpoint on
		// every reconcile; a failure there would delete the endpoint.
		state = reconcile.New()
		Expect(reconcileRunner()).To(Succeed())
		Expect(state.PluginIssues(plugin)).To(BeEmpty())
		again, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		Expect(again.GetResourceVersion()).To(Equal(rv))
		expectInferenceAuthProxy("llama-chat-leader-auth-proxy")
	})

	It("adds and removes the auth proxy on the InferenceEndpoint when auth changes", func() {
		authProxy := func() map[string]any {
			obj, err := getInferenceEndpoint()
			ExpectWithOffset(1, err).NotTo(HaveOccurred())
			proxy, _, err := unstructured.NestedMap(obj.Object, "spec", "routing", "authProxy")
			ExpectWithOffset(1, err).NotTo(HaveOccurred())
			return proxy
		}
		Expect(reconcileRunner()).To(Succeed())
		Expect(authProxy()).To(BeNil())

		setRunnerEndpoints(runner, inferenceEndpointConfig(true, 8000, inferenceTestBlock()))
		Expect(reconcileRunner()).To(Succeed())
		expectInferenceAuthProxy("llama-chat-leader-auth-proxy")

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, inferenceTestBlock()))
		Expect(reconcileRunner()).To(Succeed())
		Expect(authProxy()).To(BeNil(), "the route goes back to the InferencePool")
	})

	It("does not route a protected endpoint to an auth proxy Service it does not own", func() {
		runner = runnerFromEndpoints(inferenceEndpointConfig(true, 8000, inferenceTestBlock()))
		runner.Generation = 2
		foreignProxy := func() *corev1.Service {
			return &corev1.Service{ObjectMeta: metav1.ObjectMeta{
				Namespace: testNamespace, Name: "llama-chat-leader-auth-proxy",
			}}
		}
		// A settled ownership denial is reported as a plugin issue, not returned.
		expectDenied := func() {
			ExpectWithOffset(1, state.PluginIssues(plugin)).To(ContainElement(WithTransform(
				func(i issue.Issue) string { return i.Error() },
				ContainSubstring("auth proxy service "+testNamespace+"/llama-chat-leader-auth-proxy is not owned by WorkloadRunner"),
			)))
		}

		By("refusing to create the InferenceEndpoint while a foreign Service has the proxy name")
		Expect(k8sClient.Create(ctx, foreignProxy())).To(Succeed())
		Expect(reconcileRunner()).To(Succeed())
		expectDenied()
		_, err := getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "no InferenceEndpoint routes to the foreign Service")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(foreignProxy()), &corev1.Service{})).To(Succeed())

		By("deleting the InferenceEndpoint once a foreign Service replaces the proxy")
		Expect(k8sClient.Delete(ctx, foreignProxy())).To(Succeed())
		state = reconcile.New()
		Expect(reconcileRunner()).To(Succeed())
		Expect(state.PluginIssues(plugin)).To(BeEmpty())
		expectInferenceAuthProxy("llama-chat-leader-auth-proxy")
		Expect(k8sClient.Delete(ctx, foreignProxy())).To(Succeed())
		Expect(k8sClient.Create(ctx, foreignProxy())).To(Succeed())
		state = reconcile.New()
		Expect(reconcileRunner()).To(Succeed())
		expectDenied()
		_, err = getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the InferenceEndpoint no longer routes to the foreign Service")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(foreignProxy()), &corev1.Service{})).To(Succeed())
		Expect(httpRoutes()).To(BeEmpty())
	})

	It("switches between the composed HTTPRoute and the InferenceEndpoint when inference is added or removed", func() {
		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		Expect(reconcileRunner()).To(Succeed())
		Expect(httpRoutes()).To(HaveLen(1))
		_, err := getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue())

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, inferenceTestBlock()))
		Expect(reconcileRunner()).To(Succeed())
		_, err = getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		Expect(httpRoutes()).To(BeEmpty())
		reportInferenceStatus()

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		Expect(reconcileRunner()).To(Succeed())
		_, err = getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
		Expect(httpRoutes()).To(HaveLen(1))
		Expect(string(httpRoutes()[0].Spec.Hostnames[0])).To(Equal(testInferenceHost))
	})

	It("deletes the InferenceEndpoint when the endpoints annotation is removed", func() {
		Expect(reconcileRunner()).To(Succeed())
		reportInferenceStatus()
		delete(runner.Annotations, endpoints.Annotation)
		Expect(reconcileRunner()).To(Succeed())
		_, err := getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

	It("does not read InferenceEndpoints for a runner that never reported inference routing", func() {
		reads := 0
		k8sClient = interceptor.NewClient(k8sClient.(client.WithWatch), interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if obj.GetObjectKind().GroupVersionKind() == endpoints.InferenceEndpointGVK {
					reads++
				}
				return c.Get(ctx, key, obj, opts...)
			},
		})
		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		Expect(reconcileRunner()).To(Succeed())
		Expect(reads).To(BeZero())
	})

	It("updates the spec while preserving unrelated metadata and status", func() {
		Expect(reconcileRunner()).To(Succeed())
		markReady(metav1.ConditionTrue)
		obj, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		obj.SetAnnotations(map[string]string{"keep": "value"})
		Expect(k8sClient.Update(ctx, obj)).To(Succeed())

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 9000, inferenceTestBlock()))
		Expect(reconcileRunner()).To(Succeed())
		obj, err = getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		Expect(obj.GetAnnotations()).To(HaveKeyWithValue("keep", "value"))
		Expect(obj.Object).To(HaveKey("status"))
		port, _, err := unstructured.NestedInt64(obj.Object, "spec", "workload", "port")
		Expect(err).NotTo(HaveOccurred())
		Expect(port).To(Equal(int64(9000)))
	})

	It("refuses to adopt or delete an InferenceEndpoint controlled by another owner", func() {
		Expect(reconcileRunner()).To(Succeed())
		obj, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		obj.SetOwnerReferences(nil)
		Expect(k8sClient.Update(ctx, obj)).To(Succeed())

		Expect(reconcileRunner()).To(MatchError(ContainSubstring("not controlled")))

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		Expect(reconcileRunner()).To(Succeed())
		_, err = getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
	})

	It("records API failures as critical issues and reports the condition as failed", func() {
		k8sClient = interceptor.NewClient(k8sClient.(client.WithWatch), interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if obj.GetObjectKind().GroupVersionKind() == endpoints.InferenceEndpointGVK {
					return fmt.Errorf("write denied")
				}
				return c.Create(ctx, obj, opts...)
			},
		})
		Expect(reconcileRunner()).To(MatchError(ContainSubstring("write denied")))
		status := newPluginStatus()
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))
		condition := findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.Reason).To(Equal("ReconcileFailed"))
		Expect(condition.ObservedGeneration).To(Equal(runner.Generation))
	})

	It("mirrors the InferenceEndpoint Ready condition and reports the httpRoute URL", func() {
		Expect(reconcileRunner()).To(Succeed())

		status := newPluginStatus()
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		condition := findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)
		Expect(condition).NotTo(BeNil())
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.Reason).To(Equal("Pending"))
		Expect(status.Phase).NotTo(Equal(dromosv1alpha1.PluginPhaseReady))

		markReady(metav1.ConditionFalse)
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		condition = findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)
		Expect(condition.Reason).To(Equal("EndpointNotReady"))
		Expect(findEndpointsCondition(status, ExternalAccessReadyConditionName).Reason).To(Equal(InferenceEndpointNotReadyReason))

		markReady(metav1.ConditionTrue)
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		condition = findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)
		Expect(condition.Status).To(Equal(metav1.ConditionTrue))
		Expect(condition.ObservedGeneration).To(Equal(runner.Generation))
		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseReady))
		access := findEndpointsCondition(status, ExternalAccessReadyConditionName)
		Expect(access.Status).To(Equal(metav1.ConditionTrue))
		Expect(access.Message).To(HaveSuffix(", url: https://" + testInferenceHost + "/"))

		details, err := endpoints.NetworkingStatusFromRawExtension(status.AdditionalInfo)
		Expect(err).NotTo(HaveOccurred())
		Expect(details.Endpoints).To(HaveLen(1))
		Expect(details.Endpoints[0].ExternalAccess.Resources).To(ConsistOf(HaveField("Kind", endpoints.ExternalAccessKindInferenceEndpoint)))
		Expect(details.Endpoints[0].Services[0].URLs).To(ConsistOf(endpoints.ServiceURLStatus{
			URL:        "https://" + testInferenceHost + "/",
			SourceKind: endpoints.ExternalAccessKindInferenceEndpoint,
			SourceName: testInferenceEndpointID,
		}))

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 9000, inferenceTestBlock()))
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		Expect(findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition).Status).To(Equal(metav1.ConditionFalse))
	})

	Context("when the EPP is not available", func() {
		// statusAfter runs Status with the previous plugin status on the runner, as
		// the runner controller stores it between reconciles.
		statusAfter := func(previous *dromosv1alpha1.PluginStatus) *dromosv1alpha1.PluginStatus {
			runner.Status.Plugins = map[string]*dromosv1alpha1.PluginStatus{PluginName: previous}
			status := newPluginStatus()
			Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
			return status
		}

		It("keeps a starting endpoint initializing", func() {
			Expect(reconcileRunner()).To(Succeed())
			markReadyWithReason(metav1.ConditionFalse, "EppNotAvailable", "EPP Deployment has 0 available replicas")
			status := newPluginStatus()
			Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
			Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseInitializing))
			Expect(findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition).Reason).To(Equal("EndpointNotReady"))
		})

		It("fails the workload once a ready endpoint loses its EPP, and recovers with it", func() {
			Expect(reconcileRunner()).To(Succeed())
			markReady(metav1.ConditionTrue)
			ready := newPluginStatus()
			Expect(plugin.Status(ctx, runner, k8sClient, ready, state)).To(Succeed())
			Expect(ready.Phase).To(Equal(dromosv1alpha1.PluginPhaseReady))

			markReadyWithReason(metav1.ConditionFalse, "EppNotAvailable", "EPP Deployment has 0 available replicas")
			failed := statusAfter(ready)
			Expect(failed.Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))
			condition := findEndpointsCondition(failed, endpoints.InferenceEndpointReadyCondition)
			Expect(condition.Reason).To(Equal(RoutingComponentFailedReason))
			Expect(condition.Message).To(Equal("Load-aware routing component failed: EPP Deployment has 0 available replicas"))

			By("staying failed while the EPP is still not available")
			Expect(statusAfter(failed).Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))

			By("recovering when the EPP is available again")
			markReady(metav1.ConditionTrue)
			Expect(statusAfter(failed).Phase).To(Equal(dromosv1alpha1.PluginPhaseReady))
		})

		It("fails the workload when the EPP is lost after another not-ready result", func() {
			Expect(reconcileRunner()).To(Succeed())
			markReady(metav1.ConditionTrue)
			ready := newPluginStatus()
			Expect(plugin.Status(ctx, runner, k8sClient, ready, state)).To(Succeed())
			Expect(findEndpointsCondition(ready, InferenceEndpointHasServedCondition).Status).To(Equal(metav1.ConditionTrue))

			markReadyWithReason(metav1.ConditionFalse, "RouteNotAccepted", "parent runai/runai-gateway: NotAllowedByListeners")
			gatewayNotReady := statusAfter(ready)
			Expect(findEndpointsCondition(gatewayNotReady, endpoints.InferenceEndpointReadyCondition).Reason).To(Equal(GatewayNotReadyReason))
			Expect(findEndpointsCondition(gatewayNotReady, InferenceEndpointHasServedCondition).Status).To(Equal(metav1.ConditionTrue))

			markReadyWithReason(metav1.ConditionFalse, "EppNotAvailable", "EPP Deployment has 0 available replicas")
			failed := statusAfter(gatewayNotReady)
			Expect(failed.Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))
			Expect(findEndpointsCondition(failed, endpoints.InferenceEndpointReadyCondition).Reason).To(Equal(RoutingComponentFailedReason))
		})

		It("keeps the endpoint initializing while the EPP of a changed spec starts", func() {
			Expect(reconcileRunner()).To(Succeed())
			markReady(metav1.ConditionTrue)
			ready := newPluginStatus()
			Expect(plugin.Status(ctx, runner, k8sClient, ready, state)).To(Succeed())

			setRunnerEndpoints(runner, inferenceEndpointConfig(false, 9000, inferenceTestBlock()))
			pending := statusAfter(ready)
			Expect(findEndpointsCondition(pending, endpoints.InferenceEndpointReadyCondition).Reason).To(Equal("Pending"))
			Expect(findEndpointsCondition(pending, InferenceEndpointHasServedCondition).Status).To(Equal(metav1.ConditionFalse))

			Expect(reconcileRunner()).To(Succeed())
			markReadyWithReason(metav1.ConditionFalse, "EppNotAvailable", "EPP Deployment has 0 available replicas")
			starting := statusAfter(pending)
			Expect(starting.Phase).To(Equal(dromosv1alpha1.PluginPhaseInitializing))
			Expect(findEndpointsCondition(starting, endpoints.InferenceEndpointReadyCondition).Reason).To(Equal("EndpointNotReady"))
		})
	})

	It("reports a route the Gateway did not accept as an inactive routing issue", func() {
		Expect(reconcileRunner()).To(Succeed())
		markReadyWithReason(metav1.ConditionFalse, "RouteNotAccepted", "parent runai/runai-gateway: NotAllowedByListeners")
		status := newPluginStatus()
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseInitializing))
		condition := findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)
		Expect(condition.Reason).To(Equal(GatewayNotReadyReason))
		Expect(condition.Message).To(Equal("Load-aware routing is not active: the inference gateway is not ready. parent runai/runai-gateway: NotAllowedByListeners"))
	})

	It("does not trust Ready on an InferenceEndpoint it does not control", func() {
		Expect(reconcileRunner()).To(Succeed())
		markReady(metav1.ConditionTrue)
		obj, err := getInferenceEndpoint()
		Expect(err).NotTo(HaveOccurred())
		obj.SetOwnerReferences(nil)
		Expect(k8sClient.Update(ctx, obj)).To(Succeed())

		status := newPluginStatus()
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))
		Expect(findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition).Status).To(Equal(metav1.ConditionFalse))
	})

	It("disables a previously reported condition once inference is removed", func() {
		status := newPluginStatus()
		status.SetCondition(metav1.Condition{
			Type: endpoints.InferenceEndpointReadyCondition, Status: metav1.ConditionTrue, Reason: "Ready",
		})
		status.SetCondition(metav1.Condition{
			Type: InferenceEndpointHasServedCondition, Status: metav1.ConditionTrue, Reason: "Served",
		})
		runner.Status.Plugins = map[string]*dromosv1alpha1.PluginStatus{PluginName: status}
		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		condition := findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)
		Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		Expect(condition.Reason).To(Equal("Disabled"))
		Expect(findEndpointsCondition(status, InferenceEndpointHasServedCondition).Status).To(Equal(metav1.ConditionFalse))
	})

	It("does not report the condition for endpoints without inference", func() {
		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		Expect(reconcileRunner()).To(Succeed())
		status := newPluginStatus()
		Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
		Expect(findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition)).To(BeNil())
	})

	It("requires the configured Gateway before creating an InferenceEndpoint", func() {
		cfg := inferenceEndpointConfig(false, 8000, inferenceTestBlock())
		cfg.Endpoints[0].ExternalAccess.HTTPRoute.Spec.ParentRefs[0].Name = "other-gateway"
		setRunnerEndpoints(runner, cfg)
		Expect(reconcileRunner()).To(Succeed())
		Expect(state.PluginIssues(plugin)).To(ContainElement(WithTransform(
			func(i issue.Issue) string { return i.Error() },
			ContainSubstring("must reference the configured Gateway"),
		)))
		_, err := getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

	It("does not recreate the InferenceEndpoint for a deleting runner", func() {
		runner.DeletionTimestamp = &metav1.Time{Time: metav1.Now().Time}
		Expect(reconcileRunner()).To(Succeed())
		_, err := getInferenceEndpoint()
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

	It("reports a missing InferenceEndpoint API only for workloads that request inference", func() {
		k8sClient = testutil.WithSSASupport(fake.NewClientBuilder().
			WithScheme(inferenceTestScheme()).
			WithRESTMapper(inferenceTestMapper(false)).
			Build())
		plugin = newOwnershipTestPlugin(k8sClient)

		Expect(reconcileRunner()).To(MatchError(ContainSubstring("InferenceEndpoint")))
		_, errs := plugin.WebhookValidate(ctx, nil, runner)
		Expect(errs.ToAggregate()).To(MatchError(ContainSubstring("InferenceEndpoint")))

		bldr := &builder.Builder{}
		watched, err := plugin.Watchers(bldr)
		Expect(err).NotTo(HaveOccurred())
		Expect(watched).NotTo(BeNil())

		setRunnerEndpoints(runner, inferenceEndpointConfig(false, 8000, nil))
		state = reconcile.New()
		Expect(reconcileRunner()).To(Succeed())
		_, errs = plugin.WebhookValidate(ctx, nil, runner)
		Expect(errs).To(BeEmpty())
	})

	It("admits an unchanged configuration after the InferenceEndpoint API is removed", func() {
		plugin.mapper = inferenceTestMapper(false)
		existing := runner.DeepCopy()
		_, errs := plugin.WebhookValidate(ctx, existing, runner)
		Expect(errs).To(BeEmpty())
	})

	DescribeTable("rejects inference routing that cannot be derived",
		func(mutate func(*endpoints.Config), expected string) {
			cfg := inferenceEndpointConfig(false, 8000, inferenceTestBlock())
			mutate(cfg)
			setRunnerEndpoints(runner, cfg)
			_, errs := plugin.WebhookValidate(ctx, nil, runner)
			Expect(errs.ToAggregate()).To(MatchError(ContainSubstring(expected)))
		},
		Entry("missing httpRoute", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].ExternalAccess.HTTPRoute = nil
			cfg.Endpoints[0].ExternalAccess.Ingress = newTestIngress("llama", testInferenceHost, "/")
		}, "requires externalAccess.httpRoute"),
		Entry("referenced Service without a port", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].Services = []endpoints.Service{{Ref: &endpoints.ServiceRef{Name: "existing"}}}
		}, "requires a referenced Service with a name and a port"),
		Entry("named target port", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].Services[0].Create.Spec.Ports[0].TargetPort = intstr.FromString("http")
		}, "numeric Service targetPort"),
		Entry("no parentRef", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].ExternalAccess.HTTPRoute.Spec.ParentRefs = nil
		}, "exactly one httpRoute.spec.parentRefs"),
		Entry("listener section", func(cfg *endpoints.Config) {
			section := gatewayv1.SectionName("https")
			cfg.Endpoints[0].ExternalAccess.HTTPRoute.Spec.ParentRefs[0].SectionName = &section
		}, "without sectionName or port"),
		Entry("no hostnames", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].ExternalAccess.HTTPRoute.Spec.Hostnames = nil
		}, "httpRoute.spec.hostnames"),
		Entry("empty inference block, because the CRD has no default EPP profile", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].ExternalAccess.Inference = &endpoints.InferenceConfig{}
		}, "inference.epp"),
		Entry("empty epp", func(cfg *endpoints.Config) {
			cfg.Endpoints[0].ExternalAccess.Inference = &endpoints.InferenceConfig{Epp: json.RawMessage(`{}`)}
		}, "inference.epp"),
		Entry("two inference endpoints", func(cfg *endpoints.Config) {
			second := inferenceEndpointConfig(false, 8000, inferenceTestBlock()).Endpoints[0]
			second.Services[0].Create.Name = "second"
			second.ExternalAccess.HTTPRoute.Name = "second"
			cfg.Endpoints = append(cfg.Endpoints, second)
		}, "at most one endpoint"),
	)

	It("admits a derivable inference endpoint", func() {
		_, errs := plugin.WebhookValidate(ctx, nil, runner)
		Expect(errs).To(BeEmpty())
	})

	authenticatedUsers := &endpoints.AuthConfig{AuthorizationType: endpoints.AuthorizationTypeAuthenticatedUsers}

	DescribeTable("admits a referenced Service with inference routing, public or protected",
		func(cfg *endpoints.Config, expected string) {
			setRunnerEndpoints(runner, cfg)
			_, errs := plugin.WebhookValidate(ctx, nil, runner)
			if expected == "" {
				Expect(errs).To(BeEmpty())
				return
			}
			Expect(errs.ToAggregate()).To(MatchError(ContainSubstring(expected)))
		},
		Entry("public referenced Service with inference, before the Service exists",
			nimEndpointConfig(nil, inferenceTestBlock()), ""),
		Entry("public referenced Service without inference",
			nimEndpointConfig(nil, nil), "auth is required when using service reference"),
		Entry("protected referenced Service with inference",
			nimEndpointConfig(authenticatedUsers, inferenceTestBlock()), ""),
	)

	Context("with a referenced NIM Service", func() {
		// nimTemplate is the NIMService manifest of the runner. The NIM operator
		// has not created its Service in any of these specs.
		nimTemplate := func(name string, spec map[string]any) []byte {
			raw, err := json.Marshal(map[string]any{
				"apiVersion": "apps.nvidia.com/v1alpha1", "kind": "NIMService",
				"metadata": map[string]any{"name": name, "namespace": testNamespace},
				"spec":     spec,
			})
			Expect(err).NotTo(HaveOccurred())
			return raw
		}
		inferenceWorkloadSpec := func() map[string]any {
			obj, err := getInferenceEndpoint()
			Expect(err).NotTo(HaveOccurred())
			workload, _, err := unstructured.NestedMap(obj.Object, "spec", "workload")
			Expect(err).NotTo(HaveOccurred())
			return workload
		}

		BeforeEach(func() {
			runner = runnerFromEndpoints(nimEndpointConfig(nil, inferenceTestBlock()))
			runner.Generation = 2
			runner.Spec.Template.Raw = nimTemplate(testNIMServiceName, map[string]any{"replicas": 2})
		})

		It("predicts the single-node selector and creates the InferenceEndpoint without the operator's Service", func() {
			Expect(reconcileRunner()).To(Succeed())
			Expect(state.PluginIssues(plugin)).To(BeEmpty())

			obj, err := getInferenceEndpoint()
			Expect(err).NotTo(HaveOccurred())
			Expect(metav1.IsControlledBy(obj, runner)).To(BeTrue())
			Expect(specJSON(obj)).To(MatchJSON(`{
				"workload":{"selector":{"matchLabels":{"app":"` + testNIMServiceName + `"}},"port":8000},
				"routing":{"gatewayRef":{"name":"runai-gateway","namespace":"runai"},"hostnames":["` + testInferenceHost + `"]},
				"epp":{"profile":"llm-d-router-v1.1"}}`))
			Expect(httpRoutes()).To(BeEmpty())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: testNIMServiceName}, &corev1.Service{})).
				To(Satisfy(apierrors.IsNotFound), "the plugin does not read or create the operator's Service")

			status := newPluginStatus()
			Expect(plugin.Status(ctx, runner, k8sClient, status, state)).To(Succeed())
			Expect(findEndpointsCondition(status, endpoints.InferenceEndpointReadyCondition).Message).
				To(Equal("waiting for current InferenceEndpoint generation"))
		})

		It("puts the auth proxy in front of the EPP's Envoy for a protected NIMService", func() {
			setRunnerEndpoints(runner, nimEndpointConfig(
				&endpoints.AuthConfig{AuthorizationType: endpoints.AuthorizationTypeAuthenticatedUsers}, inferenceTestBlock(),
			))
			Expect(reconcileRunner()).To(Succeed())
			Expect(state.PluginIssues(plugin)).To(BeEmpty())

			expectInferenceAuthProxy(testNIMServiceName + "-auth-proxy")
			Expect(httpRoutes()).To(BeEmpty())
		})

		It("selects only the leader Pods of a multi-node NIMService", func() {
			runner.Spec.Template.Raw = nimTemplate(testNIMServiceName, map[string]any{
				"multiNode": map[string]any{"parallelism": map[string]any{"pipeline": 2}},
			})
			Expect(reconcileRunner()).To(Succeed())

			Expect(inferenceWorkloadSpec()).To(Equal(map[string]any{
				"selector": map[string]any{"matchLabels": map[string]any{
					"app": testNIMServiceName + "-lws", "nim-llm-role": "leader",
				}},
				"port": int64(8000),
			}))
		})

		It("uses the referenced Service port as the container port", func() {
			cfg := nimEndpointConfig(nil, inferenceTestBlock())
			cfg.Endpoints[0].Services[0].Ref.Port = 9000
			setRunnerEndpoints(runner, cfg)
			Expect(reconcileRunner()).To(Succeed())

			Expect(inferenceWorkloadSpec()).To(HaveKeyWithValue("port", int64(9000)))
		})

		It("rejects a reference that does not name the NIMService", func() {
			runner.Spec.Template.Raw = nimTemplate("another-nim", map[string]any{})
			Expect(reconcileRunner()).To(MatchError(ContainSubstring(`must name the NIMService "another-nim"`)))
			_, err := getInferenceEndpoint()
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		})

		It("rejects a reference when the runner template is not a NIMService", func() {
			raw, err := json.Marshal(map[string]any{
				"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": testNIMServiceName},
			})
			Expect(err).NotTo(HaveOccurred())
			runner.Spec.Template.Raw = raw
			Expect(reconcileRunner()).To(MatchError(ContainSubstring("requires a NIMService")))
		})
	})
})
