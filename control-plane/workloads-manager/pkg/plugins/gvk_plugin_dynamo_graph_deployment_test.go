/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package plugins

import (
	"context"

	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	orgUnitApi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/topology"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/clusters"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	common "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Dynamo scheduling", func() {
	const clusterID = "test-cluster"
	var (
		manifest, annotations, spec, labels map[string]any
		plugin                              DynamoGraphDeploymentPlugin
		client                              *clusterservice.SimpleMock
	)

	setVersion := func(version string) {
		cluster := clusterApi.DisplayedCluster{Uuid: clusterID}
		cluster.Version.Set(&version)
		checkerClient.SetMock(checkerClient.NewSimpleMockClient().WithCluster(clusterID, cluster))
		cfg := &checker.ClustersCacheConfig{}
		cfg.SetDefaults()
		checker.InitClusterCapabilitiesChecker("", cfg, "")
	}
	apply := func() {
		Expect(plugin.ApplyScheduling(context.Background(), manifest, clusterID, nil)).To(Succeed())
	}
	BeforeEach(func() {
		setVersion("3.1.0")
		client = clusterservice.NewSimpleMock()
		clusters.SetMock(client)
		annotations = map[string]any{KubeAnnotationKaiSchedulerQueue: "existing"}
		labels = map[string]any{common.LabelPriorityClassName: "medium", common.LabelPreemptibilityName: api.PREEMPTIBILITY_NON_PREEMPTIBLE}
		spec = map[string]any{}
		manifest = map[string]any{
			"apiVersion": "nvidia.com/v1beta1", "kind": DynamoGraphDeploymentKind,
			"metadata": map[string]any{"annotations": annotations, "labels": labels},
			"spec":     spec,
		}
	})

	It("keeps the queue, projects final policy and merges labels on both passes", func() {
		spec["labels"] = map[string]any{"team": "demo"}
		Expect(plugin.ProcessManifest(manifest, &orgUnitApi.Project{Name: "project"})).To(Succeed())
		labels[common.LabelPriorityClassName] = "high"
		labels[common.LabelPreemptibilityName] = "preemptible"
		apply()
		apply()
		Expect(annotations[KubeAnnotationKaiSchedulerQueue]).To(Equal("existing"))
		Expect(spec["priorityClassName"]).To(Equal("high"))
		Expect(spec["labels"]).To(Equal(map[string]any{"team": "demo", common.LabelPreemptibilityName: "preemptible"}))
	})

	It("passes the preemption delay to Grove without copying other metadata or replacing explicit values", func() {
		const delay = "kai.scheduler/preemption-delay"
		annotations[delay] = "15s"
		spec["annotations"] = map[string]any{"team": "demo"}
		apply()
		Expect(spec["annotations"]).To(Equal(map[string]any{"team": "demo", delay: "15s"}))
		annotations[delay] = "30s"
		apply()
		Expect(spec["annotations"]).To(HaveKeyWithValue(delay, "15s"))
	})

	It("preserves native scheduling supplied by the manifest or policy", func() {
		spec["priorityClassName"] = "low"
		spec["labels"] = map[string]any{common.LabelPreemptibilityName: "preemptible"}
		apply()
		Expect(spec["priorityClassName"]).To(Equal("low"))
		Expect(spec["labels"]).To(HaveKeyWithValue(common.LabelPreemptibilityName, "preemptible"))
	})

	It("preserves the previous scheduling path for older clusters", func() {
		setVersion("3.0.99")
		apply()
		Expect(spec).To(BeEmpty())
	})

	It("respects an explicit opt-out even when copying a Grove DGD", func() {
		annotations["nvidia.com/enable-grove"] = "False"
		annotations["nvidia.com/workload-provider"] = "grove"
		apply()
		Expect(spec).To(BeEmpty())
	})

	It("keeps the original Grove opt-out across successive replacement edits", func() {
		annotations["nvidia.com/enable-grove"] = "false"
		apply()
		for range 2 {
			previous := &PreviousManifest{Effective: manifest}
			annotations = map[string]any{}
			spec = map[string]any{}
			manifest = map[string]any{
				"metadata": map[string]any{"annotations": annotations, "labels": labels},
				"spec":     spec,
			}
			Expect(plugin.ApplyScheduling(context.Background(), manifest, clusterID, previous)).To(Succeed())
			Expect(annotations).To(HaveKeyWithValue("nvidia.com/enable-grove", "false"))
			Expect(spec).To(BeEmpty())
		}
	})

	It("does not switch an existing Grove deployment to a different provider", func() {
		previous := &PreviousManifest{Effective: map[string]any{"spec": map[string]any{}}}
		annotations["nvidia.com/enable-grove"] = "false"
		Expect(plugin.ApplyScheduling(context.Background(), manifest, clusterID, previous)).To(Succeed())
		Expect(annotations).NotTo(HaveKey("nvidia.com/enable-grove"))
		Expect(spec["priorityClassName"]).To(Equal("medium"))
	})

	It("ignores stale admission state and preserves non-preemptibility at medium priority", func() {
		annotations["nvidia.com/workload-provider"] = "component"
		apply()
		Expect(spec["priorityClassName"]).To(Equal("medium"))
		Expect(spec["labels"]).To(HaveKeyWithValue(common.LabelPreemptibilityName, api.PREEMPTIBILITY_NON_PREEMPTIBLE))
	})

	Context("with a workload-level KAI constraint", func() {
		var network *clusterApi.NetworkTopology
		BeforeEach(func() {
			annotations[topology.KAITopologyAnnotationKey] = "fabric"
			annotations[topology.KAITopologyAnnotationRequiredKey] = "example.com/hostname"
			network = &clusterApi.NetworkTopology{Name: "fabric", ClusterId: clusterID, Levels: []string{"example.com/rack", "example.com/hostname"}}
			network.SetGroveTopology(clusterApi.NetworkTopologyGrove{
				Name: "binding", Domains: []string{"rack", "host"},
				Conditions: []clusterApi.NetworkTopologyGroveCondition{{
					Type: convutils.Ref("SchedulerTopologyDrift"), Status: convutils.Ref("False"),
				}},
			})
			client.WithTopology("fabric", network)
		})
		DescribeTable("maps placement to Grove without changing its strength", func(version, kind string) {
			manifest["apiVersion"] = "nvidia.com/" + version
			if kind == "preferred" {
				delete(annotations, topology.KAITopologyAnnotationRequiredKey)
				annotations[topology.KAITopologyAnnotationPreferredKey] = "example.com/hostname"
			}
			apply()
			Expect(spec).NotTo(HaveKey("topologyConstraint"))
			Expect(spec["providerOverride"]).To(Equal(map[string]any{
				"apiVersion": "grove.io/v1alpha1", "target": "PodCliqueSet",
				"value": map[string]any{"spec": map[string]any{"template": map[string]any{
					"topologyConstraint": map[string]any{"topologyName": "binding", "pack": map[string]any{kind: "host"}},
				}}},
			}))
		}, Entry("alpha required", "v1alpha1", "required"), Entry("beta required", "v1beta1", "required"),
			Entry("alpha preferred", "v1alpha1", "preferred"), Entry("beta preferred", "v1beta1", "preferred"))

		It("keeps generated placement on edit without replaying unrelated policy overrides", func() {
			apply()
			original := spec["providerOverride"]
			Expect(original).NotTo(BeNil())
			previous := &PreviousManifest{Effective: manifest}
			network.SetGroveTopologyNil()
			edited := map[string]any{}
			Expect(plugin.ApplyScheduling(context.Background(), map[string]any{"spec": edited}, clusterID, previous)).To(Succeed())
			Expect(edited["providerOverride"]).To(Equal(original))

			spec["providerOverride"] = map[string]any{"target": "PodCliqueSet", "value": map[string]any{"other": "value"}}
			edited = map[string]any{}
			Expect(plugin.ApplyScheduling(context.Background(), map[string]any{"spec": edited}, clusterID, previous)).To(Succeed())
			Expect(edited).NotTo(HaveKey("providerOverride"))
		})
		It("does not replace an existing provider override", func() {
			spec["providerOverride"] = map[string]any{"target": "PodCliqueSet"}
			apply()
			Expect(spec["providerOverride"]).To(Equal(map[string]any{"target": "PodCliqueSet"}))
		})
		It("keeps explicit Dynamo topology", func() {
			spec["topologyConstraint"] = map[string]any{"clusterTopologyName": "native"}
			apply()
			Expect(spec["topologyConstraint"]).To(Equal(map[string]any{"clusterTopologyName": "native"}))
			Expect(spec).NotTo(HaveKey("providerOverride"))
		})
		It("preserves an immutable generated constraint across binding drift", func() {
			constraint := map[string]any{"clusterTopologyName": "original", "packDomain": "rack"}
			previous := &PreviousManifest{Effective: map[string]any{"spec": map[string]any{"topologyConstraint": constraint}}}
			Expect(plugin.ApplyScheduling(context.Background(), manifest, clusterID, previous)).To(Succeed())
			Expect(spec["topologyConstraint"]).To(Equal(constraint))
			Expect(spec["priorityClassName"]).To(Equal("medium"))
		})
		It("does not introduce topology on an existing DGD when a binding appears", func() {
			Expect(plugin.ApplyScheduling(context.Background(), manifest, clusterID, &PreviousManifest{})).To(Succeed())
			Expect(spec).NotTo(HaveKey("topologyConstraint"))
			Expect(spec).NotTo(HaveKey("providerOverride"))
		})
		DescribeTable("avoids incompatible typed topology", func(key string, value any) {
			spec[key] = value
			apply()
			Expect(spec).NotTo(HaveKey("topologyConstraint"))
			Expect(spec).NotTo(HaveKey("providerOverride"))
		}, Entry("LPX", "components", []any{map[string]any{"type": "lpx"}}),
			Entry("typed component", "components", []any{map[string]any{"topologyConstraint": map[string]any{"packDomain": "host"}}}),
			Entry("alpha override", "services", map[string]any{"worker": map[string]any{"providerOverride": map[string]any{}}}),
			Entry("role override", "components", []any{map[string]any{"roles": []any{map[string]any{"providerOverride": map[string]any{}}}}}))
		DescribeTable("does not guess the domain", func(change func()) {
			change()
			apply()
			Expect(spec).NotTo(HaveKey("topologyConstraint"))
			Expect(spec).NotTo(HaveKey("providerOverride"))
			Expect(spec["priorityClassName"]).To(Equal("medium"))
		}, Entry("unlinked", func() { network.SetGroveTopologyNil() }),
			Entry("another cluster", func() { network.ClusterId = "other" }),
			Entry("drift", func() { network.GroveTopology.Get().Conditions[0].Status = convutils.Ref("True") }),
			Entry("different number of levels", func() { network.GroveTopology.Get().Domains = []string{"rack"} }),
			Entry("unknown label", func() { annotations[topology.KAITopologyAnnotationRequiredKey] = "other" }))
	})
})
