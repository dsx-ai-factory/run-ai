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
	inferenceRoutingFixedAtCreationMessage      = "loadAwareRouting settings can only be set when the workload is created"
	loadAwareRoutingRequiresEnabledMessage      = "profile and modelServer require loadAwareRouting.enabled: true"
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
	eppModelServerKey         = "modelServer"
	eppSchedulingKey          = "scheduling"
	eppPrefixCacheAffinityKey = "prefixCacheAffinity"
)

// eppPrefixCacheAffinity is the InferenceEndpoint
// spec.epp.scheduling.prefixCacheAffinity: the filter that keeps a request on the
// replicas that hold its prompt beginning. Both fields are always written, also
// maxTTFTPenaltyMs with the filter off, where it has no effect, so that the
// InferenceEndpoint states the whole setting and does not depend on what the
// controller uses for a missing field.
type eppPrefixCacheAffinity struct {
	Enabled          bool  `json:"enabled"`
	MaxTTFTPenaltyMs int32 `json:"maxTTFTPenaltyMs"`
}

// crdDefaultMaxTTFTPenaltyMs is the maxTTFTPenaltyMs the inference endpoint
// controller uses when the InferenceEndpoint leaves it out. It is the value the
// routing benchmark measured.
const crdDefaultMaxTTFTPenaltyMs = 5000

// profilePrefixCacheAffinity are the filter settings of the profiles. Users see
// only the profile name, so the settings can change between releases without
// changing the API. 18000 is the llm-d-router default, which stays with the
// cached prompt for longer.
var profilePrefixCacheAffinity = map[api.LoadAwareRoutingProfile]eppPrefixCacheAffinity{
	api.LOADAWAREROUTINGPROFILE_BALANCED:       {Enabled: true, MaxTTFTPenaltyMs: crdDefaultMaxTTFTPenaltyMs},
	api.LOADAWAREROUTINGPROFILE_CACHE_AFFINITY: {Enabled: true, MaxTTFTPenaltyMs: 18000},
	api.LOADAWAREROUTINGPROFILE_LEAST_LOADED:   {Enabled: false, MaxTTFTPenaltyMs: crdDefaultMaxTTFTPenaltyMs},
}

// controllerDefaultPrefixCacheAffinity are the settings the inference endpoint
// controller applies when an InferenceEndpoint does not set the filter.
var controllerDefaultPrefixCacheAffinity = eppPrefixCacheAffinity{Enabled: true, MaxTTFTPenaltyMs: crdDefaultMaxTTFTPenaltyMs}

// inferenceRoutingOptedIn reports whether the workload spec selects the inference
// endpoint path.
func inferenceRoutingOptedIn(routing *api.WorkloadV2ConfigurationInferenceRouting) bool {
	return routing != nil && loadAwareRoutingEnabled(routing.LoadAwareRouting)
}

func loadAwareRoutingEnabled(loadAwareRouting *api.LoadAwareRouting) bool {
	return loadAwareRouting != nil && convutils.Deref(loadAwareRouting.Enabled, false)
}

// validateLoadAwareRouting rejects settings that do not apply, so they are never
// silently ignored. The schema enforces the enums.
func validateLoadAwareRouting(loadAwareRouting *api.LoadAwareRouting) *api.SubmissionErrorV2 {
	if loadAwareRouting == nil {
		return nil
	}
	if !loadAwareRoutingEnabled(loadAwareRouting) {
		if loadAwareRouting.Profile != nil || loadAwareRouting.ModelServer != nil {
			return NewConfigurationError(loadAwareRoutingRequiresEnabledMessage)
		}
	}
	return nil
}

// loadAwareRoutingSettings are the keys that only apply while routing is enabled.
var loadAwareRoutingSettings = []string{"profile", "modelServer"}

// sentLoadAwareRoutingSettings returns the routing settings that the request
// itself sets, before the policy defaults are merged in.
func sentLoadAwareRoutingSettings(loadAwareRouting *api.LoadAwareRouting) map[string]bool {
	if loadAwareRouting == nil {
		return map[string]bool{}
	}
	return map[string]bool{
		"profile":     loadAwareRouting.Profile != nil,
		"modelServer": loadAwareRouting.ModelServer != nil,
	}
}

// rejectSentLoadAwareRoutingSettings rejects routing settings that the request
// sent while routing is not turned on.
func rejectSentLoadAwareRoutingSettings(sent map[string]bool) *api.SubmissionErrorV2 {
	for _, key := range loadAwareRoutingSettings {
		if sent[key] {
			return NewConfigurationError(loadAwareRoutingRequiresEnabledMessage)
		}
	}
	return nil
}

// normalizeLoadAwareRouting resolves the merged loadAwareRouting block before the
// policy check, so the policy options rules apply to the defaulted values too.
// Settings that came from the policy defaults and do not apply are dropped, so a
// project default never fails a workload that did not ask for it; settings the
// request sent itself are still rejected when routing is off.
func normalizeLoadAwareRouting(spec map[string]interface{}, sent map[string]bool) *api.SubmissionErrorV2 {
	block, ok := spec["loadAwareRouting"].(map[string]interface{})
	if !ok {
		// The merge drops empty values, so a request that sent only empty settings
		// has no block left; those settings still need routing turned on.
		return rejectSentLoadAwareRoutingSettings(sent)
	}
	if block["enabled"] != true {
		if err := rejectSentLoadAwareRoutingSettings(sent); err != nil {
			return err
		}
		for _, key := range loadAwareRoutingSettings {
			delete(block, key)
		}
		if len(block) == 0 {
			delete(spec, "loadAwareRouting")
		}
		return nil
	}
	if block["profile"] == nil {
		block["profile"] = string(api.LOADAWAREROUTINGPROFILE_BALANCED)
	}
	if block["modelServer"] == nil {
		block["modelServer"] = string(api.LOADAWAREROUTINGMODELSERVER_VLLM)
	}
	return nil
}

// effectiveProfile applies the balanced default.
func effectiveProfile(profile *api.LoadAwareRoutingProfile) api.LoadAwareRoutingProfile {
	if profile == nil {
		return api.LOADAWAREROUTINGPROFILE_BALANCED
	}
	return *profile
}

// loadAwareRoutingPrefixCacheAffinity returns the InferenceEndpoint filter
// settings for a validated block.
func loadAwareRoutingPrefixCacheAffinity(loadAwareRouting *api.LoadAwareRouting) eppPrefixCacheAffinity {
	return profilePrefixCacheAffinity[effectiveProfile(loadAwareRouting.Profile)]
}

// resolvedLoadAwareRouting returns the block with its defaults filled in, so the
// stored spec shows the effective values. It returns nil when routing is off.
func resolvedLoadAwareRouting(loadAwareRouting *api.LoadAwareRouting) *api.LoadAwareRouting {
	if !loadAwareRoutingEnabled(loadAwareRouting) {
		return nil
	}
	resolved := *loadAwareRouting
	resolved.Profile = convutils.Ref(effectiveProfile(loadAwareRouting.Profile))
	resolved.ModelServer = convutils.Ref(effectiveModelServer(loadAwareRouting.ModelServer))
	return &resolved
}

// effectiveModelServer applies the vllm default.
func effectiveModelServer(modelServer *api.LoadAwareRoutingModelServer) api.LoadAwareRoutingModelServer {
	if modelServer == nil {
		return api.LOADAWAREROUTINGMODELSERVER_VLLM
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
		if err := validateLoadAwareRouting(routing.LoadAwareRouting); err != nil {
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
	if routing != nil {
		configuration.LoadAwareRouting = resolvedLoadAwareRouting(routing.LoadAwareRouting)
	}
	return nil
}

// setEppRouting writes the routing settings onto the InferenceEndpoint: the
// profile's filter settings, and the engine unless it is the endpoint picker
// default vllm. The settings are written in full and resolved here, at creation,
// so a later change of the profile mapping or of the controller defaults does not
// change running workloads.
func setEppRouting(inference *api.ExternalAccessInference, routing *api.WorkloadV2ConfigurationInferenceRouting) {
	if routing == nil || routing.LoadAwareRouting == nil {
		return
	}
	inference.Epp[eppSchedulingKey] = map[string]interface{}{
		eppPrefixCacheAffinityKey: loadAwareRoutingPrefixCacheAffinity(routing.LoadAwareRouting),
	}
	if modelServer := effectiveModelServer(routing.LoadAwareRouting.ModelServer); modelServer != api.LOADAWAREROUTINGMODELSERVER_VLLM {
		inference.Epp[eppModelServerKey] = string(modelServer)
	}
}

// validateInferenceRoutingUnchanged keeps a workload on the routing settings it was
// created with. An update cannot add or remove the opt-in, because that would swap
// the composed HTTPRoute and the InferenceEndpoint route on a running workload, and
// it cannot change the engine.
func validateInferenceRoutingUnchanged(existing *models.WorkloadConfiguration, routing *api.WorkloadV2ConfigurationInferenceRouting) *api.SubmissionErrorV2 {
	// The comparison resolves the requested block, so it must be valid first.
	if routing != nil {
		if err := validateLoadAwareRouting(routing.LoadAwareRouting); err != nil {
			return err
		}
	}
	existingInference := existingInferenceRouting(existing)
	if (existingInference != nil) != inferenceRoutingOptedIn(routing) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	if existingInference == nil {
		return nil
	}
	if existing.LoadAwareRouting != nil {
		if !sameLoadAwareRouting(existing.LoadAwareRouting, routing.LoadAwareRouting) {
			return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
		}
		return nil
	}
	// A record created before the selection was stored: compare with its endpoint.
	if existingModelServer(existingInference) != effectiveModelServer(routing.LoadAwareRouting.ModelServer) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	prefixCacheAffinity, err := existingPrefixCacheAffinity(existingInference)
	if err != nil {
		return NewSubmissionError(http.StatusInternalServerError, "read the stored load-aware routing settings", err)
	}
	if prefixCacheAffinity != loadAwareRoutingPrefixCacheAffinity(routing.LoadAwareRouting) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	return nil
}

// sameLoadAwareRouting compares the user's selection, not the settings the
// profile resolves to, so a later change of the profile mapping does not reject
// an update that keeps the routing.
func sameLoadAwareRouting(stored, requested *api.LoadAwareRouting) bool {
	return effectiveProfile(stored.Profile) == effectiveProfile(requested.Profile) &&
		effectiveModelServer(stored.ModelServer) == effectiveModelServer(requested.ModelServer)
}

// keepCreationRouting keeps an updated workload on the routing it was created
// with: the stored selection and the filter settings resolved at creation, which
// a later change of the profile mapping must not replace on a running workload.
func keepCreationRouting(existing, updated *models.WorkloadConfiguration) {
	existingInference, updatedInference := existingInferenceRouting(existing), existingInferenceRouting(updated)
	if existingInference == nil || updatedInference == nil {
		return
	}
	if scheduling, ok := existingInference.Epp[eppSchedulingKey]; ok {
		updatedInference.Epp[eppSchedulingKey] = scheduling
	} else {
		delete(updatedInference.Epp, eppSchedulingKey)
	}
	updated.LoadAwareRouting = existing.LoadAwareRouting
}

// existingPrefixCacheAffinity reads the filter settings that the workload was
// created with. setEppRouting writes every value, so a stored block is complete.
func existingPrefixCacheAffinity(inference *api.ExternalAccessInference) (eppPrefixCacheAffinity, error) {
	scheduling, ok := inference.Epp[eppSchedulingKey].(map[string]interface{})
	if !ok || scheduling[eppPrefixCacheAffinityKey] == nil {
		return controllerDefaultPrefixCacheAffinity, nil
	}
	raw, err := json.Marshal(scheduling[eppPrefixCacheAffinityKey])
	if err != nil {
		return eppPrefixCacheAffinity{}, fmt.Errorf("encode prefixCacheAffinity: %w", err)
	}
	var prefixCacheAffinity eppPrefixCacheAffinity
	if err := json.Unmarshal(raw, &prefixCacheAffinity); err != nil {
		return eppPrefixCacheAffinity{}, fmt.Errorf("decode prefixCacheAffinity: %w", err)
	}
	return prefixCacheAffinity, nil
}

// existingModelServer reads the engine that the workload was created with.
func existingModelServer(inference *api.ExternalAccessInference) api.LoadAwareRoutingModelServer {
	if modelServer, ok := inference.Epp[eppModelServerKey].(string); ok && modelServer != "" {
		return api.LoadAwareRoutingModelServer(modelServer)
	}
	return api.LOADAWAREROUTINGMODELSERVER_VLLM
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
	existing *models.WorkloadConfiguration,
) (*models.NetworkingConfiguration, *api.SubmissionErrorV2) {
	configuration := &models.WorkloadConfiguration{Networking: cloneNetworkingConfig(networking)}
	defaults, err := resolveInferenceRoutingDefaultsForUpdate(ctx, routing, clusterId, inferenceRoutingNIMService)
	if err != nil {
		return nil, err
	}
	if err := applyInferenceRouting(inferenceRoutingNIMService, defaults, routing, nil, configuration, workloadName); err != nil {
		return nil, err
	}
	keepCreationRouting(existing, configuration)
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
