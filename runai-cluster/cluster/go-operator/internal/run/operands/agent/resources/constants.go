/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	// RunaiAssetLabel - asset sync owned resources. values: password, access-key, docker-registry, pvc
	RunaiAssetLabel             = "run.ai/asset"
	RunaiAdsSecretName          = "runai-ads-key"
	RunaiAdsEncryptionKeyName   = "key"
	RunaiAdsEncryptionKeyEnvVar = "RUNAI_ADS_ENCRYPTION_KEY"
)
