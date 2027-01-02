/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestGetTlsSecretCertAndKey(t *testing.T) {
	t.Run("should return tls secret cert and key", func(t *testing.T) {
		secret := &v1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "secret",
				Namespace: "namespace",
			},
			Data: map[string][]byte{
				"tls.crt": []byte("cert"),
				"tls.key": []byte("key"),
			},
		}
		k8sReader := fake.NewClientBuilder().WithObjects(secret).Build()

		cert, key, err := GetTlsSecretCertAndKey(context.Background(), k8sReader, "secret", "namespace")
		require.NoError(t, err)
		assert.Equal(t, "cert", cert)
		assert.Equal(t, "key", key)
	})

	t.Run("should return error if secret not found", func(t *testing.T) {
		k8sReader := fake.NewClientBuilder().Build()
		cert, key, err := GetTlsSecretCertAndKey(context.Background(), k8sReader, "secret", "namespace")
		require.Error(t, err)
		assert.Empty(t, cert)
		assert.Empty(t, key)
	})
}
