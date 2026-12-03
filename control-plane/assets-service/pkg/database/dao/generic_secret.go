/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/auth"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/database/dbmodel"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/database/dbtables"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/encryption"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/query_types"
	"github.com/google/uuid"
)

func CreateGenericSecret(ctx context.Context, request api.GenericSecretCreationRequest, keyId int32, nameValidationQuery *database.ParametrizedQuery) (*api.GenericSecret, *api.Error) {
	id := uuid.New().String()

	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	assetMeta, err := createAssetMeta(ctx, tx, id, api.ASSETKIND_GENERIC_SECRET, request.Meta, nameValidationQuery)
	if err != nil {
		if strings.Contains(err.Error(), alreadyExistsError) {
			return nil, database.ErrorWithCode(database.CREATE, api.ASSETKIND_GENERIC_SECRET, http.StatusConflict).WithDetails(err)
		}
		return nil, database.Error(database.CREATE, api.ASSETKIND_GENERIC_SECRET).WithDetails(err)
	}

	genericSecretRecord := dbmodel.GenericSecretRecord{
		AssetId: id,
		GenericSecretSpec: api.GenericSecretSpec{
			ExistingSecretName: request.Spec.ExistingSecretName,
			KeyValuePairs:      request.Spec.KeyValuePairs,
			KeyId:              keyId,
		},
	}

	_, err = tx.Create(genericSecretRecord)
	if err != nil {
		return nil, database.Error(database.CREATE, api.ASSETKIND_GENERIC_SECRET).WithDetails(err)
	}

	if err := tx.Commit(); err != nil {
		return nil, database.Error(database.COMMIT_CREATIONS, api.ASSETKIND_GENERIC_SECRET).WithDetails(err)
	}

	committed = true
	if genericSecretRecord.KeyValuePairs != nil {
		for i := range *genericSecretRecord.KeyValuePairs {
			(*genericSecretRecord.GenericSecretSpec.KeyValuePairs)[i].Key = convutils.Ref(encryption.SecretMask)
			(*genericSecretRecord.GenericSecretSpec.KeyValuePairs)[i].Value = convutils.Ref(encryption.SecretMask)
		}
	}

	return &api.GenericSecret{
		Meta:        *assetMeta,
		Spec:        genericSecretRecord.GenericSecretSpec,
		ClusterInfo: dbmodel.GetSecretClusterInfo(assetMeta, genericSecretRecord.ExistingSecretName),
	}, nil
}

func GetGenericSecretById(ctx context.Context, id string, options CredentialsOptions) (*api.GenericSecret, *api.Error) {
	var combinedRecord dbmodel.GenericSecretFullRecord

	query := dbmodel.AssetMetaRec{
		AssetMeta: dbmodel.AssetMeta{
			Kind: api.ASSETKIND_GENERIC_SECRET,
			Id:   id,
		},
	}

	result, err := GetAssetMeta(ctx, runaidb.DB().WithContext(ctx), query, nil, dbtables.TableNameAssetsGenericSecret)
	if err != nil {
		return nil, err
	}
	// Either it's a non-private or owned by the subject
	result.Where(fmt.Sprintf("COALESCE(%v.%v, FALSE) = false OR %s.%s = ?",
		dbtables.TableNameAssetsMeta, dbtables.AssetMetaColumnPrivate,
		dbtables.TableNameAssetsMeta, dbtables.AssetMetaColumnCreatedBy), auth.SubjectIdOf(ctx))

	if options.IncludeDeleted {
		result = result.Unscoped()
	}

	scanRows, scanErr := result.Scan(&combinedRecord)
	if scanErr != nil || scanRows == 0 {
		return nil, database.Error(database.GET, api.ASSETKIND_GENERIC_SECRET).WithDetailsFromDbResult(scanRows, scanErr)
	}

	if combinedRecord.KeyValuePairs != nil {
		for i := range *combinedRecord.KeyValuePairs {
			(*combinedRecord.GenericSecretSpec.KeyValuePairs)[i].Key = convutils.Ref(encryption.SecretMask)
			(*combinedRecord.GenericSecretSpec.KeyValuePairs)[i].Value = convutils.Ref(encryption.SecretMask)
		}
	}

	apiAssetMeta := combinedRecord.ToApiAssetMeta()

	response := api.GenericSecret{
		Meta:        apiAssetMeta,
		Spec:        combinedRecord.GenericSecretSpec,
		ClusterInfo: dbmodel.GetSecretClusterInfo(&apiAssetMeta, combinedRecord.ExistingSecretName),
	}

	return &response, nil
}

func ListGenericSecrets(ctx context.Context, queryParams *query_types.QueryParams, options CredentialsOptions) (*api.GenericSecretListResponse, *api.Error) {
	combinedList := make([]dbmodel.GenericSecretFullRecord, 0)

	query := dbmodel.AssetMetaRec{
		AssetMeta: dbmodel.AssetMeta{
			Kind: api.ASSETKIND_GENERIC_SECRET,
		},
	}

	result, err := GetAssetMeta(ctx, runaidb.DB().WithContext(ctx), query, queryParams, dbtables.TableNameAssetsGenericSecret)
	if err != nil {
		return nil, err
	}

	if options.IncludeDeleted {
		result = result.Unscoped()
	}

	_, scanErr := result.
		Order(&query.AssetMeta.Id).
		Scan(&combinedList)
	if scanErr != nil {
		return nil, api.NewError(http.StatusServiceUnavailable, "error occurred while attempting to list generic secrets", scanErr)
	}

	response := api.GenericSecretListResponse{
		Entries: make([]api.GenericSecret, 0),
	}

	for _, row := range combinedList {
		if options.MaskCredentials && row.KeyValuePairs != nil {
			for i := range *row.KeyValuePairs {
				(*row.GenericSecretSpec.KeyValuePairs)[i].Key = convutils.Ref(encryption.SecretMask)
				(*row.GenericSecretSpec.KeyValuePairs)[i].Value = convutils.Ref(encryption.SecretMask)
			}
		}

		apiAssetMeta := row.ToApiAssetMeta()

		response.Entries = append(response.Entries, api.GenericSecret{
			Meta:        apiAssetMeta,
			Spec:        row.GenericSecretSpec,
			ClusterInfo: dbmodel.GetSecretClusterInfo(&apiAssetMeta, row.ExistingSecretName),
		})
	}

	return &response, nil
}

// UpdateGenericSecret applies the updatable metadata of request to the generic secret id and,
// when keyValuePairs is not nil, stores keyValuePairs (already encrypted with the tenant key
// keyId) in place of the current key-value pairs. The asset keeps its id, so the environments and
// assets that reference it keep working, and the metadata update bumps the update count, so the
// next cluster sync rewrites the Kubernetes Secret with the new value. When keyValuePairs is nil
// only the metadata changes and keyId is ignored.
func UpdateGenericSecret(ctx context.Context, id string, request api.GenericSecretUpdateRequest, keyValuePairs *[]api.KeyValuePair, keyId int32) (*api.GenericSecret, *api.Error) {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	assetMeta, rowsAffected, apiErr, dbErr := updateCredentialAssetMeta(ctx, tx, id, request.Meta)
	if apiErr != nil {
		return nil, apiErr
	}
	if dbErr != nil || rowsAffected == 0 {
		return nil, database.Error(database.UPDATE, api.ASSETKIND_GENERIC_SECRET).WithDetailsFromDbResult(rowsAffected, dbErr)
	}

	// the value is optional: without it only the metadata changes
	if keyValuePairs != nil {
		if err := replaceGenericSecretValue(tx, id, keyValuePairs, keyId); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, database.Error(database.COMMIT_UPDATES, api.ASSETKIND_GENERIC_SECRET).WithDetails(err)
	}
	committed = true

	if keyValuePairs != nil {
		NotifyAssetModified(ctx, id, assetMeta.Kind, ScopeInfoOfDbMeta(assetMeta))
	}

	return GetGenericSecretById(ctx, id, CredentialsOptions{})
}

// replaceGenericSecretValue stores keyValuePairs, encrypted with the tenant key keyId, in place of
// the key-value pairs of the generic secret id, inside the transaction tx. A generic secret created
// from an existing cluster secret holds no value in the control plane, so it is rejected with a
// validation error.
func replaceGenericSecretValue(tx orm.DB, id string, keyValuePairs *[]api.KeyValuePair, keyId int32) *api.Error {
	recId := dbmodel.GenericSecretRecord{AssetId: id}
	genericSecretUpdate := dbmodel.GenericSecretUpdate{}

	if err := tx.Model(recId).Where(recId).First(&genericSecretUpdate); err != nil {
		return database.Error(database.UPDATE, api.ASSETKIND_GENERIC_SECRET).WithDetails(err)
	}

	if convutils.IsStringHasValue(genericSecretUpdate.ExistingSecretName) {
		return api.NewValidationError("the value of a generic secret created from an existing secret cannot be replaced")
	}

	genericSecretUpdate.KeyValuePairs = keyValuePairs
	genericSecretUpdate.KeyId = keyId

	saveRows, saveErr := tx.Where(recId).Save(&genericSecretUpdate)
	if saveErr != nil || saveRows == 0 {
		return database.Error(database.UPDATE, api.ASSETKIND_GENERIC_SECRET).WithDetailsFromDbResult(saveRows, saveErr)
	}

	return nil
}

func DeleteGenericSecret(ctx context.Context, assetMeta *api.AssetMeta, deletionType DeletionType) *api.Error {
	tx := runaidb.DB().WithContext(ctx).Begin()
	committed := false
	defer orm.FinalizeTransaction(tx, &committed)

	inuse, err := checkGenericSecretInUse(ctx, tx, assetMeta.Id)
	if err != nil {
		return err
	}
	if inuse {
		return api.NewError(http.StatusPreconditionFailed, "Cannot delete generic secret since it is being used by other resources", nil)
	}

	rowsAffected, apiErr, dbErr := deleteAssetMeta(ctx, tx, assetMeta.Id, deletionType)
	if apiErr != nil {
		return apiErr
	}
	if dbErr != nil || rowsAffected == 0 {
		return database.Error(database.DELETE, api.ASSETKIND_GENERIC_SECRET).WithDetailsFromDbResult(rowsAffected, dbErr)
	}

	if deletionType == HardDelete {
		recId := dbmodel.GenericSecretRecord{AssetId: assetMeta.Id}

		delRows, delErr := tx.Where(&recId).Delete(&recId)
		if delErr != nil || delRows == 0 {
			return database.Error(database.DELETE, api.ASSETKIND_GENERIC_SECRET).WithDetailsFromDbResult(delRows, delErr)
		}
	}

	if err := tx.Commit(); err != nil {
		return database.Error(database.COMMIT_DELETIONS, api.ASSETKIND_GENERIC_SECRET).WithDetails(err)
	}
	committed = true

	NotifyAssetDeleted(ctx, assetMeta.Id, assetMeta.Kind, ScopeInfoOfAssetMeta(assetMeta))

	return nil
}

func checkGenericSecretInUse(ctx context.Context, tx orm.DB, Id string) (bool, *api.Error) {
	// Generic Secret is used by Secret Volume
	count, err := countSecretVolumeAssetsUsingCredentialId(tx, Id)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	count, err = countEnvironmentAssetsUsingCredentialAsEnvVar(ctx, Id)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	count, err = countGitAssetsUsingGenericSecret(tx, Id)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}

	return false, nil
}
