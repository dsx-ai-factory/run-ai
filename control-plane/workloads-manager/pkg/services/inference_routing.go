/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"

	clustersapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	clustersClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/clients/clusters"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/inferenceendpoint"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	lwsv1 "sigs.k8s.io/lws/api/leaderworkerset/v1"
)

const (
	inferenceRoutingNotSubmittableMessage       = "metadata.configuration.inferenceRouting is set by the server and cannot be submitted"
	loadAwareRoutingUnavailableMessage          = "load-aware routing is not available on this cluster"
	inferenceRoutingNetworkingOnlyUpdateMessage = "the networking of a workload with load-aware routing can change only through a workload update"
	inferenceRoutingFixedAtCreationMessage      = "requestRouting settings can only be set when the workload is created"
	requestRoutingRequiresEnabledMessage        = "profile, weights and modelServer require requestRouting.enabled: true"
	requestRoutingWeightsNeedCustomMessage      = "weights can only be used with profile: custom"
	requestRoutingCustomNeedsWeightsMessage     = "profile custom needs weights with at least one weight above 0"
	inferenceRoutingUnsupportedWorkloadMessage  = "load-aware routing is supported only for distributed inference and NIM service workloads"
)

// inferenceRoutingAdapter selects the intent builder for a workload that opted in.
type inferenceRoutingAdapter int

const (
	inferenceRoutingUnsupported inferenceRoutingAdapter = iota
	inferenceRoutingDistributedInference
	inferenceRoutingNIMService
)

// inferenceRoutingAdapterFor selects the adapter from the server-established
// origin. The manifest labels and kind alone are caller-controlled.
// trustedNIMService is set only by the in-process NIM API, which composes the manifest.
func inferenceRoutingAdapterFor(trustedConvertedFromNative, trustedNIMService bool, resource *ResourceInfo) inferenceRoutingAdapter {
	switch {
	case resource == nil:
		return inferenceRoutingUnsupported
	case trustedConvertedFromNative && resource.Labels[constants.LabelWorkloadKind] == composer.DistributedInference:
		return inferenceRoutingDistributedInference
	case trustedNIMService && resource.Kind == nimServiceKind && resource.APIVersion == nimServiceAPIVersion:
		return inferenceRoutingNIMService
	}
	return inferenceRoutingUnsupported
}

// InferenceEndpoint spec.epp fields that the routing settings fill.
const (
	eppModelServerKey = "modelServer"
	eppSchedulingKey  = "scheduling"
	eppScorersKey     = "scorers"
)

// eppScorer is one entry of the InferenceEndpoint spec.epp.scheduling.scorers.
type eppScorer struct {
	Type   string `json:"type"`
	Weight int32  `json:"weight"`
}

// InferenceEndpoint scorer types.
const (
	scorerQueue       = "queue"
	scorerKVCache     = "kvCache"
	scorerPrefixCache = "prefixCache"
)

// profileScorers are the weights of the fixed profiles. They are placeholders
// until the routing benchmark sets them. Users see only the profile name, so
// the weights can change between releases without changing the API.
var profileScorers = map[api.RequestRoutingProfile][]eppScorer{
	api.REQUESTROUTINGPROFILE_BALANCED:       {{scorerQueue, 30}, {scorerKVCache, 20}, {scorerPrefixCache, 10}},
	api.REQUESTROUTINGPROFILE_LEAST_LOADED:   {{scorerQueue, 1}, {scorerKVCache, 1}, {scorerPrefixCache, 0}},
	api.REQUESTROUTINGPROFILE_CACHE_AFFINITY: {{scorerQueue, 1}, {scorerKVCache, 1}, {scorerPrefixCache, 3}},
}

// controllerDefaultScorers are the weights the inference endpoint controller
// applies when an InferenceEndpoint has no scorers, as endpoints created before
// the routing profiles have.
var controllerDefaultScorers = []eppScorer{{scorerQueue, 30}, {scorerKVCache, 20}, {scorerPrefixCache, 10}}

// inferenceRoutingOptedIn reports whether the workload spec selects the inference
// endpoint path.
func inferenceRoutingOptedIn(routing *api.WorkloadV2ConfigurationInferenceRouting) bool {
	return routing != nil && requestRoutingEnabled(routing.RequestRouting)
}

func requestRoutingEnabled(requestRouting *api.RequestRouting) bool {
	return requestRouting != nil && convutils.Deref(requestRouting.Enabled, false)
}

// validateRequestRouting rejects settings that do not apply, so they are never
// silently ignored. The schema enforces the enums and the weight range.
func validateRequestRouting(requestRouting *api.RequestRouting) *api.SubmissionErrorV2 {
	if requestRouting == nil {
		return nil
	}
	if !requestRoutingEnabled(requestRouting) {
		if requestRouting.Profile != nil || requestRouting.Weights != nil || requestRouting.ModelServer != nil {
			return NewConfigurationError(requestRoutingRequiresEnabledMessage)
		}
		return nil
	}
	custom := effectiveProfile(requestRouting.Profile) == api.REQUESTROUTINGPROFILE_CUSTOM
	if !custom && requestRouting.Weights != nil {
		return NewConfigurationError(requestRoutingWeightsNeedCustomMessage)
	}
	if custom && !anyWeightAboveZero(requestRouting.Weights) {
		return NewConfigurationError(requestRoutingCustomNeedsWeightsMessage)
	}
	return nil
}

func anyWeightAboveZero(weights *api.RequestRoutingWeights) bool {
	if weights == nil {
		return false
	}
	for _, weight := range []*int32{weights.Queue, weights.KvCache, weights.PrefixCache} {
		if convutils.Deref(weight, 0) > 0 {
			return true
		}
	}
	return false
}

// effectiveProfile applies the balanced default.
func effectiveProfile(profile *api.RequestRoutingProfile) api.RequestRoutingProfile {
	if profile == nil {
		return api.REQUESTROUTINGPROFILE_BALANCED
	}
	return *profile
}

// requestRoutingScorers returns the InferenceEndpoint scorers for a validated block.
func requestRoutingScorers(requestRouting *api.RequestRouting) []eppScorer {
	profile := effectiveProfile(requestRouting.Profile)
	if profile != api.REQUESTROUTINGPROFILE_CUSTOM {
		return profileScorers[profile]
	}
	weights := requestRouting.Weights
	return []eppScorer{
		{scorerQueue, convutils.Deref(weights.Queue, 0)},
		{scorerKVCache, convutils.Deref(weights.KvCache, 0)},
		{scorerPrefixCache, convutils.Deref(weights.PrefixCache, 0)},
	}
}

// resolvedRequestRouting returns the block with its defaults filled in, so the
// stored spec shows the effective values. It returns nil when routing is off.
func resolvedRequestRouting(requestRouting *api.RequestRouting) *api.RequestRouting {
	if !requestRoutingEnabled(requestRouting) {
		return nil
	}
	resolved := *requestRouting
	resolved.Profile = convutils.Ref(effectiveProfile(requestRouting.Profile))
	resolved.ModelServer = convutils.Ref(effectiveModelServer(requestRouting.ModelServer))
	return &resolved
}

// effectiveModelServer applies the vllm default.
func effectiveModelServer(modelServer *api.RequestRoutingModelServer) api.RequestRoutingModelServer {
	if modelServer == nil {
		return api.REQUESTROUTINGMODELSERVER_VLLM
	}
	return *modelServer
}

// validateInferenceRoutingOrigin rejects inferenceRouting outside the internal API
// and the in-process NIM API. Both fill it from the spec after project policy ran;
// a caller of the public API could otherwise bypass the project policy.
func validateInferenceRoutingOrigin(configuration *api.WorkloadV2Configuration, trustedInternalCaller bool) *api.SubmissionErrorV2 {
	if trustedInternalCaller || configuration == nil || configuration.InferenceRouting == nil {
		return nil
	}
	return NewConfigurationError(inferenceRoutingNotSubmittableMessage)
}

// resolveInferenceRoutingDefaults returns nil when the workload did not opt in.
// An explicit opt-in is rejected, never ignored, when the cluster cannot serve it.
func resolveInferenceRoutingDefaults(
	ctx context.Context,
	routing *api.WorkloadV2ConfigurationInferenceRouting,
	clusterId string,
	adapter inferenceRoutingAdapter,
) (*inferenceendpoint.Defaults, *api.SubmissionErrorV2) {
	return resolveInferenceRoutingDefaultsWith(ctx, routing, clusterId, adapter, inferenceendpoint.ResolveDefaults)
}

// resolveInferenceRoutingDefaultsForUpdate is for updates of a workload that keeps
// its opt-in; it does not fail while an operand is not ready.
func resolveInferenceRoutingDefaultsForUpdate(
	ctx context.Context,
	routing *api.WorkloadV2ConfigurationInferenceRouting,
	clusterId string,
	adapter inferenceRoutingAdapter,
) (*inferenceendpoint.Defaults, *api.SubmissionErrorV2) {
	return resolveInferenceRoutingDefaultsWith(ctx, routing, clusterId, adapter, inferenceendpoint.ResolveDefaultsForUpdate)
}

func resolveInferenceRoutingDefaultsWith(
	ctx context.Context,
	routing *api.WorkloadV2ConfigurationInferenceRouting,
	clusterId string,
	adapter inferenceRoutingAdapter,
	resolve func(*clustersapi.ClusterReportedStatus) (*inferenceendpoint.Defaults, error),
) (*inferenceendpoint.Defaults, *api.SubmissionErrorV2) {
	if routing != nil {
		if err := validateRequestRouting(routing.RequestRouting); err != nil {
			return nil, err
		}
	}
	if !inferenceRoutingOptedIn(routing) {
		return nil, nil
	}
	if adapter == inferenceRoutingUnsupported {
		return nil, NewConfigurationError(inferenceRoutingUnsupportedWorkloadMessage)
	}

	cluster, clusterErr := clustersClient.Get().GetClusterByUuid(ctx, clusterId)
	if clusterErr != nil {
		return nil, NewSubmissionError(int(clusterErr.Code), fmt.Sprintf("failed to get cluster info: %s", clusterErr.Message), nil)
	}
	defaults, err := resolve(reportedClusterStatus(cluster.Status.Get()))
	if err != nil {
		return nil, NewConfigurationError(fmt.Sprintf("load-aware routing: %v", err))
	}
	if defaults == nil {
		return nil, NewConfigurationError(loadAwareRoutingUnavailableMessage)
	}
	return defaults, nil
}

// applyInferenceRouting sets externalAccess.inference on the serving endpoint. It
// runs after the caller's networking was validated, because that validation
// rejects a submitted inference block. defaults is nil when the workload did not opt in.
func applyInferenceRouting(
	adapter inferenceRoutingAdapter,
	defaults *inferenceendpoint.Defaults,
	routing *api.WorkloadV2ConfigurationInferenceRouting,
	manifest map[string]interface{},
	configuration *models.WorkloadConfiguration,
	workloadName string,
) *api.SubmissionErrorV2 {
	if defaults == nil {
		return nil
	}
	// The distributed inference composer and the NIM API create one endpoint, for the serving port.
	if configuration == nil || configuration.Networking == nil || len(*configuration.Networking) != 1 {
		return NewConfigurationError("load-aware routing requires one serving port endpoint")
	}

	endpoint := &(*configuration.Networking)[0]
	var inference *api.ExternalAccessInference
	var err error
	switch adapter {
	case inferenceRoutingDistributedInference:
		lws, decodeErr := decodeLeaderWorkerSet(manifest)
		if decodeErr != nil {
			return NewManifestError(fmt.Sprintf("load-aware routing: %v", decodeErr))
		}
		inference, err = inferenceendpoint.BuildDistributedInferenceIntent(lws, *endpoint, defaults)
	case inferenceRoutingNIMService:
		inference, err = inferenceendpoint.BuildNIMServiceIntent(*endpoint, workloadName, defaults)
	default:
		return NewConfigurationError(inferenceRoutingUnsupportedWorkloadMessage)
	}
	if err != nil {
		return NewConfigurationError(fmt.Sprintf("load-aware routing: %v", err))
	}
	setEppRouting(inference, routing)
	endpoint.ExternalAccess.Inference = inference
	return nil
}

// setEppRouting writes the routing settings onto the InferenceEndpoint: the
// profile's scorers, and the engine unless it is the endpoint picker default vllm.
// The scorers are resolved here, at creation, so a later change of the profile
// weights does not change running workloads.
func setEppRouting(inference *api.ExternalAccessInference, routing *api.WorkloadV2ConfigurationInferenceRouting) {
	if routing == nil || routing.RequestRouting == nil {
		return
	}
	inference.Epp[eppSchedulingKey] = map[string]interface{}{eppScorersKey: requestRoutingScorers(routing.RequestRouting)}
	if modelServer := effectiveModelServer(routing.RequestRouting.ModelServer); modelServer != api.REQUESTROUTINGMODELSERVER_VLLM {
		inference.Epp[eppModelServerKey] = string(modelServer)
	}
}

// validateInferenceRoutingUnchanged keeps a workload on the routing settings it was
// created with. An update cannot add or remove the opt-in, because that would swap
// the composed HTTPRoute and the InferenceEndpoint route on a running workload, and
// it cannot change the engine.
func validateInferenceRoutingUnchanged(existing *models.WorkloadConfiguration, routing *api.WorkloadV2ConfigurationInferenceRouting) *api.SubmissionErrorV2 {
	existingInference := existingInferenceRouting(existing)
	if (existingInference != nil) != inferenceRoutingOptedIn(routing) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	if existingInference == nil {
		return nil
	}
	if existingModelServer(existingInference) != effectiveModelServer(routing.RequestRouting.ModelServer) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	scorers, err := existingScorers(existingInference)
	if err != nil {
		return NewSubmissionError(http.StatusInternalServerError, "read the stored load-aware routing scorers", err)
	}
	if !reflect.DeepEqual(scorers, requestRoutingScorers(routing.RequestRouting)) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	return nil
}

// existingScorers reads the scorers that the workload was created with.
func existingScorers(inference *api.ExternalAccessInference) ([]eppScorer, error) {
	scheduling, ok := inference.Epp[eppSchedulingKey].(map[string]interface{})
	if !ok || scheduling[eppScorersKey] == nil {
		return controllerDefaultScorers, nil
	}
	raw, err := json.Marshal(scheduling[eppScorersKey])
	if err != nil {
		return nil, fmt.Errorf("encode scorers: %w", err)
	}
	var scorers []eppScorer
	if err := json.Unmarshal(raw, &scorers); err != nil {
		return nil, fmt.Errorf("decode scorers: %w", err)
	}
	return scorers, nil
}

// existingModelServer reads the engine that the workload was created with.
func existingModelServer(inference *api.ExternalAccessInference) api.RequestRoutingModelServer {
	if modelServer, ok := inference.Epp[eppModelServerKey].(string); ok && modelServer != "" {
		return api.RequestRoutingModelServer(modelServer)
	}
	return api.REQUESTROUTINGMODELSERVER_VLLM
}

// resolveNIMServiceInferenceRouting returns the NIM serving networking with the
// inference block resolved. The NIM update replaces the networking through a
// record modifier rather than the update request's configuration, so
// updateWorkloadV2 does not resolve the block for it.
func resolveNIMServiceInferenceRouting(
	ctx context.Context,
	routing *api.WorkloadV2ConfigurationInferenceRouting,
	clusterId string,
	workloadName string,
	networking *[]api.NetworkingEndpoint,
) (*models.NetworkingConfiguration, *api.SubmissionErrorV2) {
	configuration := &models.WorkloadConfiguration{Networking: cloneNetworkingConfig(networking)}
	defaults, err := resolveInferenceRoutingDefaultsForUpdate(ctx, routing, clusterId, inferenceRoutingNIMService)
	if err != nil {
		return nil, err
	}
	if err := applyInferenceRouting(inferenceRoutingNIMService, defaults, routing, nil, configuration, workloadName); err != nil {
		return nil, err
	}
	return configuration.Networking, nil
}

func hasInferenceRouting(configuration *models.WorkloadConfiguration) bool {
	return existingInferenceRouting(configuration) != nil
}

func existingInferenceRouting(configuration *models.WorkloadConfiguration) *api.ExternalAccessInference {
	if configuration == nil || configuration.Networking == nil {
		return nil
	}
	for _, endpoint := range *configuration.Networking {
		if endpoint.ExternalAccess != nil && endpoint.ExternalAccess.Inference != nil {
			return endpoint.ExternalAccess.Inference
		}
	}
	return nil
}

// reportedClusterStatus drops the control-plane connection state, which is the
// only field the displayed status adds to the status the cluster reports.
func reportedClusterStatus(status *clustersapi.ClusterDisplayedStatus) *clustersapi.ClusterReportedStatus {
	if status == nil {
		return nil
	}
	return &clustersapi.ClusterReportedStatus{
		Conditions:   status.Conditions,
		Operands:     status.Operands,
		Platform:     status.Platform,
		Config:       status.Config,
		Dependencies: status.Dependencies,
	}
}

func decodeLeaderWorkerSet(manifest map[string]interface{}) (*lwsv1.LeaderWorkerSet, error) {
	raw, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("encode LeaderWorkerSet: %w", err)
	}
	var lws lwsv1.LeaderWorkerSet
	if err := json.Unmarshal(raw, &lws); err != nil {
		return nil, fmt.Errorf("decode LeaderWorkerSet: %w", err)
	}
	return &lws, nil
}
