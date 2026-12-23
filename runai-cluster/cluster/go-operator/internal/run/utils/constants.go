/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

const (
	ArgoWorkflowRole                = "runai-argo-workflow"
	ArgoSetupValidationName         = "runai-argo-setup"
	ArgoSetupMutationName           = "runai-argo-setup-pod"
	ArgoSetupPodMutationPath        = "/mutate-argo-setup-pod"
	ArgoSetupPodValidationPath      = "/validate-argo-setup-pod"
	ArgoSetupResourceValidationPath = "/validate-argo-setup-resource-v3"
	ArgoSetupServiceMutationPath    = "/mutate-argo-setup-service"
	RunaiAnyworkloadControllerName  = "anyworkload-controller"
)
