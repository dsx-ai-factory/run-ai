/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package anyworkload_controller

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/anyworkload-controller/resources"
	runutils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/admissionpolicy"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/utils"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"sigs.k8s.io/controller-runtime/pkg/log"

	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
)

const (
	// Name specifies the name of this operand for logging purposes.
	name = operands.RunaiAnyworkloadControllerName
)

// RBAC permissions the operand requires for resource management
//+kubebuilder:rbac:namespace=runai,groups=apps,resources=deployments,verbs=get;create;update;watch;patch;delete;list
//+kubebuilder:rbac:namespace=runai,groups="",resources=serviceaccounts,verbs=get;create;update;watch;patch;delete;list
//+kubebuilder:rbac:namespace=runai,groups="",resources=services,verbs=get;create;update;watch;patch;delete;list
//+kubebuilder:rbac:namespace=runai,groups="",resources=secrets,verbs=get;create;update;watch;patch;delete;list
//+kubebuilder:rbac:namespace=runai,groups=monitoring.coreos.com,resources=servicemonitors,verbs=get;create;update;watch;patch;delete;list
//+kubebuilder:rbac:groups=admissionregistration.k8s.io,resources=validatingadmissionpolicies,verbs=get;create;update;watch;patch;delete;list
//+kubebuilder:rbac:groups=admissionregistration.k8s.io,resources=validatingadmissionpolicybindings,verbs=get;create;update;watch;patch;delete;list

type operand struct {
	runaiConfig *runv1.RunaiConfig
	resources   []operands.Resource

	// Keep serving the fail-closed Argo webhooks during disable until their
	// configurations are gone and the API server can stop calling them.
	retainForArgoAdmission bool
}

func (o *operand) Name() string {
	return name
}

func (o *operand) Resources() []operands.Resource {
	return o.resources
}

func (o *operand) Status(ctx context.Context) (operands.Status, error) {
	return utils.Status(ctx, o.resources)
}

func (o *operand) Enabled() bool {
	return *o.runaiConfig.Spec.AnyworkloadController.Enabled || o.retainForArgoAdmission
}

func Operand(ctx context.Context, k8sReader kc.HybridClient, runaiConfig *runv1.RunaiConfig) operands.Operand {
	var retainForArgoAdmission bool
	if !*runaiConfig.Spec.AnyworkloadController.Enabled {
		installed, err := runutils.ArgoSetupAdmissionInstalled(ctx, k8sReader)
		if err != nil {
			log.FromContext(ctx).Error(err, "Retaining AnyWorkload while Argo admission state is unknown")
		}
		retainForArgoAdmission = installed || err != nil
	}
	operandResources := []operands.Resource{
		resources.NewDeploymentResource(name, k8sReader, runaiConfig),
		resources.NewServiceAccountResource(name, k8sReader, runaiConfig),
		resources.NewServiceResource(name, k8sReader, runaiConfig),
		resources.NewServiceMonitorResource(name, k8sReader, runaiConfig),
		resources.NewSecretResource(name, k8sReader, runaiConfig),
		resources.NewArgoSetupSecretResource(name, k8sReader, runaiConfig.Namespace),
	}
	operandResources = append(operandResources, admissionpolicy.NewResources(
		name,
		k8sReader,
		resources.ValidatingAdmissionPolicyDefinition(runaiConfig),
	)...)

	return &operand{
		runaiConfig:            runaiConfig,
		resources:              operandResources,
		retainForArgoAdmission: retainForArgoAdmission,
	}
}
