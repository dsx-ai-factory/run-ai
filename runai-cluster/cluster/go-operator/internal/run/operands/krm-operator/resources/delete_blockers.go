/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	kaiv1alpha1 "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// ClusterWideResourceLabel - customer-owned secret that
	//          needs to be replicated to all the projects in the cluster
	ClusterWideResourceLabel = "run.ai/cluster-wide"
	// DepartmentScopeLabel - resource (asset sync or user owned)
	//          needs to be replicated to all the projects of the department whose id is given in the value
	DepartmentScopeLabel = "run.ai/department"
	// RunaiAssetLabel - asset sync owned resources. values: password, access-key, docker-registry, pvc
	RunaiAssetLabel = "run.ai/asset"
	// RunaiResourceLabel - user owned secrets. values: password, access-key, docker-registry
	RunaiResourceLabel = "run.ai/resource"
	// TenantScopeLabel - resource associated with a tenant scope assets.
	//          to be replicated to all projects in this cluster
	TenantScopeLabel = "run.ai/tenant-wide"
)

// runaiDeletionBlockers is the runai-specific set of project-deletion blockers,
// reproducing the historically hard-coded Workload/DataVolume/Secret/PVC set.
// KRM's operator writes them into the ConfigMap its project-controller reads, so
// this is the single source of truth for the runai packaging.
//
// Blockers sharing a displayName (Workloads, Secrets) are grouped by the
// controller into a single project condition.
//
// A blocker the controller lacks RBAC to list is an error that blocks deletion
// outright, so the chart must keep granting get/list/watch on every kind here.
func runaiDeletionBlockers() []kaiv1alpha1.DeleteBlocker {
	const (
		runaiGroup = "run.ai"
		v2alpha1   = "v2alpha1"
		v1alpha1   = "v1alpha1"
		workloads  = "Workloads"
	)
	assetKinds := []string{"password", "access-key", "generic", "docker-registry"}

	// projectScopeExpressions excludes department / cluster-wide / tenant-wide scoped
	// resources, matching common.getProjectScopeLabelSelector in project-controller.
	projectScopeExpressions := []metav1.LabelSelectorRequirement{
		{Key: DepartmentScopeLabel, Operator: metav1.LabelSelectorOpDoesNotExist},
		{Key: ClusterWideResourceLabel, Operator: metav1.LabelSelectorOpDoesNotExist},
		{Key: TenantScopeLabel, Operator: metav1.LabelSelectorOpDoesNotExist},
	}

	projectScopeWithType := func(typeLabel string) *metav1.LabelSelector {
		exprs := append(projectScopeExpressions, metav1.LabelSelectorRequirement{
			Key: typeLabel, Operator: metav1.LabelSelectorOpIn, Values: assetKinds,
		})
		return &metav1.LabelSelector{MatchExpressions: exprs}
	}

	return []kaiv1alpha1.DeleteBlocker{
		{DisplayName: workloads, Group: runaiGroup, Version: v2alpha1, Kind: "TrainingWorkload"},
		{DisplayName: workloads, Group: runaiGroup, Version: v2alpha1, Kind: "InferenceWorkload"},
		{DisplayName: workloads, Group: runaiGroup, Version: v2alpha1, Kind: "DistributedWorkload"},
		{DisplayName: workloads, Group: runaiGroup, Version: v2alpha1, Kind: "InteractiveWorkload"},
		{DisplayName: workloads, Group: runaiGroup, Version: v1alpha1, Kind: "ExternalWorkload"},
		{DisplayName: workloads, Group: runaiGroup, Version: v1alpha1, Kind: "DistributedInferenceWorkload"},
		{DisplayName: workloads, Group: runaiGroup, Version: "v1", Kind: "RunaiJob"},
		{DisplayName: workloads, Group: runaiGroup, Version: v1alpha1, Kind: "WorkloadRunner"},
		{DisplayName: "DataVolumes", Group: runaiGroup, Version: v1alpha1, Kind: "DataVolume"},
		{DisplayName: "Secrets", Group: "", Version: "v1", Kind: "Secret",
			LabelSelector: projectScopeWithType(RunaiResourceLabel)},
		{DisplayName: "Secrets", Group: "", Version: "v1", Kind: "Secret",
			LabelSelector: projectScopeWithType(RunaiAssetLabel)},
		{DisplayName: "Pvcs", Group: "", Version: "v1", Kind: "PersistentVolumeClaim",
			LabelSelector: &metav1.LabelSelector{MatchExpressions: projectScopeExpressions}},
	}
}
