/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/stretchr/testify/require"
)

// genericSecretSpecForTest builds a creation spec with one pair per key, every pair with the same
// non-empty value.
func genericSecretSpecForTest(keys ...string) *api.GenericSecretCreationSpec {
	pairs := make([]api.KeyValuePair, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, api.KeyValuePair{Key: convutils.Ref(key), Value: convutils.Ref("value")})
	}
	return &api.GenericSecretCreationSpec{KeyValuePairs: &pairs}
}

func TestValidateGenericSecretRequest_AcceptsSecretDataKeys(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
	}{
		{"upper case with underscore", []string{"HF_TOKEN"}},
		{"dots and dashes", []string{"tls.crt", "tls-key"}},
		{"leading dot", []string{".dockerconfigjson"}},
		{"digits only", []string{"0123"}},
		{"keys that differ only in case", []string{"token", "TOKEN"}},
		{"longest key", []string{strings.Repeat("a", 253)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Nil(t, ValidateGenericSecretRequest(genericSecretSpecForTest(tc.keys...)))
		})
	}
}

func TestValidateGenericSecretRequest_RejectsInvalidKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []string
		path string
	}{
		{"space", []string{"my key"}, "keyValuePairs[0].key"},
		{"slash", []string{"path/to/key"}, "keyValuePairs[0].key"},
		{"colon", []string{"a:b"}, "keyValuePairs[0].key"},
		{"non ASCII letter", []string{"clé"}, "keyValuePairs[0].key"},
		{"trailing newline", []string{"token\n"}, "keyValuePairs[0].key"},
		{"single dot", []string{"."}, "keyValuePairs[0].key"},
		{"double dot", []string{".."}, "keyValuePairs[0].key"},
		{"double dot prefix", []string{"..token"}, "keyValuePairs[0].key"},
		{"too long", []string{strings.Repeat("a", 254)}, "keyValuePairs[0].key"},
		{"second pair", []string{"first", "se cond"}, "keyValuePairs[1].key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateGenericSecretRequest(genericSecretSpecForTest(tc.keys...))
			require.NotNil(t, err)
			require.Equal(t, int32(http.StatusBadRequest), err.Code)
			require.Contains(t, err.Message, tc.path+" is not a valid Kubernetes Secret key")
			for _, key := range tc.keys {
				if len(key) < 3 {
					continue
				}
				require.NotContains(t, err.Message, key, "the message must not echo a key")
			}
		})
	}
}

func TestValidateGenericSecretRequest_RejectsDuplicateKey(t *testing.T) {
	err := ValidateGenericSecretRequest(genericSecretSpecForTest("token", "other", "token"))
	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusBadRequest), err.Code)
	require.Equal(t, "keyValuePairs[2].key repeats the key of keyValuePairs[0]", err.Message)
}

func TestValidateGenericSecretRequest_KeepsMandatoryChecks(t *testing.T) {
	spec := &api.GenericSecretCreationSpec{KeyValuePairs: &[]api.KeyValuePair{
		{Key: convutils.Ref(""), Value: convutils.Ref("value")},
	}}
	err := ValidateGenericSecretRequest(spec)
	require.NotNil(t, err)
	require.Equal(t, "mandatory key property is not provided", err.Message)

	spec = &api.GenericSecretCreationSpec{KeyValuePairs: &[]api.KeyValuePair{
		{Key: convutils.Ref("token"), Value: convutils.Ref("")},
	}}
	err = ValidateGenericSecretRequest(spec)
	require.NotNil(t, err)
	require.Equal(t, "mandatory value property is not provided", err.Message)
}
