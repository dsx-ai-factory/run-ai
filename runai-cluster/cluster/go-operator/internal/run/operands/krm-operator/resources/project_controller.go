/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"strconv"

	kaicommon "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1/common"
	kaiv1alpha1 "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	"k8s.io/utils/ptr"

	clustercommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	project_controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/project-controller"
)

func convertProjectController(runaiConfig *runaiv1.RunaiConfig, grantArgoAccess bool) *kaiv1alpha1.ProjectController {
	config := runaiConfig.Spec.ProjectController
	if config == nil {
		return nil
	}

	return &kaiv1alpha1.ProjectController{
		Service: &kaicommon.Service{
			Enabled:   config.Enabled,
			Resources: (*kaicommon.Resources)(config.Resources),
			// KAI's client defaults are lower than runai's, so leaving this unset
			// would quietly throttle the controller.
			K8sClientConfig: (*kaicommon.K8sClientConfig)(config.K8sClientConfig),
			Affinity:        config.Affinity,
			Image:           krmServiceImage(config.Image),
			// PodDisruptionBudget is left to KRM's default of disabled, matching
			// runai, which creates none.
		},
		ControllerService: &kaiv1alpha1.ProjectControllerService{
			Metrics: projectControllerMetricsPorts(config),
			// No webhook port: both validating webhooks are off, see Webhooks below.
		},
		Webhooks: &kaiv1alpha1.ProjectControllerWebhooks{
			// Project and department validation are served by the agent, so the
			// chart renders no webhook configuration and mints no certificate.
			EnableProjectValidation:    ptr.To(false),
			EnableDepartmentValidation: ptr.To(false),
		},
		Features: &kaiv1alpha1.ProjectControllerFeatures{
			CreateNamespaces:   config.CreateNamespaces,
			CreateRoleBindings: config.CreateRoleBindings,
			LimitRange:         config.LimitRange,
		},
		Profiling: projectControllerProfiling(config),
		Args: &kaiv1alpha1.ProjectControllerArgs{
			Debug:                          projectControllerDebug(config),
			ProjectNamePrefix:              ptr.To(clustercommonconstants.NamespaceRunAi),
			ProjectIDLabelKey:              ptr.To(clustercommonconstants.ProjectIdLabel),
			QueueDepartmentNameLabelKey:    ptr.To(clustercommonconstants.QueueDepartmentNameLabel),
			NamespaceVersionLabelKey:       ptr.To(clustercommonconstants.RunaiNamespaceVersionLabel),
			ResourceManualOverrideLabelKey: ptr.To(clustercommonconstants.RunaiResourceManualOverrideLabel),
			LimitRangeName:                 ptr.To(clustercommonconstants.RunaiLimitRangeName),
		},
		// No extra args: every flag the operand passed is either modelled above or
		// already passed by KRM's operator from the CR.
		ExtraProjectRoleBindings: runaiProjectRoleBindings(runaiConfig, grantArgoAccess),
		// RoleBindingsConfigMapName is deliberately unset: KRM names and owns it
		DeleteBlockers: runaiDeletionBlockers(),
		Replicas:       config.Replicas,
		// RunaiConfig carries no VPA or extra project role bindings for this
		// controller, so both stay at KRM's defaults.
	}
}

// projectControllerDeletesNamespaces reports whether deleting a project should
// also delete its generated namespace. The project controller only deletes
// namespaces it created, so the option has no effect without CreateNamespaces.
//
// The KRM ProjectController CR has no field for this yet: the controller reads
// it from the RUN_AI_PROJECT_CONTROLLER_FEATURE_FINALIZE_NS environment
// variable. Once ProjectControllerFeatures grows a matching field, the result
// is meant to be set on Features in convertProjectController.
func projectControllerDeletesNamespaces(config *project_controller.ProjectController) bool {
	if config == nil {
		return false
	}
	return ptr.Deref(config.CreateNamespaces, false) && ptr.Deref(config.DeleteNamespaceOnProjectDeletion, false)
}

func projectControllerMetricsPorts(config *project_controller.ProjectController) *kaiv1alpha1.PortMapping {
	if config.Service == nil {
		return nil
	}
	return portMapping(config.Service.Metrics.Port, config.Service.Metrics.TargetPort)
}

// projectControllerProfiling carries the port as a number; RunaiConfig stores it
// as a string, and an unparseable value is left to KRM's own default.
func projectControllerProfiling(config *project_controller.ProjectController) *kaiv1alpha1.Profiling {
	if config.Profiling == nil {
		return nil
	}

	profiling := &kaiv1alpha1.Profiling{Enabled: config.Profiling.Enabled}
	if apiPort, err := strconv.ParseInt(config.Profiling.ApiPort, 10, 32); err == nil {
		profiling.APIPort = ptr.To(int32(apiPort))
	}
	return profiling
}

// projectControllerDebug mirrors the operand: this controller takes a verbosity
// number rather than a boolean, and anything below zero means debug.
func projectControllerDebug(config *project_controller.ProjectController) *bool {
	if config.Args == nil || config.Args.Verbosity == nil {
		return nil
	}
	return ptr.To(*config.Args.Verbosity < 0)
}
