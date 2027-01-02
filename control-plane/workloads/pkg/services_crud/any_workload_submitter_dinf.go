/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2"
	dinfToLWS "github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2/dinf_to_lws"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/gojsonq"
	workloadMgrApi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
)

const (
	loadAwareRoutingUnavailableMessage       = "load-aware routing is not available on this cluster"
	loadAwareRoutingRequiresEnabledMessage   = "profile, weights and modelServer require loadAwareRouting.enabled: true"
	loadAwareRoutingWeightsNeedCustomMessage = "weights can only be used with profile: custom"
	rolloutStrategyUnavailableMessage        = "rolloutStrategy is not supported for distributed inference workloads on this cluster"
)

// AnyWorkloadSubmitterDinf handles submission decisions for Distributed Inference workloads (LeaderWorkerSet).
type AnyWorkloadSubmitterDinf struct{}

// CanCreate checks if this submitter can handle workload creation.
func (s *AnyWorkloadSubmitterDinf) DetermineSubmissionMethods(ctx context.Context, wc *workloadContext) SubmissionMethods {
	return determineSubmissionMethods(ctx, wc.tenantId, wc.workloadType, wc.clusterCapabilities)
}

// CanUpdate checks if this submitter can handle workload updates for a specific workload.
// For distributed inference workloads, checks workload-manager ownership and validates the LWS GVK.
// Returns the workload from workload-manager so the Update function can use it.
func (s *AnyWorkloadSubmitterDinf) CanUpdate(ctx context.Context, origSubmissionMethod SubmissionMethods, wc *workloadContext, _ string) *workloadsApi.SubmissionErrorV2 {
	return canUpdateForSubmissionMethod(ctx, origSubmissionMethod, wc)
}

func (s *AnyWorkloadSubmitterDinf) Create(ctx context.Context, wc *workloadContext) (*Submission, *workloadsApi.SubmissionErrorV2) {
	if wc == nil || wc.create == nil || wc.create.createParams == nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, "distributed inference create context is incomplete")
	}

	spec := wc.distributedInferenceSpec
	if spec == nil {
		var err error
		spec, err = projectDistributedInferenceSpec(wc.spec)
		if err != nil {
			return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, fmt.Sprintf("failed to project distributed inference spec: %v", err))
		}
	}

	options := wc.options
	if err := composer_v2.SetClusterDependentOptions(ctx, &options, wc.clusterCapabilities); err != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusServiceUnavailable, err.Error())
	}

	params := wc.create.createParams
	composer := dinfToLWS.NewDistributedInferenceToLWSComposer(
		wc.workloadName,
		wc.create.project.Name,
		wc.create.namespace,
		wc.createdBy,
		wc.create.assetsMapping,
		wc.create.assetsMapping,
		options,
		wc.create.actualNodePools,
	).WithWorkloadID(params.Response.WorkloadId)

	clusterStorageConfig, configErr := buildClusterStorageConfig(ctx, params.Response.ClusterId)
	if configErr != nil {
		return nil, configErr
	}
	composer.WithStorageClassConfiguration(wc.storageClassConfigs).WithClusterStorageConfig(clusterStorageConfig)

	target := dinfToLWS.NewMinimalLeaderWorkerSetTarget()
	if composeErr := composer.Compose(ctx, spec, target)(); composeErr != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(composeErr.Code, composeErr.Message)
	}
	manifest, err := gojsonq.LoadJson(target.LeaderWorkerSet)
	if err != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, err.Error())
	}
	if metadataErr := composeDinfConnectionMetadata(ctx, wc, spec); metadataErr != nil {
		return nil, metadataErr
	}
	if routingErr := setDinfInferenceRouting(spec, &target.Config); routingErr != nil {
		return nil, routingErr
	}

	return &Submission{
		Request: workloadMgrApi.WorkloadV2CreateRequest{
			Metadata: buildDinfWorkloadV2Metadata(&params.Response.Name, &params.Response.ProjectId, &target.Config, spec),
			Manifest: manifest,
		},
		Requirements:             composer.WorkloadRequirements,
		ConnectionMetadata:       newWorkloadsServiceConnectionMetadata(wc.create.notificationsComposer.Output),
		ConnectionCreationFields: wc.create.notificationsComposer.Output,
	}, nil
}

func composeDinfConnectionMetadata(
	ctx context.Context,
	wc *workloadContext,
	spec *workloadsApi.DistributedInferenceSpecSpec,
) *workloadsApi.SubmissionErrorV2 {
	if wc.create.notificationsComposer == nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, "workload notification composer was not initialized")
	}

	leaderSpec, ok := spec.GetLeaderOk()
	if !ok || leaderSpec == nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, "leader spec is required for distributed inference workload")
	}

	var leaderAsSuperset workloadsApi.SupersetSpec
	if err := convutils.CopySpecs(&leaderAsSuperset, leaderSpec); err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, err.Error())
	}
	leaderAsSuperset.Category.Set(spec.Category.Get())
	if servingPort := spec.ServingPort.Get(); servingPort != nil {
		var servingPortAsSuperset workloadsApi.SupersetServingPort
		if err := convutils.CopySpecs(&servingPortAsSuperset, servingPort); err != nil {
			return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, err.Error())
		}
		leaderAsSuperset.ServingPort.Set(&servingPortAsSuperset)
	}
	leaderAsSuperset.NodePools = spec.NodePools
	leaderAsSuperset.Workers.Set(spec.Workers.Get())
	leaderAsSuperset.Replicas.Set(spec.Replicas.Get())

	leaderReplicaType := workloadsApi.REPLICATYPE_LEADER
	if composerErr := wc.create.notificationsComposer.Compose(ctx, &leaderReplicaType, nil, &leaderAsSuperset)(); composerErr != nil {
		return workloadsApi.NewSubmissionErrorV2(composerErr.Code, composerErr.Message)
	}

	if spec.GetWorkers() == 0 {
		return nil
	}

	workerSpec, ok := spec.GetWorkerOk()
	if !ok || workerSpec == nil {
		// V2 LWS composition copies the leader pod template when workers are requested
		// without a distinct worker spec. Mirror that effective topology in metadata.
		workerSpec = leaderSpec
	}

	var workerAsSuperset workloadsApi.SupersetSpec
	if err := convutils.CopySpecs(&workerAsSuperset, workerSpec); err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, err.Error())
	}
	workerAsSuperset.Category.Set(spec.Category.Get())

	workerReplicaType := workloadsApi.REPLICATYPE_WORKER
	if composerErr := wc.create.notificationsComposer.Compose(ctx, &workerReplicaType, nil, &workerAsSuperset)(); composerErr != nil {
		return workloadsApi.NewSubmissionErrorV2(composerErr.Code, composerErr.Message)
	}

	return nil
}

func (s *AnyWorkloadSubmitterDinf) Update(ctx context.Context, wc *workloadContext, workloadId string,
	existingWorkload *workloadMgrApi.WorkloadV2GetResponse, mergedWorkload *models_crud.Workload,
) (*Update, *workloadsApi.SubmissionErrorV2) {
	if mergedWorkload == nil || existingWorkload == nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, "distributed inference update context is incomplete")
	}

	spec, err := projectDistributedInferenceSpec(mergedWorkload.Spec)
	if err != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, fmt.Sprintf("failed to project distributed inference spec: %v", err))
	}

	clusterCapabilities := wc.clusterCapabilities
	if clusterCapabilities == nil {
		clusterCapabilities = checker.NewClusterCapabilitiesChecker(mergedWorkload.ClusterId)
	}
	options := wc.options
	if err := composer_v2.SetClusterDependentOptions(ctx, &options, clusterCapabilities); err != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusServiceUnavailable, err.Error())
	}

	nodePoolsResponse, nodePoolsErr := clusterservice.Get().GetNodePoolsInternalByCluster(ctx, mergedWorkload.ClusterId)
	if nodePoolsErr != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, nodePoolsErr.Error())
	}
	var actualNodePools []clusterApi.Nodepool
	if nodePoolsResponse != nil {
		actualNodePools = nodePoolsResponse.Nodepools
	}

	dinfComposer := dinfToLWS.NewDistributedInferenceToLWSComposer(
		mergedWorkload.Name,
		existingWorkload.Workload.Metadata.ProjectName,
		mergedWorkload.Namespace,
		mergedWorkload.CreatedBy,
		mergedWorkload.AssetsMapping,
		mergedWorkload.AssetsMapping,
		options,
		actualNodePools,
	)
	existingLWSName, ok := manifestName(existingWorkload.Workload.WorkloadManifest)
	if !ok {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, "existing LeaderWorkerSet manifest has no name")
	}
	dinfComposer.WithLeaderWorkerSetName(existingLWSName)
	clusterStorageConfig, configErr := buildClusterStorageConfig(ctx, mergedWorkload.ClusterId)
	if configErr != nil {
		return nil, configErr
	}
	dinfComposer.WithStorageClassConfiguration(wc.storageClassConfigs).WithClusterStorageConfig(clusterStorageConfig)

	target := dinfToLWS.NewMinimalLeaderWorkerSetTarget()
	if composeErr := dinfComposer.Compose(ctx, spec, target)(); composeErr != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(composeErr.Code, composeErr.Message)
	}
	manifest, err := gojsonq.LoadJson(target.LeaderWorkerSet)
	if err != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, err.Error())
	}
	// The update replaces the whole configuration, so it must carry the routing
	// again; workloads-manager rejects an update whose opt-in differs from the
	// one the workload was created with.
	if routingErr := setDinfInferenceRouting(spec, &target.Config); routingErr != nil {
		return nil, routingErr
	}

	return &Update{
		Request: workloadMgrApi.WorkloadV2UpdateRequest{
			Metadata: &workloadMgrApi.WorkloadV2MetadataUpdateParams{
				Configuration: *workloadMgrApi.NewNullableWorkloadV2MetadataUpdateConfiguration((*workloadMgrApi.WorkloadV2MetadataUpdateConfiguration)(&target.Config)),
			},
			Manifest: manifest,
		},
		Requirements: dinfComposer.WorkloadRequirements,
	}, nil
}

// dinfLoadAwareRoutingRequested is the opt-in rule that workloads-manager applies
// to inferenceRouting.
func dinfLoadAwareRoutingRequested(spec *workloadsApi.DistributedInferenceSpecSpec) bool {
	if spec == nil {
		return false
	}
	loadAwareRouting := spec.GetLoadAwareRouting()
	return convutils.Deref(loadAwareRouting.Enabled.Get(), false)
}

// sentRolloutStrategy reports whether the request itself sets a rolling update value. Only the
// LeaderWorkerSet composer applies it, so the native path must reject it instead of persisting a
// setting it ignores. It must read the request before policy defaults are merged in, so that a
// policy default alone does not make native submissions fail.
func sentRolloutStrategy(spec map[string]interface{}) bool {
	block, ok := spec[rolloutStrategyField].(map[string]interface{})
	return ok && (block[rolloutMaxUnavailableField] != nil || block[rolloutMaxSurgeField] != nil)
}

const (
	rolloutStrategyField            = "rolloutStrategy"
	rolloutMaxUnavailableField      = "maxUnavailable"
	rolloutMaxSurgeField            = "maxSurge"
	lwsDefaultRolloutMaxUnavailable = int32(1)
	lwsDefaultRolloutMaxSurge       = int32(0)
)

// rolloutStrategyDefault returns the value applied for an omitted rollout field: the policy
// default when there is one, otherwise the LeaderWorkerSet default the composer would use.
func rolloutStrategyDefault(policyDefaults map[string]interface{}, field string) int32 {
	// The defaults come from JSON in more than one representation, so decode them through JSON
	// rather than asserting concrete map and number types.
	var policyStrategy workloadsApi.DistributedInferenceRolloutStrategy
	if raw, err := json.Marshal(policyDefaults[rolloutStrategyField]); err == nil && json.Unmarshal(raw, &policyStrategy) == nil {
		policyValue := policyStrategy.MaxSurge.Get()
		if field == rolloutMaxUnavailableField {
			policyValue = policyStrategy.MaxUnavailable.Get()
		}
		if policyValue != nil {
			return *policyValue
		}
	}
	if field == rolloutMaxUnavailableField {
		return lwsDefaultRolloutMaxUnavailable
	}
	return lwsDefaultRolloutMaxSurge
}

// fillRolloutStrategyDefaultsInSpec makes every omitted field of a present rollout strategy
// explicit, including an empty one, so policy validation checks the values that are actually
// applied rather than skipping the omitted ones. An absent or fully set strategy is left as is.
func fillRolloutStrategyDefaultsInSpec(spec map[string]interface{}, policyDefaults map[string]interface{}) {
	block, ok := spec[rolloutStrategyField].(map[string]interface{})
	if !ok {
		return
	}
	hasMaxUnavailable := block[rolloutMaxUnavailableField] != nil
	hasMaxSurge := block[rolloutMaxSurgeField] != nil
	if hasMaxUnavailable && hasMaxSurge {
		return
	}
	// The spec holds numbers as json.Number (gojsonq.LoadJson), and policy validation cannot
	// compare a raw int32 against them, so the filled values use the same representation.
	if !hasMaxUnavailable {
		block[rolloutMaxUnavailableField] = gojsonq.NormalizeNumbers(rolloutStrategyDefault(policyDefaults, rolloutMaxUnavailableField))
	}
	if !hasMaxSurge {
		block[rolloutMaxSurgeField] = gojsonq.NormalizeNumbers(rolloutStrategyDefault(policyDefaults, rolloutMaxSurgeField))
	}
}

// fillRolloutStrategyDefaults is fillRolloutStrategyDefaultsInSpec for a typed spec.
func fillRolloutStrategyDefaults(spec *workloadsApi.SupersetSpec, policyDefaults map[string]interface{}) {
	strategy := spec.RolloutStrategy.Get()
	if strategy == nil {
		return
	}
	hasMaxUnavailable := strategy.MaxUnavailable.Get() != nil
	hasMaxSurge := strategy.MaxSurge.Get() != nil
	if hasMaxUnavailable && hasMaxSurge {
		return
	}
	if !hasMaxUnavailable {
		strategy.SetMaxUnavailable(rolloutStrategyDefault(policyDefaults, rolloutMaxUnavailableField))
	}
	if !hasMaxSurge {
		strategy.SetMaxSurge(rolloutStrategyDefault(policyDefaults, rolloutMaxSurgeField))
	}
}

// loadAwareRoutingSettings are the keys that only apply while routing is enabled.
var loadAwareRoutingSettings = []string{"profile", "weights", "modelServer"}

// sentLoadAwareRoutingSettings returns the routing settings that the request
// itself sets, before the template and the policy defaults are merged in.
func sentLoadAwareRoutingSettings(spec map[string]interface{}) map[string]bool {
	sent := map[string]bool{}
	block, ok := spec["loadAwareRouting"].(map[string]interface{})
	if !ok {
		return sent
	}
	for _, key := range loadAwareRoutingSettings {
		if block[key] != nil {
			sent[key] = true
		}
	}
	return sent
}

// rejectSentLoadAwareRoutingSettings rejects routing settings that the request
// sent while routing is not turned on.
func rejectSentLoadAwareRoutingSettings(sent map[string]bool) *workloadsApi.SubmissionErrorV2 {
	for _, key := range loadAwareRoutingSettings {
		if sent[key] {
			return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, loadAwareRoutingRequiresEnabledMessage)
		}
	}
	return nil
}

// normalizeLoadAwareRouting resolves the merged loadAwareRouting block before the
// policy check, so the policy options rules apply to the defaulted values too.
// Settings that came from a template or the policy defaults and do not apply are
// dropped, so a project default never fails a workload that did not ask for it;
// settings the request sent itself are still rejected when routing is off.
func normalizeLoadAwareRouting(spec map[string]interface{}, sent map[string]bool) *workloadsApi.SubmissionErrorV2 {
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
		block["profile"] = string(workloadsApi.LOADAWAREROUTINGPROFILE_BALANCED)
	}
	if block["modelServer"] == nil {
		block["modelServer"] = string(workloadsApi.LOADAWAREROUTINGMODELSERVER_VLLM)
	}
	if block["profile"] != string(workloadsApi.LOADAWAREROUTINGPROFILE_CUSTOM) {
		if sent["weights"] && block["weights"] == nil {
			// The merge drops an empty weights map, so the later check would not see it.
			return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, loadAwareRoutingWeightsNeedCustomMessage)
		}
		if !sent["weights"] {
			delete(block, "weights")
		}
	}
	return nil
}

// resolveDinfLoadAwareRouting rejects routing settings sent without routing turned
// on, and fills in the engine default, so the stored spec shows the effective values.
func resolveDinfLoadAwareRouting(spec *workloadsApi.SupersetSpec) *workloadsApi.SubmissionErrorV2 {
	if spec == nil {
		return nil
	}
	loadAwareRouting := spec.LoadAwareRouting.Get()
	if loadAwareRouting == nil {
		return nil
	}
	if !convutils.Deref(loadAwareRouting.Enabled.Get(), false) {
		if loadAwareRouting.Profile.Get() != nil || loadAwareRouting.Weights.Get() != nil || loadAwareRouting.ModelServer.Get() != nil {
			return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, loadAwareRoutingRequiresEnabledMessage)
		}
		return nil
	}
	if loadAwareRouting.Profile.Get() == nil {
		loadAwareRouting.SetProfile(workloadsApi.LOADAWAREROUTINGPROFILE_BALANCED)
	}
	if loadAwareRouting.ModelServer.Get() == nil {
		loadAwareRouting.SetModelServer(workloadsApi.LOADAWAREROUTINGMODELSERVER_VLLM)
	}
	return nil
}

// setDinfInferenceRouting sets the inferenceRouting carrier on the request
// configuration when the workload opts in.
func setDinfInferenceRouting(spec *workloadsApi.DistributedInferenceSpecSpec, configuration *workloadMgrApi.WorkloadV2Configuration) *workloadsApi.SubmissionErrorV2 {
	routing, err := dinfInferenceRouting(spec)
	if err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, fmt.Sprintf("failed to carry the load-aware routing settings: %v", err))
	}
	if routing != nil {
		configuration.SetInferenceRouting(*routing)
	}
	return nil
}

// dinfInferenceRouting carries the policy-validated loadAwareRouting block that
// workloads-manager needs to build the InferenceEndpoint intent. It returns nil
// when the workload did not opt in, so the request stays unchanged.
func dinfInferenceRouting(spec *workloadsApi.DistributedInferenceSpecSpec) (*workloadMgrApi.WorkloadV2ConfigurationInferenceRouting, error) {
	if !dinfLoadAwareRoutingRequested(spec) {
		return nil, nil
	}
	var loadAwareRouting workloadMgrApi.LoadAwareRouting
	if err := convutils.CopySpecs(&loadAwareRouting, spec.GetLoadAwareRouting()); err != nil {
		return nil, fmt.Errorf("copy loadAwareRouting: %w", err)
	}
	routing := workloadMgrApi.NewWorkloadV2ConfigurationInferenceRouting()
	routing.SetLoadAwareRouting(loadAwareRouting)
	return routing, nil
}

func manifestName(manifest map[string]interface{}) (string, bool) {
	metadata, ok := manifest["metadata"].(map[string]interface{})
	if !ok {
		return "", false
	}
	name, ok := metadata["name"].(string)
	return name, ok && name != ""
}

func projectDistributedInferenceSpec(src *workloadsApi.SupersetSpec) (*workloadsApi.DistributedInferenceSpecSpec, error) {
	target := &workloadsApi.DistributedInferenceSpecSpec{}
	if err := convutils.CopySpecs(target, src); err != nil {
		return nil, err
	}
	return target, nil
}

func buildDinfWorkloadV2Metadata(
	name, projectID *string,
	configuration *workloadMgrApi.WorkloadV2Configuration,
	spec *workloadsApi.DistributedInferenceSpecSpec,
) workloadMgrApi.WorkloadV2MetadataCreateParams {
	metadata := workloadMgrApi.WorkloadV2MetadataCreateParams{
		Name:          name,
		ProjectId:     projectID,
		Configuration: configuration,
	}
	if spec == nil {
		return metadata
	}
	if category := spec.Category.Get(); category != nil {
		metadata.Category.Set(category)
	}
	if priority := spec.PriorityClass.Get(); priority != nil {
		metadata.Priority.Set(priority)
	}
	if preemptibility := spec.Preemptibility.Get(); preemptibility != nil {
		converted := workloadMgrApi.Preemptibility(*preemptibility)
		metadata.Preemptibility.Set(&converted)
	}
	return metadata
}
