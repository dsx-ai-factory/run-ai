/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	prom_common "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/common/prometheus"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/common/shared_data"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestTLSSecretResource(t *testing.T) {
	var (
		ctx         context.Context
		k8sClient   client.Client
		runaiConfig *runv1.RunaiConfig
		sharedData  *shared_data.SharedData
		resource    *TLSSecretResource
	)

	beforeEach1 := func(t *testing.T) {
		ctx = context.Background()
		k8sClient = fake.NewClientBuilder().Build()
		runaiConfig = &runv1.RunaiConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-config",
				Namespace: "test-namespace",
			},
		}
		sharedData = shared_data.NewSharedData()
		resource = NewTLSSecretResource("test-operand", k8sClient, runaiConfig, sharedData)
	}

	t.Run("when creating a new TLS secret", func(t *testing.T) {
		t.Run("should generate a valid certificate and key", func(t *testing.T) {
			beforeEach1(t)
			obj, err := resource.Object(ctx)
			require.NoError(t, err)

			secret := obj.(*corev1.Secret)
			assert.Equal(t, tlsSecretName, secret.Name)
			assert.Equal(t, runaiConfig.Namespace, secret.Namespace)
			assert.Equal(t, corev1.SecretTypeTLS, secret.Type)

			// Verify certificate and key exist
			assert.Contains(t, secret.Data, "tls.crt")
			assert.Contains(t, secret.Data, "tls.key")

			// Verify certificate is valid
			block, _ := pem.Decode(secret.Data["tls.crt"])
			require.NotNil(t, block)

			cert, err := x509.ParseCertificate(block.Bytes)
			require.NoError(t, err)

			// Verify certificate properties
			assert.Contains(t, cert.DNSNames, prom_common.MgmtPrometheusDomain)
			assert.True(t, cert.NotAfter.After(time.Now().AddDate(0, 1, 0)))
		})

		t.Run("should store the certificate in shared data", func(t *testing.T) {
			beforeEach1(t)
			_, err := resource.Object(ctx)
			require.NoError(t, err)

			certData, exists := sharedData.Get(shared_data.NmcMgmtPrometheusCA)
			assert.True(t, exists)
			require.NotNil(t, certData)
		})
	})

	t.Run("when secret already exists", func(t *testing.T) {
		var existingSecret *corev1.Secret

		beforeEach2 := func(t *testing.T) {
			existingSecret = &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      tlsSecretName,
					Namespace: runaiConfig.Namespace,
				},
				Type: corev1.SecretTypeTLS,
				Data: map[string][]byte{
					"tls.crt": []byte("existing-cert"),
					"tls.key": []byte("existing-key"),
				},
			}
			err := k8sClient.Create(ctx, existingSecret)
			require.NoError(t, err)
		}

		t.Run("should not regenerate certificate if it exists and is valid", func(t *testing.T) {
			beforeEach1(t)
			beforeEach2(t)
			obj, err := resource.Object(ctx)
			require.NoError(t, err)

			secret := obj.(*corev1.Secret)
			assert.Equal(t, []byte("existing-cert"), secret.Data["tls.crt"])
			assert.Equal(t, []byte("existing-key"), secret.Data["tls.key"])
		})
	})

	t.Run("Status", func(t *testing.T) {
		t.Run("should return error if secret does not exist", func(t *testing.T) {
			beforeEach1(t)
			err := resource.Status(ctx)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "is missing")
		})

		t.Run("should return nil if secret exists", func(t *testing.T) {
			beforeEach1(t)
			secret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      tlsSecretName,
					Namespace: runaiConfig.Namespace,
					UID:       "test-uid",
				},
			}
			err := k8sClient.Create(ctx, secret)
			require.NoError(t, err)

			err = resource.Status(ctx)
			require.NoError(t, err)
		})
	})

	t.Run("Certificate expiration", func(t *testing.T) {
		t.Run("should correctly identify expired certificates", func(t *testing.T) {
			beforeEach1(t)
			// Generate a private key for self signing
			privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)

			// Create certificate template
			template := &x509.Certificate{
				SerialNumber: big.NewInt(1),
				Subject: pkix.Name{
					CommonName: "test.local",
				},
				NotBefore:             time.Now().AddDate(-1, 0, 0), // 1 year ago
				NotAfter:              time.Now().AddDate(0, -1, 0), // 1 month ago
				KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
				ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
				BasicConstraintsValid: true,
				IsCA:                  true,
			}

			// Create the self-signed certificate
			derBytes, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
			require.NoError(t, err)

			// Encode as PEM
			certPEM := pem.EncodeToMemory(&pem.Block{
				Type:  "CERTIFICATE",
				Bytes: derBytes,
			})

			result := isCertExpiredOrExpiringSoon(certPEM)
			assert.True(t, result)
		})

		t.Run("should correctly identify valid certificates", func(t *testing.T) {
			beforeEach1(t)
			obj, err := resource.Object(ctx)
			require.NoError(t, err)

			secret := obj.(*corev1.Secret)
			result := isCertExpiredOrExpiringSoon(secret.Data["tls.crt"])
			assert.False(t, result)
		})
	})
}
