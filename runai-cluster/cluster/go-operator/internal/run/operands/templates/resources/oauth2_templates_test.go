/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/templates"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/templates/resources/configmaps"
	cu "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/controller-utils"
	kcfake "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client/fake"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	// ClusterWideResourceLabel - customer-owned secret that
	//          needs to be replicated to all the projects in the cluster
	ClusterWideResourceLabel = "run.ai/cluster-wide"
	ConfigMapName            = "runai-oauth2-proxy-templates"
	TemplateKey              = "error.html"
)

type oauth2TemplatesFixture struct {
	ctx         context.Context
	runaiConfig runv1.RunaiConfig
	k8s         client.Client
	resource    *configmaps.OAuth2Templates
}

func newOAuth2TemplatesFixture(t *testing.T) *oauth2TemplatesFixture {
	t.Helper()
	f := &oauth2TemplatesFixture{ctx: context.Background()}
	f.runaiConfig = runv1.RunaiConfig{
		TypeMeta:   metav1.TypeMeta{APIVersion: runv1.GroupVersion.String(), Kind: runv1.RunaiConfigKind},
		ObjectMeta: metav1.ObjectMeta{Name: "runai", Namespace: "operator-namespace", UID: "owner"},
	}
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, runv1.AddToScheme(scheme))
	f.k8s = fake.NewClientBuilder().WithScheme(scheme).Build()
	f.resource = configmaps.NewOAuth2Templates("templates", f.k8s, f.runaiConfig)
	return f
}

func (f *oauth2TemplatesFixture) controllerReference() metav1.OwnerReference {
	return *metav1.NewControllerRef(&f.runaiConfig, runv1.GroupVersion.WithKind(runv1.RunaiConfigKind))
}

func (f *oauth2TemplatesFixture) reconcile(ownResources bool) error {
	cluster := &runv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: runv1.ClusterName, UID: "cluster-owner"}}
	return cu.CreateOrUpdateResources(f.k8s, f.ctx, []operands.Resource{f.resource}, &f.runaiConfig, cluster, ownResources)
}

func TestOAuth2TemplatesConfigMap(t *testing.T) {
	t.Run("registers a cluster-wide source with the Run:ai error page in the operator namespace", func(t *testing.T) {
		f := newOAuth2TemplatesFixture(t)
		operand := templates.Operand(kcfake.New(f.k8s, f.k8s, nil), f.runaiConfig)
		var registered *configmaps.OAuth2Templates
		for _, candidate := range operand.Resources() {
			if templateResource, ok := candidate.(*configmaps.OAuth2Templates); ok {
				registered = templateResource
			}
		}
		require.NotNil(t, registered)

		obj, err := registered.Object(f.ctx)
		require.NoError(t, err)
		configMap := obj.(*corev1.ConfigMap)
		assert.Equal(t, ConfigMapName, configMap.Name)
		assert.Equal(t, f.runaiConfig.Namespace, configMap.Namespace)
		assert.Equal(t, "true", configMap.Labels[ClusterWideResourceLabel])
		require.Len(t, configMap.Data, 1)
		assert.Contains(t, configMap.Data[TemplateKey], "Sorry, we can't let you see this page.")
	})

	t.Run("repairs template content and the replication label while preserving metadata", func(t *testing.T) {
		f := newOAuth2TemplatesFixture(t)
		obj, err := f.resource.Object(f.ctx)
		require.NoError(t, err)
		expectedData := obj.(*corev1.ConfigMap).Data
		existing := obj.(*corev1.ConfigMap).DeepCopy()
		existing.UID = "existing-configmap"
		existing.Labels = map[string]string{"custom-label": "preserved", ClusterWideResourceLabel: "false"}
		existing.Annotations = map[string]string{"custom-annotation": "preserved"}
		existing.OwnerReferences = []metav1.OwnerReference{f.controllerReference()}
		existing.BinaryData = map[string][]byte{TemplateKey: []byte("outdated page")}
		existing.Data = nil
		require.NoError(t, f.k8s.Create(f.ctx, existing))

		obj, err = f.resource.Object(f.ctx)
		require.NoError(t, err)
		actual := obj.(*corev1.ConfigMap)
		assert.Equal(t, expectedData, actual.Data)
		assert.Nil(t, actual.BinaryData)
		assert.Equal(t, "true", actual.Labels[ClusterWideResourceLabel])
		assert.Equal(t, "preserved", actual.Labels["custom-label"])
		assert.Equal(t, existing.Annotations, actual.Annotations)
		assert.Equal(t, existing.OwnerReferences, actual.OwnerReferences)
		assert.Equal(t, existing.UID, actual.UID)
		assert.Equal(t, existing.ResourceVersion, actual.ResourceVersion)
	})

	for _, ownResources := range []bool{true, false} {
		t.Run(fmt.Sprintf("with ownResources=%t", ownResources), func(t *testing.T) {
			t.Run("leaves a foreign ConfigMap unchanged", func(t *testing.T) {
				for _, tc := range []struct {
					name   string
					change func(f *oauth2TemplatesFixture, cm *corev1.ConfigMap)
				}{
					{"foreign controller", func(f *oauth2TemplatesFixture, cm *corev1.ConfigMap) {
						owner := f.controllerReference()
						owner.APIVersion = "apps/v1"
						owner.Kind = "Deployment"
						owner.Name = "other-controller"
						owner.UID = "other-owner"
						cm.OwnerReferences = []metav1.OwnerReference{owner}
					}},
					{"different controller UID", func(f *oauth2TemplatesFixture, cm *corev1.ConfigMap) {
						owner := f.controllerReference()
						owner.UID = "previous-owner"
						cm.OwnerReferences = []metav1.OwnerReference{owner}
					}},
					{"different annotated owner", func(_ *oauth2TemplatesFixture, cm *corev1.ConfigMap) {
						cm.Annotations = map[string]string{runv1.NamespacedNameAnnotation: "other-namespace/runai"}
					}},
					{"different annotated owner type", func(_ *oauth2TemplatesFixture, cm *corev1.ConfigMap) {
						cm.Annotations = map[string]string{runv1.TypeAnnotation: "OtherController.run.ai"}
					}},
				} {
					t.Run(tc.name, func(t *testing.T) {
						f := newOAuth2TemplatesFixture(t)
						existing := &corev1.ConfigMap{
							ObjectMeta: metav1.ObjectMeta{
								Name: ConfigMapName, Namespace: f.runaiConfig.Namespace,
								Labels: map[string]string{"custom-label": "preserved"},
							},
							Data:       map[string]string{"legacy": "preserved"},
							BinaryData: map[string][]byte{TemplateKey: []byte("existing page")},
						}
						tc.change(f, existing)
						require.NoError(t, f.k8s.Create(f.ctx, existing))
						before := existing.DeepCopy()

						require.Error(t, f.reconcile(ownResources))

						actual := &corev1.ConfigMap{}
						require.NoError(t, f.k8s.Get(f.ctx, client.ObjectKeyFromObject(existing), actual))
						assert.Equal(t, before, actual)
					})
				}
			})

			t.Run("repairs an eligible ConfigMap", func(t *testing.T) {
				for _, tc := range []struct {
					name   string
					change func(f *oauth2TemplatesFixture, cm *corev1.ConfigMap)
				}{
					{"unowned legacy source", func(*oauth2TemplatesFixture, *corev1.ConfigMap) {}},
					{"current RunaiConfig controller and non-controller Cluster owner", func(f *oauth2TemplatesFixture, cm *corev1.ConfigMap) {
						cm.OwnerReferences = []metav1.OwnerReference{
							f.controllerReference(),
							{APIVersion: runv1.GroupVersion.String(), Kind: runv1.ClusterKind, Name: runv1.ClusterName, UID: "cluster-owner"},
						}
					}},
					{"matching remote ownership annotations", func(f *oauth2TemplatesFixture, cm *corev1.ConfigMap) {
						cm.Annotations = map[string]string{
							runv1.NamespacedNameAnnotation: client.ObjectKeyFromObject(&f.runaiConfig).String(),
							runv1.TypeAnnotation:           runv1.GroupVersion.WithKind(runv1.RunaiConfigKind).GroupKind().String(),
						}
					}},
				} {
					t.Run(tc.name, func(t *testing.T) {
						f := newOAuth2TemplatesFixture(t)
						obj, err := f.resource.Object(f.ctx)
						require.NoError(t, err)
						existing := obj.(*corev1.ConfigMap)
						expectedData := existing.Data
						existing.Data = nil
						existing.BinaryData = map[string][]byte{TemplateKey: []byte("outdated page")}
						existing.Labels = map[string]string{ClusterWideResourceLabel: "false"}
						tc.change(f, existing)
						require.NoError(t, f.k8s.Create(f.ctx, existing))

						require.NoError(t, f.reconcile(ownResources))

						actual := &corev1.ConfigMap{}
						require.NoError(t, f.k8s.Get(f.ctx, client.ObjectKeyFromObject(existing), actual))
						assert.Equal(t, expectedData, actual.Data)
						assert.Nil(t, actual.BinaryData)
						assert.Equal(t, "true", actual.Labels[ClusterWideResourceLabel])
						assert.NoError(t, f.resource.Status(f.ctx))
					})
				}
			})
		})
	}

	t.Run("reports a missing source as not ready", func(t *testing.T) {
		f := newOAuth2TemplatesFixture(t)
		assert.True(t, kerrors.IsNotFound(f.resource.Status(f.ctx)))
	})

	t.Run("checks the live source before reporting ready", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			change func(*corev1.ConfigMap)
			ready  bool
		}{
			{"current template and replication label", func(*corev1.ConfigMap) {}, true},
			{"outdated template", func(cm *corev1.ConfigMap) { cm.Data[TemplateKey] = "old page" }, false},
			{"missing template", func(cm *corev1.ConfigMap) { cm.Data = nil }, false},
			{"missing replication label", func(cm *corev1.ConfigMap) { cm.Labels = nil }, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f := newOAuth2TemplatesFixture(t)
				obj, err := f.resource.Object(f.ctx)
				require.NoError(t, err)
				configMap := obj.(*corev1.ConfigMap)
				tc.change(configMap)
				require.NoError(t, f.k8s.Create(f.ctx, configMap))
				if tc.ready {
					assert.NoError(t, f.resource.Status(f.ctx))
				} else {
					assert.Error(t, f.resource.Status(f.ctx))
				}
			})
		}
	})

	t.Run("preserves API errors from object construction and status", func(t *testing.T) {
		f := newOAuth2TemplatesFixture(t)
		readErr := errors.New("API unavailable")
		k8s := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return readErr
			},
		}).Build()
		resource := configmaps.NewOAuth2Templates("templates", k8s, f.runaiConfig)
		_, err := resource.Object(f.ctx)
		assert.True(t, errors.Is(err, readErr))
		assert.True(t, errors.Is(resource.Status(f.ctx), readErr))
	})
}
