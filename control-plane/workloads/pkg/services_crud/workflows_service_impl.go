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
	"slices"
	"time"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2/workflows"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/gpucompat"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/topology"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	clients "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/backend"
	workloadsMgrClient "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/workloads_mgr"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_crud/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_integration"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_utils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/gojsonq"
	workloadMgrApi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	logging "github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

const workflowTypeGroup = "argoproj.io"

func createWorkflow(ctx context.Context, params *createWorkloadParams, spec *workloadsApi.WorkflowSpecSpec,
	tenantSettingsClient clients.TenantSettingsClient,
) *workloadsApi.SubmissionErrorV2 {
	if err := validateWorkflowComputeProfiles(params.Spec); err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, err.Error())
	}
	removeWholeGpuPortionLimits(spec)

	target, targetErr := resolveSubmissionTarget(ctx, params.Response.ProjectId, params.Response.ClusterId)
	if targetErr != nil {
		return targetErr
	}

	if versionErr := services_utils.ValidateClusterSupportsCapability(ctx, params.Response.ClusterId, checker.MinVersionOfWorkflows); versionErr != nil {
		return versionErr
	}

	if identityErr := assignWorkloadIdentity(ctx, params, target); identityErr != nil {
		return identityErr
	}

	if fieldsErr := applyWorkflowFields(ctx, target, params.Response.ClusterId, spec); fieldsErr != nil {
		return fieldsErr
	}

	references := workflowSecretReferences(spec)
	if imagePullSecretErr := preValidateImagePullSecrets(ctx, params.Response.ClusterId, params.Response.ProjectId, references...); imagePullSecretErr != nil {
		return imagePullSecretErr
	}

	assetsMapping, credentialsProcessErr := processCredentials(ctx, params.Response.ClusterId, references...)
	if credentialsProcessErr != nil {
		return credentialsProcessErr
	}
	params.Response.AssetsMapping = assetsMapping

	if securityErr := setTokenUIDGIDForWorkflowTasks(ctx, spec); securityErr != nil {
		return securityErr
	}

	actualNodePools, nodePoolsErr := validateWorkflowNodePools(ctx, params.Response.ClusterId, spec)
	if nodePoolsErr != nil {
		return nodePoolsErr
	}

	options, optionsErr := determineComposerOptions(ctx, checker.NewClusterCapabilitiesChecker(params.Response.ClusterId))
	if optionsErr != nil {
		return optionsErr
	}

	clusterStorageConfig, configErr := buildClusterStorageConfig(ctx, params.Response.ClusterId)
	if configErr != nil {
		return configErr
	}

	composed := &workflows.WorkflowTarget{}
	workflowComposer := workflows.NewWorkflowComposer(params.WorkloadType, params.Response.Name, target.project.Name, target.namespace,
		params.Response.CreatedBy, params.Response.AssetsMapping, options, actualNodePools).WithClusterStorageConfig(clusterStorageConfig)
	if composerErr := workflowComposer.Compose(spec, composed)(); composerErr != nil {
		return workloadsApi.NewSubmissionErrorV2(composerErr.Code, composerErr.Message)
	}
	if requirementsErr := validateRequirements(ctx, tenantSettingsClient, &workflowComposer.WorkloadRequirements); requirementsErr != nil {
		return requirementsErr
	}

	manifest, manifestErr := gojsonq.LoadJson(composed.Workflow)
	if manifestErr != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, manifestErr.Error())
	}
	// The Argo type serializes an unset status with null timestamps, which the Workflow CRD schema rejects on create.
	delete(manifest, "status")

	submission := &Submission{
		Request: workloadMgrApi.WorkloadV2CreateRequest{
			Metadata: buildWorkflowV2Metadata(params, spec, &composed.Config),
			Manifest: manifest,
		},
	}
	updateCount, submitErr := sendSubmissionToWorkloadMgr(ctx, params, submission)
	if submitErr != nil {
		return submitErr
	}

	persistWorkflowSnapshot(ctx, params, spec, target.namespace, updateCount)

	return nil
}

func buildWorkflowV2Metadata(params *createWorkloadParams, spec *workloadsApi.WorkflowSpecSpec,
	configuration *workloadMgrApi.WorkloadV2Configuration,
) workloadMgrApi.WorkloadV2MetadataCreateParams {
	metadata := workloadMgrApi.WorkloadV2MetadataCreateParams{
		Name:          &params.Response.Name,
		ProjectId:     &params.Response.ProjectId,
		Configuration: configuration,
	}
	if category := spec.Category.Get(); category != nil {
		metadata.Category.Set(category)
	}
	if priorityClass := spec.PriorityClass.Get(); priorityClass != nil {
		metadata.Priority.Set(priorityClass)
	}
	if preemptibility := spec.Preemptibility.Get(); preemptibility != nil {
		convertedPreemptibility := workloadMgrApi.Preemptibility(*preemptibility)
		metadata.Preemptibility.Set(&convertedPreemptibility)
	}
	return metadata
}

// persistWorkflowSnapshot stores the workflow spec for a later get. Workloads-manager has already accepted the
// workflow at this point, so a failure is logged and does not fail the submission.
func persistWorkflowSnapshot(ctx context.Context, params *createWorkloadParams, spec *workloadsApi.WorkflowSpecSpec, namespace string, updateCount int64) {
	snapshot := &models_crud.WorkflowSnapshot{
		SnapshotBase: models_crud.SnapshotBase{
			ID:            params.WorkloadId,
			UpdateCount:   updateCount,
			CreatedAt:     params.Response.CreatedAt,
			CreatedBy:     params.Response.CreatedBy,
			UpdatedAt:     params.Response.CreatedAt,
			UpdatedBy:     params.Response.CreatedBy,
			TenantId:      params.TenantId,
			ClusterId:     params.Response.ClusterId,
			DepartmentId:  convutils.Deref(params.Response.DepartmentId, ""),
			ProjectId:     params.Response.ProjectId,
			WorkloadType:  params.WorkloadType,
			RequestedName: params.Response.RequestedName,
			Name:          params.Response.Name,
			Namespace:     namespace,
		},
		Spec:          spec,
		AssetsMapping: params.Response.AssetsMapping,
	}
	if dbErr := dao_crud.DbUpsertWorkflowSnapshot(ctx, snapshot); dbErr != nil {
		logging.WithCtx(runaictx.LoggerHook(ctx)).Errorf("failed to persist workflow snapshot for workflow %s: %v", snapshot.ID, dbErr.Message)
	}
}

func validateWorkflowComputeProfiles(spec map[string]interface{}) error {
	profiles, _ := spec["compute"].([]interface{})
	for index, profile := range profiles {
		if profileFields, isMap := profile.(map[string]interface{}); isMap {
			if err := gpucompat.ValidateComputeMemoryRequestInput(profileFields, fmt.Sprintf("compute[%d]", index)); err != nil {
				return err
			}
		}
	}
	return nil
}

// removeWholeGpuPortionLimits drops the portion limit of a profile that requests a whole GPU, because a whole GPU has
// no GPU fraction, and KAI rejects a pod that has a portion limit without a GPU fraction.
func removeWholeGpuPortionLimits(spec *workloadsApi.WorkflowSpecSpec) {
	for index := range spec.Compute {
		profile := &spec.Compute[index]
		if convutils.Deref(profile.GpuMemoryPortionRequest.Get(), 0) == 1 && convutils.Deref(profile.GpuMemoryPortionLimit.Get(), 0) == 1 {
			profile.GpuMemoryPortionLimit.Unset()
		}
	}
}

func workflowSecretReferences(spec *workloadsApi.WorkflowSpecSpec) []secretReferences {
	var references []secretReferences
	for _, group := range spec.Groups {
		for _, task := range group.Tasks {
			references = append(references, secretReferences{environmentVariables: task.EnvironmentVariables, imagePullSecrets: task.ImagePullSecrets})
		}
	}
	return references
}

func setTokenUIDGIDForWorkflowTasks(ctx context.Context, spec *workloadsApi.WorkflowSpecSpec) *workloadsApi.SubmissionErrorV2 {
	for groupIndex := range spec.Groups {
		for taskIndex := range spec.Groups[groupIndex].Tasks {
			task := &spec.Groups[groupIndex].Tasks[taskIndex]
			if task.Security.Get() == nil {
				continue
			}
			security, setTokenErr := setTokenUIDGIDForSecurity(ctx, *task.Security.Get())
			if setTokenErr != nil {
				return workloadsApi.NewSubmissionErrorV2(setTokenErr.Code, setTokenErr.Message)
			}
			if security != nil {
				task.SetSecurity(*security)
			}
		}
	}
	return nil
}

// validateWorkflowNodePools returns the cluster's node pools, after it verifies that the node pools of the workflow and
// of its groups exist in the cluster.
func validateWorkflowNodePools(ctx context.Context, clusterId string, spec *workloadsApi.WorkflowSpecSpec,
) ([]clusterApi.Nodepool, *workloadsApi.SubmissionErrorV2) {
	actualNodePools, nodePoolsFetchErr := getClusterNodePools(ctx, clusterId)
	if nodePoolsFetchErr != nil {
		return nil, nodePoolsFetchErr
	}

	nodePools := slices.Clone(spec.NodePools)
	for _, group := range spec.Groups {
		nodePools = append(nodePools, group.NodePools...)
	}
	if _, checkErr := topology.CheckNodePoolsNames(ctx, actualNodePools, nodePools); checkErr != nil {
		return nil, NewSubmissionErrorWithDetails(http.StatusBadRequest, checkErr.Message, checkErr.Details)
	}
	return actualNodePools, nil
}

// applyWorkflowFields defaults and validates the workflow-level fields. The category, priority and preemptibility
// defaults come from the Argo Workflow workload type config, so admins can change them per tenant.
func applyWorkflowFields(ctx context.Context, target *submissionTarget, clusterId string, spec *workloadsApi.WorkflowSpecSpec) *workloadsApi.SubmissionErrorV2 {
	if categoryErr := validators.ValidateWorkloadCategory(ctx, spec.Category); categoryErr != nil {
		return categoryErr
	}

	if !convutils.HasValue(spec.Category) || !convutils.HasValue(spec.PriorityClass) {
		typeConfig, typeConfigErr := dao.DbGetWorkloadTypeConfigByNameGroup(ctx, target.tenantId, Workflow, workflowTypeGroup)
		if typeConfigErr != nil {
			return ToSubmissionError(typeConfigErr)
		}

		if !convutils.HasValue(spec.Category) && typeConfig.CategoryName != "" {
			spec.SetCategory(typeConfig.CategoryName)
		}

		if !convutils.HasValue(spec.PriorityClass) && typeConfig.PriorityName != "" {
			spec.SetPriorityClass(typeConfig.PriorityName)
			if !convutils.HasValue(spec.Preemptibility) {
				if preemptibility, valueErr := workloadsApi.NewPreemptibilityFromValue(typeConfig.Preemptibility); valueErr == nil {
					spec.SetPreemptibility(*preemptibility)
				}
			}
		}
	}

	priorityValues, priorityErr := validators.ValidateCustomPriorityClass(ctx, clusterId, spec.PriorityClass)
	if priorityErr != nil {
		return priorityErr
	}

	if !convutils.HasValue(spec.Preemptibility) {
		if preemptibility, found := preemptibilityOfPriority(spec.PriorityClass, priorityValues); found {
			spec.SetPreemptibility(preemptibility)
		}
	}

	if len(spec.NodePools) == 0 {
		spec.NodePools = getDefaultNodepools(target.project)
	}

	return nil
}

func loadWorkflowSpec(spec map[string]interface{}) (*workloadsApi.WorkflowSpecSpec, *workloadsApi.SubmissionErrorV2) {
	var workflowSpec workloadsApi.WorkflowSpecSpec
	if err := json.Unmarshal(gojsonq.ToBytes(spec), &workflowSpec); err != nil {
		return nil, workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, fmt.Sprintf("invalid workflow spec: %v", err))
	}
	return &workflowSpec, nil
}

func newWorkflowResponse(meta *workloadsApi.SupersetWorkload, spec *workloadsApi.WorkflowSpecSpec) workloadsApi.Workflow {
	return workloadsApi.Workflow{
		Name:          meta.Name,
		RequestedName: meta.RequestedName,
		WorkloadId:    meta.WorkloadId,
		ProjectId:     meta.ProjectId,
		DepartmentId:  meta.DepartmentId,
		ClusterId:     meta.ClusterId,
		CreatedBy:     meta.CreatedBy,
		CreatedAt:     meta.CreatedAt,
		DeletedAt:     meta.DeletedAt,
		DesiredPhase:  meta.DesiredPhase,
		ActualPhase:   meta.ActualPhase,
		Spec:          spec,
	}
}

func getWorkflow(ctx context.Context, workloadId string) (api.ImplResponse, error) {
	snapshot, getErr := getWorkflowSnapshot(ctx, workloadId)
	if getErr != nil {
		return api.Response(int(getErr.Code), getErr), nil
	}

	actualPhase, phaseErr := services_integration.GetPhaseOfWorkload(ctx, &snapshot.ClusterId, workloadId)
	if phaseErr != nil {
		return api.Response(int(phaseErr.Code), phaseErr), nil
	}

	phase := workloadsApi.Phase(actualPhase)
	response := newWorkflowResponse(&workloadsApi.SupersetWorkload{
		Name:          snapshot.Name,
		RequestedName: snapshot.RequestedName,
		WorkloadId:    snapshot.ID.String(),
		ProjectId:     snapshot.ProjectId,
		DepartmentId:  &snapshot.DepartmentId,
		ClusterId:     snapshot.ClusterId,
		CreatedBy:     snapshot.CreatedBy,
		CreatedAt:     snapshot.CreatedAt,
		ActualPhase:   &phase,
	}, snapshot.Spec)
	sanitizeWorkflowResponse(ctx, &response)

	return api.Response(http.StatusOK, response), nil
}

func setWorkflowRunState(ctx context.Context, workloadId string, request api.WorkflowRunStateRequest) (api.ImplResponse, error) {
	if request.Value != api.WORKFLOWRUNSTATE_CANCEL {
		return api.Response(http.StatusBadRequest, api.NewValidationError("only cancel is supported for workflows")), nil
	}
	snapshot, getErr := getWorkflowSnapshot(ctx, workloadId)
	if getErr != nil {
		return api.Response(int(getErr.Code), getErr), nil
	}
	if ownershipErr := services_utils.CheckWorkloadOwnershipProtection(ctx, snapshot.ClusterId, snapshot.DepartmentId, snapshot.CreatedBy); ownershipErr != nil {
		return api.Response(int(ownershipErr.Code), ownershipErr), nil
	}
	result, cancelErr := workloadsMgrClient.Get().BatchWorkloads(ctx, workloadMgrApi.WorkloadsV2Batch{
		Ids: []string{workloadId}, Action: workloadMgrApi.WORKLOADSV2BATCHACTION_SUSPEND,
	})
	if cancelErr != nil {
		return api.Response(int(cancelErr.Code), cancelErr), nil
	}
	if result == nil {
		return api.Response(http.StatusServiceUnavailable, api.NewError(http.StatusServiceUnavailable, "missing workflow cancellation result", nil)), nil
	}
	if len(result.Failed) > 0 {
		failure := result.Failed[0]
		return api.Response(int(failure.Code), api.NewError(int(failure.Code), failure.Message, nil)), nil
	}
	if !slices.Contains(result.Succeeded, workloadId) {
		return api.Response(http.StatusServiceUnavailable, api.NewError(http.StatusServiceUnavailable, "workflow cancellation was not acknowledged", nil)), nil
	}
	recordWorkloadResponseAction(ctx, workloadsApi.SupersetWorkload{
		WorkloadId: workloadId, ClusterId: snapshot.ClusterId, ProjectId: snapshot.ProjectId,
		DepartmentId: &snapshot.DepartmentId, Name: snapshot.Name,
	}, api.WORKLOADACTIONTYPE_SUSPEND, time.Now())

	return api.Response(http.StatusAccepted, api.HttpResponse{Code: http.StatusAccepted, Message: "Workflow cancellation request accepted."}), nil
}

func deleteWorkflow(ctx context.Context, workloadId string) (api.ImplResponse, error) {
	if _, getErr := getWorkflowSnapshot(ctx, workloadId); getErr != nil {
		if getErr.Code != http.StatusNotFound {
			return api.Response(int(getErr.Code), getErr), nil
		}
		// A failure to save the snapshot doesn't fail the submission, so a workflow without a snapshot is still deleted.
		logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("workflow snapshot of workload %s not found, deleting the workload without it", workloadId)
	}

	res, err := ChangeDesiredStates(ctx, []string{workloadId}, api.WORKLOADDESIREDPHASE_DELETED)
	if res.Code >= 200 && res.Code < 300 {
		res.Body = nil // When deleting a single workload, we do not return a response body for 2xx status codes.
	}
	return res, err
}

// getWorkflowSnapshot returns the snapshot of a workflow that was submitted through the workflows API. A workload of
// another type has no workflow snapshot, so the workflows API doesn't get it.
func getWorkflowSnapshot(ctx context.Context, workloadId string) (*models_crud.WorkflowSnapshot, *api.Error) {
	tenantId, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return nil, apiErr
	}

	permittedScopes, scopesErr := authorization_client.ParsePermittedScopes(ctx)
	if scopesErr != nil {
		permittedScopes = nil
	}

	return dao_crud.DbGetWorkflowSnapshot(ctx, tenantId, workloadId, permittedScopes)
}
