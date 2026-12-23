/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGenerateSelfSignedCert_ValidSelfSignedCertificate(t *testing.T) {
	cert, key, err := generateSelfSignedCert("domain.com", []string{"domain.com", "www.domain.com"})
	require.NoError(t, err)
	require.NotEmpty(t, key)

	block, _ := pem.Decode(cert)
	require.NotNil(t, block)
	require.Equal(t, "CERTIFICATE", block.Type)

	parsedCert, err := x509.ParseCertificate(block.Bytes)
	require.NoError(t, err)
	require.Equal(t, parsedCert.Subject, parsedCert.Issuer)
	require.NoError(t, parsedCert.CheckSignature(parsedCert.SignatureAlgorithm, parsedCert.RawTBSCertificate, parsedCert.Signature))
	require.Equal(t, "domain.com", parsedCert.Subject.CommonName)
	require.Equal(t, []string{"domain.com", "www.domain.com"}, parsedCert.DNSNames)
}

func TestGenerateSelfSignedCert_PrivateKeyIsPEMEncodedRSA(t *testing.T) {
	_, key, err := generateSelfSignedCert("domain.com", []string{"domain.com"})
	require.NoError(t, err)

	block, _ := pem.Decode(key)
	require.NotNil(t, block)
	require.Equal(t, "RSA PRIVATE KEY", block.Type)

	_, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	require.NoError(t, err)
}
