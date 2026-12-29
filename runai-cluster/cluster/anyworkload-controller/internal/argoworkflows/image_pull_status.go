/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argoworkflows

import (
	"context"

	dromosv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func (p *imagePullPlugin) Status(_ context.Context, runner *dromosv1.WorkloadRunner, _ client.Client,
	status framework.PluginStatusSetter, state *reconcile.State,
) error {
	// The previous plugin name could leave an Unknown status after a transient
	// failure. Retaining it after the rename would keep running workflows initializing.
	delete(runner.Status.Plugins, "argo-image-pull")
	condition := metav1.Condition{
		Type: "ImagePullCredentialsReady", Status: metav1.ConditionTrue,
		Reason: "Ready", Message: "Argo image-pull credential preparation succeeded",
		ObservedGeneration: runner.Generation,
	}
	phase := dromosv1.PluginPhaseReady
	if issues := state.PluginIssues(p); len(issues) > 0 {
		phase = dromosv1.PluginPhaseInitializing
		condition.Status = metav1.ConditionFalse
		condition.Reason = "PreparationPending"
		condition.Message = issues[0].Error()
	}
	status.SetCondition(condition)
	status.SetPhase(phase)
	return nil
}

var _ framework.StatusPlugin = &imagePullPlugin{}
