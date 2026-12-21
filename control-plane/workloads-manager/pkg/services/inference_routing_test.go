/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"net/http"

	clustersapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2/dinf_to_lws"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/clusters"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/inferenceendpoint"
	workloadsapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/utils/ptr"
)

const inferenceRoutingTestCluster = "inference-routing-cluster"

// inferenceIntegrationClusterForTest returns a cluster that declares the
// InferenceEndpoint integration with ready operands and an administrator Gateway.
func inferenceIntegrationClusterForTest() *clustersapi.DisplayedCluster {
	return &clustersapi.DisplayedCluster{
		Status: *clustersapi.NewNullableClusterDisplayedStatus(&clustersapi.ClusterDisplayedStatus{
			Config: *clustersapi.NewNullableClusterReportedConfig(&clustersapi.ClusterReportedConfig{
				InferenceEndpointSchemaVersion: *clustersapi.NewNullableString(ptr.To("v1")),
				GatewayAPIEnabled:              *clustersapi.NewNullableBool(ptr.To(true)),
				GatewayName:                    *clustersapi.NewNullableString(ptr.To("inference")),
				GatewayNamespace:               *clustersapi.NewNullableString(ptr.To("gateways")),
			}),
			Operands: &map[string]clustersapi.ClusterReportedStatusOperandsValue{
				"agent": {Ready: true}, "anyworkload-controller": {Ready: true}, "inference-endpoint-controller": {Ready: true},
			},
		}),
	}
}

// composeDistributedInferenceForTest runs the native distributed inference composer
// and returns its LWS as a manifest and its networking as the persisted configuration.
func composeDistributedInferenceForTest(
	authorizationType *workloadsapi.DistributedInferenceServingPortAccessAuthorizationTypeEnum,
) (map[string]interface{}, *models.WorkloadConfiguration) {
	config := &composer.StaticClusterStorageConfig{}
	config.SetIngressEnabled(false)
	config.SetGatewayAPIEnabled(true)
	config.SetGatewayName("inference")
	config.SetGatewayNamespace("gateways")
	config.SetClusterDomain("example.com")
	spec := workloadsapi.NewDistributedInferenceSpecSpec()
	leader := workloadsapi.NewDistributedInferenceLeaderWorkerSpec()
	leader.SetImage("example.com/model:1")
	spec.SetLeader(*leader)
	port := workloadsapi.NewDistributedInferenceServingPort()
	port.SetPort(8000)
	port.SetExposeExternally(true)
	port.SetExposedUrl("https://model.example.com")
	if authorizationType != nil {
		port.SetAuthorizationType(*authorizationType)
	}
	spec.SetServingPort(*port)
	// The intent is built only for a workload with load-aware routing, whose protected
	// serving port uses the standalone auth proxy on every cluster version.
	loadAwareRouting := workloadsapi.NewLoadAwareRouting()
	loadAwareRouting.SetEnabled(true)
	spec.SetLoadAwareRouting(*loadAwareRouting)
	builder := dinf_to_lws.NewDistributedInferenceToLWSComposer("model", "project", "runai-project", "user", nil, nil, composer.FieldsComposerOptions{}, nil).
		WithLeaderWorkerSetName("model-1234").WithClusterStorageConfig(config)
	target := dinf_to_lws.NewMinimalLeaderWorkerSetTarget()
	Expect(builder.Compose(context.Background(), spec, target)()).To(BeNil())

	rawManifest, err := json.Marshal(target.LeaderWorkerSet)
	Expect(err).NotTo(HaveOccurred())
	var manifest map[string]interface{}
	Expect(json.Unmarshal(rawManifest, &manifest)).To(Succeed())

	rawNetworking, err := json.Marshal(target.Config.Networking)
	Expect(err).NotTo(HaveOccurred())
	var networking models.NetworkingConfiguration
	Expect(json.Unmarshal(rawNetworking, &networking)).To(Succeed())
	return manifest, &models.WorkloadConfiguration{Networking: &networking}
}

var _ = Describe("inference routing", func() {
	dinfLabels := map[string]string{
		ConvertedFromNativeLabel:    TrueAsString,
		constants.LabelWorkloadKind: composer.DistributedInference,
	}
	defaults := &inferenceendpoint.Defaults{GatewayName: "inference", GatewayNamespace: "gateways", EPPProfile: "gie-v1.5"}

	DescribeTable("opts in only through the spec fields",
		func(routing *api.WorkloadV2ConfigurationInferenceRouting, expected bool) {
			Expect(inferenceRoutingOptedIn(routing)).To(Equal(expected))
		},
		Entry("no routing fields", nil, false),
		Entry("enabled false", &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(false)}}, false),
		Entry("enabled true", &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(true)}}, true),
	)

	DescribeTable("accepts the routing settings only when they apply",
		func(loadAwareRouting *api.LoadAwareRouting, rejectedWith string) {
			err := validateLoadAwareRouting(loadAwareRouting)
			if rejectedWith == "" {
				Expect(err).To(BeNil())
				return
			}
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(Equal(rejectedWith))
		},
		Entry("no block", nil, ""),
		Entry("enabled false without settings", &api.LoadAwareRouting{Enabled: ptr.To(false)}, ""),
		Entry("enabled true with modelServer", &api.LoadAwareRouting{Enabled: ptr.To(true), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)}, ""),
		Entry("enabled true with a fixed profile", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_LEAST_LOADED)}, ""),
		Entry("custom with one weight above 0", &api.LoadAwareRouting{
			Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM), Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(0)), PrefixCache: ptr.To(int32(4))},
		}, ""),
		Entry("enabled false with modelServer", &api.LoadAwareRouting{Enabled: ptr.To(false), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)}, loadAwareRoutingRequiresEnabledMessage),
		Entry("enabled missing with modelServer", &api.LoadAwareRouting{ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_VLLM)}, loadAwareRoutingRequiresEnabledMessage),
		Entry("enabled false with profile", &api.LoadAwareRouting{Enabled: ptr.To(false), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_BALANCED)}, loadAwareRoutingRequiresEnabledMessage),
		Entry("enabled false with weights", &api.LoadAwareRouting{Enabled: ptr.To(false), Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(1))}}, loadAwareRoutingRequiresEnabledMessage),
		Entry("weights with the default profile", &api.LoadAwareRouting{Enabled: ptr.To(true), Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(1))}}, loadAwareRoutingWeightsNeedCustomMessage),
		Entry("weights with a fixed profile", &api.LoadAwareRouting{
			Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CACHE_AFFINITY), Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(1))},
		}, loadAwareRoutingWeightsNeedCustomMessage),
		Entry("custom without weights", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM)}, loadAwareRoutingCustomNeedsWeightsMessage),
		Entry("custom with all weights 0", &api.LoadAwareRouting{
			Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM),
			Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(0)), KvCache: ptr.To(int32(0)), PrefixCache: ptr.To(int32(0))},
		}, loadAwareRoutingCustomNeedsWeightsMessage),
	)

	DescribeTable("keeps the routing settings the workload was created with",
		func(existingEpp map[string]interface{}, requested *api.LoadAwareRouting, rejected bool) {
			existing := &models.WorkloadConfiguration{}
			if existingEpp != nil {
				existing.Networking = &models.NetworkingConfiguration{{ExternalAccess: &api.ExternalAccess{Inference: &api.ExternalAccessInference{Epp: existingEpp}}}}
			}
			err := validateInferenceRoutingUnchanged(existing, &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: requested})
			if !rejected {
				Expect(err).To(BeNil())
				return
			}
			Expect(err).NotTo(BeNil())
			Expect(err.Message).To(Equal(inferenceRoutingFixedAtCreationMessage))
		},
		Entry("off stays off", nil, &api.LoadAwareRouting{Enabled: ptr.To(false)}, false),
		Entry("off cannot be turned on", nil, &api.LoadAwareRouting{Enabled: ptr.To(true)}, true),
		Entry("on cannot be turned off", map[string]interface{}{"profile": "gie-v1.5"}, &api.LoadAwareRouting{Enabled: ptr.To(false)}, true),
		Entry("vllm stays vllm when the engine is omitted", map[string]interface{}{"profile": "gie-v1.5"}, &api.LoadAwareRouting{Enabled: ptr.To(true)}, false),
		Entry("sglang stays sglang", map[string]interface{}{"profile": "gie-v1.5", "modelServer": "sglang"},
			&api.LoadAwareRouting{Enabled: ptr.To(true), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)}, false),
		Entry("vllm cannot change to sglang", map[string]interface{}{"profile": "gie-v1.5"},
			&api.LoadAwareRouting{Enabled: ptr.To(true), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)}, true),
		Entry("sglang cannot change to the vllm default", map[string]interface{}{"profile": "gie-v1.5", "modelServer": "sglang"},
			&api.LoadAwareRouting{Enabled: ptr.To(true)}, true),
		Entry("an endpoint without scorers keeps the balanced profile", map[string]interface{}{"profile": "gie-v1.5"},
			&api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_BALANCED)}, false),
		Entry("the stored profile cannot change", storedEpp(`[{"type":"queue","weight":2},{"type":"kvCache","weight":1},{"type":"prefixCache","weight":5}]`),
			&api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_LEAST_LOADED)}, true),
		Entry("the stored profile stays", storedEpp(`[{"type":"queue","weight":2},{"type":"kvCache","weight":1},{"type":"prefixCache","weight":5}]`),
			&api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CACHE_AFFINITY)}, false),
		Entry("custom weights stay", storedEpp(`[{"type":"queue","weight":3},{"type":"kvCache","weight":2},{"type":"prefixCache","weight":4}]`),
			customRouting(3, 2, 4), false),
		Entry("custom weights cannot change", storedEpp(`[{"type":"queue","weight":3},{"type":"kvCache","weight":2},{"type":"prefixCache","weight":4}]`),
			customRouting(3, 2, 5), true),
	)

	Context("with the routing selection stored at creation", func() {
		// A workload created with balanced when balanced resolved to other weights
		// than the profile table holds today.
		createdEpp := func() map[string]interface{} {
			return storedEpp(`[{"type":"queue","weight":2},{"type":"kvCache","weight":2},{"type":"prefixCache","weight":3}]`)
		}
		created := func() *models.WorkloadConfiguration {
			return &models.WorkloadConfiguration{
				Networking: &models.NetworkingConfiguration{{ExternalAccess: &api.ExternalAccess{Inference: &api.ExternalAccessInference{Epp: createdEpp()}}}},
				LoadAwareRouting: &api.LoadAwareRouting{
					Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_BALANCED), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_VLLM),
				},
			}
		}

		DescribeTable("compares the selection, not the weights the profile resolves to today",
			func(requested *api.LoadAwareRouting, rejected bool) {
				err := validateInferenceRoutingUnchanged(created(), &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: requested})
				if !rejected {
					Expect(err).To(BeNil())
					return
				}
				Expect(err).NotTo(BeNil())
				Expect(err.Message).To(Equal(inferenceRoutingFixedAtCreationMessage))
			},
			Entry("the same profile", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_BALANCED)}, false),
			Entry("the profile omitted, which is balanced", &api.LoadAwareRouting{Enabled: ptr.To(true)}, false),
			Entry("another profile", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CACHE_AFFINITY)}, true),
			Entry("another engine", &api.LoadAwareRouting{Enabled: ptr.To(true), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)}, true),
			Entry("custom weights equal to the stored scorers", customRouting(2, 2, 3), true),
		)

		It("rejects an invalid update block before it compares it", func() {
			existing := created()
			existing.LoadAwareRouting = customRouting(3, 2, 4)
			requested := &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM)}
			err := validateInferenceRoutingUnchanged(existing, &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: requested})
			Expect(err).NotTo(BeNil())
			Expect(err.Message).To(Equal(loadAwareRoutingCustomNeedsWeightsMessage))
		})

		It("keeps the creation-time scorers and selection when an update rebuilds the endpoint", func() {
			manifest, updated := composeDistributedInferenceForTest(nil)
			routing := &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(true)}}
			Expect(applyInferenceRouting(inferenceRoutingDistributedInference, defaults, routing, manifest, updated, "model")).To(BeNil())

			existing := created()
			keepCreationRouting(existing, updated)

			raw, err := json.Marshal((*updated.Networking)[0].ExternalAccess.Inference)
			Expect(err).NotTo(HaveOccurred())
			Expect(raw).To(MatchJSON(`{"epp":{"profile":"gie-v1.5","scheduling":{"scorers":[{"type":"queue","weight":2},{"type":"kvCache","weight":2},{"type":"prefixCache","weight":3}]}}}`))
			Expect(updated.LoadAwareRouting).To(Equal(existing.LoadAwareRouting))
		})
	})

	It("stores the resolved selection when it applies the intent", func() {
		manifest, configuration := composeDistributedInferenceForTest(nil)
		routing := &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(true)}}
		Expect(applyInferenceRouting(inferenceRoutingDistributedInference, defaults, routing, manifest, configuration, "model")).To(BeNil())
		Expect(configuration.LoadAwareRouting).To(Equal(&api.LoadAwareRouting{
			Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_BALANCED), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_VLLM),
		}))
	})

	DescribeTable("resolves the merged block before the policy check",
		func(request *api.LoadAwareRouting, merged map[string]interface{}, expected map[string]interface{}) {
			Expect(normalizeLoadAwareRouting(merged, sentLoadAwareRoutingSettings(request))).To(BeNil())
			Expect(merged).To(Equal(expected))
		},
		Entry("no block", nil, map[string]interface{}{}, map[string]interface{}{}),
		Entry("routing off", &api.LoadAwareRouting{Enabled: ptr.To(false)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": false}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": false}}),
		Entry("routing on", &api.LoadAwareRouting{Enabled: ptr.To(true)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "balanced", "modelServer": "vllm"}}),
		Entry("routing on with set values",
			&api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_LEAST_LOADED), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "leastLoaded", "modelServer": "sglang"}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "leastLoaded", "modelServer": "sglang"}}),
		Entry("policy profile default without a request block is dropped", nil,
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"profile": "cacheAffinity"}},
			map[string]interface{}{}),
		Entry("policy defaults are dropped when the request turns routing off", &api.LoadAwareRouting{Enabled: ptr.To(false)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": false, "profile": "cacheAffinity", "modelServer": "vllm", "weights": map[string]interface{}{"queue": 1}}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": false}}),
		Entry("policy defaults apply when the request turns routing on", &api.LoadAwareRouting{Enabled: ptr.To(true)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "cacheAffinity"}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "cacheAffinity", "modelServer": "vllm"}}),
		Entry("policy weights are dropped for a profile other than custom",
			&api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_LEAST_LOADED)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "leastLoaded", "weights": map[string]interface{}{"queue": 1}}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "leastLoaded", "modelServer": "vllm"}}),
		Entry("policy weights stay for the custom profile",
			&api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "custom", "weights": map[string]interface{}{"queue": 1}}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "custom", "modelServer": "vllm", "weights": map[string]interface{}{"queue": 1}}}),
		Entry("request weights stay for a profile other than custom, so they are rejected later",
			&api.LoadAwareRouting{Enabled: ptr.To(true), Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(1))}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "weights": map[string]interface{}{"queue": 1}}},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true, "profile": "balanced", "modelServer": "vllm", "weights": map[string]interface{}{"queue": 1}}}),
	)

	DescribeTable("rejects request settings sent without routing turned on",
		func(request *api.LoadAwareRouting, merged map[string]interface{}) {
			err := normalizeLoadAwareRouting(merged, sentLoadAwareRoutingSettings(request))
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(ContainSubstring(loadAwareRoutingRequiresEnabledMessage))
		},
		Entry("profile without enabled", &api.LoadAwareRouting{Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_LEAST_LOADED)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"profile": "leastLoaded"}}),
		Entry("engine with routing off", &api.LoadAwareRouting{Enabled: ptr.To(false), ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)},
			map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": false, "modelServer": "sglang"}}),
		Entry("empty weights that the merge removed", &api.LoadAwareRouting{Weights: &api.LoadAwareRoutingWeights{}},
			map[string]interface{}{}),
	)

	It("rejects request empty weights that the merge removed when routing is on with a fixed profile", func() {
		request := &api.LoadAwareRouting{Enabled: ptr.To(true), Weights: &api.LoadAwareRoutingWeights{}}
		merged := map[string]interface{}{"loadAwareRouting": map[string]interface{}{"enabled": true}}
		err := normalizeLoadAwareRouting(merged, sentLoadAwareRoutingSettings(request))
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
		Expect(err.Message).To(ContainSubstring(loadAwareRoutingWeightsNeedCustomMessage))
	})

	DescribeTable("writes the profile's scorers onto the InferenceEndpoint",
		func(loadAwareRouting *api.LoadAwareRouting, scorers string) {
			manifest, configuration := composeDistributedInferenceForTest(nil)
			routing := &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: loadAwareRouting}
			Expect(applyInferenceRouting(inferenceRoutingDistributedInference, defaults, routing, manifest, configuration, "model")).To(BeNil())
			raw, err := json.Marshal((*configuration.Networking)[0].ExternalAccess.Inference)
			Expect(err).NotTo(HaveOccurred())
			Expect(raw).To(MatchJSON(`{"epp":{"profile":"gie-v1.5","scheduling":{"scorers":` + scorers + `}}}`))
		},
		Entry("omitted is balanced", &api.LoadAwareRouting{Enabled: ptr.To(true)}, `[{"type":"queue","weight":30},{"type":"kvCache","weight":20},{"type":"prefixCache","weight":10}]`),
		Entry("balanced", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_BALANCED)}, `[{"type":"queue","weight":30},{"type":"kvCache","weight":20},{"type":"prefixCache","weight":10}]`),
		Entry("leastLoaded", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_LEAST_LOADED)},
			`[{"type":"queue","weight":3},{"type":"kvCache","weight":2},{"type":"prefixCache","weight":0}]`),
		Entry("cacheAffinity", &api.LoadAwareRouting{Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CACHE_AFFINITY)},
			`[{"type":"queue","weight":2},{"type":"kvCache","weight":1},{"type":"prefixCache","weight":5}]`),
		Entry("custom, with an omitted weight as 0", &api.LoadAwareRouting{
			Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM), Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(int32(3)), PrefixCache: ptr.To(int32(4))},
		}, `[{"type":"queue","weight":3},{"type":"kvCache","weight":0},{"type":"prefixCache","weight":4}]`),
	)

	It("accepts inferenceRouting only from the trusted internal caller", func() {
		configuration := &api.WorkloadV2Configuration{InferenceRouting: &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(true)}}}
		Expect(validateInferenceRoutingOrigin(configuration, true)).To(BeNil())

		err := validateInferenceRoutingOrigin(configuration, false)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
		Expect(err.Message).To(Equal(inferenceRoutingNotSubmittableMessage))

		Expect(validateInferenceRoutingOrigin(&api.WorkloadV2Configuration{}, false)).To(BeNil())
		Expect(validateInferenceRoutingOrigin(nil, false)).To(BeNil())
	})

	Context("resolving cluster defaults", func() {
		var clusterMock *clusterservice.SimpleMock
		optedIn := &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(true)}}

		BeforeEach(func() {
			clusterMock = clusterservice.NewSimpleMock()
			clusters.SetMock(clusterMock)
		})

		It("does not read the cluster when the workload did not opt in", func() {
			// The mock has no cluster, so any lookup would fail.
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(false)}},
				inferenceRoutingTestCluster, inferenceRoutingDistributedInference)
			Expect(err).To(BeNil())
			Expect(resolved).To(BeNil())
		})

		It("rejects modelServer without enabled before reading the cluster", func() {
			// The mock has no cluster, so any lookup would fail with another message.
			routing := &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{ModelServer: ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG)}}
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), routing, inferenceRoutingTestCluster, inferenceRoutingDistributedInference)
			Expect(resolved).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Message).To(Equal(loadAwareRoutingRequiresEnabledMessage))
		})

		It("resolves the administrator defaults on a cluster with the integration", func() {
			clusterMock.WithCluster(inferenceRoutingTestCluster, inferenceIntegrationClusterForTest())
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), optedIn, inferenceRoutingTestCluster, inferenceRoutingDistributedInference)
			Expect(err).To(BeNil())
			Expect(resolved).To(Equal(defaults))
		})

		It("rejects an opt-in on a cluster that does not declare the integration", func() {
			clusterMock.WithCluster(inferenceRoutingTestCluster, &clustersapi.DisplayedCluster{})
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), optedIn, inferenceRoutingTestCluster, inferenceRoutingDistributedInference)
			Expect(resolved).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(Equal(loadAwareRoutingUnavailableMessage))
		})

		It("rejects an opt-in on a cluster that is not a Gateway cluster", func() {
			cluster := inferenceIntegrationClusterForTest()
			cluster.Status.Get().Config.Get().GatewayAPIEnabled.Set(ptr.To(false))
			clusterMock.WithCluster(inferenceRoutingTestCluster, cluster)
			for _, adapter := range []inferenceRoutingAdapter{inferenceRoutingDistributedInference, inferenceRoutingNIMService} {
				resolved, err := resolveInferenceRoutingDefaults(context.Background(), optedIn, inferenceRoutingTestCluster, adapter)
				Expect(resolved).To(BeNil())
				Expect(err).NotTo(BeNil())
				Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
				Expect(err.Message).To(Equal("load-aware routing: " + inferenceendpoint.GatewayClusterRequiredMessage))
			}
		})

		It("rejects an opt-in with the integration error", func() {
			cluster := inferenceIntegrationClusterForTest()
			(*cluster.Status.Get().Operands)["inference-endpoint-controller"] = clustersapi.ClusterReportedStatusOperandsValue{Ready: false}
			clusterMock.WithCluster(inferenceRoutingTestCluster, cluster)
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), optedIn, inferenceRoutingTestCluster, inferenceRoutingDistributedInference)
			Expect(resolved).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(ContainSubstring("requires ready operand inference-endpoint-controller"))
		})

		It("rejects an opt-in on a workload without a supported adapter", func() {
			clusterMock.WithCluster(inferenceRoutingTestCluster, inferenceIntegrationClusterForTest())
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), optedIn, inferenceRoutingTestCluster, inferenceRoutingUnsupported)
			Expect(resolved).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(Equal(inferenceRoutingUnsupportedWorkloadMessage))
		})

		It("resolves the administrator defaults for a NIM service", func() {
			clusterMock.WithCluster(inferenceRoutingTestCluster, inferenceIntegrationClusterForTest())
			resolved, err := resolveInferenceRoutingDefaults(context.Background(), optedIn, inferenceRoutingTestCluster, inferenceRoutingNIMService)
			Expect(err).To(BeNil())
			Expect(resolved).To(Equal(defaults))
		})
	})

	DescribeTable("selects the adapter from the trusted origin",
		func(trustedConvertedFromNative, trustedNIMService bool, resource *ResourceInfo, expected inferenceRoutingAdapter) {
			Expect(inferenceRoutingAdapterFor(trustedConvertedFromNative, trustedNIMService, resource)).To(Equal(expected))
		},
		Entry("trusted distributed inference", true, false, &ResourceInfo{Labels: dinfLabels}, inferenceRoutingDistributedInference),
		Entry("untrusted distributed inference", false, false, &ResourceInfo{Labels: dinfLabels}, inferenceRoutingUnsupported),
		Entry("another converted workload kind", true, false,
			&ResourceInfo{Labels: map[string]string{ConvertedFromNativeLabel: TrueAsString, constants.LabelWorkloadKind: "Inference"}}, inferenceRoutingUnsupported),
		Entry("NIMService from the NIM API", false, true, &ResourceInfo{APIVersion: nimServiceAPIVersion, Kind: nimServiceKind}, inferenceRoutingNIMService),
		Entry("NIMService from the public API", false, false, &ResourceInfo{APIVersion: nimServiceAPIVersion, Kind: nimServiceKind}, inferenceRoutingUnsupported),
		Entry("another kind from the NIM API", false, true, &ResourceInfo{APIVersion: "v1", Kind: "Pod"}, inferenceRoutingUnsupported),
		Entry("distributed inference labels from the NIM API", false, true, &ResourceInfo{Labels: dinfLabels}, inferenceRoutingUnsupported),
	)

	Context("applying the intent", func() {
		It("leaves the configuration unchanged when the workload did not opt in", func() {
			manifest, configuration := composeDistributedInferenceForTest(nil)
			before, err := json.Marshal(configuration)
			Expect(err).NotTo(HaveOccurred())

			Expect(applyInferenceRouting(inferenceRoutingDistributedInference, nil, nil, manifest, configuration, "model")).To(BeNil())

			after, err := json.Marshal(configuration)
			Expect(err).NotTo(HaveOccurred())
			Expect(after).To(MatchJSON(before))
			Expect((*configuration.Networking)[0].ExternalAccess.Inference).To(BeNil())
		})

		It("sets the inference block on the serving endpoint", func() {
			manifest, configuration := composeDistributedInferenceForTest(nil)
			Expect(applyInferenceRouting(inferenceRoutingDistributedInference, defaults, nil, manifest, configuration, "model")).To(BeNil())

			access := (*configuration.Networking)[0].ExternalAccess
			Expect(access.HttpRoute).NotTo(BeNil())
			raw, err := json.Marshal(access.Inference)
			Expect(err).NotTo(HaveOccurred())
			Expect(raw).To(MatchJSON(`{"epp":{"profile":"gie-v1.5"}}`))
		})

		DescribeTable("names the engine on the InferenceEndpoint only when it is not the vllm default",
			func(modelServer *api.LoadAwareRoutingModelServer, expected string) {
				manifest, configuration := composeDistributedInferenceForTest(nil)
				routing := &api.WorkloadV2ConfigurationInferenceRouting{LoadAwareRouting: &api.LoadAwareRouting{Enabled: ptr.To(true), ModelServer: modelServer}}
				Expect(applyInferenceRouting(inferenceRoutingDistributedInference, defaults, routing, manifest, configuration, "model")).To(BeNil())
				raw, err := json.Marshal((*configuration.Networking)[0].ExternalAccess.Inference)
				Expect(err).NotTo(HaveOccurred())
				Expect(raw).To(MatchJSON(expected))
			},
			Entry("omitted", nil, `{"epp":{"profile":"gie-v1.5","scheduling":{"scorers":[{"type":"queue","weight":30},{"type":"kvCache","weight":20},{"type":"prefixCache","weight":10}]}}}`),
			Entry("vllm", ptr.To(api.LOADAWAREROUTINGMODELSERVER_VLLM), `{"epp":{"profile":"gie-v1.5","scheduling":{"scorers":[{"type":"queue","weight":30},{"type":"kvCache","weight":20},{"type":"prefixCache","weight":10}]}}}`),
			Entry("sglang", ptr.To(api.LOADAWAREROUTINGMODELSERVER_SGLANG), `{"epp":{"profile":"gie-v1.5","modelServer":"sglang","scheduling":{"scorers":[{"type":"queue","weight":30},{"type":"kvCache","weight":20},{"type":"prefixCache","weight":10}]}}}`),
		)

		It("sets the inference block on a composed protected serving port", func() {
			authenticated := workloadsapi.DISTRIBUTEDINFERENCESERVINGPORTACCESSAUTHORIZATIONTYPEENUM_AUTHENTICATED_USERS
			manifest, configuration := composeDistributedInferenceForTest(&authenticated)
			Expect((*(*configuration.Networking)[0].Services)[0].Authorization).NotTo(BeNil())

			Expect(applyInferenceRouting(inferenceRoutingDistributedInference, defaults, nil, manifest, configuration, "model")).To(BeNil())
			raw, err := json.Marshal((*configuration.Networking)[0].ExternalAccess.Inference)
			Expect(err).NotTo(HaveOccurred())
			Expect(raw).To(MatchJSON(`{"epp":{"profile":"gie-v1.5"}}`))
		})

		It("rejects a serving port that the primary leader container does not declare", func() {
			manifest, configuration := composeDistributedInferenceForTest(nil)
			undeclaredPort := int32(9000)
			(*(*configuration.Networking)[0].Services)[0].Spec.Ports[0].TargetPort = &undeclaredPort

			err := applyInferenceRouting(inferenceRoutingDistributedInference, defaults, nil, manifest, configuration, "model")
			Expect(err).NotTo(BeNil())
			Expect(err.Message).To(ContainSubstring(inferenceendpoint.PrimaryContainerPortMessage))
		})

		It("rejects a workload without one serving endpoint", func() {
			manifest, _ := composeDistributedInferenceForTest(nil)
			err := applyInferenceRouting(inferenceRoutingDistributedInference, defaults, nil, manifest, &models.WorkloadConfiguration{}, "model")
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(ContainSubstring("requires one serving port endpoint"))
		})
	})

	Context("applying the intent to a NIM service", func() {
		// The networking that the NIM API composes on a Gateway-only cluster.
		nimGatewayNetworking := func(servingPort *api.NimServiceServingPort, inferenceRouting bool) *[]api.NetworkingEndpoint {
			networking, err := nimServingPortToNetworkingConfig("my-nim", servingPort, nimServiceNetworkingInfo{
				IngressEnabled:   ptr.To(false),
				UseGatewayAPI:    true,
				GatewayName:      "inference",
				GatewayNamespace: "gateways",
			}, inferenceRouting)
			Expect(err).To(BeNil())
			return networking
		}
		publicServingPort := func(url string) *api.NimServiceServingPort {
			return &api.NimServiceServingPort{Port: ptr.To(int32(8000)), ExposeExternally: ptr.To(true), ExposedUrl: ptr.To(url)}
		}

		It("sets the inference block on the composed NIM serving endpoint", func() {
			configuration := &models.WorkloadConfiguration{Networking: cloneNetworkingConfig(nimGatewayNetworking(publicServingPort("https://my-nim.example.com"), true))}
			Expect(applyInferenceRouting(inferenceRoutingNIMService, defaults, nil, nil, configuration, "my-nim")).To(BeNil())

			raw, err := json.Marshal((*configuration.Networking)[0].ExternalAccess.Inference)
			Expect(err).NotTo(HaveOccurred())
			Expect(raw).To(MatchJSON(`{"epp":{"profile":"gie-v1.5"}}`))
		})

		It("rejects the composed path-based NIM endpoint", func() {
			configuration := &models.WorkloadConfiguration{Networking: cloneNetworkingConfig(nimGatewayNetworking(publicServingPort("https://example.com/project/my-nim"), true))}
			err := applyInferenceRouting(inferenceRoutingNIMService, defaults, nil, nil, configuration, "my-nim")
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(Equal("load-aware routing: NIM service requires a host-based URL; path-based URLs are not supported"))
		})

		It("rejects NIM networking composed without the Service reference", func() {
			configuration := &models.WorkloadConfiguration{Networking: cloneNetworkingConfig(nimGatewayNetworking(publicServingPort("https://my-nim.example.com"), false))}
			err := applyInferenceRouting(inferenceRoutingNIMService, defaults, nil, nil, configuration, "my-nim")
			Expect(err).NotTo(BeNil())
			Expect(err.Message).To(ContainSubstring("requires exactly one referenced serving Service"))
		})
	})
})

// storedEpp is an InferenceEndpoint spec.epp as read back from the database.
func storedEpp(scorers string) map[string]interface{} {
	var epp map[string]interface{}
	Expect(json.Unmarshal([]byte(`{"profile":"gie-v1.5","scheduling":{"scorers":`+scorers+`}}`), &epp)).To(Succeed())
	return epp
}

func customRouting(queue, kvCache, prefixCache int32) *api.LoadAwareRouting {
	return &api.LoadAwareRouting{
		Enabled: ptr.To(true), Profile: ptr.To(api.LOADAWAREROUTINGPROFILE_CUSTOM),
		Weights: &api.LoadAwareRoutingWeights{Queue: ptr.To(queue), KvCache: ptr.To(kvCache), PrefixCache: ptr.To(prefixCache)},
	}
}
