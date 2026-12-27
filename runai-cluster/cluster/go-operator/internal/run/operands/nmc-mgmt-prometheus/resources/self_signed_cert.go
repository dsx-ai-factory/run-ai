/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"time"
)

const selfSignedCertValidity = 10 * 365 * 24 * time.Hour

func generateSelfSignedCert(commonName string, dnsNames []string) (certBytes, keyBytes []byte, err error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now()
	unsignedCert := &x509.Certificate{
		SerialNumber: big.NewInt(2019),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     dnsNames,
		IsCA:         true,
		NotBefore:    now,
		NotAfter:     now.Add(selfSignedCertValidity),
	}

	signedCertBytes, err := x509.CreateCertificate(rand.Reader, unsignedCert, unsignedCert, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}

	certBytes = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signedCertBytes})
	keyBytes = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	return certBytes, keyBytes, nil
}
