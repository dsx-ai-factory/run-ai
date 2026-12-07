/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argosetup

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	anyworkloadcontroller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/anyworkload-controller"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	registrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

const projectNamespace = "runai-argo-test"

func testCluster(t *testing.T) (client.Client, *rest.Config) {
	t.Helper()
	assets := os.Getenv("KUBEBUILDER_ASSETS")
	if assets == "" {
		t.Skip("KUBEBUILDER_ASSETS is required for API-server-backed admission testing")
	}
	environment := &envtest.Environment{BinaryAssetsDirectory: assets}
	config, err := environment.Start()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, environment.Stop()) })
	admin, err := client.New(config, client.Options{})
	require.NoError(t, err)
	return admin, config
}

func TestArgoAdmissionUpgradeAndDisableOnWorkloadCluster(t *testing.T) {
	ctx := context.Background()
	management, _ := testCluster(t)
	workload, _ := testCluster(t)
	for _, name := range []string{"runai", projectNamespace} {
		require.NoError(t, workload.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}))
	}
	config := &runv1.RunaiConfig{ObjectMeta: metav1.ObjectMeta{Namespace: "runai"}}
	config.SetDefaultsWhereNeeded()
	config.Spec.Internal.Global.Platform.KubernetesFlavor = runv1internal.KubernetesFlavorOpenShift
	config.Spec.InitCA.Enabled = ptr.To(false)
	oldValidation := validatingWebhook(config.Namespace)
	oldValidation.Webhooks[1].ClientConfig.Service.Path = ptr.To("/validate-argo-setup-resource-v2")
	oldMutation := mutatingWebhook(config.Namespace, oldValidation.Webhooks[0])
	oldMutation.Webhooks = oldMutation.Webhooks[:1]
	require.NoError(t, workload.Create(ctx, oldValidation))
	require.NoError(t, workload.Create(ctx, oldMutation))
	assertAdmissionReady(t, workload, config.Namespace, false)

	resources, err := resourcesForConfig(ctx, workload, config)
	require.NoError(t, err)
	for _, resource := range resources {
		require.True(t, resource.Enabled)
		require.Equal(t, "true", resource.Object.GetAnnotations()[injectServiceCA])
	}
	validation := resources[0].Object.(*registrationv1.ValidatingWebhookConfiguration)
	mutation := resources[1].Object.(*registrationv1.MutatingWebhookConfiguration)
	validation.ResourceVersion = oldValidation.ResourceVersion
	mutation.ResourceVersion = oldMutation.ResourceVersion
	require.NoError(t, workload.Update(ctx, validation))
	require.NoError(t, workload.Update(ctx, mutation))
	assertAdmissionReady(t, workload, config.Namespace, false)
	assertAdmissionReady(t, management, config.Namespace, false)

	tlsServer := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(tlsServer.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tlsServer.Certificate().Raw})
	setCABundles(validation, mutation, ca, ca)
	require.NoError(t, workload.Update(ctx, validation))
	require.NoError(t, workload.Update(ctx, mutation))
	assertAdmissionReady(t, workload, config.Namespace, true)
	resources, err = resourcesForConfig(ctx, workload, config)
	require.NoError(t, err)
	require.Equal(t, ca, resources[1].Object.(*registrationv1.MutatingWebhookConfiguration).Webhooks[1].ClientConfig.CABundle)

	role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: constants.ArgoWorkflowRole}}
	require.NoError(t, workload.Create(ctx, role))
	binding := grantBinding(constants.ArgoWorkflowRole, constants.ArgoWorkflowRole, "default")
	binding.Finalizers = []string{"run.ai/test-hold"}
	require.NoError(t, workload.Create(ctx, binding))
	template := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "project-controller-rolebindings-plugin", Namespace: config.Namespace},
		Data:       map[string]string{constants.ArgoWorkflowRole + ".yaml": "test binding"},
	}
	require.NoError(t, workload.Create(ctx, template))
	config.Spec.AnyworkloadController.Enabled = ptr.To(false)
	workloadClient := kc.New(workload, workload, nil)
	assertResourcesEnabled(t, management, config, false)
	assertResourcesEnabled(t, workload, config, true)
	require.True(t, anyworkloadcontroller.Operand(ctx, workloadClient, config).Enabled())
	require.NoError(t, workload.Delete(ctx, template))
	require.NoError(t, workload.Delete(ctx, binding))
	require.NoError(t, workload.Get(ctx, client.ObjectKeyFromObject(binding), binding))
	require.NotNil(t, binding.DeletionTimestamp)
	assertResourcesEnabled(t, workload, config, true)
	binding.Finalizers = nil
	require.NoError(t, workload.Update(ctx, binding))
	require.Eventually(t, func() bool {
		return errors.IsNotFound(workload.Get(ctx, client.ObjectKeyFromObject(binding), binding))
	}, 5*time.Second, 100*time.Millisecond)
	require.NoError(t, workload.Create(ctx, grantBinding(constants.ArgoWorkflowRole, "unrelated", "dedicated")))
	resources = assertResourcesEnabled(t, workload, config, false)
	require.NoError(t, workload.Delete(ctx, resources[0].Object))
	require.True(t, anyworkloadcontroller.Operand(ctx, workloadClient, config).Enabled())
	require.NoError(t, workload.Delete(ctx, resources[1].Object))
	assertAdmissionReady(t, workload, config.Namespace, false)
	require.False(t, anyworkloadcontroller.Operand(ctx, workloadClient, config).Enabled())

	config.Spec.Internal.Global.Platform.KubernetesFlavor = ""
	config.Spec.AnyworkloadController.Enabled = ptr.To(true)
	_, err = resourcesForConfig(ctx, workload, config)
	require.ErrorContains(t, err, "get AnyWorkload webhook certificate")
	require.NoError(t, workload.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: servingSecretName, Namespace: config.Namespace},
		Data:       map[string][]byte{corev1.TLSCertKey: ca},
	}))
	for _, resource := range assertResourcesEnabled(t, workload, config, true) {
		require.Empty(t, resource.Object.GetAnnotations()[injectServiceCA])
		require.NoError(t, workload.Create(ctx, resource.Object))
	}
	assertAdmissionReady(t, workload, config.Namespace, true)
}

func TestArgoResourceWebhookPreservesIndependentRBAC(t *testing.T) {
	ctx := context.Background()
	admin, config := testCluster(t)
	require.NoError(t, admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name: projectNamespace, Labels: map[string]string{constants.RunaiQueueLabel: "test-queue"},
	}}))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var review admissionv1.AdmissionReview
		if err := json.NewDecoder(req.Body).Decode(&review); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		review.Response = &admissionv1.AdmissionResponse{UID: review.Request.UID, Result: &metav1.Status{
			Code: http.StatusForbidden, Status: metav1.StatusFailure, Reason: metav1.StatusReasonForbidden, Message: "Argo scope check",
		}}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(review); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	registration := validatingWebhook("runai")
	registration.Webhooks = registration.Webhooks[1:]
	registration.Webhooks[0].ClientConfig = registrationv1.WebhookClientConfig{
		URL: &server.URL, CABundle: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}),
	}
	require.NoError(t, admin.Create(ctx, registration))
	writer := &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: "independent-service-writer"},
		Rules:      []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"services"}, Verbs: []string{"create"}}},
	}
	require.NoError(t, admin.Create(ctx, writer))
	require.NoError(t, admin.Create(ctx, grantBinding(writer.Name, writer.Name, "default")))
	scoped := rest.CopyConfig(config)
	scoped.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:" + projectNamespace + ":default"}
	caller, err := client.New(scoped, client.Options{})
	require.NoError(t, err)
	createService := func() error {
		return caller.Create(ctx, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "service", Namespace: projectNamespace},
			Spec: corev1.ServiceSpec{ClusterIP: corev1.ClusterIPNone, Ports: []corev1.ServicePort{{Port: 8080}}}}, client.DryRunAll)
	}
	var lastError error
	require.Eventually(t, func() bool { lastError = createService(); return lastError == nil }, 10*time.Second, 100*time.Millisecond)
	marker := &rbacv1.ClusterRole{
		ObjectMeta: metav1.ObjectMeta{Name: constants.ArgoWorkflowRole},
		Rules:      []rbacv1.PolicyRule{{APIGroups: []string{"run.ai"}, Resources: []string{constants.ArgoSetupPermissionResource}, Verbs: []string{"use"}}},
	}
	require.NoError(t, admin.Create(ctx, marker))
	binding := grantBinding(marker.Name, marker.Name, "default")
	require.NoError(t, admin.Create(ctx, binding))
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		lastError = createService()
		if errors.IsForbidden(lastError) && strings.Contains(lastError.Error(), "Argo scope check") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	require.ErrorContains(t, lastError, "Argo scope check")
	require.True(t, errors.IsForbidden(lastError))
	require.NoError(t, admin.Delete(ctx, binding))
	require.Eventually(t, func() bool { return createService() == nil }, 10*time.Second, 100*time.Millisecond)
}

func grantBinding(name, role, subject string) *rbacv1.RoleBinding {
	return &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: projectNamespace},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role},
		Subjects:   []rbacv1.Subject{{Kind: "ServiceAccount", Name: subject, Namespace: projectNamespace}},
	}
}

func assertResourcesEnabled(t *testing.T, workload client.Reader, config *runv1.RunaiConfig, enabled bool) []operands.ResourceOld {
	t.Helper()
	resources, err := resourcesForConfig(context.Background(), workload, config)
	require.NoError(t, err)
	require.Len(t, resources, 2)
	for _, resource := range resources {
		require.Equal(t, enabled, resource.Enabled)
	}
	return resources
}

func assertAdmissionReady(t *testing.T, workload client.Reader, namespace string, want bool) {
	t.Helper()
	ready, err := utils.ArgoSetupAdmissionReady(context.Background(), workload, namespace)
	require.NoError(t, err)
	require.Equal(t, want, ready)
}
