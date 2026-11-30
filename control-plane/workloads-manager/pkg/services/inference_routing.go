/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"encoding/json"
	"fmt"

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
	requestRoutingRequiresEnabledMessage        = "modelServer requires requestRouting.enabled: true"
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

// eppModelServerKey is the InferenceEndpoint spec.epp field that names the engine.
const eppModelServerKey = "modelServer"

// inferenceRoutingOptedIn reports whether the workload spec selects the inference
// endpoint path.
func inferenceRoutingOptedIn(routing *api.WorkloadV2ConfigurationInferenceRouting) bool {
	return routing != nil && requestRoutingEnabled(routing.RequestRouting)
}

func requestRoutingEnabled(requestRouting *api.RequestRouting) bool {
	return requestRouting != nil && convutils.Deref(requestRouting.Enabled, false)
}

// validateRequestRouting rejects settings that only apply when routing is on,
// so they are never silently ignored.
func validateRequestRouting(requestRouting *api.RequestRouting) *api.SubmissionErrorV2 {
	if requestRouting != nil && !requestRoutingEnabled(requestRouting) && requestRouting.ModelServer != nil {
		return NewConfigurationError(requestRoutingRequiresEnabledMessage)
	}
	return nil
}

// resolvedRequestRouting returns the block with its defaults filled in, so the
// stored spec shows the effective values. It returns nil when routing is off.
func resolvedRequestRouting(requestRouting *api.RequestRouting) *api.RequestRouting {
	if !requestRoutingEnabled(requestRouting) {
		return nil
	}
	resolved := *requestRouting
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
	setEppModelServer(inference, routing)
	endpoint.ExternalAccess.Inference = inference
	return nil
}

// setEppModelServer names the engine on the InferenceEndpoint. vllm is the
// endpoint picker default, so it is left out and the endpoint stays as before.
func setEppModelServer(inference *api.ExternalAccessInference, routing *api.WorkloadV2ConfigurationInferenceRouting) {
	if routing == nil || routing.RequestRouting == nil {
		return
	}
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
	if existingInference != nil && existingModelServer(existingInference) != effectiveModelServer(routing.RequestRouting.ModelServer) {
		return NewConfigurationError(inferenceRoutingFixedAtCreationMessage)
	}
	return nil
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
