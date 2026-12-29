/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	pcreds "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/personalcreds"
	dromosv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile/issue"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	kartav1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apiserver/pkg/authentication/serviceaccount"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// Dromos runs additional-resource plugins in name order. Personal credentials
// must be materialized before their image-pull permissions can be prepared.
const imagePullPluginName = "workflow-image-pull"

type imagePullPlugin struct {
	reader             client.Reader
	controllerOverride string
}

// NewImagePullPlugin runs after personal credentials and before the Workflow is
// applied, so Argo's first image lookup can read the materialized pull Secrets.
func NewImagePullPlugin(_ context.Context, deps framework.PluginDeps) (framework.Plugin, error) {
	if deps.Client == nil {
		return nil, errors.New("argo image-pull plugin requires a reader")
	}
	return &imagePullPlugin{reader: deps.Client, controllerOverride: os.Getenv(constants.ArgoSetupTrustedControllerEnv)}, nil
}

func (p *imagePullPlugin) Name() string { return imagePullPluginName }

func (p *imagePullPlugin) HandleAdditionalResources(ctx context.Context, runner *dromosv1.WorkloadRunner,
	resource *unstructured.Unstructured, _ *kartav1.Karta, kube client.Client, state *reconcile.State,
) error {
	if err := p.reconcileImagePullAccess(ctx, runner, resource, kube); err != nil {
		critical := !workflowStopping(resource)
		err = state.AddPluginIssue(ctx, p, runner, err, critical, "prepare Argo image-pull credentials", issue.Storage)
		if critical {
			return err
		}
		// Permission cleanup is retried, but must not prevent the shutdown update.
		log.FromContext(ctx).Error(err, "Failed to clean up Argo image-pull permissions during shutdown")
	}
	return nil
}

func (p *imagePullPlugin) reconcileImagePullAccess(ctx context.Context, runner *dromosv1.WorkloadRunner,
	resource *unstructured.Unstructured, kube client.Client,
) error {
	if runner.UID == "" {
		return errors.New("argo image-pull permissions require a persisted WorkloadRunner")
	}
	key := client.ObjectKey{Namespace: runner.Namespace, Name: "runai-argo-pull-" + string(runner.UID)}
	role := &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}}
	binding := &rbacv1.RoleBinding{ObjectMeta: role.ObjectMeta}
	bindingExists, err := readOwnedImagePullResource(ctx, kube, runner, binding)
	if err != nil {
		return err
	}
	revoke := func() error {
		if !bindingExists {
			return nil
		}
		return deleteImagePullResource(ctx, kube, binding)
	}
	roleExists, err := readOwnedImagePullResource(ctx, kube, runner, role)
	if err != nil {
		return errors.Join(err, revoke())
	}
	names, err := imagePullSecretNames(runner, resource)
	if err != nil {
		return errors.Join(err, revoke())
	}
	if len(names) > 0 {
		finished, err := p.workflowFinished(ctx, runner, resource)
		if err != nil {
			return errors.Join(err, revoke())
		}
		if finished {
			names = nil
		}
	}
	if len(names) == 0 {
		if err := revoke(); err != nil {
			return err
		}
		if roleExists {
			return deleteImagePullResource(ctx, kube, role)
		}
		return nil
	}
	subject, err := p.imagePullSubject(ctx, runner, names)
	if err != nil {
		return errors.Join(err, revoke())
	}
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, ResourceNames: names, Verbs: []string{"get"}}}
	ref := rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: key.Name}
	subjects := []rbacv1.Subject{subject}
	// Revoke first when either identity or references change. A partially applied
	// update must not leave the old controller authorized for newly added Secrets.
	if bindingExists && (!apiequality.Semantic.DeepEqual(role.Rules, rules) ||
		!apiequality.Semantic.DeepEqual(binding.Subjects, subjects) || binding.RoleRef != ref) {
		if err := revoke(); err != nil {
			return err
		}
		bindingExists = false
	}
	if !roleExists || !apiequality.Semantic.DeepEqual(role.Rules, rules) {
		role.Rules = rules
		if err := controllerutil.SetControllerReference(runner, role, kube.Scheme()); err != nil {
			return fmt.Errorf("own image-pull Role: %w", err)
		}
		if roleExists {
			err = kube.Update(ctx, role)
		} else {
			err = kube.Create(ctx, role)
		}
		if err != nil {
			return fmt.Errorf("reconcile image-pull Role: %w", err)
		}
	}
	if !bindingExists {
		binding = &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}, RoleRef: ref, Subjects: subjects}
		if err := controllerutil.SetControllerReference(runner, binding, kube.Scheme()); err != nil {
			return fmt.Errorf("own image-pull RoleBinding: %w", err)
		}
		if err := kube.Create(ctx, binding); err != nil {
			return fmt.Errorf("create image-pull RoleBinding: %w", err)
		}
	}
	// RoleBinding writes and authorizer caches are asynchronous. Do not let Argo
	// fail its first lookup while the newly created grant is still propagating.
	for _, name := range names {
		review := &authorizationv1.SubjectAccessReview{Spec: authorizationv1.SubjectAccessReviewSpec{
			User:               serviceaccount.MakeUsername(subject.Namespace, subject.Name),
			Groups:             serviceaccount.MakeGroupNames(subject.Namespace),
			ResourceAttributes: &authorizationv1.ResourceAttributes{Namespace: runner.Namespace, Verb: "get", Resource: "secrets", Name: name},
		}}
		if err := kube.Create(ctx, review); err != nil {
			return fmt.Errorf("check Argo pull-secret access: %w", err)
		}
		if !review.Status.Allowed {
			return fmt.Errorf("waiting for trusted Argo controller to read pull Secret %s/%s", runner.Namespace, name)
		}
	}
	return nil
}

func (p *imagePullPlugin) workflowFinished(ctx context.Context, runner *dromosv1.WorkloadRunner, desired *unstructured.Unstructured) (bool, error) {
	current := &unstructured.Unstructured{}
	current.SetGroupVersionKind(workflowGVK)
	err := p.reader.Get(ctx, client.ObjectKey{Namespace: runner.Namespace, Name: desired.GetName()}, current)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read Workflow before granting image access: %w", err)
	}
	if !metav1.IsControlledBy(current, runner) {
		return false, errors.New("existing Workflow is not owned by this WorkloadRunner")
	}
	phase, _, err := unstructured.NestedString(current.Object, "status", "phase")
	if err != nil {
		return false, fmt.Errorf("read Workflow phase: %w", err)
	}
	return phase == "Succeeded" || phase == "Failed" || phase == "Error", nil
}

func readOwnedImagePullResource(ctx context.Context, kube client.Client, runner *dromosv1.WorkloadRunner, object client.Object) (bool, error) {
	if err := kube.Get(ctx, client.ObjectKeyFromObject(object), object); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("read image-pull RBAC: %w", err)
	}
	if !metav1.IsControlledBy(object, runner) {
		return false, fmt.Errorf("image-pull RBAC %s/%s is not owned by WorkloadRunner %s", object.GetNamespace(), object.GetName(), runner.Name)
	}
	return true, nil
}

func deleteImagePullResource(ctx context.Context, kube client.Client, object client.Object) error {
	uid := object.GetUID()
	if err := kube.Delete(ctx, object, client.Preconditions{UID: &uid}); client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("delete image-pull RBAC: %w", err)
	}
	return nil
}

func imagePullSecretNames(runner *dromosv1.WorkloadRunner, resource *unstructured.Unstructured) ([]string, error) {
	// Only the platform-delivered native Workflow path can delegate credential
	// access. Watching an arbitrary Argo Workflow must never authorize its Secrets.
	if runner.Labels[commonconstants.ControlPlaneManagedLabel] != "true" || resource.GroupVersionKind() != workflowGVK ||
		resource.GetLabels()[commonconstants.ConvertedFromNativeLabel] != "true" {
		return nil, nil
	}
	if workflowStopping(resource) {
		return nil, nil
	}

	templates, _, err := unstructured.NestedSlice(resource.Object, "spec", "templates")
	if err != nil {
		return nil, fmt.Errorf("read Workflow templates: %w", err)
	}
	deferred := false
	for _, value := range templates {
		template, ok := value.(map[string]any)
		if !ok {
			return nil, errors.New("invalid Workflow template")
		}
		marker, _, err := unstructured.NestedString(template, "metadata", "labels", constants.WorkflowTaskWrapperLabel)
		if err != nil {
			return nil, fmt.Errorf("read Workflow wrapper label: %w", err)
		}
		container, found, err := unstructured.NestedMap(template, "container")
		if err != nil {
			return nil, fmt.Errorf("read Workflow container: %w", err)
		}
		command, _, err := unstructured.NestedStringSlice(container, "command")
		if err != nil {
			return nil, fmt.Errorf("read Workflow command: %w", err)
		}
		deferred = deferred || (found && marker == "true" && len(command) == 0)
	}
	if !deferred {
		return nil, nil
	}
	secrets, _, err := unstructured.NestedSlice(resource.Object, "spec", "imagePullSecrets")
	if err != nil {
		return nil, fmt.Errorf("read Workflow pull Secrets: %w", err)
	}
	names := datastructs.NewSet[string]()
	for _, value := range secrets {
		ref, ok := value.(map[string]any)
		if !ok {
			return nil, errors.New("invalid Workflow pull Secret reference")
		}
		name, _, err := unstructured.NestedString(ref, "name")
		if err != nil || name == "" || len(validation.IsDNS1123Subdomain(name)) != 0 {
			return nil, errors.New("workflow pull Secret must have a valid nonempty name")
		}
		names.Add(name)
	}
	result := names.Keys()
	slices.Sort(result)
	return result, nil
}

func (p *imagePullPlugin) imagePullSubject(ctx context.Context, runner *dromosv1.WorkloadRunner, names []string) (rbacv1.Subject, error) {
	namespace := &corev1.Namespace{}
	if err := p.reader.Get(ctx, client.ObjectKey{Name: runner.Namespace}, namespace); err != nil {
		return rbacv1.Subject{}, fmt.Errorf("read Workflow namespace: %w", err)
	}
	if runner.Namespace == constants.NamespaceRunAi || namespace.Labels[constants.RunaiQueueLabel] == "" {
		return rbacv1.Subject{}, errors.New("argo image-pull permissions require a Run:ai project namespace")
	}
	for _, name := range names {
		secret := &corev1.Secret{}
		if err := p.reader.Get(ctx, client.ObjectKey{Namespace: runner.Namespace, Name: name}, secret); err != nil {
			return rbacv1.Subject{}, fmt.Errorf("read Workflow pull Secret %s: %w", name, err)
		}
		if secret.Type != corev1.SecretTypeDockerConfigJson && secret.Type != corev1.SecretTypeDockercfg {
			return rbacv1.Subject{}, fmt.Errorf("workflow pull Secret %s is not a registry credential", name)
		}
		owner := metav1.GetControllerOf(secret)
		if (secret.Labels[pcreds.CopyLabel] == "true" || (owner != nil && owner.Kind == dromosv1.WorkloadRunnerKind)) && !metav1.IsControlledBy(secret, runner) {
			return rbacv1.Subject{}, fmt.Errorf("workflow pull Secret %s is not owned by this WorkloadRunner", name)
		}
	}
	username, err := trustedControllerUsername(ctx, p.reader, p.controllerOverride)
	if err != nil {
		return rbacv1.Subject{}, err
	}
	namespaceName, name, err := serviceaccount.SplitUsername(username)
	if err != nil {
		return rbacv1.Subject{}, fmt.Errorf("trusted Argo controller must be a ServiceAccount: %w", err)
	}
	return rbacv1.Subject{Kind: rbacv1.ServiceAccountKind, Namespace: namespaceName, Name: name}, nil
}

func workflowStopping(resource *unstructured.Unstructured) bool {
	if resource.GroupVersionKind() != workflowGVK {
		return false
	}
	shutdown, _, err := unstructured.NestedString(resource.Object, "spec", "shutdown")
	return err == nil && (shutdown == "Terminate" || shutdown == "Stop")
}

// Cleanup must also run when an earlier preparation plugin failed. Retrying
// after the spec update keeps credential failures from blocking shutdown.
func (p *imagePullPlugin) HandlePostPhase(ctx context.Context, runner *dromosv1.WorkloadRunner,
	resource *unstructured.Unstructured, _ *kartav1.Karta, kube client.Client,
) error {
	if resource.GroupVersionKind() != workflowGVK {
		return nil
	}
	if !workflowStopping(resource) {
		finished, err := p.workflowFinished(ctx, runner, resource)
		if err != nil {
			return err
		}
		if !finished {
			return nil
		}
	}
	return p.reconcileImagePullAccess(ctx, runner, resource, kube)
}

var _ framework.PostPhasePlugin = &imagePullPlugin{}

var _ framework.AdditionalResourcePlugin = &imagePullPlugin{}
