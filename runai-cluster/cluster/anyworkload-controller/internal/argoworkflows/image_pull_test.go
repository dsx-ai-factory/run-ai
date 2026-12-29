/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"os"
	"strings"

	personalplugin "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/personalcreds"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/testutil"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	pcreds "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/personalcreds"
	dromosv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

var _ = Describe("Workflow image-pull permissions", func() {
	var kube client.WithWatch
	var p *imagePullPlugin
	var runner *dromosv1.WorkloadRunner
	var workflow *unstructured.Unstructured
	var key client.ObjectKey
	var run func(context.Context) error

	BeforeEach(func() {
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(authorizationv1.AddToScheme(scheme)).To(Succeed())
		Expect(rbacv1.AddToScheme(scheme)).To(Succeed())
		Expect(dromosv1.AddToScheme(scheme)).To(Succeed())
		runner = &dromosv1.WorkloadRunner{ObjectMeta: metav1.ObjectMeta{Name: "workflow", Namespace: "project", UID: types.UID("runner-uid"), Labels: map[string]string{commonconstants.ControlPlaneManagedLabel: "true"}}}
		workflow = &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
			"metadata": map[string]any{"labels": map[string]any{commonconstants.ConvertedFromNativeLabel: "true"}},
			"spec": map[string]any{
				"imagePullSecrets": []any{map[string]any{"name": "pull-b"}, map[string]any{"name": "pull-a"}, map[string]any{"name": "pull-a"}},
				"templates":        []any{map[string]any{"metadata": map[string]any{"labels": map[string]any{constants.WorkflowTaskWrapperLabel: "true"}}, "container": map[string]any{"image": "registry.example.com/train"}}},
			},
		}}
		workflow.SetName(runner.Name)
		runner.Spec.Template = runtime.RawExtension{Raw: encode(workflow)}
		kube = fake.NewClientBuilder().WithScheme(scheme).WithObjects(runner,
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "runai"}},
			&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "project", Labels: map[string]string{constants.RunaiQueueLabel: "project"}}},
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pull-a", Namespace: "project"}, Type: corev1.SecretTypeDockerConfigJson},
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pull-b", Namespace: "project"}, Type: corev1.SecretTypeDockerConfigJson},
		).Build()
		kube = interceptor.NewClient(kube, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, object client.Object, options ...client.CreateOption) error {
			if review, ok := object.(*authorizationv1.SubjectAccessReview); ok {
				review.Status.Allowed = true
				return nil
			}
			return c.Create(ctx, object, options...)
		}})
		p = &imagePullPlugin{reader: kube}
		key = client.ObjectKey{Namespace: runner.Namespace, Name: "runai-argo-pull-" + string(runner.UID)}
		run = func(ctx context.Context) error {
			return p.HandleAdditionalResources(ctx, runner, workflow, nil, kube, reconcile.New())
		}
	})

	preparePersonalWorkflow := func(ctx SpecContext) *framework.Framework {
		oldKey, hadKey := os.LookupEnv(constants.RunaiAdsEncryptionKeyEnvVar)
		Expect(os.Setenv(constants.RunaiAdsEncryptionKeyEnvVar, strings.Repeat("x", 32))).To(Succeed())
		DeferCleanup(func() {
			if hadKey {
				Expect(os.Setenv(constants.RunaiAdsEncryptionKeyEnvVar, oldKey)).To(Succeed())
			} else {
				Expect(os.Unsetenv(constants.RunaiAdsEncryptionKeyEnvVar)).To(Succeed())
			}
		})
		source := "personal-source"
		destination := pcreds.DestName(runner.Name, source)
		Expect(pcreds.Set(runner, []pcreds.Cred{{SourceSecret: source}})).To(Succeed())
		Expect(unstructured.SetNestedSlice(workflow.Object, []any{map[string]any{"name": destination}}, "spec", "imagePullSecrets")).To(Succeed())
		runner.Spec.Template = runtime.RawExtension{Raw: encode(workflow)}
		block, err := aes.NewCipher([]byte(strings.Repeat("x", 32)))
		Expect(err).NotTo(HaveOccurred())
		gcm, err := cipher.NewGCMWithRandomNonce(block)
		Expect(err).NotTo(HaveOccurred())
		data := []byte(`{"auths":{}}`)
		Expect(kube.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: source, Namespace: "runai", Labels: map[string]string{constants.RunaiAssetLabel: pcreds.DockerRegistryAssetKind}},
			Data:       map[string][]byte{corev1.DockerConfigJsonKey: gcm.Seal(nil, nil, data, nil)},
		})).To(Succeed())
		personal := personalplugin.NewPlugin(kube, "runai")
		f := framework.NewFramework(framework.NewRegistry(p, personal), nil)
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, testutil.WithSSASupport(kube), reconcile.New())).To(Succeed())
		return f
	}

	newOwnedWorkflow := func(ctx SpecContext, phase string) *unstructured.Unstructured {
		current := workflow.DeepCopy()
		current.SetNamespace(runner.Namespace)
		current.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(runner, dromosv1.GroupVersion.WithKind(dromosv1.WorkloadRunnerKind))})
		Expect(unstructured.SetNestedField(current.Object, phase, "status", "phase")).To(Succeed())
		Expect(kube.Create(ctx, current)).To(Succeed())
		return current
	}

	DescribeTable("revokes terminal Workflow access after personal source deletion", func(ctx SpecContext, phase string) {
		f := preparePersonalWorkflow(ctx)
		current := newOwnedWorkflow(ctx, phase)
		Expect(kube.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "personal-source", Namespace: "runai"}})).To(Succeed())
		state := reconcile.New()
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, testutil.WithSSASupport(kube), state)).To(Succeed())
		Expect(f.RunResourcesStatus(ctx, runner, kube, state)).To(Succeed())
		Expect(state.Issues()).To(BeEmpty())
		Expect(f.RunPostPhase(ctx, runner, current, nil, kube)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.Role{}))).To(BeTrue())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	}, Entry("successful completion", "Succeeded"), Entry("application failure", "Failed"), Entry("workflow error", "Error"))

	It("revokes terminal access even when an earlier plugin fails", func(ctx SpecContext) {
		preparePersonalWorkflow(ctx)
		current := newOwnedWorkflow(ctx, "Succeeded")
		Expect(kube.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "personal-source", Namespace: "runai"}})).To(Succeed())
		reader := interceptor.NewClient(kube, interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, object client.Object, options ...client.GetOption) error {
			if object.GetObjectKind().GroupVersionKind() == workflowGVK {
				return errors.New("earlier plugin lookup failure")
			}
			return c.Get(ctx, key, object, options...)
		}})
		personal := personalplugin.NewPlugin(reader, "runai")
		f := framework.NewFramework(framework.NewRegistry(p, personal), nil)
		state := reconcile.New()
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, testutil.WithSSASupport(kube), state)).To(MatchError(ContainSubstring("failed in plugin personalcreds")))
		Expect(f.RunResourcesStatus(ctx, runner, kube, state)).To(Succeed())
		reconcile.SetControllerIssues(ctx, runner, state)
		Expect(f.RunPostPhase(ctx, runner, current, nil, kube)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.Role{}))).To(BeTrue())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	})

	DescribeTable("admits and reconciles shutdown after personal source deletion", func(ctx SpecContext, strategy string) {
		f := preparePersonalWorkflow(ctx)
		current := newOwnedWorkflow(ctx, "Running")
		Expect(kube.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "personal-source", Namespace: "runai"}})).To(Succeed())
		desired := runner.DeepCopy()
		Expect(unstructured.SetNestedField(workflow.Object, strategy, "spec", "shutdown")).To(Succeed())
		desired.Spec.Template = runtime.RawExtension{Raw: encode(workflow)}
		_, errs := f.RunValidators(ctx, runner, desired)
		Expect(errs).To(BeEmpty())
		state := reconcile.New()
		Expect(f.RunHandleAdditionalResources(ctx, desired, workflow, nil, testutil.WithSSASupport(kube), state)).To(Succeed())
		Expect(state.Issues()).To(BeEmpty())
		Expect(unstructured.SetNestedField(current.Object, strategy, "spec", "shutdown")).To(Succeed())
		Expect(kube.Update(ctx, current)).To(Succeed())
		Expect(f.RunPostPhase(ctx, desired, current, nil, kube)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	}, Entry("termination", "Terminate"), Entry("graceful stop", "Stop"))

	It("does not treat an unowned terminal Workflow as completed personal preparation", func(ctx SpecContext) {
		f := preparePersonalWorkflow(ctx)
		current := newOwnedWorkflow(ctx, "Succeeded")
		current.SetOwnerReferences(nil)
		Expect(kube.Update(ctx, current)).To(Succeed())
		Expect(kube.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "personal-source", Namespace: "runai"}})).To(Succeed())
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, testutil.WithSSASupport(kube), reconcile.New())).To(MatchError(ContainSubstring("failed to get source secret")))
	})

	It("materializes personal credentials before granting image access through the framework", func(ctx SpecContext) {
		preparePersonalWorkflow(ctx)
		destination := pcreds.DestName(runner.Name, "personal-source")
		data := []byte(`{"auths":{}}`)
		copy := &corev1.Secret{}
		Expect(kube.Get(ctx, client.ObjectKey{Namespace: runner.Namespace, Name: destination}, copy)).To(Succeed())
		Expect(copy.Type).To(Equal(corev1.SecretTypeDockerConfigJson))
		Expect(copy.Data[corev1.DockerConfigJsonKey]).To(Equal(data))
		Expect(metav1.IsControlledBy(copy, runner)).To(BeTrue())
		role := &rbacv1.Role{}
		Expect(kube.Get(ctx, key, role)).To(Succeed())
		Expect(role.Rules[0].ResourceNames).To(Equal([]string{destination}))
	})

	DescribeTable("allows shutdown after a referenced Secret disappears", func(ctx SpecContext, strategy string) {
		Expect(run(ctx)).To(Succeed())
		current := workflow.DeepCopy()
		current.SetNamespace(runner.Namespace)
		current.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(runner, dromosv1.GroupVersion.WithKind(dromosv1.WorkloadRunnerKind))})
		Expect(unstructured.SetNestedField(current.Object, "Running", "status", "phase")).To(Succeed())
		Expect(kube.Create(ctx, current)).To(Succeed())
		Expect(kube.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pull-a", Namespace: runner.Namespace}})).To(Succeed())
		Expect(unstructured.SetNestedField(workflow.Object, strategy, "spec", "shutdown")).To(Succeed())
		f := framework.NewFramework(framework.NewRegistry(p), nil)
		state := reconcile.New()
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, kube, state)).To(Succeed())
		Expect(state.PluginIssues(p)).To(BeEmpty())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.Role{}))).To(BeTrue())
	}, Entry("termination", "Terminate"), Entry("graceful stop", "Stop"))

	It("does not block shutdown on permission cleanup failure and retries cleanup", func(ctx SpecContext) {
		Expect(run(ctx)).To(Succeed())
		Expect(unstructured.SetNestedField(workflow.Object, "Terminate", "spec", "shutdown")).To(Succeed())
		cleanupFails := true
		kube = interceptor.NewClient(kube, interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, object client.Object, options ...client.DeleteOption) error {
			if _, ok := object.(*rbacv1.RoleBinding); ok && cleanupFails {
				return errors.New("temporary cleanup failure")
			}
			return c.Delete(ctx, object, options...)
		}})
		state := reconcile.New()
		Expect(p.HandleAdditionalResources(ctx, runner, workflow, nil, kube, state)).To(Succeed())
		Expect(state.PluginIssues(p)).To(HaveLen(1))
		Expect(state.PluginIssues(p)[0].IsCritical).To(BeFalse())
		Expect(kube.Get(ctx, key, &rbacv1.RoleBinding{})).To(Succeed())
		f := framework.NewFramework(framework.NewRegistry(p), nil)
		Expect(f.RunPostPhase(ctx, runner, workflow, nil, kube)).To(MatchError(ContainSubstring("temporary cleanup failure")))
		cleanupFails = false
		Expect(f.RunPostPhase(ctx, runner, workflow, nil, kube)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.Role{}))).To(BeTrue())
	})

	It("reports Ready after an authorization failure recovers and removes the obsolete plugin status", func(ctx SpecContext) {
		allowed := false
		kube = interceptor.NewClient(kube, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, object client.Object, options ...client.CreateOption) error {
			if review, ok := object.(*authorizationv1.SubjectAccessReview); ok {
				review.Status.Allowed = allowed
				return nil
			}
			return c.Create(ctx, object, options...)
		}})
		f := framework.NewFramework(framework.NewRegistry(p), nil)
		failed := reconcile.New()
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, kube, failed)).NotTo(Succeed())
		reconcile.SetControllerIssues(ctx, runner, failed)
		runner.Status.Plugins["argo-image-pull"] = &dromosv1.PluginStatus{Phase: dromosv1.PluginPhaseUnknown}
		Expect(f.RunResourcesStatus(ctx, runner, kube, failed)).To(Succeed())
		Expect(runner.Status.Plugins).NotTo(HaveKey("argo-image-pull"))
		Expect(runner.Status.Plugins[p.Name()].Phase).To(Equal(dromosv1.PluginPhaseInitializing))
		Expect(runner.Status.Plugins[p.Name()].Conditions[0].Status).To(Equal(metav1.ConditionFalse))
		allowed = true
		recovered := reconcile.New()
		Expect(f.RunHandleAdditionalResources(ctx, runner, workflow, nil, kube, recovered)).To(Succeed())
		Expect(f.RunResourcesStatus(ctx, runner, kube, recovered)).To(Succeed())
		reconcile.SetControllerIssues(ctx, runner, recovered)
		Expect(runner.Status.Plugins[p.Name()].Issues).To(BeEmpty())
		Expect(runner.Status.Plugins[p.Name()].Phase).To(Equal(dromosv1.PluginPhaseReady))
		Expect(runner.Status.Plugins[p.Name()].Conditions[0].Status).To(Equal(metav1.ConditionTrue))
	})

	It("grants only get on sorted, distinct referenced Secrets and owns both grants", func(ctx SpecContext) {
		Expect(run(ctx)).To(Succeed())
		role := &rbacv1.Role{}
		binding := &rbacv1.RoleBinding{}
		Expect(kube.Get(ctx, key, role)).To(Succeed())
		Expect(kube.Get(ctx, key, binding)).To(Succeed())
		Expect(role.Rules).To(Equal([]rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, ResourceNames: []string{"pull-a", "pull-b"}, Verbs: []string{"get"}}}))
		Expect(binding.RoleRef).To(Equal(rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: key.Name}))
		Expect(binding.Subjects).To(Equal([]rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: "argo", Name: "argo"}}))
		Expect(metav1.IsControlledBy(role, runner)).To(BeTrue())
		Expect(metav1.IsControlledBy(binding, runner)).To(BeTrue())
		version := role.ResourceVersion
		bindingVersion := binding.ResourceVersion
		Expect(run(ctx)).To(Succeed())
		Expect(kube.Get(ctx, key, role)).To(Succeed())
		Expect(kube.Get(ctx, key, binding)).To(Succeed())
		Expect(role.ResourceVersion).To(Equal(version))
		Expect(binding.ResourceVersion).To(Equal(bindingVersion))
	})

	DescribeTable("does not authorize unrelated or explicit-command workloads", func(ctx SpecContext, change func(*dromosv1.WorkloadRunner, *unstructured.Unstructured)) {
		change(runner, workflow)
		Expect(run(ctx)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.Role{}))).To(BeTrue())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	},
		Entry("unmanaged runner", func(r *dromosv1.WorkloadRunner, _ *unstructured.Unstructured) { r.Labels = nil }),
		Entry("non-native Workflow", func(_ *dromosv1.WorkloadRunner, w *unstructured.Unstructured) { w.SetLabels(nil) }),
		Entry("another GVK", func(_ *dromosv1.WorkloadRunner, w *unstructured.Unstructured) { w.SetKind("Job") }),
		Entry("no pull Secrets", func(_ *dromosv1.WorkloadRunner, w *unstructured.Unstructured) {
			unstructured.RemoveNestedField(w.Object, "spec", "imagePullSecrets")
		}),
		Entry("no wrapper marker", func(_ *dromosv1.WorkloadRunner, w *unstructured.Unstructured) {
			w.Object["spec"].(map[string]any)["templates"] = []any{map[string]any{"container": map[string]any{"image": "private"}}}
		}),
		Entry("explicit command", func(_ *dromosv1.WorkloadRunner, w *unstructured.Unstructured) {
			templates := w.Object["spec"].(map[string]any)["templates"].([]any)
			templates[0].(map[string]any)["container"].(map[string]any)["command"] = []any{"app"}
		}),
	)

	It("blocks creation until personal credential copies are materialized and only authorizes this runner's copy", func(ctx SpecContext) {
		Expect(unstructured.SetNestedSlice(workflow.Object, []any{map[string]any{"name": "personal-copy"}}, "spec", "imagePullSecrets")).To(Succeed())
		Expect(run(ctx)).NotTo(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
		secret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name: "personal-copy", Namespace: "project", Labels: map[string]string{pcreds.CopyLabel: "true"},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(runner, dromosv1.GroupVersion.WithKind(dromosv1.WorkloadRunnerKind))},
			},
			Type: corev1.SecretTypeDockerConfigJson,
		}
		Expect(kube.Create(ctx, secret)).To(Succeed())
		Expect(run(ctx)).To(Succeed())
		secret.OwnerReferences[0].UID = "another-runner"
		Expect(kube.Update(ctx, secret)).To(Succeed())
		Expect(run(ctx)).To(MatchError(ContainSubstring("not owned by this WorkloadRunner")))
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	})

	It("removes obsolete references and revokes grants when lookup is no longer needed", func(ctx SpecContext) {
		Expect(run(ctx)).To(Succeed())
		Expect(unstructured.SetNestedSlice(workflow.Object, []any{map[string]any{"name": "pull-a"}}, "spec", "imagePullSecrets")).To(Succeed())
		Expect(run(ctx)).To(Succeed())
		role := &rbacv1.Role{}
		Expect(kube.Get(ctx, key, role)).To(Succeed())
		Expect(role.Rules[0].ResourceNames).To(Equal([]string{"pull-a"}))
		unstructured.RemoveNestedField(workflow.Object, "spec", "imagePullSecrets")
		Expect(run(ctx)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, role))).To(BeTrue())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	})

	It("revokes completed Workflow access and recreates it only for a new attempt", func(ctx SpecContext) {
		Expect(run(ctx)).To(Succeed())
		current := workflow.DeepCopy()
		current.SetNamespace(runner.Namespace)
		current.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(runner, dromosv1.GroupVersion.WithKind(dromosv1.WorkloadRunnerKind))})
		Expect(unstructured.SetNestedField(current.Object, "Succeeded", "status", "phase")).To(Succeed())
		Expect(kube.Create(ctx, current)).To(Succeed())
		Expect(run(ctx)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
		Expect(run(ctx)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.Role{}))).To(BeTrue())
		Expect(kube.Delete(ctx, current)).To(Succeed())
		Expect(run(ctx)).To(Succeed())
		Expect(kube.Get(ctx, key, &rbacv1.RoleBinding{})).To(Succeed())
	})

	It("keeps separate grants for runners that share a credential", func(ctx SpecContext) {
		Expect(run(ctx)).To(Succeed())
		first := runner.DeepCopy()
		firstKey := key
		runner = runner.DeepCopy()
		runner.Name = "second"
		runner.UID = "second-uid"
		runner.ResourceVersion = ""
		Expect(kube.Create(ctx, runner)).To(Succeed())
		Expect(run(ctx)).To(Succeed())
		secondKey := client.ObjectKey{Namespace: runner.Namespace, Name: "runai-argo-pull-" + string(runner.UID)}
		runner = first
		unstructured.RemoveNestedField(workflow.Object, "spec", "imagePullSecrets")
		Expect(run(ctx)).To(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, firstKey, &rbacv1.RoleBinding{}))).To(BeTrue())
		Expect(kube.Get(ctx, secondKey, &rbacv1.RoleBinding{})).To(Succeed())
	})

	It("uses the configured controller and updates subjects when the namespace override changes", func(ctx SpecContext) {
		ns := &corev1.Namespace{}
		Expect(kube.Get(ctx, client.ObjectKey{Name: "runai"}, ns)).To(Succeed())
		ns.Annotations = map[string]string{constants.ArgoSetupControllerAnnotation: "system:serviceaccount:kubeflow:argo"}
		Expect(kube.Update(ctx, ns)).To(Succeed())
		Expect(run(ctx)).To(Succeed())
		binding := &rbacv1.RoleBinding{}
		Expect(kube.Get(ctx, key, binding)).To(Succeed())
		Expect(binding.Subjects[0].Namespace).To(Equal("kubeflow"))
		p.controllerOverride = "system:serviceaccount:custom:controller"
		Expect(run(ctx)).To(Succeed())
		Expect(kube.Get(ctx, key, binding)).To(Succeed())
		Expect(binding.Subjects[0].Name).To(Equal("controller"))
		Expect(binding.Subjects[0].Namespace).To(Equal("custom"))
		p.controllerOverride = "system:admin"
		Expect(run(ctx)).NotTo(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, binding))).To(BeTrue())
	})

	DescribeTable("rejects unsafe Secret references and revokes existing access", func(ctx SpecContext, change func(context.Context, client.Client, *unstructured.Unstructured)) {
		Expect(run(ctx)).To(Succeed())
		change(ctx, kube, workflow)
		Expect(run(ctx)).NotTo(Succeed())
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	},
		Entry("empty name cannot grant all Secrets", func(_ context.Context, _ client.Client, w *unstructured.Unstructured) {
			Expect(unstructured.SetNestedSlice(w.Object, []any{map[string]any{"name": ""}}, "spec", "imagePullSecrets")).To(Succeed())
		}),
		Entry("opaque Secret", func(ctx context.Context, k client.Client, _ *unstructured.Unstructured) {
			secret := &corev1.Secret{}
			Expect(k.Get(ctx, client.ObjectKey{Namespace: "project", Name: "pull-a"}, secret)).To(Succeed())
			secret.Type = corev1.SecretTypeOpaque
			Expect(k.Update(ctx, secret)).To(Succeed())
		}),
		Entry("missing local Secret even if another namespace has it", func(ctx context.Context, k client.Client, _ *unstructured.Unstructured) {
			secret := &corev1.Secret{}
			Expect(k.Get(ctx, client.ObjectKey{Namespace: "project", Name: "pull-a"}, secret)).To(Succeed())
			Expect(k.Delete(ctx, secret)).To(Succeed())
			Expect(k.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pull-a", Namespace: "other"}, Type: corev1.SecretTypeDockerConfigJson})).To(Succeed())
		}),
		Entry("non-project namespace", func(ctx context.Context, k client.Client, _ *unstructured.Unstructured) {
			ns := &corev1.Namespace{}
			Expect(k.Get(ctx, client.ObjectKey{Name: "project"}, ns)).To(Succeed())
			ns.Labels = nil
			Expect(k.Update(ctx, ns)).To(Succeed())
		}),
	)

	It("never adopts foreign RBAC and revokes an owned binding if its Role was replaced", func(ctx SpecContext) {
		Expect(run(ctx)).To(Succeed())
		role := &rbacv1.Role{}
		Expect(kube.Get(ctx, key, role)).To(Succeed())
		Expect(kube.Delete(ctx, role)).To(Succeed())
		foreign := &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}, Rules: []rbacv1.PolicyRule{{APIGroups: []string{"*"}, Resources: []string{"*"}, Verbs: []string{"*"}}}}
		Expect(kube.Create(ctx, foreign)).To(Succeed())
		Expect(run(ctx)).To(MatchError(ContainSubstring("not owned")))
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
		Expect(kube.Get(ctx, key, role)).To(Succeed())
		Expect(role.Rules).To(Equal(foreign.Rules))
	})

	It("does not continue when the API refuses a Role write", func(ctx SpecContext) {
		kube = interceptor.NewClient(kube, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if _, ok := o.(*rbacv1.Role); ok {
				return errors.New("injected permission failure")
			}
			return c.Create(ctx, o, opts...)
		}})
		Expect(run(ctx)).To(MatchError(ContainSubstring("injected permission failure")))
		Expect(apierrors.IsNotFound(kube.Get(ctx, key, &rbacv1.RoleBinding{}))).To(BeTrue())
	})

	It("waits for the API authorizer to observe the grant before allowing Workflow creation", func(ctx SpecContext) {
		kube = interceptor.NewClient(kube, interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, object client.Object, options ...client.CreateOption) error {
			if review, ok := object.(*authorizationv1.SubjectAccessReview); ok {
				Expect(review.Spec.User).To(Equal("system:serviceaccount:argo:argo"))
				Expect(review.Spec.ResourceAttributes).To(Equal(&authorizationv1.ResourceAttributes{Namespace: "project", Verb: "get", Resource: "secrets", Name: "pull-a"}))
				review.Status.Allowed = false
				return nil
			}
			return c.Create(ctx, object, options...)
		}})
		Expect(run(ctx)).To(MatchError(ContainSubstring("waiting for trusted Argo controller")))
		Expect(kube.Get(ctx, key, &rbacv1.RoleBinding{})).To(Succeed())
	})

	It("watches only referenced Secrets in the runner's project and reacts to controller configuration", func(ctx SpecContext) {
		requests := p.imagePullRunners(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pull-a", Namespace: "project"}})
		Expect(requests).To(HaveLen(1))
		Expect(requests[0].Name).To(Equal(runner.Name))
		Expect(p.imagePullRunners(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "unrelated", Namespace: "project"}})).To(BeEmpty())
		Expect(p.imagePullRunners(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "pull-a", Namespace: "other"}})).To(BeEmpty())
		Expect(p.imagePullRunners(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "runai"}})).To(HaveLen(1))
	})
})
