/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/database/dbmodel"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/encryption"
	authApi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/authorization"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
	"github.com/stretchr/testify/require"
)

const (
	gsValueAssetId     = "g-1"
	gsValueStoredKeyId = int32(1)
	gsValueActiveKeyId = int32(3)

	sqlGsValueAssetMeta  = `SELECT assets_metadata.*, assets_supported_workload_types.* FROM assets_metadata left join assets_supported_workload_types on assets_supported_workload_types.asset_id = assets_metadata.id WHERE assets_metadata.kind <> ? AND (assets_metadata.scope = ? OR assets_metadata.tenant_id = ?) AND (COALESCE(assets_metadata.private, FALSE) = false OR assets_metadata.created_by = ?) AND assets_metadata.id = ?`
	sqlGsValueStoredSpec = `SELECT assets_generic_secret.existing_secret_name,assets_generic_secret.key_value_pairs,assets_generic_secret.key_id FROM assets_generic_secret WHERE assets_generic_secret.asset_id = ? ORDER BY assets_generic_secret.asset_id LIMIT ?`
	sqlGsValueMetaSelect = `SELECT * FROM assets_metadata WHERE assets_metadata.id = ? AND assets_metadata.kind <> ? AND (assets_metadata.scope = ? OR assets_metadata.tenant_id = ?) AND assets_metadata.deleted_at IS NULL`
	sqlGsValueMetaSave   = `UPDATE assets_metadata SET name=?,scope=?,cluster_id=?,department_id=?,project_id=?,auto_delete=?,kind=?,tenant_id=?,created_by=?,created_at=?,updated_by=?,updated_at=?,deleted_by=?,deleted_at=?,project_name=?,description=?,update_count=?,prev_name=?,private=? WHERE assets_metadata.deleted_at IS NULL AND id = ?`
	sqlGsValueSave       = `UPDATE assets_generic_secret SET key_value_pairs=?,key_id=? WHERE assets_generic_secret.asset_id = ?`
	sqlGsValueGet        = `SELECT assets_metadata.*, assets_supported_workload_types.*,assets_generic_secret.* FROM assets_metadata left join assets_supported_workload_types on assets_supported_workload_types.asset_id = assets_metadata.id left join assets_generic_secret on assets_metadata.id = assets_generic_secret.asset_id WHERE (assets_metadata.id = ? AND assets_metadata.kind = ?) AND (assets_metadata.scope = ? OR assets_metadata.tenant_id = ?) AND (COALESCE(assets_metadata.private, FALSE) = false OR assets_metadata.created_by = ?) AND assets_metadata.deleted_at IS NULL`
)

func TestEncryptKeyValuePairs(t *testing.T) {
	ctx := context.Background()
	label := string(api.ASSETKIND_GENERIC_SECRET)

	tenantKeys := newTenantKeysForTest(t, 3)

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

func TestUpdateGenericSecretValue_StoresPairsEncryptedWithActiveKey(t *testing.T) {
	m, tenantKeys := setupGenericSecretValueTest(t)
	expectGenericSecretValueAssetMeta(m)
	m.ExpectQuery(sqlGsValueStoredSpec, gsValueAssetId, dbtesting.AnyArg()).
		Returns(storedGenericSecretValue(t, tenantKeys, [2]string{"HF_TOKEN", "old-token"}, [2]string{"REGISTRY_USER", "svc-user"}))
	m.ExpectTransaction().Begin()
	expectGenericSecretValueMetaUpdate(m)
	saved := &encryptedPairsArg{keys: tenantKeys, keyId: gsValueActiveKeyId, want: [][2]string{{"REGISTRY_USER", "svc-user-2"}, {"HF_TOKEN", "new-token"}}}
	m.ExpectExec(sqlGsValueSave, saved, gsValueActiveKeyId, gsValueAssetId).Returns(1)
	m.ExpectTransaction().Commit()
	m.ExpectQuery(sqlGsValueGet, gsValueAssetId, "genericSecret", dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg()).
		Returns([]dbmodel.GenericSecretFullRecord{{}})

	newValue := keyValuePairsOf([2]string{"REGISTRY_USER", "svc-user-2"}, [2]string{"HF_TOKEN", "new-token"})
	resp, err := NewCredentialsApiService().updateGenericSecret(auth.MockAuthInfo(), gsValueAssetId, api.GenericSecretUpdateRequest{}, newValue)

	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, resp.Code, "response %+v, stored value mismatch: %s", resp.Body, saved.mismatch)
}

func TestUpdateGenericSecretValue_RejectsInvalidPair(t *testing.T) {
	m, _ := setupGenericSecretValueTest(t)
	expectGenericSecretValueAssetMeta(m)

	newValue := keyValuePairsOf([2]string{"HF_TOKEN", ""}, [2]string{"REGISTRY_USER", "svc-user-2"})
	resp, err := NewCredentialsApiService().updateGenericSecret(auth.MockAuthInfo(), gsValueAssetId, api.GenericSecretUpdateRequest{}, newValue)

	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.Code, "response %+v", resp.Body)
	require.Equal(t, "mandatory value property is not provided", resp.Body.(api.Error).Message)
}

func TestUpdateGenericSecretValue_RejectsChangedKeys(t *testing.T) {
	stored := [][2]string{{"HF_TOKEN", "old-token"}, {"REGISTRY_USER", "svc-user"}}
	cases := map[string][][2]string{
		"removed key":   {{"HF_TOKEN", "new-token"}},
		"renamed key":   {{"HF_TOKEN", "new-token"}, {"REGISTRY_LOGIN", "svc-user"}},
		"added key":     {{"HF_TOKEN", "new-token"}, {"REGISTRY_USER", "svc-user"}, {"EXTRA", "x"}},
		"duplicate key": {{"HF_TOKEN", "new-token"}, {"HF_TOKEN", "other-token"}},
	}

	for name, newPairs := range cases {
		t.Run(name, func(t *testing.T) {
			m, tenantKeys := setupGenericSecretValueTest(t)
			expectGenericSecretValueAssetMeta(m)
			m.ExpectQuery(sqlGsValueStoredSpec, gsValueAssetId, dbtesting.AnyArg()).Returns(storedGenericSecretValue(t, tenantKeys, stored...))

			resp, err := NewCredentialsApiService().updateGenericSecret(auth.MockAuthInfo(), gsValueAssetId, api.GenericSecretUpdateRequest{}, keyValuePairsOf(newPairs...))

			require.NoError(t, err)
			require.Equal(t, http.StatusBadRequest, resp.Code, "response %+v", resp.Body)
			message := resp.Body.(api.Error).Message
			require.Equal(t, genericSecretKeysChangedMessage, message)
			for _, pair := range append(stored, newPairs...) {
				require.NotContains(t, message, pair[0], "the error must not reveal key names")
			}
		})
	}
}

func TestUpdateGenericSecretValue_RejectsExistingSecret(t *testing.T) {
	m, _ := setupGenericSecretValueTest(t)
	expectGenericSecretValueAssetMeta(m)
	m.ExpectQuery(sqlGsValueStoredSpec, gsValueAssetId, dbtesting.AnyArg()).Returns([]dbmodel.GenericSecretUpdate{{
		GenericSecretSpec: api.GenericSecretSpec{ExistingSecretName: convutils.Ref("my-cluster-secret")},
	}})

	newValue := keyValuePairsOf([2]string{"HF_TOKEN", "new-token"})
	resp, err := NewCredentialsApiService().updateGenericSecret(auth.MockAuthInfo(), gsValueAssetId, api.GenericSecretUpdateRequest{}, newValue)

	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, resp.Code, "response %+v", resp.Body)
	require.Contains(t, resp.Body.(api.Error).Message, "existing secret")
}

func TestUpdateGenericSecretValue_MetaOnlyLeavesValueAlone(t *testing.T) {
	m, _ := setupGenericSecretValueTest(t)
	tenantEncryptionKeys = func(context.Context) (*encryption.TenantEncryptionKeys, *api.Error) {
		t.Error("a meta only update must not use the tenant keys")
		return nil, api.NewError(http.StatusInternalServerError, "unexpected", nil)
	}
	expectGenericSecretValueAssetMeta(m)
	m.ExpectTransaction().Begin()
	expectGenericSecretValueMetaUpdate(m)
	m.ExpectTransaction().Commit()
	m.ExpectQuery(sqlGsValueGet, gsValueAssetId, "genericSecret", dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg()).
		Returns([]dbmodel.GenericSecretFullRecord{{}})

	request := api.GenericSecretUpdateRequest{Meta: api.CredentialUpdateRequest{Description: convutils.Ref("model registry token")}}
	resp, err := NewCredentialsApiService().updateGenericSecret(auth.MockAuthInfo(), gsValueAssetId, request, nil)

	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, resp.Code, "response %+v", resp.Body)
}

// setupGenericSecretValueTest replaces, for one test, the database with a SQL mock, the
// authorization client with one that permits every action on the tenant of auth.MockAuthInfo, and
// the tenant key store with keys gsValueStoredKeyId (used for the stored value) and
// gsValueActiveKeyId (the active key). It returns the SQL mock and the tenant keys.
func setupGenericSecretValueTest(t *testing.T) (dbtesting.Mocker, *encryption.TenantEncryptionKeys) {
	t.Helper()

	tenantKeys := newTenantKeysForTest(t, gsValueStoredKeyId, gsValueActiveKeyId)
	previousKeys := tenantEncryptionKeys
	tenantEncryptionKeys = func(context.Context) (*encryption.TenantEncryptionKeys, *api.Error) { return tenantKeys, nil }
	t.Cleanup(func() { tenantEncryptionKeys = previousKeys })

	authorization.SetMock(tenantAuthorization{})
	t.Cleanup(func() { authorization.SetMock(authorization.RealFactory{}) })

	return dbtesting.SetSQLMock(t), tenantKeys
}

// newTenantKeysForTest returns tenant keys with an RSA key for each id in keyIds; the last id is
// the active key.
func newTenantKeysForTest(t *testing.T, keyIds ...int32) *encryption.TenantEncryptionKeys {
	t.Helper()

	tenantKeys := encryption.NewTenantEncryptionKeys()
	for _, keyId := range keyIds {
		privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		tenantKeys.Keys[keyId] = encryption.TenantEncryptionKey{Id: keyId, Private: privateKey, Public: &privateKey.PublicKey}
		tenantKeys.ActiveKeyId = keyId
	}
	return tenantKeys
}

// storedGenericSecretValue returns the stored spec row of a generic secret holding pairs,
// encrypted with the tenant key gsValueStoredKeyId as the create path stores them.
func storedGenericSecretValue(t *testing.T, tenantKeys *encryption.TenantEncryptionKeys, pairs ...[2]string) []dbmodel.GenericSecretUpdate {
	t.Helper()

	storedKeys := &encryption.TenantEncryptionKeys{ActiveKeyId: gsValueStoredKeyId, Keys: tenantKeys.Keys}
	keyValuePairs := keyValuePairsOf(pairs...)
	require.Nil(t, encryptKeyValuePairs(context.Background(), storedKeys, *keyValuePairs, string(api.ASSETKIND_GENERIC_SECRET)))

	return []dbmodel.GenericSecretUpdate{{GenericSecretSpec: api.GenericSecretSpec{KeyValuePairs: keyValuePairs, KeyId: gsValueStoredKeyId}}}
}

// keyValuePairsOf returns pairs as plaintext generic secret key-value pairs.
func keyValuePairsOf(pairs ...[2]string) *[]api.KeyValuePair {
	keyValuePairs := make([]api.KeyValuePair, 0, len(pairs))
	for _, pair := range pairs {
		keyValuePairs = append(keyValuePairs, api.KeyValuePair{Key: convutils.Ref(pair[0]), Value: convutils.Ref(pair[1])})
	}
	return &keyValuePairs
}

// expectGenericSecretValueAssetMeta expects the lookup of the tenant scoped asset metadata that
// precedes the access check.
func expectGenericSecretValueAssetMeta(m dbtesting.Mocker) {
	m.ExpectQuery(sqlGsValueAssetMeta, dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg(), dbtesting.AnyArg(), gsValueAssetId).Returns([]dbmodel.AssetMetaRec{{AssetMeta: dbmodel.AssetMeta{
		Id: gsValueAssetId, Kind: api.ASSETKIND_GENERIC_SECRET, Scope: api.SCOPE_TENANT, TenantId: convutils.Ref(int32(1)),
	}}})
}

// expectGenericSecretValueMetaUpdate expects the metadata update done in the update transaction.
func expectGenericSecretValueMetaUpdate(m dbtesting.Mocker) {
	row := []dbmodel.AssetMetaRec{{AssetMeta: dbmodel.AssetMeta{Id: gsValueAssetId, Kind: api.ASSETKIND_GENERIC_SECRET, Scope: api.SCOPE_TENANT}}}
	m.ExpectQuery(sqlGsValueMetaSelect).Returns(row)
	m.ExpectExec(sqlGsValueMetaSave).Returns(1)
	m.ExpectQuery(sqlGsValueMetaSelect).Returns(row)
}

// tenantAuthorization is an authorization client that permits every action on tenant 1, the
// tenant of auth.MockAuthInfo.
type tenantAuthorization struct{}

// Client returns the client itself.
func (a tenantAuthorization) Client() authorization.ClientInterface { return a }

// CheckPermittedScopes permits the action on tenant 1.
func (tenantAuthorization) CheckPermittedScopes(context.Context, authApi.ResourceType, authApi.Action) (*authApi.PermittedScopes, *authApi.Error) {
	return &authApi.PermittedScopes{Tenants: []string{"1"}}, nil
}

// encryptedPairsArg matches the key_value_pairs column written to the database when it holds,
// in order, the pairs want encrypted with the tenant key keyId. mismatch tells why it did not match.
type encryptedPairsArg struct {
	keys     *encryption.TenantEncryptionKeys
	keyId    int32
	want     [][2]string
	mismatch string
}

// Match decrypts the written key-value pairs and compares them with want.
func (e *encryptedPairsArg) Match(v driver.Value) bool {
	e.mismatch = e.check(v)
	return e.mismatch == ""
}

// check returns why v does not hold want encrypted with keyId, or "" when it does.
func (e *encryptedPairsArg) check(v driver.Value) string {
	var raw []byte
	switch typed := v.(type) {
	case string:
		raw = []byte(typed)
	case []byte:
		raw = typed
	default:
		return fmt.Sprintf("unexpected column type %T", v)
	}

	var written []api.KeyValuePair
	if err := json.Unmarshal(raw, &written); err != nil {
		return fmt.Sprintf("column is not a list of key-value pairs: %v", err)
	}
	if len(written) != len(e.want) {
		return fmt.Sprintf("%d pairs written, want %d", len(written), len(e.want))
	}

	ctx := context.Background()
	for i, pair := range written {
		for j, field := range []*string{pair.Key, pair.Value} {
			if *field == e.want[i][j] {
				return fmt.Sprintf("pair %d field %d written in plaintext", i, j)
			}
			plain, err := encryption.DecryptOAEPChunks(ctx, e.keys, e.keyId, field, "test")
			if err != nil {
				return fmt.Sprintf("pair %d field %d does not decrypt with key %d: %s", i, j, e.keyId, err.Message)
			}
			if plain != e.want[i][j] {
				return fmt.Sprintf("pair %d field %d decrypts to a different text", i, j)
			}
		}
	}
	return ""
}
