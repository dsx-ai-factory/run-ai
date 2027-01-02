/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestInitCADeployment(t *testing.T) {
	t.Run("enables leader election without legacy controller flags", func(t *testing.T) {
		assert.Equal(t, []string{"--leader-elect"}, handleDeploymentArgs())
	})

	securityTests := []struct {
		name          string
		flavor        runv1internal.KubernetesFlavor
		wantRunAsUser *int64
	}{
		{
			name:          "Kubernetes",
			flavor:        runv1internal.KubernetesFlavorVanilla,
			wantRunAsUser: ptr.To[int64](10000),
		},
		{
			name:   "OpenShift",
			flavor: runv1internal.KubernetesFlavorOpenShift,
		},
	}

	for _, tt := range securityTests {
		t.Run("hardens the init-ca container on "+tt.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			require.NoError(t, appsv1.AddToScheme(scheme))
			require.NoError(t, runv1.AddToScheme(scheme))
			reader := fake.NewClientBuilder().WithScheme(scheme).Build()
			runaiConfig := &runv1.RunaiConfig{}
			runaiConfig.SetDefaultsWhereNeeded()
			runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = tt.flavor

			resource, err := DeploymentForRunaiConfig(context.Background(), reader, runaiConfig)

			require.NoError(t, err)
			deployment := resource.(*appsv1.Deployment)
			assert.Equal(t, ptr.To(true), deployment.Spec.Template.Spec.AutomountServiceAccountToken)
			assert.Equal(t, &corev1.SecurityContext{
				AllowPrivilegeEscalation: ptr.To(false),
				Capabilities: &corev1.Capabilities{
					Drop: []corev1.Capability{"ALL"},
				},
				ReadOnlyRootFilesystem: ptr.To(true),
				RunAsNonRoot:           ptr.To(true),
				RunAsUser:              tt.wantRunAsUser,
				SeccompProfile: &corev1.SeccompProfile{
					Type: corev1.SeccompProfileTypeRuntimeDefault,
				},
			}, deployment.Spec.Template.Spec.Containers[0].SecurityContext)
		})
	}
}
