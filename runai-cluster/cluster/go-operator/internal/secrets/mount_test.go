/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package secrets_test

import (
	"fmt"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/secrets"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	DeploymentName       = "agent"
	DeploymentSecretName = "whisper-agent-secret"
	DeploymentNS         = "any"
)

func TestSecretMounting_Mount(t *testing.T) {
	t.Run("no secret", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		d := createDeployment()
		err := secrets.MountToDeployment(ctx, k8sClient, d)
		require.NoError(t, err)
		require.Len(t, d.Spec.Template.Spec.Volumes, 0)
		require.Len(t, d.Spec.Template.Spec.Containers, 0)
	})

	t.Run("has secret but without data", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		d := createDeployment()
		secret := createSecret()
		err := k8sClient.Create(ctx, secret)
		require.NoError(t, err)

		err = secrets.MountToDeployment(ctx, k8sClient, d)
		require.NoError(t, err)
		require.Len(t, d.Spec.Template.Spec.Volumes, 0)
		require.Len(t, d.Spec.Template.Spec.Containers, 0)
	})

	t.Run("has secret but without data", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		d := createDeployment()
		secret := createSecret()
		err := k8sClient.Create(ctx, secret)
		require.NoError(t, err)

		err = secrets.MountToDeployment(ctx, k8sClient, d)
		require.NoError(t, err)
		require.Len(t, d.Spec.Template.Spec.Volumes, 0)
		require.Len(t, d.Spec.Template.Spec.Containers, 0)
	})

	t.Run("deployment without containers - volume added", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		d := createDeployment()
		secret := createSecret()
		secret.Data = make(map[string][]byte)
		secret.Data[DeploymentName] = []byte("bla")
		err := k8sClient.Create(ctx, secret)
		require.NoError(t, err)

		err = secrets.MountToDeployment(ctx, k8sClient, d)
		require.NoError(t, err)
		volumes := d.Spec.Template.Spec.Volumes
		require.Len(t, volumes, 1)
		require.Len(t, d.Spec.Template.Spec.Containers, 0)
		require.Len(t, volumes[0].Secret.Items, 1)
	})

	t.Run("deployment with containers - volume added and mounted", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		d := createDeployment()
		containers := &d.Spec.Template.Spec.Containers
		*containers = make([]corev1.Container, 0)
		*containers = append(*containers, corev1.Container{
			Name:  "cont1",
			Image: "image1",
		})

		secret := createSecret()
		secret.Data = make(map[string][]byte)
		secret.Data[DeploymentName] = []byte("bla")
		err := k8sClient.Create(ctx, secret)
		require.NoError(t, err)

		err = secrets.MountToDeployment(ctx, k8sClient, d)
		require.NoError(t, err)
		volumes := d.Spec.Template.Spec.Volumes
		require.Len(t, volumes, 1)
		require.Len(t, *containers, 1)
		vs := volumes[0].Secret
		assert.Equal(t, DeploymentSecretName, vs.SecretName)

		require.Len(t, (*containers)[0].VolumeMounts, 1)
		vm := (*containers)[0].VolumeMounts
		assert.Equal(t, DeploymentSecretName, vm[0].Name)
	})
}

func createDeployment() *appsv1.Deployment {
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: DeploymentName, Namespace: DeploymentNS},
	}
}

func createSecret() *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf(secrets.SecretName, "agent"), Namespace: runaiv1.DefaultNamespace}}
}
