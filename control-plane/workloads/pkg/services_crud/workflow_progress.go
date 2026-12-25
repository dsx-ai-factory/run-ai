/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_utils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	logging "github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
)

func getWorkflowProgress(ctx context.Context, workloadsDao *dao.WorkloadsDao, workloadId string, offset, limit int32,
) (api.ImplResponse, error) {
	tenantId, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}
	wid, err := uuid.Parse(workloadId)
	if err != nil {
		apiErr = api.NewValidationError(fmt.Sprintf("Invalid workload id %q", workloadId))
		return api.Response(int(apiErr.Code), apiErr), nil
	}

	// A failure to save the snapshot doesn't fail the submission, so the workload rather than its snapshot decides
	// whether the workflow exists.
	if _, apiErr = workloadsDao.DbGetWorkloadClusterId(ctx, tenantId, workloadId); apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}

	stored, apiErr := dao.DbGetWorkflowProgressEntries(ctx, tenantId, wid)
	if apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}
	entries := make([]api.WorkflowProgressEntry, 0, len(stored))
	for _, entry := range stored {
		entries = append(entries, toWorkflowProgressEntry(entry))
	}

	snapshot, apiErr := getWorkflowSnapshot(ctx, workloadId)
	if apiErr != nil && apiErr.Code != http.StatusNotFound {
		return api.Response(int(apiErr.Code), apiErr), nil
	}
	if snapshot != nil {
		entries = append(entries, notStartedWorkflowEntries(snapshot.Spec, entries)...)
	}
	slices.SortFunc(entries, func(a, b api.WorkflowProgressEntry) int {
		return strings.Compare(a.Path, b.Path)
	})

	// The entries of the spec aren't stored, so the page is cut after they're added.
	start := min(max(int(offset), 0), len(entries))
	page := entries[start:min(start+int(limit), len(entries))]
	response := api.WorkflowProgressResponse{
		Entries: page,
	}
	if int32(len(page)) == limit {
		response.Next = int32(start + len(page))
	}
	return api.Response(http.StatusOK, response), nil
}

func updateWorkflowProgress(ctx context.Context, workloadId string, request api.WorkflowProgressUpdateRequest,
) (api.ImplResponse, error) {
	tenantId, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}

	wid, entries, apiErr := toWorkflowProgressEntryModels(tenantId, workloadId, request.Entries)
	if apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}
	if apiErr = dao.DbUpsertWorkflowProgressEntries(ctx, tenantId, wid, entries); apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}
	return api.Response(http.StatusNoContent, nil), nil
}

func syncWorkflowProgress(ctx context.Context, requests []api.WorkflowProgressSyncRequest) (api.ImplResponse, error) {
	tenantId, apiErr := services_utils.ParseTenantId(ctx)
	if apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}

	// A malformed workload ID fails the whole sync, as a missing one does in the generated handler, so that the failed
	// workloads are always IDs. A workflow with invalid entries fails alone, so that it doesn't block the progress of
	// the others in each retry of the sync.
	var failedWorkloads []string
	entriesByWorkload := make(map[uuid.UUID][]models.WorkflowProgressEntry, len(requests))
	for _, request := range requests {
		if _, err := uuid.Parse(request.WorkloadId); err != nil {
			apiErr = api.NewValidationError(fmt.Sprintf("Invalid workload id %q", request.WorkloadId))
			return api.Response(int(apiErr.Code), apiErr), nil
		}
		wid, entries, validationErr := toWorkflowProgressEntryModels(tenantId, request.WorkloadId, request.Entries)
		if validationErr != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("Failed to sync the progress of workflow <%s>, error: %s",
				request.WorkloadId, validationErr.Message)
			failedWorkloads = append(failedWorkloads, request.WorkloadId)
			continue
		}
		entriesByWorkload[wid] = entries
	}

	failedInDb, apiErr := dao.DbSyncWorkflowsProgress(ctx, tenantId, entriesByWorkload)
	if apiErr != nil {
		return api.Response(int(apiErr.Code), apiErr), nil
	}
	if len(failedWorkloads) == 0 && len(failedInDb) == 0 {
		return api.Response(http.StatusNoContent, nil), nil
	}

	response := api.WorkflowProgressSyncResponse{
		SuccessfullySyncedWorkloads: []string{},
		FailedWorkloads:             failedWorkloads,
	}
	for wid := range entriesByWorkload {
		if slices.Contains(failedInDb, wid) {
			response.FailedWorkloads = append(response.FailedWorkloads, wid.String())
		} else {
			response.SuccessfullySyncedWorkloads = append(response.SuccessfullySyncedWorkloads, wid.String())
		}
	}
	return api.Response(http.StatusMultiStatus, response), nil
}

// notStartedWorkflowEntries returns an entry for each group of the spec that the cluster hasn't reported yet, and for
// each of its tasks, so that the whole workflow is shown before Argo starts all its groups.
func notStartedWorkflowEntries(spec *workloadsApi.WorkflowSpecSpec, entries []api.WorkflowProgressEntry,
) []api.WorkflowProgressEntry {
	if spec == nil {
		return nil
	}

	reported := datastructs.NewSet[string]()
	for _, entry := range entries {
		if entry.Type == api.WORKFLOWPROGRESSENTRYTYPE_GROUP {
			reported.Add(entry.Name)
		}
	}

	var notStarted []api.WorkflowProgressEntry
	for _, group := range spec.Groups {
		groupName := convutils.Deref(group.Name.Get(), "")
		if reported.Has(groupName) {
			continue
		}

		var dependsOn *[]string
		if len(group.DependsOn) > 0 {
			names := make([]string, 0, len(group.DependsOn))
			for _, name := range group.DependsOn {
				names = append(names, convutils.Deref(name, ""))
			}
			dependsOn = &names
		}
		notStarted = append(notStarted, api.WorkflowProgressEntry{
			Path:      groupName,
			Type:      api.WORKFLOWPROGRESSENTRYTYPE_GROUP,
			Name:      groupName,
			DependsOn: dependsOn,
			Status:    api.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED,
		})

		for _, task := range group.Tasks {
			// the single task of a group can omit its name, and takes the group's name
			taskName := cmp.Or(convutils.Deref(task.Name.Get(), ""), groupName)
			notStarted = append(notStarted, api.WorkflowProgressEntry{
				Path:       groupName + "." + taskName,
				Type:       api.WORKFLOWPROGRESSENTRYTYPE_TASK,
				Name:       taskName,
				ParentPath: &groupName,
				Status:     api.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED,
			})
		}
	}
	return notStarted
}

// toWorkflowProgressEntryModels validates the progress entries that the cluster sent for a workflow, and converts them
// to the database model.
func toWorkflowProgressEntryModels(tenantId uint, workloadId string, entries []api.WorkflowProgressEntry,
) (uuid.UUID, []models.WorkflowProgressEntry, *api.Error) {
	wid, err := uuid.Parse(workloadId)
	if err != nil {
		return uuid.Nil, nil, api.NewValidationError(fmt.Sprintf("Invalid workload id %q", workloadId))
	}

	paths := datastructs.NewSet[string]()
	result := make([]models.WorkflowProgressEntry, 0, len(entries))
	for _, entry := range entries {
		// the generated handler of the sync, unlike the one of the update, doesn't check the entries' constraints
		if err = api.AssertWorkflowProgressEntryConstraints(entry); err != nil {
			return uuid.Nil, nil, api.NewValidationError(fmt.Sprintf("Invalid progress entry %q of workflow %s: %v",
				entry.Path, workloadId, err))
		}
		// a single upsert can't update the same row twice
		if paths.Has(entry.Path) {
			return uuid.Nil, nil, api.NewValidationError(fmt.Sprintf("Duplicate progress entry %q of workflow %s",
				entry.Path, workloadId))
		}
		paths.Add(entry.Path)

		var podId *uuid.UUID
		if entry.PodId != nil {
			parsed, parseErr := uuid.Parse(*entry.PodId)
			if parseErr != nil {
				return uuid.Nil, nil, api.NewValidationError(fmt.Sprintf("Invalid pod id %q of progress entry %q of workflow %s",
					*entry.PodId, entry.Path, workloadId))
			}
			podId = &parsed
		}

		result = append(result, models.WorkflowProgressEntry{
			WorkloadID: wid,
			Path:       entry.Path,
			TenantID:   tenantId,
			EntryType:  string(entry.Type),
			Name:       entry.Name,
			ParentPath: entry.ParentPath,
			DependsOn:  entry.DependsOn,
			Attempt:    entry.Attempt,
			Status:     string(entry.Status),
			Message:    entry.Message,
			StartedAt:  entry.StartedAt,
			FinishedAt: entry.FinishedAt,
			PodID:      podId,
			NodeName:   entry.NodeName,
			ExitCode:   entry.ExitCode,
			Action:     entry.Action,
		})
	}
	return wid, result, nil
}

func toWorkflowProgressEntry(entry models.WorkflowProgressEntry) api.WorkflowProgressEntry {
	var podId *string
	if entry.PodID != nil {
		podId = convutils.Ref(entry.PodID.String())
	}

	return api.WorkflowProgressEntry{
		Path:       entry.Path,
		Type:       api.WorkflowProgressEntryType(entry.EntryType),
		Name:       entry.Name,
		ParentPath: entry.ParentPath,
		DependsOn:  entry.DependsOn,
		Attempt:    entry.Attempt,
		Status:     api.WorkflowProgressEntryStatus(entry.Status),
		Message:    entry.Message,
		StartedAt:  entry.StartedAt,
		FinishedAt: entry.FinishedAt,
		PodId:      podId,
		NodeName:   entry.NodeName,
		ExitCode:   entry.ExitCode,
		Action:     entry.Action,
	}
}
