/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	ArgoSetupSigningKeyEnv        = "ARGO_SETUP_SIGNING_KEY"
	ArgoSetupTrustedControllerEnv = "ARGO_SETUP_TRUSTED_CONTROLLER"
	LabelName                     = "run.ai/name"
	RunaiAdsSecretName            = "runai-ads-key"
	RunaiAdsEncryptionKeyName     = "key"
	RunaiAdsEncryptionKeyEnvVar   = "RUNAI_ADS_ENCRYPTION_KEY"
	// ClusterWideResourceLabel - customer-owned secret that
	//          needs to be replicated to all the projects in the cluster
	ClusterWideResourceLabel = "run.ai/cluster-wide"
	TemplatesEnabledEnvVar   = "RUNAI_OAUTH2_PROXY_TEMPLATES_ENABLED"
	RuntimeRulesOperandName  = "runtime-rules"
	// Workloads Auth
	WorkloadAuthSecretName       = "workloads-auth"
	WorkloadAuthCookieSecretKey  = "OAUTH2_PROXY_COOKIE_SECRET"
	WorkloadAuthClientSecretKey  = "OAUTH2_PROXY_CLIENT_SECRET"
	WorkloadAuthRedisPasswordKey = "OAUTH2_PROXY_REDIS_PASSWORD"
)
