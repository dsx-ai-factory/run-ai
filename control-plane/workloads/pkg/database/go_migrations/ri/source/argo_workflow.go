/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package source

import (
	"fmt"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	clusterconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	kartav1alpha1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	"k8s.io/utils/ptr"
)

func GetArgoWorkflowRIConfiguration() KartaConfiguration {
	return KartaConfiguration{
		Category:       "Deploy",
		Priority:       "very-high",
		Preemptibility: openapi.WORKLOADTYPEPREEMPTIBILITY_NON_PREEMPTIBLE,
		Kartas: []models.Karta{
			BuildArgoWorkflowV1alpha1(),
		},
	}
}

func BuildArgoWorkflowV1alpha1() models.Karta {
	return models.Karta{
		Spec: kartav1alpha1.KartaSpec{
			StructureDefinition: kartav1alpha1.StructureDefinition{
				RootComponent: kartav1alpha1.ComponentDefinition{
					Name: "workflow",
					Kind: &kartav1alpha1.GroupVersionKind{
						Group:   commonconstants.ArgoWorkflowGroup,
						Version: "v1alpha1",
						Kind:    commonconstants.ArgoWorkflowKind,
					},
					StatusDefinition: buildArgoWorkflowStatusDefinition(),
					SpecDefinition: &kartav1alpha1.SpecDefinition{
						FragmentedPodSpecDefinition: &kartav1alpha1.FragmentedPodSpecDefinition{
							PodAffinityPath:   ptr.To(".spec.affinity.podAffinity"),
							NodeAffinityPath:  ptr.To(".spec.affinity.nodeAffinity"),
							SchedulerNamePath: ptr.To(".spec.schedulerName"),
						},
						MetadataPath: ptr.To("spec.workflowMetadata"),
					},
					ScaleDefinition: &kartav1alpha1.ScaleDefinition{
						ReplicasPath: ptr.To(".spec.parallelism"),
					},
				},
				ChildComponents: []kartav1alpha1.ComponentDefinition{{
					Kind: &kartav1alpha1.GroupVersionKind{
						Group:   "",
						Version: "v1",
						Kind:    "Pod",
					},
					Name: "templates[].name",
					SpecDefinition: &kartav1alpha1.SpecDefinition{
						FragmentedPodSpecDefinition: &kartav1alpha1.FragmentedPodSpecDefinition{
							PodAffinityPath:       ptr.To("spec.templates[].affinity.podAffinity"),
							NodeAffinityPath:      ptr.To("spec.templates[].affinity.nodeAffinity"),
							AnnotationsPath:       ptr.To("spec.templates[].metadata.annotations"),
							LabelsPath:            ptr.To("spec.templates[].metadata.labels"),
							PriorityClassNamePath: ptr.To("spec.templates[].priorityClassName"),
							SchedulerNamePath:     ptr.To("spec.templates[].schedulerName"),
						},
						MetadataPath: ptr.To("spec.templates[].metadata"),
					},
					ScaleDefinition: &kartav1alpha1.ScaleDefinition{
						ReplicasPath: ptr.To(".spec.templates[].parallelism"),
					},
					OwnerRef: ptr.To("workflow"),
				},
				},
			},
		},
	}
}

func buildArgoWorkflowStatusDefinition() *kartav1alpha1.StatusDefinition {
	notCanceled := fmt.Sprintf(`(.metadata.labels["%s"] != "%s" or (.spec.shutdown // "") == "")`, commonconstants.ConvertedFromNativeLabel, clusterconstants.BoolTrueAsString)
	canceled := fmt.Sprintf(`(.metadata.labels["%s"] == "%s" and (.spec.shutdown // "") != "")`, commonconstants.ConvertedFromNativeLabel, clusterconstants.BoolTrueAsString)
	const terminal = `(.status.phase == "Succeeded" or .status.phase == "Failed" or .status.phase == "Error")`

	return &kartav1alpha1.StatusDefinition{
		PhaseDefinition: &kartav1alpha1.PhaseDefinition{
			Path: ".status.phase",
		},
		ConditionsDefinition: &kartav1alpha1.ConditionsDefinition{
			Path:            ".status.conditions",
			TypeFieldName:   "type",
			StatusFieldName: "status",
		},
		StatusMappings: kartav1alpha1.StatusMappings{
			Running: []kartav1alpha1.StatusMatcher{
				{ByExpression: &kartav1alpha1.ExpressionMatcher{
					Expression:     fmt.Sprintf(`%s and .status.phase == "Running"`, notCanceled),
					ExpectedResult: clusterconstants.BoolTrueAsString,
				}},
			},
			Completed: []kartav1alpha1.StatusMatcher{
				{ByExpression: &kartav1alpha1.ExpressionMatcher{
					Expression:     fmt.Sprintf(`%s and .status.phase == "Succeeded"`, notCanceled),
					ExpectedResult: clusterconstants.BoolTrueAsString,
				}},
			},
			Failed: []kartav1alpha1.StatusMatcher{
				{ByExpression: &kartav1alpha1.ExpressionMatcher{
					Expression:     fmt.Sprintf(`%s and (.status.phase == "Failed" or .status.phase == "Error")`, notCanceled),
					ExpectedResult: clusterconstants.BoolTrueAsString,
				}},
			},
			// Native cancellation uses the shared workloads UI's Stopping/Stopped states.
			Suspending: []kartav1alpha1.StatusMatcher{
				{ByExpression: &kartav1alpha1.ExpressionMatcher{
					Expression:     fmt.Sprintf(`%s and (%s | not)`, canceled, terminal),
					ExpectedResult: clusterconstants.BoolTrueAsString,
				}},
			},
			Suspended: []kartav1alpha1.StatusMatcher{
				{ByExpression: &kartav1alpha1.ExpressionMatcher{
					Expression:     fmt.Sprintf(`%s and %s`, canceled, terminal),
					ExpectedResult: clusterconstants.BoolTrueAsString,
				}},
			},
		},
	}
}
