/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package source

import (
	"fmt"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	karta "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	"k8s.io/utils/ptr"
)

const (
	llmisvcRootComponent   = "llminferenceservice"
	llmisvcCategory        = "Deploy"
	llmisvcPriority        = "very-high"
	llmisvcConditionsPath  = ".status.conditions"
	llmisvcConditionType   = "type"
	llmisvcConditionStatus = "status"
	llmisvcAppsGroup       = "apps"
	llmisvcDeploymentKind  = "Deployment"
	llmisvcLWSGroup        = "leaderworkerset.x-k8s.io"
	llmisvcLWSKind         = "LeaderWorkerSet"
	llmisvcPodGroup        = "role"
	llmisvcNameLabel       = `.metadata.labels["app.kubernetes.io/name"]`
	llmisvcComponentKey    = `.metadata.labels["app.kubernetes.io/component"]`
)

func GetKserveLLMInferenceServiceRIConfiguration() KartaConfiguration {
	return KartaConfiguration{
		Category:       llmisvcCategory,
		Priority:       llmisvcPriority,
		Preemptibility: openapi.WORKLOADTYPEPREEMPTIBILITY_NON_PREEMPTIBLE,
		Kartas: []models.Karta{
			BuildKServeLLMInferenceServiceV1alpha1(),
			BuildKServeLLMInferenceServiceV1alpha2(),
		},
	}
}

// BuildKServeLLMInferenceServiceV1alpha1 returns the built-in Karta for LLMInferenceService
// v1alpha1. Every field and condition it reads is identical to v1alpha2 (the storage version
// and conversion hub), so it is registered to accept manifests still written for v1alpha1.
func BuildKServeLLMInferenceServiceV1alpha1() models.Karta {
	return buildKServeLLMInferenceService("v1alpha1")
}

// BuildKServeLLMInferenceServiceV1alpha2 returns the built-in Karta for LLMInferenceService
// v1alpha2.
//
// Keep in sync: workloads-manager tests read a JSON copy of this Karta from
// control-plane/workloads-manager/pkg/services/testdata/ownership/krt-v1alpha2-serving-kserve-io-llminferenceservice.json
// (pod ownership stamping and the Workloads V2 dryRun tests). It is not generated
// automatically: after changing this definition, regenerate it by JSON-marshalling
// karta.Karta(BuildKServeLLMInferenceServiceV1alpha2()), keeping only spec, dropping null
// fields, and wrapping it with apiVersion run.ai/v1alpha1 and kind Karta.
func BuildKServeLLMInferenceServiceV1alpha2() models.Karta {
	return buildKServeLLMInferenceService("v1alpha2")
}

// Status expression fragments. Running, Failed and Initializing are mutually exclusive,
// because consumers rank matched statuses differently.
const (
	llmisvcReady = `([.status.conditions[]? | select(.type == "Ready" and .status == "True")] | length > 0)`
	// KServe stops a service through this annotation and then reports reason Stopped.
	llmisvcStopped = `((((.metadata.annotations["serving.kserve.io/stop"] // "") | ascii_downcase) == "true")
		or ([.status.conditions[]? | select(.reason == "Stopped")] | length > 0))`
	// A preset merge failure, or a reason that needs a spec or cluster fix. Transient
	// Reconcile*Error reasons are left out. ProgressDeadlineExceeded is listed only for the
	// scheduler: for the workloads KServe copies the Deployment's Available condition last,
	// which overwrites the Progressing reason.
	llmisvcFailed = `([.status.conditions[]? | select(.status == "False" and (
		(.type == "PresetsCombined" and (.reason // "") != "Stopped")
		or ((.reason // "") | IN(
			"RefsInvalid",
			"InvalidHTTPRoute",
			"InvalidPVCEvictorConfiguration",
			"UnsupportedSchedulerPlugin",
			"UnsafeKVEventsZMQEndpoint",
			"ScalingCRDNotFound"))
		or (.type == "SchedulerWorkloadReady" and .reason == "ProgressDeadlineExceeded")
	))] | length > 0)`
	// Pods rolling out or routing waiting on its Gateway, routes or pool. A LeaderWorkerSet
	// that loses availability keeps reason AllGroupsReady. A crash-looping Deployment also
	// reports MinimumReplicasUnavailable; KServe gives no separate signal for it.
	llmisvcProgressing = `([.status.conditions[]? | select(.status == "False" and ((.reason // "") | IN(
		"MinimumReplicasUnavailable",
		"Progressing",
		"AllGroupsReady",
		"WaitingForGateway",
		"GatewaysNotReady",
		"GatewayPreconditionNotMet",
		"HTTPRoutesNotReady",
		"InferencePoolNotReady")))] | length > 0)`
)

// Component guards and scale expressions. Each guard yields the owning spec object
// (WorkloadSpec or SchedulerSpec) only while KServe creates the component, and nothing
// otherwise.
const (
	// replicas and scaling are mutually exclusive in a WorkloadSpec.
	llmisvcWorkloadReplicas  = `(.replicas // .scaling.minReplicas // 1)`
	llmisvcSchedulerReplicas = `(.replicas // 1)`
	// Mirrors ParallelismSpec.GetSize: data/dataLocal when data parallel, else pipeline.
	llmisvcGroupSize = `((.parallelism // {}) as $p
		| if (($p.data // 0) > 0 or ($p.dataLocal // 0) > 0)
			then ([((([($p.data // 1), 1] | max) / ([($p.dataLocal // 1), 1] | max)) | floor), 1] | max)
		elif (($p.pipeline // 0) > 0) then $p.pipeline
		else 1 end)`
	// KServe creates no scheduler Deployment when the scheduler references an existing InferencePool.
	llmisvcSchedulerActive = `(.spec.router.scheduler | select(. != null and ((.pool.ref.name // "") == "")))`
)

var (
	llmisvcDeploymentGVK = &karta.GroupVersionKind{Group: llmisvcAppsGroup, Version: "v1", Kind: llmisvcDeploymentKind}
	llmisvcLWSGVK        = &karta.GroupVersionKind{Group: llmisvcLWSGroup, Version: "v1", Kind: llmisvcLWSKind}
)

// TODO: resolve LLMInferenceServiceConfig references. KServe merges the service with the
// configs in spec.baseRefs and the default presets; that result picks the topology (worker,
// prefill, prefill.worker, router.scheduler, parallelism) and supplies the pod templates.
// This Karta reads only the LLMInferenceService object, so:
//   - Topology guards: a worker, prefill or scheduler that comes only from a config has no
//     instance. Its pods match their component by label, but receive neither write-back
//     (e.g. schedulerName) nor ownership labels, and their pod group gets minimum size 0.
//   - Scale: replicas, parallelism (LeaderWorkerSet group size), scaling bounds and
//     router.scheduler.replicas fall back to defaults when set only in a config.
//   - Pod spec reads: containers (so GPU requests), schedulerName, priorityClassName, affinity,
//     resourceClaims, labels and annotations show only what the object itself sets.
//
// Not affected: status (written by KServe), pod selectors and gang keys (labels on the real
// pods), and writes, because KServe applies the service last, so values written here win.
func buildKServeLLMInferenceService(version string) models.Karta {
	const expressionTrue = "true"

	// Ready=False alone cannot mean Failed: KServe also reports it while Deployments roll out
	// (MinimumReplicasUnavailable) and when the service is stopped (reason Stopped).
	notReady := "(" + llmisvcReady + " | not)"
	failedExpression := notReady + " and " + llmisvcFailed
	initializingExpression := notReady + " and (" + llmisvcStopped + " | not) and (" +
		llmisvcFailed + " | not) and " + llmisvcProgressing

	childComponents := append(
		llmisvcWorkloadComponents("workload", ".spec", "llminferenceservice-workload",
			"llminferenceservice-workload-leader", "llminferenceservice-workload-worker"),
		// KServe puts the role before the prefill suffix for multi-node prefill pods.
		llmisvcWorkloadComponents("prefill", ".spec.prefill", "llminferenceservice-workload-prefill",
			"llminferenceservice-workload-leader-prefill", "llminferenceservice-workload-worker-prefill")...,
	)
	childComponents = append(childComponents, llmisvcComponent(
		"scheduler", llmisvcDeploymentGVK, llmisvcSchedulerActive, "template",
		"llminferenceservice-router-scheduler",
		karta.ScaleDefinition{ReplicasPath: ptr.To(llmisvcSchedulerActive + " | " + llmisvcSchedulerReplicas)},
	))

	// One pod group per pod role of a service. The pod grouper takes the minimum size from
	// the pod's own component, so all pods of one group must come from one component.
	members := make([]karta.PodGroupMemberDefinition, 0, len(childComponents))
	for _, component := range childComponents {
		members = append(members, karta.PodGroupMemberDefinition{
			ComponentName:   component.Name,
			GroupByKeyPaths: []string{llmisvcNameLabel, llmisvcComponentKey},
		})
	}

	return models.Karta{
		Spec: karta.KartaSpec{
			StructureDefinition: karta.StructureDefinition{
				RootComponent: karta.ComponentDefinition{
					Name: llmisvcRootComponent,
					Kind: &karta.GroupVersionKind{
						Group:   "serving.kserve.io",
						Version: version,
						Kind:    "LLMInferenceService",
					},
					// Ref: https://kserve.github.io/website/docs/model-serving/generative-inference/llmisvc/llmisvc-status
					StatusDefinition: &karta.StatusDefinition{
						ConditionsDefinition: &karta.ConditionsDefinition{
							Path:             llmisvcConditionsPath,
							TypeFieldName:    llmisvcConditionType,
							StatusFieldName:  llmisvcConditionStatus,
							MessageFieldName: ptr.To("message"),
						},
						StatusMappings: karta.StatusMappings{
							Initializing: []karta.StatusMatcher{
								{
									ByExpression: &karta.ExpressionMatcher{
										Expression:     initializingExpression,
										ExpectedResult: expressionTrue,
									},
								},
							},
							Running: []karta.StatusMatcher{
								{
									// Ready aggregates PresetsCombined, WorkloadsReady and RouterReady.
									ByExpression: &karta.ExpressionMatcher{
										Expression:     llmisvcReady,
										ExpectedResult: expressionTrue,
									},
								},
							},
							Failed: []karta.StatusMatcher{
								{
									ByExpression: &karta.ExpressionMatcher{
										Expression:     failedExpression,
										ExpectedResult: expressionTrue,
									},
								},
							},
						},
					},
				},
				ChildComponents: childComponents,
			},
			Instructions: karta.OptimizationInstructions{
				GangScheduling: &karta.GangSchedulingInstruction{
					PodGroups: []karta.PodGroupDefinition{
						{
							Name:    llmisvcPodGroup,
							Members: members,
						},
					},
				},
			},
		},
	}
}

// llmisvcWorkloadComponents models one WorkloadSpec (the top-level decode workload or
// spec.prefill). KServe renders it as a Deployment when worker is unset, otherwise as a
// LeaderWorkerSet whose leader runs template and whose workers run worker. Pods are told
// apart by the app.kubernetes.io/component label KServe sets on each.
//
// Child components of the LLMInferenceService Karta (scheduler is added by the caller):
//
//	Component        Kind             Pod spec from                    app.kubernetes.io/component
//	---------------  ---------------  -------------------------------  ---------------------------------------------
//	workload         Deployment       .spec.template                   llminferenceservice-workload
//	workload-leader  LeaderWorkerSet  .spec.template                   llminferenceservice-workload-leader
//	workload-worker  LeaderWorkerSet  .spec.worker                     llminferenceservice-workload-worker
//	prefill          Deployment       .spec.prefill.template           llminferenceservice-workload-prefill
//	prefill-leader   LeaderWorkerSet  .spec.prefill.template           llminferenceservice-workload-leader-prefill
//	prefill-worker   LeaderWorkerSet  .spec.prefill.worker             llminferenceservice-workload-worker-prefill
//	scheduler        Deployment       .spec.router.scheduler.template  llminferenceservice-router-scheduler
//
// Only the Deployment or the LeaderWorkerSet variant of a workload exists at a time; the
// inactive variant has no instances (see llmisvcComponent).
func llmisvcWorkloadComponents(name, specPath, componentLabel, leaderLabel, workerLabel string) []karta.ComponentDefinition {
	singleNode := fmt.Sprintf("(%s | select(. != null and .worker == null))", specPath)
	multiNode := fmt.Sprintf("(%s | select(. != null and .worker != null))", specPath)

	return []karta.ComponentDefinition{
		llmisvcComponent(name, llmisvcDeploymentGVK, singleNode, "template", componentLabel, karta.ScaleDefinition{
			ReplicasPath:    ptr.To(singleNode + " | " + llmisvcWorkloadReplicas),
			MinReplicasPath: ptr.To(singleNode + " | .scaling.minReplicas"),
			MaxReplicasPath: ptr.To(singleNode + " | .scaling.maxReplicas"),
		}),
		llmisvcComponent(name+"-leader", llmisvcLWSGVK, multiNode, "template", leaderLabel, karta.ScaleDefinition{
			ReplicasPath: ptr.To(multiNode + " | " + llmisvcWorkloadReplicas),
		}),
		llmisvcComponent(name+"-worker", llmisvcLWSGVK, multiNode, "worker", workerLabel, karta.ScaleDefinition{
			ReplicasPath: ptr.To(multiNode + " | (" + llmisvcWorkloadReplicas + " * (" + llmisvcGroupSize + " - 1))"),
		}),
	}
}

// llmisvcComponent builds a component whose every path starts at active, a jq expression
// that yields the owning spec object only while the component exists and nothing otherwise.
//
// KServe picks the topology from field presence (worker, prefill, router.scheduler), so an
// inactive component must select nothing. Karta otherwise extracts an empty instance for it,
// and code that writes every instance back (dromos setting schedulerName, for one) would
// create the field and switch the service to multi-node, P/D or a managed scheduler.
// InstanceIdPath yields one id while active and none otherwise; scale paths start at the
// same expression so their result count always matches.
//
// The fragmented form keeps labels and annotations on the spec object next to the pod
// spec, so pod ownership stamping anchors on that object and still works when the pod
// spec itself comes from a preset.
func llmisvcComponent(name string, kind *karta.GroupVersionKind, active, podField, componentLabel string, scale karta.ScaleDefinition) karta.ComponentDefinition {
	pod := active + "." + podField
	return karta.ComponentDefinition{
		Name:           name,
		Kind:           kind,
		OwnerRef:       ptr.To(llmisvcRootComponent),
		InstanceIdPath: ptr.To(fmt.Sprintf("%s | %q", active, name)),
		SpecDefinition: &karta.SpecDefinition{
			FragmentedPodSpecDefinition: &karta.FragmentedPodSpecDefinition{
				LabelsPath:            ptr.To(active + ".labels"),
				AnnotationsPath:       ptr.To(active + ".annotations"),
				ContainersPath:        ptr.To(pod + ".containers"),
				SchedulerNamePath:     ptr.To(pod + ".schedulerName"),
				PriorityClassNamePath: ptr.To(pod + ".priorityClassName"),
				NodeAffinityPath:      ptr.To(pod + ".affinity.nodeAffinity"),
				PodAffinityPath:       ptr.To(pod + ".affinity.podAffinity"),
				ResourceClaimsPath:    ptr.To(pod + ".resourceClaims"),
			},
		},
		ScaleDefinition: &scale,
		PodSelector: &karta.PodSelector{
			ComponentTypeSelector: &karta.ComponentTypeSelector{
				KeyPath: llmisvcComponentKey,
				Value:   ptr.To(componentLabel),
			},
			// Pods are matched to the component by label; the single instance id is constant.
			ComponentInstanceSelector: &karta.ComponentInstanceSelector{IdPath: fmt.Sprintf("%q", name)},
		},
	}
}
