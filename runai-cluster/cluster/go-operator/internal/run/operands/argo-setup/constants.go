/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argosetup

const (
	ArgoWorkflowLabel               = "workflows.argoproj.io/workflow"
	ArgoSetupValidationName         = "runai-argo-setup"
	ArgoSetupMutationName           = "runai-argo-setup-pod"
	ArgoSetupPodMutationPath        = "/mutate-argo-setup-pod"
	ArgoSetupPodValidationPath      = "/validate-argo-setup-pod"
	ArgoSetupResourceValidationPath = "/validate-argo-setup-resource-v3"
	ArgoSetupServiceMutationPath    = "/mutate-argo-setup-service"
	ArgoSetupWorkflowUIDLabel       = "run.ai/argo-setup-workflow-uid"
	ArgoSetupProofAnnotation        = "run.ai/argo-pod-admission-proof"
	ArgoSetupPermissionResource     = "argoworkflowsetups"
	RunaiAnyworkloadControllerName  = "anyworkload-controller"
	LabelApp                        = "app"
)
