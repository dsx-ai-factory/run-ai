/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/OneOfOne/xxhash"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	runaiBackendClient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	topowner "github.com/dsx-ai-factory/run-ai/runai-cluster/common/top-owner"
	"go.uber.org/zap"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// maxProgressSyncRequestSize is the size of the progress that a periodic sync sends in a request, so that the request
// stays under the control plane's limit of 1 MiB on the size of a request. The integrator keeps the progress of a
// workflow under 1 MB, so a workflow that doesn't fit with others is sent alone.
const maxProgressSyncRequestSize = 1_000_000

// WorkflowProgressHandler sends the progress of the workflows to the control plane. A change of a workflow sends only
// the entries that changed since the control plane got them (see sentEntryHashes), and the periodic sync sends the
// whole progress of each workflow, so that the control plane deletes the entries that are gone.
type WorkflowProgressHandler struct {
	backendClient *runaiBackendClient.BackendClient
	cachedClient  client.Client

	mutex      sync.Mutex
	sentHashes map[string]*sentEntryHashes // by the IDs of the workflows
}

// sentEntryHashes are the hashes of a workflow's progress entries as the control plane got them last, so that a change
// of the workflow sends only the entries that changed:
//   - byPath holds the xxhash of each entry's JSON by the entry's path, such as "train", "train(1)" or
//     "train(1).worker". The entries are the groups, attempts and tasks of the progress, not Argo's nodes.
//   - A change sends the entries whose paths aren't in byPath, or whose hashes differ. Once the control plane gets them,
//     byPath is replaced by the hashes of all the current entries.
//   - The periodic sync sends all the entries, and byPath is then replaced by their hashes.
//   - A nil byPath means that the entries that the control plane has aren't known, so the next change sends all of
//     them. That is the case before a workflow's first change, also after a restart since the hashes are kept only in
//     memory, after a 412 since the control plane doesn't have the workflow, and after the periodic sync failed for the
//     workflow.
//   - The mutex keeps the requests of a workflow from overlapping, so that byPath is of the entries that were sent last.
//     The periodic sync holds it from reading the workflow's progress until its request ends, so that a change during
//     the sync is sent after the sync's request, rather than be overwritten by it in the control plane.
type sentEntryHashes struct {
	sync.Mutex
	byPath map[string]uint64
}

// syncedWorkflow is a workflow in a request of the periodic sync: its hashes, which stay locked until the request
// ends, and the hashes of the entries that the request sends.
type syncedWorkflow struct {
	sent   *sentEntryHashes
	byPath map[string]uint64
}

func NewWorkflowProgressHandler(backendClient *runaiBackendClient.BackendClient,
	cachedClient client.Client) *WorkflowProgressHandler {
	return &WorkflowProgressHandler{
		backendClient: backendClient,
		cachedClient:  cachedClient,
		sentHashes:    map[string]*sentEntryHashes{},
	}
}

// HandleUpdate sends the entries of a workflow that changed since the control plane got them. A 412 means that the
// control plane doesn't have the workflow, so all its entries will be sent with its next change, or in the periodic
// sync.
func (h *WorkflowProgressHandler) HandleUpdate(externalWorkload *v1alpha1.ExternalWorkload) error {
	progress := externalWorkload.Status.WorkflowProgress
	if progress == nil {
		return nil
	}
	workloadId := topowner.GetRunaiWorkloadId(externalWorkload.Spec.OriginalWorkloadUID, externalWorkload.Annotations)
	sent := h.sentHashesOf(workloadId)
	sent.Lock()
	defer sent.Unlock()

	byPath := entriesHashes(progress.Entries)
	changed := []openapi.WorkflowProgressEntry{}
	for _, entry := range progress.Entries {
		if sentHash, found := sent.byPath[entry.Path]; !found || sentHash != byPath[entry.Path] {
			changed = append(changed, toWorkflowProgressEntry(entry))
		}
	}
	if len(changed) == 0 {
		return nil
	}

	msg := fmt.Sprintf("Updated the progress of ExternalWorkload <%s/%s>", externalWorkload.Namespace,
		externalWorkload.Name)
	request := h.backendClient.WorkloadsClient.WorkflowsAPI.UpdateWorkflowProgress(h.backendClient.Context(), workloadId)
	request = request.WorkflowProgressUpdateRequest(openapi.WorkflowProgressUpdateRequest{Entries: changed})
	res, err := request.Execute()
	if res != nil {
		defer func() { _ = res.Body.Close() }()
	}
	logDetailedApiErrorMessageIfNeeded(res, err, "update workflow progress")
	statusCode, err := h.backendClient.HandleHttpResponseGetStatus(res, err, msg)
	if statusCode == http.StatusPreconditionFailed {
		sent.byPath = nil
		return nil
	}
	if err != nil {
		return err
	}
	sent.byPath = byPath
	return nil
}

// HandleDelete drops the hashes of a workflow that was deleted.
func (h *WorkflowProgressHandler) HandleDelete(workloadId string) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	delete(h.sentHashes, workloadId)
}

// Sync sends the whole progress of each workflow, in requests of up to maxProgressSyncRequestSize. The hashes of each
// workflow stay locked from reading its progress until its request ends (see sentEntryHashes).
func (h *WorkflowProgressHandler) Sync() {
	externalWorkloads := &v1alpha1.ExternalWorkloadList{}
	if err := h.cachedClient.List(context.Background(), externalWorkloads); err != nil {
		zap.S().Errorf("Failed listing ExternalWorkloads while syncing the progress of workflows, error: %s",
			err.Error())
		return
	}

	var chunk []openapi.WorkflowProgressSyncRequest
	chunkWorkflows := map[string]syncedWorkflow{}
	chunkSize := 0
	for i := range externalWorkloads.Items {
		externalWorkload := &externalWorkloads.Items[i]
		if externalWorkload.Status.WorkflowProgress == nil {
			continue
		}
		workloadId := topowner.GetRunaiWorkloadId(externalWorkload.Spec.OriginalWorkloadUID,
			externalWorkload.Annotations)
		// Locking the hashes of a workflow that is already in the request would never return
		if _, found := chunkWorkflows[workloadId]; found {
			continue
		}
		sent, progress := h.lockProgress(workloadId, client.ObjectKeyFromObject(externalWorkload))
		if sent == nil {
			continue
		}
		workflow := openapi.WorkflowProgressSyncRequest{
			WorkloadId: workloadId,
			Entries:    toWorkflowProgressEntries(progress.Entries),
		}
		marshaled, err := json.Marshal(workflow)
		if err != nil {
			zap.S().Errorf("Failed to json.Marshal the progress of ExternalWorkload <%s/%s>, error: %s",
				externalWorkload.Namespace, externalWorkload.Name, err.Error())
			sent.Unlock()
			continue
		}

		if len(chunk) > 0 && chunkSize+len(marshaled) > maxProgressSyncRequestSize {
			h.sendSync(chunk, chunkWorkflows)
			chunk, chunkWorkflows, chunkSize = nil, map[string]syncedWorkflow{}, 0
		}
		chunk = append(chunk, workflow)
		chunkWorkflows[workloadId] = syncedWorkflow{
			sent:   sent,
			byPath: entriesHashes(progress.Entries),
		}
		chunkSize += len(marshaled)
	}
	if len(chunk) > 0 {
		h.sendSync(chunk, chunkWorkflows)
	}
}

// lockProgress locks the hashes of a workflow and reads its progress again, since a change that was sent after the
// list has a newer progress than the list's. It returns nil, with the hashes unlocked, when the workflow has no
// progress anymore.
func (h *WorkflowProgressHandler) lockProgress(workloadId string,
	key client.ObjectKey) (*sentEntryHashes, *v1alpha1.WorkflowProgress) {
	sent := h.sentHashesOf(workloadId)
	sent.Lock()
	externalWorkload := &v1alpha1.ExternalWorkload{}
	if err := h.cachedClient.Get(context.Background(), key, externalWorkload); err != nil {
		if client.IgnoreNotFound(err) != nil {
			zap.S().Errorf("Failed getting ExternalWorkload <%s> while syncing the progress of workflows, error: %s",
				key, err.Error())
		}
		sent.Unlock()
		return nil, nil
	}
	if externalWorkload.Status.WorkflowProgress == nil {
		sent.Unlock()
		return nil, nil
	}
	return sent, externalWorkload.Status.WorkflowProgress
}

// sendSync sends the progress of the workflows, and keeps the hashes of those that the control plane synced. The
// hashes of those that it didn't sync, and of all of them when the request fails, are reset, so that their next change
// sends all their entries. The workflows' hashes are unlocked once the request ends.
func (h *WorkflowProgressHandler) sendSync(workflows []openapi.WorkflowProgressSyncRequest,
	syncedWorkflows map[string]syncedWorkflow) {
	defer func() {
		for _, synced := range syncedWorkflows {
			synced.sent.Unlock()
		}
	}()
	msg := fmt.Sprintf("Synced the progress of %d workflows", len(workflows))
	request := h.backendClient.WorkloadsClient.WorkflowsAPI.SyncWorkflowProgress(h.backendClient.Context())
	request = request.WorkflowProgressSyncRequest(workflows)
	res, err := request.Execute()
	if res != nil {
		defer func() { _ = res.Body.Close() }()
	}
	logDetailedApiErrorMessageIfNeeded(res, err, "sync workflow progress")
	if _, err = h.backendClient.HandleHttpResponseGetStatus(res, err, msg); err != nil {
		zap.S().Errorf("Failed syncing the progress of %d workflows, error: %s", len(workflows), err.Error())
		// the control plane might have synced the workflows, and deleted their entries that are gone, before it failed
		for _, synced := range syncedWorkflows {
			synced.sent.byPath = nil
		}
		return
	}

	failed := datastructs.NewSet[string]()
	if res.StatusCode == http.StatusMultiStatus {
		response := openapi.WorkflowProgressSyncResponse{}
		if err = json.NewDecoder(res.Body).Decode(&response); err != nil {
			zap.S().Errorf("Failed decoding the response of syncing the progress of workflows, error: %s",
				err.Error())
			for _, workflow := range workflows {
				failed.Add(workflow.WorkloadId)
			}
		}
		failed.Add(response.FailedWorkloads...)
		zap.S().Warnf("Failed syncing the progress of workflows %v", response.FailedWorkloads)
	}

	for workloadId, synced := range syncedWorkflows {
		if failed.Has(workloadId) {
			synced.sent.byPath = nil
		} else {
			synced.sent.byPath = synced.byPath
		}
	}
}

func (h *WorkflowProgressHandler) sentHashesOf(workloadId string) *sentEntryHashes {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	sent, found := h.sentHashes[workloadId]
	if !found {
		sent = &sentEntryHashes{}
		h.sentHashes[workloadId] = sent
	}
	return sent
}

// entriesHashes returns the hashes of the entries by their paths. An entry that can't be marshaled has no hash, so it
// is sent with each change.
func entriesHashes(entries []v1alpha1.WorkflowProgressEntry) map[string]uint64 {
	hashes := make(map[string]uint64, len(entries))
	for i := range entries {
		marshaled, err := json.Marshal(&entries[i])
		if err != nil {
			continue
		}
		hashes[entries[i].Path] = xxhash.Checksum64(marshaled)
	}
	return hashes
}

func toWorkflowProgressEntries(entries []v1alpha1.WorkflowProgressEntry) []openapi.WorkflowProgressEntry {
	apiEntries := make([]openapi.WorkflowProgressEntry, 0, len(entries))
	for _, entry := range entries {
		apiEntries = append(apiEntries, toWorkflowProgressEntry(entry))
	}
	return apiEntries
}

func toWorkflowProgressEntry(entry v1alpha1.WorkflowProgressEntry) openapi.WorkflowProgressEntry {
	apiEntry := openapi.WorkflowProgressEntry{
		Path:      entry.Path,
		Type:      openapi.WorkflowProgressEntryType(entry.Type),
		Name:      entry.Name,
		DependsOn: entry.DependsOn,
		Status:    entry.Status,
	}
	if entry.ParentPath != "" {
		apiEntry.SetParentPath(entry.ParentPath)
	}
	if entry.Attempt != 0 {
		apiEntry.SetAttempt(entry.Attempt)
	}
	if entry.Message != "" {
		apiEntry.SetMessage(entry.Message)
	}
	if entry.StartedAt != nil {
		apiEntry.SetStartedAt(entry.StartedAt.Time)
	}
	if entry.FinishedAt != nil {
		apiEntry.SetFinishedAt(entry.FinishedAt.Time)
	}
	if entry.PodUID != "" {
		apiEntry.SetPodId(string(entry.PodUID))
	}
	if entry.NodeName != "" {
		apiEntry.SetNodeName(entry.NodeName)
	}
	if entry.ExitCode != nil {
		apiEntry.SetExitCode(*entry.ExitCode)
	}
	if entry.Action != "" {
		apiEntry.SetAction(entry.Action)
	}
	return apiEntry
}
