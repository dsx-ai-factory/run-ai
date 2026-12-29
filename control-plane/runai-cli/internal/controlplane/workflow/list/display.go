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
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/settings"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/field"
	uitable "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/table"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/util/duration"
)

const (
	columnKeyName        = "name"
	columnKeyProject     = "project"
	columnKeyStatus      = "status"
	columnKeyAge         = "age"
	columnKeySubmittedBy = "submittedby"
	columnKeyCreatedAt   = "createdat"
	columnKeyDuration    = "duration"
	columnKeyPriority    = "priority"
	unavailableValue     = "-"
)

type workflowColumn struct {
	title string
	value func(workflowRow) string
}

var (
	defaultColumns = []string{columnKeyName, columnKeyProject, columnKeyStatus, columnKeyAge}
	columnsByKey   = map[string]workflowColumn{
		columnKeyName:        {title: "Name", value: func(row workflowRow) string { return row.Name }},
		columnKeyProject:     {title: "Project", value: func(row workflowRow) string { return row.Project }},
		columnKeyStatus:      {title: "Status", value: func(row workflowRow) string { return row.Status }},
		columnKeyAge:         {title: "Age", value: func(row workflowRow) string { return row.Age }},
		columnKeySubmittedBy: {title: "Created By", value: func(row workflowRow) string { return row.submittedBy }},
		columnKeyCreatedAt:   {title: "Creation Time", value: func(row workflowRow) string { return row.createdAt }},
		columnKeyDuration:    {title: "Duration", value: func(row workflowRow) string { return row.duration }},
		columnKeyPriority:    {title: "Priority", value: func(row workflowRow) string { return row.priority }},
	}
)

type workflowRow struct {
	Name        string `json:"name" yaml:"name"`
	Project     string `json:"project" yaml:"project"`
	Status      string `json:"status,omitempty" yaml:"status,omitempty"`
	Age         string `json:"age" yaml:"age"`
	submittedBy string
	createdAt   string
	duration    string
	priority    string
}

type workflowList[T any] struct {
	Workloads []T    `json:"workloads" yaml:"workloads"`
	NextToken string `json:"nextToken,omitempty" yaml:"nextToken,omitempty"`
}

type Output struct {
	workloads []openapi.Workload
	nextToken string
	deleted   bool
	raw       bool
	columns   []string
}

func newOutput(workloads []openapi.Workload, next *structs.NextToken, deleted bool) (*Output, error) {
	output := &Output{workloads: workloads, deleted: deleted}
	if next != nil {
		var err error
		output.nextToken, err = next.Encode()
		if err != nil {
			return nil, err
		}
	}
	return output, nil
}

func DefaultColumns() []string {
	return slices.Clone(defaultColumns)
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

func (o *Output) SetRaw(raw bool) {
	o.raw = raw
}

func (o *Output) SetColumns(columns []string) error {
	if o.raw {
		return nil
	}
	if len(columns) == 0 {
		columns = settings.GetInstance().GetWorkflowColumns()
	}
	var err error
	o.columns, err = ParseColumns(columns)
	return err
}

func (o *Output) activeColumns() []string {
	if len(o.columns) != 0 {
		return o.columns
	}
	if o.deleted {
		return []string{columnKeyName, columnKeyProject, columnKeyAge}
	}
	return defaultColumns
}

func (o *Output) rows() []workflowRow {
	now := time.Now()
	rows := make([]workflowRow, 0, len(o.workloads))
	for i := range o.workloads {
		workload := &o.workloads[i]
		row := workflowRow{
			Name:        workload.Name,
			Project:     workload.ProjectName,
			Status:      string(workload.Phase),
			Age:         unavailableValue,
			submittedBy: field.PtrStringOrDash(workload.SubmittedBy),
			createdAt:   unavailableValue,
			duration:    workflowDuration(workload, now),
			priority:    field.StringOrDash(field.Int32OrEmpty(workload.Priority.Get())),
		}
		if !workload.CreatedAt.IsZero() {
			row.Age = duration.ShortHumanDuration(max(now.Sub(workload.CreatedAt), 0))
			row.createdAt = workload.CreatedAt.Format(time.RFC3339)
		}
		rows = append(rows, row)
	}
	return rows
}

func workflowDuration(workload *openapi.Workload, now time.Time) string {
	end := workload.GetCompletedAt()
	if end.IsZero() && workload.Phase == openapi.PHASE_RUNNING && workload.GetDeletedAt().IsZero() {
		end = now
	}
	if workload.CreatedAt.IsZero() || end.IsZero() || end.Before(workload.CreatedAt) {
		return unavailableValue
	}
	return duration.ShortHumanDuration(end.Sub(workload.CreatedAt))
}

func (o *Output) Subject() string { return "workflows" }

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

func (o *Output) structuredData() any {
	if o.raw {
		return workflowList[openapi.Workload]{Workloads: o.workloads, NextToken: o.nextToken}
	}
	rows := o.rows()
	if settings.GetInstance().GetListFormatAlign() {
		columns := o.activeColumns()
		aligned := make([]map[string]string, 0, len(rows))
		for _, row := range rows {
			fields := make(map[string]string, len(columns))
			for _, column := range columns {
				fields[column] = columnsByKey[column].value(row)
			}
			aligned = append(aligned, fields)
		}
		return workflowList[map[string]string]{Workloads: aligned, NextToken: o.nextToken}
	}
	if o.deleted {
		for i := range rows {
			rows[i].Status = ""
		}
	}
	return workflowList[workflowRow]{Workloads: rows, NextToken: o.nextToken}
}

func (o *Output) GenerateJson() (string, error) {
	output, err := json.MarshalIndent(o.structuredData(), "", "  ")
	return string(output), err
}

func (o *Output) GenerateYaml() (string, error) {
	data := o.structuredData()
	if o.raw {
		// The generated models define their wire names and nullable values through JSON.
		jsonData, err := json.Marshal(data)
		if err != nil {
			return "", err
		}
		var wireData map[string]any
		if err := yaml.Unmarshal(jsonData, &wireData); err != nil {
			return "", err
		}
		data = wireData
	}
	output, err := yaml.Marshal(data)
	return string(output), err
}
