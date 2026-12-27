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
	"sync/atomic"

	"github.com/OneOfOne/xxhash"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	runaiBackendClient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/constants"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/workflowprogress"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	topowner "github.com/dsx-ai-factory/run-ai/runai-cluster/common/top-owner"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// initialProgressRequestSizeLimit is the limit on the size of the progress in a request, which keeps the request
	// under the limit of the control plane's ingress, 1 MiB by default in ingress-nginx.
	initialProgressRequestSizeLimit = 1_000_000
	// minProgressRequestSizeLimit applies only when the ingress is configured with a lower limit than the initial one:
	// each request that it rejects as too large (413) lowers the limit by 20%, as the other syncs lower their counts,
	// down to this. It doesn't go lower since a workflow whose progress is over the limit doesn't fit in a request of
	// the periodic sync, so it's sent in update requests instead, and the control plane doesn't delete its entries that
	// are gone. 100 KB still fits a workflow of a few hundred entries, at about 300 bytes each.
	minProgressRequestSizeLimit = 100_000
)

// WorkflowProgressHandler sends the progress of the Run:ai workflows to the control plane, which it computes from their
// Workflows and pods. A change of a Workflow sends only the entries that changed since the control plane got them (see
// sentEntryHashes), and the periodic sync sends the whole progress of each workflow, so that the control plane deletes
// the entries that are gone.
type WorkflowProgressHandler struct {
	backendClient *runaiBackendClient.BackendClient
	cachedClient  client.Client

	mutex      sync.Mutex
	sentHashes map[string]*sentEntryHashes // by the IDs of the workflows

	requestSizeLimit atomic.Int64 // see initialProgressRequestSizeLimit
}

// sentEntryHashes are the hashes of a workflow's progress entries as the control plane got them last, so that a change
// of the workflow sends only the entries that changed:
//   - byPath holds the xxhash of each entry's JSON by the entry's path, such as "train", "train(1)" or
//     "train(1).worker". The entries are the groups, attempts and tasks of the progress, not Argo's nodes.
//   - A change sends the entries whose paths aren't in byPath, or whose hashes differ, in requests of up to
//     requestSizeLimit. The hashes of a request's entries are added to byPath once the control plane gets them,
//     so that a failed request sends again only its own entries and those after it.
//   - The periodic sync sends all the entries, and byPath is then replaced by their hashes.
//   - A nil byPath means that the entries that the control plane has aren't known, so the next change sends all of
//     them. That is the case before a workflow's first change, also after a restart since the hashes are kept only in
//     memory, after a 412 since the control plane doesn't have the workflow, and after the periodic sync failed for the
//     workflow.
//   - The mutex keeps the requests of a workflow from overlapping, so that byPath is of the entries that were sent last.
//     A change and the periodic sync both read the workflow's progress only once they hold it, so that neither sends
//     a progress older than the one sent before it. The periodic sync holds it until its request ends, so that a
//     change during the sync is sent after the sync's request, rather than be overwritten by it in the control plane.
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
	progressHandler := &WorkflowProgressHandler{
		backendClient: backendClient,
		cachedClient:  cachedClient,
		sentHashes:    map[string]*sentEntryHashes{},
	}
	progressHandler.requestSizeLimit.Store(initialProgressRequestSizeLimit)
	return progressHandler
}

// HandleUpdateItem sends the entries of a workflow that changed since the control plane got them, once its Workflow
// changed. A 412 means that the control plane doesn't have the workflow yet, so all its entries will be sent once its
// workload is upserted, or in the periodic sync.
func (h *WorkflowProgressHandler) HandleUpdateItem(key client.ObjectKey) error {
	argoWorkflow := &workflow.Workflow{}
	if err := h.cachedClient.Get(context.Background(), key, argoWorkflow); err != nil {
		return err
	}
	if !isRunaiWorkflow(argoWorkflow) {
		return nil
	}

	sent, argoWorkflow, entries, err := h.lockProgress(workflowWorkloadId(argoWorkflow), key)
	if sent == nil {
		return err
	}
	defer sent.Unlock()
	return h.sendChanges(argoWorkflow, entries, sent)
}

// HandleDelete drops the hashes of a workflow whose Workflow was deleted.
func (h *WorkflowProgressHandler) HandleDelete(argoWorkflow *workflow.Workflow) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	delete(h.sentHashes, workflowWorkloadId(argoWorkflow))
}

// Sync sends the whole progress of each workflow, in requests of up to requestSizeLimit. The hashes of each workflow
// stay locked from reading its progress until its request ends (see sentEntryHashes).
func (h *WorkflowProgressHandler) Sync() {
	sizeLimit := int(h.requestSizeLimit.Load())
	argoWorkflows := &workflow.WorkflowList{}
	if err := h.cachedClient.List(context.Background(), argoWorkflows); err != nil {
		zap.S().Errorf("Failed listing Workflows while syncing the progress of workflows, error: %s", err.Error())
		return
	}

	var chunk []openapi.WorkflowProgressSyncRequest
	chunkWorkflows := map[string]syncedWorkflow{}
	chunkSize := 0
	for i := range argoWorkflows.Items {
		if !isRunaiWorkflow(&argoWorkflows.Items[i]) {
			continue
		}
		workloadId := workflowWorkloadId(&argoWorkflows.Items[i])
		// Locking the hashes of a workflow that is already in the request would never return
		if _, found := chunkWorkflows[workloadId]; found {
			continue
		}
		key := client.ObjectKeyFromObject(&argoWorkflows.Items[i])
		sent, argoWorkflow, entries, err := h.lockProgress(workloadId, key)
		if err != nil {
			zap.S().Errorf("Failed getting the progress of Workflow <%s> while syncing the progress of workflows, "+
				"error: %s", key, err.Error())
		}
		if sent == nil {
			continue
		}
		request := openapi.WorkflowProgressSyncRequest{
			WorkloadId: workloadId,
			Entries:    entries,
		}
		marshaled, err := json.Marshal(request)
		if err != nil {
			zap.S().Errorf("Failed to json.Marshal the progress of Workflow <%s/%s>, error: %s",
				argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
			sent.Unlock()
			continue
		}

		// A sync request has all the entries of a workflow, so a workflow whose progress doesn't fit in a request is
		// sent in update requests instead. They send all its entries, as the sync does, so that the control plane gets
		// again the entries that it's missing, but it keeps its entries that are gone.
		if len(marshaled) > sizeLimit {
			sent.byPath = nil
			if err = h.sendChanges(argoWorkflow, entries, sent); err != nil {
				zap.S().Errorf("Failed syncing the progress of Workflow <%s/%s>, error: %s",
					argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
			}
			sent.Unlock()
			continue
		}

		if len(chunk) > 0 && chunkSize+len(marshaled) > sizeLimit {
			h.sendSync(chunk, chunkWorkflows, sizeLimit)
			chunk, chunkWorkflows, chunkSize = nil, map[string]syncedWorkflow{}, 0
		}
		chunk = append(chunk, request)
		chunkWorkflows[workloadId] = syncedWorkflow{
			sent:   sent,
			byPath: entriesHashes(entries),
		}
		chunkSize += len(marshaled)
	}
	if len(chunk) > 0 {
		h.sendSync(chunk, chunkWorkflows, sizeLimit)
	}
}

// lockProgress locks the hashes of a workflow, and only then reads its Workflow and computes its progress, so that the
// progress isn't older than the progress that was sent while it waited for the lock. It returns nil, with the hashes
// unlocked, when the workflow has no progress anymore, or its Workflow was replaced.
func (h *WorkflowProgressHandler) lockProgress(workloadId string, key client.ObjectKey) (*sentEntryHashes,
	*workflow.Workflow, []openapi.WorkflowProgressEntry, error) {
	sent := h.sentHashesOf(workloadId)
	sent.Lock()
	argoWorkflow := &workflow.Workflow{}
	err := h.cachedClient.Get(context.Background(), key, argoWorkflow)
	var entries []openapi.WorkflowProgressEntry
	// a Workflow that was created again under the same name is of another workflow, whose own event, or the next
	// periodic sync, sends its progress under its own ID
	if err == nil && workflowWorkloadId(argoWorkflow) == workloadId {
		entries, err = h.progressOf(argoWorkflow)
	}
	if len(entries) == 0 {
		sent.Unlock()
		return nil, nil, nil, client.IgnoreNotFound(err)
	}
	return sent, argoWorkflow, entries, nil
}

// progressOf returns the progress of a Run:ai workflow. A Workflow that was submitted as YAML has no groups and tasks
// of Run:ai, so it has no progress.
func (h *WorkflowProgressHandler) progressOf(argoWorkflow *workflow.Workflow) ([]openapi.WorkflowProgressEntry, error) {
	if !isRunaiWorkflow(argoWorkflow) {
		return nil, nil
	}
	pods := &corev1.PodList{}
	err := h.cachedClient.List(context.Background(), pods, client.InNamespace(argoWorkflow.Namespace),
		client.MatchingLabels{constants.ArgoWorkflowLabelKey: argoWorkflow.Name})
	if err != nil {
		return nil, fmt.Errorf("list the pods of Workflow %s/%s: %w", argoWorkflow.Namespace, argoWorkflow.Name, err)
	}
	entries, err := workflowprogress.Compute(argoWorkflow, pods.Items)
	if err != nil {
		// retrying won't decode the Workflow's nodes, which its next change will
		zap.S().Warnf("Failed computing the progress of Workflow <%s/%s>, error: %s",
			argoWorkflow.Namespace, argoWorkflow.Name, err.Error())
		return nil, nil
	}
	return toWorkflowProgressEntries(entries), nil
}

// sendChanges sends the entries that changed since the control plane got them, in requests of up to
// requestSizeLimit. The workflow's hashes must be locked.
func (h *WorkflowProgressHandler) sendChanges(argoWorkflow *workflow.Workflow, entries []openapi.WorkflowProgressEntry,
	sent *sentEntryHashes) error {
	sizeLimit := int(h.requestSizeLimit.Load())
	byPath := make(map[string]uint64, len(entries))
	var requests [][]openapi.WorkflowProgressEntry
	requestSize := 0
	for _, entry := range entries {
		// An entry that can't be marshaled has no hash, so it is sent with each change
		marshaled, err := json.Marshal(&entry)
		if err == nil {
			byPath[entry.Path] = xxhash.Checksum64(marshaled)
		}
		if sentHash, found := sent.byPath[entry.Path]; found && sentHash == byPath[entry.Path] {
			continue
		}
		if len(requests) == 0 || requestSize+len(marshaled) > sizeLimit {
			requests = append(requests, nil)
			requestSize = 0
		}
		requests[len(requests)-1] = append(requests[len(requests)-1], entry)
		requestSize += len(marshaled)
	}

	workloadId := workflowWorkloadId(argoWorkflow)
	msg := fmt.Sprintf("Updated the progress of Workflow <%s/%s>", argoWorkflow.Namespace, argoWorkflow.Name)
	for _, request := range requests {
		statusCode, err := h.sendUpdate(workloadId, request, msg)
		h.lowerRequestSizeLimit(statusCode, sizeLimit)
		if statusCode == http.StatusPreconditionFailed {
			sent.byPath = nil
			return nil
		}
		if err != nil {
			return err
		}
		if sent.byPath == nil {
			sent.byPath = make(map[string]uint64, len(byPath))
		}
		for _, entry := range request {
			if hash, found := byPath[entry.Path]; found {
				sent.byPath[entry.Path] = hash
			}
		}
	}
	return nil
}

func (h *WorkflowProgressHandler) sendUpdate(workloadId string, entries []openapi.WorkflowProgressEntry,
	msg string) (int, error) {
	request := h.backendClient.WorkloadsClient.WorkflowsAPI.UpdateWorkflowProgress(h.backendClient.Context(), workloadId)
	request = request.WorkflowProgressUpdateRequest(openapi.WorkflowProgressUpdateRequest{Entries: entries})
	res, err := request.Execute()
	if res != nil {
		defer func() { _ = res.Body.Close() }()
	}
	logDetailedApiErrorMessageIfNeeded(res, err, "update workflow progress")
	return h.backendClient.HandleHttpResponseGetStatus(res, err, msg)
}

// sendSync sends the progress of the workflows, and keeps the hashes of those that the control plane synced. The
// hashes of those that it didn't sync, and of all of them when the request fails, are reset, so that their next change
// sends all their entries. The workflows' hashes are unlocked once the request ends.
func (h *WorkflowProgressHandler) sendSync(workflows []openapi.WorkflowProgressSyncRequest,
	syncedWorkflows map[string]syncedWorkflow, sizeLimit int) {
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
	statusCode, err := h.backendClient.HandleHttpResponseGetStatus(res, err, msg)
	h.lowerRequestSizeLimit(statusCode, sizeLimit)
	if err != nil {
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
			for _, synced := range workflows {
				failed.Add(synced.WorkloadId)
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

// lowerRequestSizeLimit lowers the limit by 20% when the ingress rejects a request as too large (413). The other
// requests that were sent under the same limit don't lower it again once it's lowered.
func (h *WorkflowProgressHandler) lowerRequestSizeLimit(statusCode, sizeLimit int) {
	lowered := max(sizeLimit*4/5, minProgressRequestSizeLimit)
	if statusCode == http.StatusRequestEntityTooLarge && lowered < sizeLimit &&
		h.requestSizeLimit.CompareAndSwap(int64(sizeLimit), int64(lowered)) {
		zap.S().Warnf("Changing the limit on the size of the progress in a request to: %d", lowered)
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

// isRunaiWorkflow tells whether a Workflow is of a Run:ai workflow, which the control plane converted to Argo.
func isRunaiWorkflow(argoWorkflow *workflow.Workflow) bool {
	return argoWorkflow.Labels[commonconstants.ConvertedFromNativeLabel] == "true"
}

// workflowWorkloadId returns the ID of a Workflow's workload, as the integrator sets it on the Workflow's
// ExternalWorkload.
func workflowWorkloadId(argoWorkflow *workflow.Workflow) string {
	return topowner.GetRunaiWorkloadId(argoWorkflow.UID, argoWorkflow.Annotations)
}

// entriesHashes returns the hashes of the entries by their paths. An entry that can't be marshaled has no hash, so it
// is sent with each change.
func entriesHashes(entries []openapi.WorkflowProgressEntry) map[string]uint64 {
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

func toWorkflowProgressEntries(entries []workflowprogress.ProgressEntry) []openapi.WorkflowProgressEntry {
	apiEntries := make([]openapi.WorkflowProgressEntry, 0, len(entries))
	for _, entry := range entries {
		apiEntries = append(apiEntries, toWorkflowProgressEntry(entry))
	}
	return apiEntries
}

func toWorkflowProgressEntry(entry workflowprogress.ProgressEntry) openapi.WorkflowProgressEntry {
	apiEntry := openapi.WorkflowProgressEntry{
		Path:      entry.Path,
		Type:      openapi.WorkflowProgressEntryType(entry.Type),
		Name:      entry.Name,
		DependsOn: entry.DependsOn,
		Status:    openapi.WorkflowProgressEntryStatus(entry.Status),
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
