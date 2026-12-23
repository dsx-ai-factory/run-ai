/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	kaiv1 "github.com/kai-scheduler/api/kai/v1"
	kaicommon "github.com/kai-scheduler/api/kai/v1/common"
	v1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
)

const (
	// NodePoolNameLabel is the label key used to associate a resource with a node pool.
	NodePoolNameLabel = "runai/node-pool"
	RunaiQueueLabel   = "runai/queue"
	RunaiScheduler    = "runai-scheduler"
)

func convertKAIGlobal(runaiConfig *runaiv1.RunaiConfig, gpuSharingMode kaicommon.GpuSharingMode) *kaiv1.GlobalConfig {
	// Image pull secrets (the control-plane registry secret runai-reg-creds plus any
	// additional secrets) are chart-configured and delivered via AdditionalImagePullSecrets;
	// they go in the ImagePullSecrets slice (the singular ImagePullSecret field is deprecated).
	imagePullSecrets := runaiConfig.Spec.Internal.Global.AdditionalImagePullSecrets

	globalConfig := &kaiv1.GlobalConfig{
		Affinity:                          utils.GetAffinity(runaiConfig),
		Tolerations:                       utils.GetTolerations(runaiConfig),
		DaemonsetsTolerations:             runaiConfig.Spec.Global.DaemonsetsTolerations,
		SecurityContext:                   (*v1.SecurityContext)(runaiConfig.Spec.Global.SecurityContext),
		ImagePullSecrets:                  imagePullSecrets,
		ReplicaCount:                      runaiConfig.Spec.Global.ReplicaCount,
		SchedulerName:                     ptr.To(RunaiScheduler),
		QueueLabelKey:                     ptr.To(RunaiQueueLabel),
		NodePoolLabelKey:                  ptr.To(NodePoolNameLabel),
		RequireDefaultPodAntiAffinityTerm: ptr.To(runaiConfig.Spec.Global.RequireDefaultPodAntiAffinity),
		VPA:                               convertVPA(runaiConfig.Spec.Global.VPA),
		FIPSOnly:                          ptr.To(runaiConfig.Spec.Internal.Global.FipsMode == "only"),
		// NvFractions unless the cluster cannot do fractions at all (see gpuSharingModeFor). Never
		// the legacy modes: a node that cannot run CUDA-native fractions keeps the workload
		// Pending rather than falling back to the unenforced legacy ones.
		GpuSharingMode: ptr.To(gpuSharingMode),
	}

	if runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor == runv1internal.KubernetesFlavorOpenShift {
		globalConfig.Openshift = ptr.To(true)
	}

	return globalConfig
}
