/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package constants

const (
	ArgoWorkflowLabel               = "workflows.argoproj.io/workflow"
	ArgoWorkflowNodeIDAnnotation    = "workflows.argoproj.io/node-id"
	ArgoWorkflowRole                = "runai-argo-workflow"
	ArgoSetupValidationName         = "runai-argo-setup"
	ArgoSetupMutationName           = "runai-argo-setup-pod"
	ArgoSetupPodMutationPath        = "/mutate-argo-setup-pod"
	ArgoSetupPodValidationPath      = "/validate-argo-setup-pod"
	ArgoSetupResourceValidationPath = "/validate-argo-setup-resource-v3"
	ArgoSetupServiceMutationPath    = "/mutate-argo-setup-service"
	ArgoWorkflowGroupLabel          = "run.ai/workflow-group"
	ArgoSetupWorkflowUIDLabel       = "run.ai/argo-setup-workflow-uid"
	ArgoSetupProofAnnotation        = "run.ai/argo-pod-admission-proof"
	ArgoSetupControllerAnnotation   = "run.ai/argo-setup-controller"
	ArgoSetupPermissionResource     = "argoworkflowsetups"
	ArgoSetupSigningKeyEnv          = "ARGO_SETUP_SIGNING_KEY"
	ArgoSetupTrustedControllerEnv   = "ARGO_SETUP_TRUSTED_CONTROLLER"
)
