/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"encoding/base64"
	"fmt"
	"testing"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSecret(t *testing.T) {
	const operandName = "cluster-redis"

	t.Run("should generate matching Redis credentials when no password exists", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		secret := obj.(*v1.Secret)
		password := string(secret.Data[WorkloadAuthRedisPasswordKey])

		assert.NotEmpty(t, password)
		decoded, err := base64.URLEncoding.DecodeString(password)
		require.NoError(t, err)
		require.Len(t, decoded, 32)
		assert.Equal(t, []byte(fmt.Sprintf(`requirepass "%s"`, password)), secret.Data[valkeyConfFileName])
	})

	t.Run("should migrate the existing workloads-auth password", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		workloadsAuthSecret := newSecret(WorkloadAuthSecretName, runaiConfig.GetNamespace(), map[string][]byte{
			WorkloadAuthRedisPasswordKey: []byte("existing-password"),
		})
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).WithObjects(workloadsAuthSecret).Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		secret := obj.(*v1.Secret)

		assert.Equal(t, []byte("existing-password"), secret.Data[WorkloadAuthRedisPasswordKey])
		assert.Equal(t, []byte(`requirepass "existing-password"`), secret.Data[valkeyConfFileName])
	})

	t.Run("should preserve its existing password", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		redisSecret := newSecret(DeploymentName, runaiConfig.GetNamespace(), map[string][]byte{
			WorkloadAuthRedisPasswordKey: []byte("redis-password"),
		})
		workloadsAuthSecret := newSecret(WorkloadAuthSecretName, runaiConfig.GetNamespace(), map[string][]byte{
			WorkloadAuthRedisPasswordKey: []byte("workloads-password"),
		})
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).
			WithObjects(redisSecret, workloadsAuthSecret).
			Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		secret := obj.(*v1.Secret)

		assert.Equal(t, []byte("redis-password"), secret.Data[WorkloadAuthRedisPasswordKey])
		assert.Equal(t, []byte(`requirepass "redis-password"`), secret.Data[valkeyConfFileName])
	})

	t.Run("should preserve a generated password across reconciliations", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		firstObj, err := resource.Object(context.Background())
		require.NoError(t, err)
		require.NoError(t, fakeClient.Create(context.Background(), firstObj))

		secondObj, err := resource.Object(context.Background())
		require.NoError(t, err)

		firstSecret := firstObj.(*v1.Secret)
		secondSecret := secondObj.(*v1.Secret)
		assert.Equal(t, firstSecret.Data[WorkloadAuthRedisPasswordKey], secondSecret.Data[WorkloadAuthRedisPasswordKey])
	})
}

func newSecret(name, namespace string, data map[string][]byte) *v1.Secret {
	return &v1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Data: data,
	}
}
