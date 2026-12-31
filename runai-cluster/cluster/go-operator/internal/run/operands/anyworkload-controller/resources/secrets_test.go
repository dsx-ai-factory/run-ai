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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestSecret(t *testing.T) {
	const operandName = "anyworkload-controller"

	t.Run("should wait until the cluster-redis secret exists", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		existingSecret := newWorkloadsAuthSecret(runaiConfig.GetNamespace(), nil)
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).WithObjects(existingSecret).Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		_, err := resource.Object(context.Background())
		assert.EqualError(t, err, "redis secret /cluster-redis is not ready")

		redisSecret := newClusterRedisSecret(runaiConfig.GetNamespace(), map[string][]byte{
			WorkloadAuthRedisPasswordKey: []byte("redis-password"),
		})
		require.NoError(t, fakeClient.Create(context.Background(), redisSecret))

		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		secret := obj.(*v1.Secret)
		assert.Equal(t, []byte("redis-password"), secret.Data[WorkloadAuthRedisPasswordKey])
	})

	t.Run("should wait until the cluster-redis secret contains a password", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		workloadsAuthSecret := newWorkloadsAuthSecret(runaiConfig.GetNamespace(), nil)
		redisSecret := newClusterRedisSecret(runaiConfig.GetNamespace(), nil)
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).
			WithObjects(workloadsAuthSecret, redisSecret).
			Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		_, err := resource.Object(context.Background())
		assert.EqualError(t, err, "redis secret /cluster-redis does not contain OAUTH2_PROXY_REDIS_PASSWORD")
	})

	t.Run("should copy the password from the cluster-redis secret", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		workloadsAuthSecret := newWorkloadsAuthSecret(runaiConfig.GetNamespace(), map[string][]byte{
			WorkloadAuthRedisPasswordKey: []byte("old-password"),
		})
		redisSecret := newClusterRedisSecret(runaiConfig.GetNamespace(), map[string][]byte{
			WorkloadAuthRedisPasswordKey: []byte("redis-password"),
		})
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).
			WithObjects(workloadsAuthSecret, redisSecret).
			Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		obj, err := resource.Object(context.Background())
		require.NoError(t, err)
		secret := obj.(*v1.Secret)
		assert.Equal(t, []byte("redis-password"), secret.Data[WorkloadAuthRedisPasswordKey])
	})

	t.Run("should report not ready when the live secret is missing a required key", func(t *testing.T) {
		for _, tc := range []struct{ name, missingKey string }{
			{"client ID", oAuthClientIDKey},
			{"client secret", oAuthClientSecretKey},
			{"cookie secret", oAuthProxyCookieSecretKey},
			{"Redis password", oAuthProxyRedisPasswordKey},
		} {
			t.Run(tc.name, func(t *testing.T) {
				runaiConfig := utils.GetDefaultRunaiConfig()
				workloadsAuthSecret := newWorkloadsAuthSecret(runaiConfig.GetNamespace(), map[string][]byte{
					oAuthClientIDKey:           []byte("client-id"),
					oAuthProxyCookieSecretKey:  []byte("cookie-secret"),
					oAuthProxyRedisPasswordKey: []byte("redis-password"),
				})
				delete(workloadsAuthSecret.Data, tc.missingKey)
				workloadsAuthSecret.UID = "existing-uid"
				redisSecret := newClusterRedisSecret(runaiConfig.GetNamespace(), map[string][]byte{
					WorkloadAuthRedisPasswordKey: []byte("redis-password"),
				})
				fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).
					WithObjects(workloadsAuthSecret, redisSecret).
					Build()
				resource := NewSecretResource(operandName, fakeClient, runaiConfig)

				assert.EqualError(t, resource.Status(context.Background()),
					"secret [/workloads-auth] does not contain "+tc.missingKey)
			})
		}
	})

	t.Run("should report ready when the live secret contains every required key", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		workloadsAuthSecret := newWorkloadsAuthSecret(runaiConfig.GetNamespace(), map[string][]byte{
			oAuthClientIDKey:           []byte("client-id"),
			oAuthProxyCookieSecretKey:  []byte("cookie-secret"),
			oAuthProxyRedisPasswordKey: []byte("redis-password"),
		})
		fakeClient := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).WithObjects(workloadsAuthSecret).Build()
		resource := NewSecretResource(operandName, fakeClient, runaiConfig)

		assert.NoError(t, resource.Status(context.Background()))
	})
}

func newWorkloadsAuthSecret(namespace string, data map[string][]byte) *v1.Secret {
	if data == nil {
		data = map[string][]byte{}
	}
	data[oAuthClientSecretKey] = []byte("client-secret")
	return &v1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      WorkloadAuthSecretName,
			Namespace: namespace,
		},
		Data: data,
	}
}

func newClusterRedisSecret(namespace string, data map[string][]byte) *v1.Secret {
	return &v1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      clusterRedisSecretName,
			Namespace: namespace,
		},
		Data: data,
	}
}
