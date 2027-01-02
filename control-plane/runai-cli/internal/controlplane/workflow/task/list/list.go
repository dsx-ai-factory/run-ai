/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package list

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/filter"
	apipage "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api/page"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli/structs"
	apilist "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/list"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/project"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

const (
	taskWorkloadType = "Task"
	// pageSize is the API page size behind the list, as in workflow list.
	// There is no --page-size flag: --max-items and --next-token are the
	// only pagination controls this command exposes.
	pageSize = 100
	// podLookupChunk bounds one pods request; the pods API caps a page at
	// 500 records, and a task workload has one pod.
	podLookupChunk = 100
	podPageLimit   = 500
)

type Options struct {
	Project  string
	Workflow string
	Status   string
	Deleted  bool
	Page     apilist.PageOptions
}

// taskDetails is the workflowTask entry of a task workload's
// additionalFields, written when the task attempt is reported.
type taskDetails struct {
	Workflow    string `json:"workflow"`
	Group       string `json:"group"`
	Task        string `json:"task"`
	Attempt     int    `json:"attempt"`
	TaskAttempt *int   `json:"taskAttempt,omitempty"`
}

func (d taskDetails) attempt() int {
	if d.TaskAttempt != nil {
		return *d.TaskAttempt
	}
	return d.Attempt
}

type taskRecord struct {
	workload openapi.Workload
	details  taskDetails
	hasInfo  bool
}

func List(instance *config.Instance, options Options) (*Output, error) {
	if options.Page.MaxItems < 0 {
		return nil, fmt.Errorf("--max-items must be a non-negative number, got %d", options.Page.MaxItems)
	}

	clusterID := instance.GetConfigValue(config.ClusterUUID)
	if clusterID == "" {
		return nil, errors.New("cluster ID is missing. Set the cluster with 'runai cluster set <CLUSTER_NAME>'")
	}
	controlPlaneURL := instance.GetConfigValue(config.ControlPlaneUrl)
	token := instance.GetToken()
	txn := instance.GetTxn()

	if _, err := project.GetProjectId(txn, controlPlaneURL, token, clusterID, options.Project); err != nil {
		return nil, err
	}

	workloads, err := client.NewWorkloadServiceClient(controlPlaneURL, token)
	if err != nil {
		return nil, err
	}

	records, next, err := fetchTasks(instance, workloads, clusterID, options)
	if err != nil {
		return nil, err
	}

	nodes, err := fetchNodes(instance, workloads, records, options.Deleted)
	if err != nil {
		return nil, err
	}
	return newOutput(records, nodes, next, options.Deleted)
}

// fetchTasks pages through Task workloads in creation order, as workflow
// list does. The --workflow name prefix only prefilters on the server: the
// exact workflow is verified against additionalFields here, and
// --max-items counts records after that check, so a page can hold records
// that never reach the output.
func fetchTasks(instance *config.Instance, workloads *client.BackendWorkloadServiceClient, clusterID string, options Options) ([]taskRecord, *structs.NextToken, error) {
	filters := filter.NewBuilder().
		WithClusterID(clusterID).
		WithWorkloadType(taskWorkloadType).
		WithProject(options.Project).
		WithWorkloadStatus(options.Status)
	if options.Workflow != "" {
		filters.WithNamePrefix(options.Workflow + ".")
	}

	cursor := options.Page.NextToken.GetTimestamp()
	seen := map[string]bool{}
	records := []taskRecord{}

	for {
		filters.WithCreatedAt(cursor)
		page, err := workloads.List(instance.GetTxn().GetCtx(), pageSize+1, 0, filters.StringList(), options.Deleted)
		if err != nil {
			return nil, nil, err
		}

		// The record past pageSize only marks that another page exists.
		// Leave it unconsumed so the inclusive continuation filter
		// returns it first on the next page or call, instead of
		// repeating a task this call already printed when --max-items
		// lands exactly on the page boundary.
		items := page.Workloads
		if len(items) > pageSize {
			items = items[:pageSize]
		}
		for i := range items {
			workload := items[i]
			if seen[workload.Id] {
				continue
			}
			seen[workload.Id] = true

			record := newTaskRecord(workload)
			if options.Workflow != "" && (!record.hasInfo || record.details.Workflow != options.Workflow) {
				continue
			}
			if options.Page.MaxItems > 0 && len(records) >= int(options.Page.MaxItems) {
				next, err := structs.NextTokenFromTimestamp(workload.CreatedAt)
				return records, next, err
			}
			records = append(records, record)
		}

		if len(page.Workloads) <= pageSize {
			return records, nil, nil
		}
		// The extra record starts the next page. Its creation time is the
		// continuation cursor, and the inclusive filter plus the seen set
		// keep the boundary records from repeating.
		nextCursor := page.Workloads[pageSize].CreatedAt
		if !cursor.IsZero() {
			if err := apipage.CheckNextTimeStampAfterCurrent(cursor, nextCursor); err != nil {
				return nil, nil, err
			}
		}
		if options.Page.MaxItems > 0 && len(records) >= int(options.Page.MaxItems) {
			next, err := structs.NextTokenFromTimestamp(nextCursor)
			return records, next, err
		}
		cursor = nextCursor
	}
}

func newTaskRecord(workload openapi.Workload) taskRecord {
	record := taskRecord{workload: workload}
	raw, ok := workload.AdditionalFields["workflowTask"]
	if !ok {
		return record
	}
	var encoded []byte
	var err error
	if text, isText := raw.(string); isText {
		encoded = []byte(text)
	} else {
		encoded, err = json.Marshal(raw)
		if err != nil {
			return record
		}
	}
	if err := json.Unmarshal(encoded, &record.details); err != nil {
		return record
	}
	record.hasInfo = record.details.Workflow != "" || record.details.Task != ""
	return record
}

// fetchNodes maps each listed task workload to the node of its latest pod.
func fetchNodes(instance *config.Instance, workloads *client.BackendWorkloadServiceClient, records []taskRecord, deleted bool) (map[string]string, error) {
	nodes := map[string]string{}
	if len(records) == 0 {
		return nodes, nil
	}

	latest := map[string]time.Time{}
	for start := 0; start < len(records); start += podLookupChunk {
		end := min(start+podLookupChunk, len(records))
		ids := make([]string, 0, end-start)
		for _, record := range records[start:end] {
			ids = append(ids, record.workload.Id)
		}
		filterBy := []string{"workloadId==" + strings.Join(ids, "||")}

		var offset int32
		for {
			page, err := workloads.ListPods(instance.GetTxn().GetCtx(), offset, podPageLimit, filterBy, deleted)
			if err != nil {
				return nil, err
			}
			for i := range page.Pods {
				pod := &page.Pods[i]
				node := pod.NodeName.Get()
				if node == nil || *node == "" {
					continue
				}
				if created, ok := latest[pod.WorkloadId]; !ok || !pod.CreatedAt.Before(created) {
					latest[pod.WorkloadId] = pod.CreatedAt
					nodes[pod.WorkloadId] = *node
				}
			}
			if page.Next == nil || *page.Next <= offset || len(page.Pods) == 0 {
				break
			}
			offset = *page.Next
		}
	}
	return nodes, nil
}
