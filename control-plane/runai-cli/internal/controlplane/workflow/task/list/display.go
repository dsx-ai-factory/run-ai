/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package list

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli/structs"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	uitable "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/table"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/util/duration"
)

const (
	columnKeyWorkflow = "workflow"
	columnKeyGroup    = "group"
	columnKeyTask     = "task"
	columnKeyAttempt  = "attempt"
	columnKeyStatus   = "status"
	columnKeyReason   = "reason"
	columnKeyNode     = "node"
	columnKeyAge      = "age"
	unavailableValue  = "—"
)

type taskColumn struct {
	title string
	value func(taskRow) string
}

var (
	defaultColumns = []string{
		columnKeyWorkflow, columnKeyGroup, columnKeyTask, columnKeyAttempt,
		columnKeyStatus, columnKeyReason, columnKeyNode, columnKeyAge,
	}
	columnsByKey = map[string]taskColumn{
		columnKeyWorkflow: {title: "WORKFLOW", value: func(row taskRow) string { return row.Workflow }},
		columnKeyGroup:    {title: "GROUP", value: func(row taskRow) string { return row.Group }},
		columnKeyTask:     {title: "TASK", value: func(row taskRow) string { return row.Task }},
		columnKeyAttempt:  {title: "ATTEMPT", value: func(row taskRow) string { return strconv.Itoa(row.Attempt) }},
		columnKeyStatus:   {title: "STATUS", value: func(row taskRow) string { return row.Status }},
		columnKeyReason: {title: "REASON", value: func(row taskRow) string {
			if row.Reason == nil {
				return unavailableValue
			}
			return *row.Reason
		}},
		columnKeyNode: {title: "NODE", value: func(row taskRow) string {
			if row.NodeName == "" {
				return unavailableValue
			}
			return row.NodeName
		}},
		columnKeyAge: {title: "AGE", value: func(row taskRow) string { return row.Age }},
	}
)

type taskRow struct {
	Workflow string  `json:"workflow" yaml:"workflow"`
	Group    string  `json:"group" yaml:"group"`
	Task     string  `json:"task" yaml:"task"`
	Attempt  int     `json:"attempt" yaml:"attempt"`
	Status   string  `json:"status,omitempty" yaml:"status,omitempty"`
	Reason   *string `json:"reason" yaml:"reason"`
	NodeName string  `json:"nodeName" yaml:"nodeName"`
	Age      string  `json:"age" yaml:"age"`
}

type taskList struct {
	Workloads []taskRow `json:"workloads" yaml:"workloads"`
	NextToken string    `json:"nextToken,omitempty" yaml:"nextToken,omitempty"`
}

type Output struct {
	records   []taskRecord
	nodes     map[string]string
	nextToken string
	deleted   bool
	columns   []string
}

func newOutput(records []taskRecord, nodes map[string]string, next *structs.NextToken, deleted bool) (*Output, error) {
	output := &Output{records: records, nodes: nodes, deleted: deleted}
	if next != nil {
		var err error
		output.nextToken, err = next.Encode()
		if err != nil {
			return nil, err
		}
	}
	return output, nil
}

func AvailableColumns() []string {
	return slices.Sorted(maps.Keys(columnsByKey))
}

func ParseColumns(values []string) ([]string, error) {
	columns := make([]string, 0, len(values))
	var invalid []string
	for _, value := range values {
		column := strings.ToLower(strings.TrimSpace(value))
		if _, ok := columnsByKey[column]; !ok {
			invalid = append(invalid, strconv.Quote(value))
			continue
		}
		columns = append(columns, column)
	}
	if len(invalid) != 0 {
		return nil, fmt.Errorf(consts.ErrorInvalidColumns, strings.Join(invalid, ", "))
	}
	return columns, nil
}

func (o *Output) SetColumns(columns []string) error {
	var err error
	o.columns, err = ParseColumns(columns)
	return err
}

func (o *Output) activeColumns() []string {
	if len(o.columns) != 0 {
		return o.columns
	}
	if o.deleted {
		return slices.DeleteFunc(slices.Clone(defaultColumns), func(column string) bool {
			return column == columnKeyStatus
		})
	}
	return defaultColumns
}

func (o *Output) rows() []taskRow {
	now := time.Now()
	rows := make([]taskRow, 0, len(o.records))
	for _, record := range o.records {
		workload := &record.workload
		row := taskRow{
			Workflow: record.details.Workflow,
			Group:    record.details.Group,
			Task:     record.details.Task,
			Attempt:  record.details.attempt(),
			Status:   string(workload.Phase),
			NodeName: o.nodes[workload.Id],
			Age:      unavailableValue,
		}
		if !record.hasInfo {
			// A task record without reported details still lists, named
			// by its workload name: <workflow>.<group>.<task>.
			parts := strings.Split(workload.Name, ".")
			switch {
			case len(parts) >= 3:
				row.Workflow, row.Group, row.Task = parts[0], parts[1], strings.Join(parts[2:], ".")
			case len(parts) == 2:
				row.Workflow, row.Task = parts[0], parts[1]
			default:
				row.Task = workload.Name
			}
			row.Attempt = 1
		}
		if workload.PhaseMessage != nil && *workload.PhaseMessage != "" {
			row.Reason = workload.PhaseMessage
		}
		if !workload.CreatedAt.IsZero() {
			row.Age = duration.ShortHumanDuration(max(now.Sub(workload.CreatedAt), 0))
		}
		rows = append(rows, row)
	}
	return rows
}

func (o *Output) Subject() string { return "workflow tasks" }

func (o *Output) Columns() []table.Column {
	active := o.activeColumns()
	columns := make([]table.Column, 0, len(active))
	for _, column := range active {
		title := columnsByKey[column].title
		columns = append(columns, table.Column{Title: title, Width: len(title)})
	}
	return columns
}

func (o *Output) Data() [][]string {
	rows := o.rows()
	columns := o.activeColumns()
	data := make([][]string, 0, len(rows))
	for _, row := range rows {
		values := make([]string, 0, len(columns))
		for _, column := range columns {
			values = append(values, columnsByKey[column].value(row))
		}
		data = append(data, values)
	}
	return data
}

func (o *Output) GenerateTable() (string, error) {
	output, err := uitable.NewTableDisplay(o).Generate()
	if err != nil {
		return "", err
	}
	if o.nextToken != "" {
		output = strings.TrimRight(output, "\r\n") + "\n\nnext token: " + o.nextToken
	}
	return output, nil
}

func (o *Output) structuredData() taskList {
	rows := o.rows()
	if o.deleted {
		for i := range rows {
			rows[i].Status = ""
		}
	}
	return taskList{Workloads: rows, NextToken: o.nextToken}
}

func (o *Output) GenerateJson() (string, error) {
	output, err := json.MarshalIndent(o.structuredData(), "", "  ")
	return string(output), err
}

func (o *Output) GenerateYaml() (string, error) {
	output, err := yaml.Marshal(o.structuredData())
	return string(output), err
}
