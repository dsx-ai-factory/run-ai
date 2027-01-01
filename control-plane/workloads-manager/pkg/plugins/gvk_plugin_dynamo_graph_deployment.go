/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package plugins

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	orgUnitApi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/topology"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/clusters"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/constants"
	common "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
)

// DynamoGraphDeploymentPlugin handles DynamoGraphDeployment-specific logic
type DynamoGraphDeploymentPlugin struct{}

func (d *DynamoGraphDeploymentPlugin) ProcessManifest(manifest map[string]any, project *orgUnitApi.Project) error {
	if project == nil {
		return fmt.Errorf("project cannot be nil")
	}

	metadata, ok := manifest[constants.FieldMetadata].(map[string]any)
	if !ok {
		return fmt.Errorf("manifest metadata is missing or not a valid map")
	}

	annotations, ok := metadata[constants.FieldAnnotations].(map[string]any)
	if !ok {
		annotations = make(map[string]any)
		metadata[constants.FieldAnnotations] = annotations
	}

	if _, exists := annotations[KubeAnnotationKaiSchedulerQueue]; exists {
		return nil
	}

	annotations[KubeAnnotationKaiSchedulerQueue] = d.deriveQueueName(project)

	return nil
}

// Grove creates the PodGroup itself and skips the KAI podgrouper that reads
// owner labels. Dynamo renders the PodCliqueSet from the DGD spec instead.
func (d *DynamoGraphDeploymentPlugin) ApplyScheduling(ctx context.Context, manifest map[string]any, clusterID string, previous *PreviousManifest) error {
	// Both DGD API versions can target older operators that reject Grove-only fields.
	supported, err := checker.NewClusterCapabilitiesChecker(clusterID).ValidateClusterCapability(ctx, checker.MinVersionDynamoGroveScheduling)
	if err != nil {
		return fmt.Errorf("check Dynamo scheduling support: %w", err)
	}
	if !supported {
		return nil
	}
	// Dynamo chooses the provider once, on creation. Carry that selection in
	// the effective manifest so successive full replacements cannot switch it.
	const enableGrove = "nvidia.com/enable-grove"
	enabled, _, _ := unstructured.NestedString(manifest, constants.FieldMetadata, constants.FieldAnnotations, enableGrove)
	if previous != nil {
		original, _, _ := unstructured.NestedString(previous.Effective, constants.FieldMetadata, constants.FieldAnnotations, enableGrove)
		if strings.EqualFold(original, "false") != strings.EqualFold(enabled, "false") {
			if original == "" {
				unstructured.RemoveNestedField(manifest, constants.FieldMetadata, constants.FieldAnnotations, enableGrove)
			} else if err := unstructured.SetNestedField(manifest, original, constants.FieldMetadata, constants.FieldAnnotations, enableGrove); err != nil {
				return fmt.Errorf("preserve Dynamo provider: %w", err)
			}
			enabled = original
		}
	}
	if strings.EqualFold(enabled, "false") {
		return nil
	}
	return applyGroveScheduling(ctx, manifest, clusterID, previous)
}

func applyGroveScheduling(ctx context.Context, manifest map[string]any, clusterID string, previous *PreviousManifest) error {
	spec, ok := manifest["spec"].(map[string]any)
	if !ok {
		return nil
	}
	metadata, _ := manifest[constants.FieldMetadata].(map[string]any)
	labels, _ := metadata[constants.FieldLabels].(map[string]any)
	annotations, _ := metadata[constants.FieldAnnotations].(map[string]any)
	if priority, ok := labels[common.LabelPriorityClassName].(string); ok && priority != "" && spec["priorityClassName"] == nil {
		spec["priorityClassName"] = priority
	}
	const delay = "kai.scheduler/preemption-delay"
	setGroveMetadata(spec, constants.FieldLabels, common.LabelPreemptibilityName, labels[common.LabelPreemptibilityName])
	setGroveMetadata(spec, constants.FieldAnnotations, delay, annotations[delay])

	if spec["topologyConstraint"] != nil || hasIncompatibleGroveTopology(spec) {
		return nil
	}
	// Dynamo topology is immutable. Do not re-resolve a binding on edit, even
	// if the original deployment had no placement and a binding now exists.
	if previous != nil {
		preserveGrovePlacement(spec, previous)
		return nil
	}
	name, _ := annotations[topology.KAITopologyAnnotationKey].(string)
	required, _ := annotations[topology.KAITopologyAnnotationRequiredKey].(string)
	preferred, _ := annotations[topology.KAITopologyAnnotationPreferredKey].(string)
	if name == "" || (required == "" && preferred == "") {
		return nil
	}
	res, err := clusters.Get().GetNetworkTopologies(ctx, []string{"name==" + name, "clusterId==" + clusterID})
	if err != nil {
		return fmt.Errorf("resolve Grove topology %q: %w", name, err)
	}
	if res == nil || len(res.NetworkTopologies) != 1 {
		return nil
	}
	t := res.NetworkTopologies[0]
	binding := t.GroveTopology.Get()
	if t.ClusterId != clusterID || t.Name != name || binding == nil || binding.Name == "" || len(binding.Domains) != len(t.Levels) {
		return nil
	}
	// KRM links by name. Only an in-sync binding guarantees that Grove's
	// ordered domains correspond to these KAI node label keys.
	if !slices.ContainsFunc(binding.Conditions, func(c clusterApi.NetworkTopologyGroveCondition) bool {
		return c.GetType() == "SchedulerTopologyDrift" && c.GetStatus() == "False"
	}) {
		return nil
	}
	pack := make(map[string]any)
	for kind, label := range map[string]string{"required": required, "preferred": preferred} {
		if label == "" {
			continue
		}
		level := slices.Index(t.Levels, label)
		if level < 0 || binding.Domains[level] == "" || slices.Contains(t.Levels[level+1:], label) {
			return nil
		}
		pack[kind] = binding.Domains[level]
	}
	spec["providerOverride"] = grovePlacement(binding.Name, pack)
	return nil
}

// Dynamo's typed packDomain is always required. The PodCliqueSet override
// preserves both placement modes and keeps KAI labels in workload reporting.
// Dynamo 1.7 requires the alpha override API even for a beta DGD.
func grovePlacement(name string, pack map[string]any) map[string]any {
	return map[string]any{
		"apiVersion": "grove.io/v1alpha1", "target": "PodCliqueSet",
		"value": map[string]any{"spec": map[string]any{"template": map[string]any{
			"topologyConstraint": map[string]any{"topologyName": name, "pack": pack},
		}}},
	}
}

func preserveGrovePlacement(spec map[string]any, previous *PreviousManifest) {
	raw, _ := previous.Raw["spec"].(map[string]any)
	effective, _ := previous.Effective["spec"].(map[string]any)
	if raw["topologyConstraint"] == nil && effective["topologyConstraint"] != nil {
		spec["topologyConstraint"] = effective["topologyConstraint"]
		return
	}
	if raw["providerOverride"] != nil {
		return
	}
	// Restore only placement, never other fields from an old policy.
	constraint, _, _ := unstructured.NestedMap(effective, "providerOverride", "value", "spec", "template", "topologyConstraint")
	name, _ := constraint["topologyName"].(string)
	pack, _ := constraint["pack"].(map[string]any)
	if name != "" && len(pack) > 0 {
		spec["providerOverride"] = grovePlacement(name, pack)
	}
}

// Dynamo rejects provider placement for LPX and in combination with typed
// constraints. Leave existing overrides at any scope to their author.
func hasIncompatibleGroveTopology(spec map[string]any) bool {
	if spec["providerOverride"] != nil {
		return true
	}
	incompatible := func(value any) bool {
		component, _ := value.(map[string]any)
		if component["type"] == "lpx" || component["componentType"] == "lpx" || component["providerOverride"] != nil || component["topologyConstraint"] != nil {
			return true
		}
		roles, _ := component["roles"].([]any)
		return slices.ContainsFunc(roles, func(value any) bool {
			role, _ := value.(map[string]any)
			return role["providerOverride"] != nil
		})
	}
	services, _ := spec["services"].(map[string]any)
	for _, service := range services {
		if incompatible(service) {
			return true
		}
	}
	components, _ := spec["components"].([]any)
	return slices.ContainsFunc(components, incompatible)
}

func setGroveMetadata(spec map[string]any, field, key string, value any) {
	if value == nil || value == "" {
		return
	}
	if spec[field] == nil {
		spec[field] = make(map[string]any)
	}
	if metadata, ok := spec[field].(map[string]any); ok && metadata[key] == nil {
		metadata[key] = value
	}
}

// deriveQueueName isolates the logic for naming
func (d *DynamoGraphDeploymentPlugin) deriveQueueName(project *orgUnitApi.Project) string {
	queueName := project.Name
	pools := project.GetDefaultNodePools()

	if len(pools) > 0 {
		firstPool := pools[0]
		if firstPool != DefaultNodepoolName {
			queueName = fmt.Sprintf("%s-%s", queueName, firstPool)
		}
	}

	return queueName
}
