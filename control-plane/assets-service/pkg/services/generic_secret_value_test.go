/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/encryption"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/stretchr/testify/require"
)

func TestEncryptKeyValuePairs(t *testing.T) {
	ctx := context.Background()
	label := string(api.ASSETKIND_GENERIC_SECRET)

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	tenantKeys := encryption.NewTenantEncryptionKeys()
	tenantKeys.ActiveKeyId = 3
	tenantKeys.Keys[3] = encryption.TenantEncryptionKey{Id: 3, Private: privateKey, Public: &privateKey.PublicKey}

	keyValuePairs := []api.KeyValuePair{
		{Key: convutils.Ref("HF_TOKEN"), Value: convutils.Ref("rotated-token")},
		{Key: convutils.Ref("REGISTRY_USER"), Value: convutils.Ref("svc-user")},
	}

	encryptErr := encryptKeyValuePairs(ctx, tenantKeys, keyValuePairs, label)
	require.Nil(t, encryptErr)

	expected := [][2]string{{"HF_TOKEN", "rotated-token"}, {"REGISTRY_USER", "svc-user"}}
	for i, pair := range keyValuePairs {
		require.NotEqual(t, expected[i][0], *pair.Key, "key %d must be stored encrypted", i)
		require.NotEqual(t, expected[i][1], *pair.Value, "value %d must be stored encrypted", i)

		key, decryptErr := encryption.DecryptOAEPChunks(ctx, tenantKeys, tenantKeys.ActiveKeyId, pair.Key, label)
		require.Nil(t, decryptErr)
		require.Equal(t, expected[i][0], key)

		value, decryptErr := encryption.DecryptOAEPChunks(ctx, tenantKeys, tenantKeys.ActiveKeyId, pair.Value, label)
		require.Nil(t, decryptErr)
		require.Equal(t, expected[i][1], value)
	}
}
