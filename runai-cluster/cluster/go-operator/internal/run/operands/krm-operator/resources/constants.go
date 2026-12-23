/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	ArgoWorkflowRole = "runai-argo-workflow"
	// RunaiAssetLabel - asset sync owned resources. values: password, access-key, docker-registry, pvc
	RunaiAssetLabel = "run.ai/asset"
	// RunaiResourceLabel - user owned secrets. values: password, access-key, docker-registry
	RunaiResourceLabel       = "run.ai/resource"
	ManagedNodesConfigName   = "runai-managed-nodes-config"
	ExcludedNodepoolName     = "runai-excluded-nodes"
	ShouldBeExcludedLabelKey = "runai.ai/to-exclude"
	// RunaiLimitRangeName is the name of the LimitRange resource
	// project-controller creates in each project namespace.
	RunaiLimitRangeName                    = "runai-limit-range"
	RunaiResourceManualOverrideLabel       = "run.ai/resource-override"
	EnforceSchedulerAnnotationName         = "runai/enforce-scheduler-name"
	QueueDepartmentNameLabel               = "runai/department-name"
	GroveTopologyAnnotation                = "run.ai/grove-topology-name"
	GroveTopologyResourceVersionAnnotation = "run.ai/grove-topology-resource-version"
	// DepartmentScopeLabel - resource (asset sync or user owned)
	//          needs to be replicated to all the projects of the department whose id is given in the value
	DepartmentScopeLabel = "run.ai/department"
	// ClusterWideResourceLabel - customer-owned secret that
	//          needs to be replicated to all the projects in the cluster
	ClusterWideResourceLabel = "run.ai/cluster-wide"
	// TenantScopeLabel - resource associated with a tenant scope assets.
	//          to be replicated to all projects in this cluster
	TenantScopeLabel = "run.ai/tenant-wide"
	NamespaceRunAi   = "runai"
	// RunaiOrgDomain is the run:ai DNS-style organization prefix used for
	// `run.ai/*` label keys and for composing the project-controller's
	// finalizer string (`run.ai.finalizers.project`).
	RunaiOrgDomain = "run.ai"
	// RunaiNamespaceVersionLabel is the label key project-controller writes
	// on managed namespaces to track their schema version.
	RunaiNamespaceVersionLabel = "runai/namespace-version"
	RunaiProjectLabel          = "project"
	RunaiQueueLabel            = "runai/queue"
	RunaiScheduler             = "runai-scheduler"
	// NodePoolNameLabel is the label key used to associate a resource with a node pool.
	NodePoolNameLabel                            = "runai/node-pool"
	LabelMarkedUnschedulableByNodePoolController = "runai/unschedulable"
	ProjectIdLabel                               = "run.ai/project-id"
	AnnotationNodepools                          = "runai-nodepools"
)
