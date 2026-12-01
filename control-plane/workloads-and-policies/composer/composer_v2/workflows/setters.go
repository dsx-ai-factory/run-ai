/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	openapi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	pcreds "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/personalcreds"
	corev1 "k8s.io/api/core/v1"
)

type imagePullSecretsTarget struct {
	spec   *wfv1.WorkflowSpec
	config *openapi.WorkloadV2Configuration
}

// imagePullSecretsToWorkflow adds a task's image pull secrets to the workflow's, since an Argo template can't set its
// own. A user credential is replaced by the copy of its secret that the WorkloadRunner's plugin creates in the
// workflow's namespace.
func imagePullSecretsToWorkflow(src []string, target any, cookie any) *workloadsApi.Error {
	pullSecretsTarget, ok := target.(*imagePullSecretsTarget)
	if !ok || pullSecretsTarget == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("imagePullSecretsToWorkflow: target type %T is not a non-nil *imagePullSecretsTarget", target))
	}
	credsCookie, ok := cookie.(*composer_v2.PersonalCredsCookie)
	if !ok || credsCookie == nil {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("imagePullSecretsToWorkflow: cookie type %T is not a non-nil *PersonalCredsCookie", cookie))
	}

	for _, secretName := range src {
		name := secretName
		if strings.HasPrefix(secretName, composer.UserCredentialsPrefix+":") {
			sourceSecret, _, parseErr := composer.ParseUserCredentialRef(secretName)
			if parseErr != nil {
				return parseErr
			}
			composer.RecordUserCredSource(pullSecretsTarget.config, sourceSecret)
			name = pcreds.DestName(credsCookie.WorkloadName, sourceSecret)
		}
		if !slices.ContainsFunc(pullSecretsTarget.spec.ImagePullSecrets, func(secret corev1.LocalObjectReference) bool { return secret.Name == name }) {
			pullSecretsTarget.spec.ImagePullSecrets = append(pullSecretsTarget.spec.ImagePullSecrets, corev1.LocalObjectReference{Name: name})
		}
	}
	return nil
}
