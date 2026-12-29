/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

var _ = Describe("Workflow image-pull permissions against the API server", func() {
	It("uses the chart's bounded controller permissions and revokes Argo access on completion", func(ctx SpecContext) {
		if os.Getenv("KUBEBUILDER_ASSETS") == "" {
			Skip("requires the service envtest target's Kubernetes binaries")
		}
		environment := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "..", "..", "dromos", "config", "crd", "bases")}, ErrorIfCRDPathMissing: true}
		environment.ControlPlane.GetAPIServer().Configure().Set("authorization-mode", "RBAC")
		cfg, err := environment.Start()
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(environment.Stop()).To(Succeed()) })
		scheme := runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(rbacv1.AddToScheme(scheme)).To(Succeed())
		Expect(authorizationv1.AddToScheme(scheme)).To(Succeed())
		Expect(apiextensionsv1.AddToScheme(scheme)).To(Succeed())
		Expect(dromosv1.AddToScheme(scheme)).To(Succeed())
		admin, err := client.New(cfg, client.Options{Scheme: scheme})
		Expect(err).NotTo(HaveOccurred())
		for _, name := range []string{"runai", "argo", "project"} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{constants.RunaiQueueLabel: "project"}}})).To(Succeed())
		}
		chart, err := os.Open(filepath.Join("..", "..", "..", "runai-chart", "templates", "clusterroles", "anyworkload-controller.yaml"))
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(chart.Close()).To(Succeed()) })
		decoder := yaml.NewYAMLOrJSONDecoder(chart, 4096)
		for {
			object := &unstructured.Unstructured{}
			err = decoder.Decode(&object.Object)
			if err == io.EOF {
				break
			}
			Expect(err).NotTo(HaveOccurred())
			if object.GetKind() == "ClusterRole" && (object.GetName() == "runai-anyworkload-controller" || object.GetName() == "runai-anyworkload-controller-project") {
				Expect(admin.Create(ctx, object)).To(Succeed())
			}
		}
		for namespace, name := range map[string]string{"runai": "anyworkload-controller", "argo": "argo"} {
			Expect(admin.Create(ctx, &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace}})).To(Succeed())
		}
		subject := []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: "runai", Name: "anyworkload-controller"}}
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: "controller"},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "runai-anyworkload-controller"},
			Subjects:   subject})).To(Succeed())
		Expect(admin.Create(ctx, &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: "controller", Namespace: "project"},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "runai-anyworkload-controller-project"},
			Subjects:   subject})).To(Succeed())
		crd := &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "workflows.argoproj.io"}, Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: "argoproj.io", Names: apiextensionsv1.CustomResourceDefinitionNames{Plural: "workflows", Singular: "workflow", Kind: "Workflow", ListKind: "WorkflowList"}, Scope: apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{
				Name: "v1alpha1", Served: true, Storage: true,
				Schema: &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{Type: "object", XPreserveUnknownFields: ptr.To(true)}}}},
		}}
		Expect(admin.Create(ctx, crd)).To(Succeed())
		for _, name := range []string{"pull-secret", "unrelated"} {
			Expect(admin.Create(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "project"},
				Type:       corev1.SecretTypeDockerConfigJson,
				Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)}})).To(Succeed())
		}
		workflow := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
			"metadata": map[string]any{"name": "workflow", "labels": map[string]any{commonconstants.ConvertedFromNativeLabel: "true"}}, "spec": map[string]any{
				"imagePullSecrets": []any{map[string]any{"name": "pull-secret"}},
				"templates": []any{map[string]any{"metadata": map[string]any{"labels": map[string]any{constants.WorkflowTaskWrapperLabel: "true"}},
					"container": map[string]any{"image": "registry.example.com/private"}}},
			}}}
		runner := &dromosv1.WorkloadRunner{
			ObjectMeta: metav1.ObjectMeta{Name: "workflow", Namespace: "project", Labels: map[string]string{commonconstants.ControlPlaneManagedLabel: "true"}},
			Spec:       dromosv1.WorkloadRunnerSpec{Template: runtime.RawExtension{Raw: encode(workflow)}}}
		Expect(admin.Create(ctx, runner)).To(Succeed())
		controllerConfig := rest.CopyConfig(cfg)
		controllerConfig.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:runai:anyworkload-controller"}
		controller, err := client.New(controllerConfig, client.Options{Scheme: scheme})
		Expect(err).NotTo(HaveOccurred())
		p := &imagePullPlugin{reader: controller}
		Eventually(func() error {
			return p.HandleAdditionalResources(ctx, runner, workflow, nil, controller, reconcile.New())
		}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
		canRead := func(secret string) bool {
			review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
				User:               "system:serviceaccount:argo:argo",
				ResourceAttributes: &authorizationv1.ResourceAttributes{Namespace: "project", Verb: "get", Resource: "secrets", Name: secret}}}
			Expect(admin.Create(ctx, review)).To(Succeed())
			return review.Status.Allowed
		}
		Expect(canRead("pull-secret")).To(BeTrue())
		Expect(canRead("unrelated")).To(BeFalse())
		// The Argo resource is applied only after the additional-resource plugin succeeds.
		workflow.SetNamespace("project")
		workflow.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(runner, dromosv1.GroupVersion.WithKind(dromosv1.WorkloadRunnerKind))})
		Expect(unstructured.SetNestedField(workflow.Object, "Succeeded", "status", "phase")).To(Succeed())
		Expect(admin.Create(ctx, workflow)).To(Succeed())
		Expect(p.HandleAdditionalResources(ctx, runner, workflow, nil, controller, reconcile.New())).To(Succeed())
		Eventually(func() bool { return canRead("pull-secret") }, 10*time.Second, 100*time.Millisecond).Should(BeFalse())
	})
})
