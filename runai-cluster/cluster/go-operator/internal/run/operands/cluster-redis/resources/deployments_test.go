/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	runaiv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDeployment(t *testing.T) {
	beforeEach := func(t *testing.T) {
		t.Setenv("IMG_THIRD_PARTY_VALKEY_REGISTRY", "docker.io")
		t.Setenv("IMG_THIRD_PARTY_VALKEY_REPOSITORY", "valkey/valkey")
		t.Setenv("IMG_THIRD_PARTY_VALKEY_TAG", "9.0.4")
	}

	buildDeployment := func(t *testing.T) *appsv1.Deployment {
		runaiConfig := utils.GetDefaultRunaiConfig()
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
		resource := NewDeploymentResource("cluster-redis", fakeClient, runaiConfig)
		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		return obj.(*appsv1.Deployment)
	}

	t.Run("should use the official valkey image from RunaiConfig defaults", func(t *testing.T) {
		beforeEach(t)
		deployment := buildDeployment(t)
		assert.Equal(t, "docker.io/valkey/valkey:9.0.4", deployment.Spec.Template.Spec.Containers[0].Image)
	})

	t.Run("should start valkey-server with the mounted config file", func(t *testing.T) {
		beforeEach(t)
		deployment := buildDeployment(t)
		container := deployment.Spec.Template.Spec.Containers[0]
		assert.Equal(t, []string{"valkey-server"}, container.Command)
		assert.Equal(t, []string{"/usr/local/etc/valkey/valkey.conf"}, container.Args)
	})

	t.Run("should mount valkey config from the cluster-redis secret", func(t *testing.T) {
		beforeEach(t)
		deployment := buildDeployment(t)
		container := deployment.Spec.Template.Spec.Containers[0]
		assert.Empty(t, container.Env)
		assert.ElementsMatch(t, []v1.VolumeMount{
			{Name: "valkey-config", MountPath: "/usr/local/etc/valkey"},
			{Name: "valkey-data", MountPath: "/data"},
		}, container.VolumeMounts)
		assert.ElementsMatch(t, []v1.Volume{
			{
				Name: "valkey-config",
				VolumeSource: v1.VolumeSource{
					Secret: &v1.SecretVolumeSource{
						SecretName: DeploymentName,
						Items:      []v1.KeyToPath{{Key: valkeyConfFileName, Path: valkeyConfFileName}},
					},
				},
			},
			{
				Name: "valkey-data",
				VolumeSource: v1.VolumeSource{
					EmptyDir: &v1.EmptyDirVolumeSource{},
				},
			},
		}, deployment.Spec.Template.Spec.Volumes)
	})

	t.Run("should harden the pod and container security context", func(t *testing.T) {
		beforeEach(t)
		deployment := buildDeployment(t)
		assert.Equal(t, ptr.To(false), deployment.Spec.Template.Spec.AutomountServiceAccountToken)
		container := deployment.Spec.Template.Spec.Containers[0]
		assert.Equal(t, &v1.SecurityContext{
			AllowPrivilegeEscalation: ptr.To(false),
			RunAsNonRoot:             ptr.To(true),
			RunAsUser:                ptr.To(valkeyImageUID),
			ReadOnlyRootFilesystem:   ptr.To(true),
		}, container.SecurityContext)
	})

	t.Run("should omit runAsUser on OpenShift", func(t *testing.T) {
		beforeEach(t)
		runaiConfig := utils.GetDefaultRunaiConfig()
		runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runaiv1internal.KubernetesFlavorOpenShift
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
		resource := NewDeploymentResource("cluster-redis", fakeClient, runaiConfig)
		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		deployment := obj.(*appsv1.Deployment)
		assert.Nil(t, deployment.Spec.Template.Spec.Containers[0].SecurityContext.RunAsUser)
	})
}
