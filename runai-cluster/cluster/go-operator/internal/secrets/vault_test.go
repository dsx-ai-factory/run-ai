/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package secrets_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/secrets"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const (
	agentDeploymentName           = "agent"
	installationConfigurationData = "global:\n" +
		"  clusterURL: https://cluster.example.com\n" +
		"  controlPlane:\n" +
		"    clusterUUID: 00000000-0000-0000-0000-000000000001\n" +
		"    config:\n" +
		"      agent:\n" +
		"        client:\n" +
		"          id: 00000000-0000-0000-0000-000000000002\n" +
		"          name: runai-internal.00000000-0000-0000-0000-000000000001.agent\n" +
		"          secret: test-secret\n" +
		"      clusterName: example-cluster"
)

// newSecretsFixture returns a fresh context and fake client for each subtest.
func newSecretsFixture() (context.Context, client.Client) {
	return context.Background(), fake.NewFakeClient()
}

func TestSecretHandling_Vault(t *testing.T) {
	t.Run("create vault to empty secret and nil secret deployment", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		_, err = secrets.NewVault(agentDeploymentName, secret, nil)
		require.Error(t, err)
		assert.Equal(t, "deployment secret is nil", err.Error())
	})

	t.Run("create vault to empty secret", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		_, err = secrets.NewVault(agentDeploymentName, secret, &v1.Secret{})
		require.Error(t, err)
		assert.Equal(t, "secret data is empty", err.Error())
	})

	t.Run("create vault when secret data is nil", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		emptySecret := createInstallationConfigSecret()
		err := k8sClient.Create(ctx, emptySecret)
		require.NoError(t, err)

		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		_, err = secrets.NewVault(agentDeploymentName, secret, &v1.Secret{})
		require.Error(t, err)
		assert.Equal(t, "secret data is empty", err.Error())
	})

	t.Run("create vault when secret data missing 'installation-configuration", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		icSecret := createInstallationConfigSecret()
		icSecret.Data = make(map[string][]byte)
		icSecret.Data["bla"] = []byte("bla1")
		err := k8sClient.Create(ctx, icSecret)
		require.NoError(t, err)

		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		_, err = secrets.NewVault(agentDeploymentName, secret, &v1.Secret{})
		require.Error(t, err)
		assert.Equal(t, "data does not contain 'installation-configuration'", err.Error())
	})

	t.Run("create vault when secret data exist 'installation-configuration' does have valid values", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		icSecret := createInstallationConfigSecret()
		icSecret.Data = make(map[string][]byte)
		icSecret.Data[secrets.InstallationConfigurationSecretName] = []byte("bla1")
		err := k8sClient.Create(ctx, icSecret)
		require.NoError(t, err)

		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		_, err = secrets.NewVault(agentDeploymentName, secret, &v1.Secret{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bla1")
		assert.Contains(t, err.Error(), "cannot unmarshal")
	})

	t.Run("vault create a secret with values", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		icSecret := createInstallationConfigSecret()
		icSecret.Data = make(map[string][]byte)
		icSecret.Data[secrets.InstallationConfigurationSecretName] = []byte(installationConfigurationData)
		err := k8sClient.Create(ctx, icSecret)
		require.NoError(t, err)

		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		vault, err := secrets.NewVault("agent", secret, &v1.Secret{})
		require.NoError(t, err)

		vault.AddFromSecret(secrets.ClientName, "CLIENT_NAME")
		secret, err = vault.Generate()
		require.NoError(t, err)
		assert.NotNil(t, secret)
		require.Len(t, secret.Data, 1)
		extData := map[string]string{}
		err = json.Unmarshal(secret.Data["agent"], &extData)
		require.NoError(t, err)
		require.Len(t, extData, 1)
		assert.Equal(t, "runai-internal.00000000-0000-0000-0000-000000000001.agent", extData["CLIENT_NAME"])
	})

	t.Run("vault create a secret and proprietary values", func(t *testing.T) {
		ctx, k8sClient := newSecretsFixture()
		icSecret := createInstallationConfigSecret()
		icSecret.Data = make(map[string][]byte)
		icSecret.Data[secrets.InstallationConfigurationSecretName] = []byte(installationConfigurationData)
		err := k8sClient.Create(ctx, icSecret)
		require.NoError(t, err)

		secret, err := secrets.GetConfigurationSecret(ctx, k8sClient)
		require.NoError(t, err)
		assert.NotNil(t, secret)

		vault, err := secrets.NewVault("agent", secret, &v1.Secret{})
		require.NoError(t, err)

		vault.AddFromSecret(secrets.ClientName, "CLIENT_NAME")
		vault.AddFromSecretByPath("global.controlPlane.clusterUUID", "CLUSTER_UUID")
		vault.AddKeyValueSecret("ANOTHER_SECRET", "justfortesting")
		secret, err = vault.Generate()
		require.NoError(t, err)
		assert.NotNil(t, secret)
		require.Len(t, secret.Data, 1)
		extData := map[string]string{}
		err = json.Unmarshal(secret.Data["agent"], &extData)
		require.NoError(t, err)
		require.Len(t, extData, 3)
		assert.Equal(t, "runai-internal.00000000-0000-0000-0000-000000000001.agent", extData["CLIENT_NAME"])
		assert.Equal(t, "00000000-0000-0000-0000-000000000001", extData["CLUSTER_UUID"])
		assert.Equal(t, "justfortesting", extData["ANOTHER_SECRET"])
	})
}

func createInstallationConfigSecret() *v1.Secret {
	return &v1.Secret{ObjectMeta: metav1.ObjectMeta{Name: secrets.InstallationConfigurationSecretName, Namespace: runaiv1.DefaultNamespace}}
}
