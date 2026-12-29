/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cli"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/consts"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/field"
	uitable "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/table"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/util/duration"
)

const (
	columnKeyName       = "name"
	columnKeyDependsOn  = "dependson"
	columnKeyStatus     = "status"
	columnKeyDuration   = "duration"
	columnKeyMessage    = "message"
	columnKeyStartedAt  = "startedat"
	columnKeyFinishedAt = "finishedat"

	columnTitleName       = "Name"
	columnTitleDependsOn  = "Depends On"
	columnTitleStatus     = "Status"
	columnTitleDuration   = "Duration"
	columnTitleMessage    = "Message"
	columnTitleStartedAt  = "Started At"
	columnTitleFinishedAt = "Finished At"

	summaryTitleID            = "ID"
	summaryTitlePhase         = "Phase"
	summaryTitleProject       = "Project"
	summaryTitleCreatedAt     = "Created At"
	summaryTitleSubmittedBy   = "Submitted By"
	summaryTitlePriorityClass = "Priority Class"
	summaryColumnPadding      = 16
)

type displayField struct {
	name  string
	value string
}

type tableColumn struct {
	title string
	value func(progressRow) string
}

var (
	singleLineMessage = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ")
	defaultColumns    = []string{columnKeyName, columnKeyDependsOn, columnKeyStatus, columnKeyDuration, columnKeyMessage}
	columnDefinitions = map[string]tableColumn{
		columnKeyName:       {title: columnTitleName, value: func(row progressRow) string { return row.name }},
		columnKeyDependsOn:  {title: columnTitleDependsOn, value: func(row progressRow) string { return row.dependsOn }},
		columnKeyStatus:     {title: columnTitleStatus, value: func(row progressRow) string { return displayStatus(row.Status) }},
		columnKeyDuration:   {title: columnTitleDuration, value: func(row progressRow) string { return formatDuration(row.DurationSeconds) }},
		columnKeyMessage:    {title: columnTitleMessage, value: func(row progressRow) string { return singleLineMessage.Replace(row.Message) }},
		columnKeyStartedAt:  {title: columnTitleStartedAt, value: func(row progressRow) string { return field.TimeOrEmpty(row.startedAt) }},
		columnKeyFinishedAt: {title: columnTitleFinishedAt, value: func(row progressRow) string { return field.TimeOrEmpty(row.finishedAt) }},
	}
)

type Output struct {
	format  string
	columns []tableColumn
}

func NewOutput(format string, columns []string) (*Output, error) {
	switch format {
	case cli.TableOutput, cli.JsonOutput, cli.YamlOutput:
	default:
		return nil, fmt.Errorf("unsupported output format: %s", format)
	}

	if len(columns) == 0 {
		columns = defaultColumns
	}
	output := &Output{format: format, columns: make([]tableColumn, 0, len(columns))}
	var invalid []string
	for _, name := range columns {
		column, ok := columnDefinitions[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			invalid = append(invalid, strconv.Quote(name))
			continue
		}
		output.columns = append(output.columns, column)
	}
	if len(invalid) != 0 {
		return nil, fmt.Errorf(consts.ErrorInvalidColumns, strings.Join(invalid, ", "))
	}
	return output, nil
}

func (o *Output) Render(writer io.Writer, details *Details) error {
	switch o.format {
	case cli.JsonOutput:
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(details)
	case cli.YamlOutput:
		encoder := yaml.NewEncoder(writer)
		encoder.SetIndent(2)
		return encoder.Encode(details)
	default:
		progress := workflowTable{columns: o.columns, rows: progressRows(details)}
		rendered, err := uitable.NewTableDisplay(progress).Generate()
		if err != nil {
			return err
		}
		fields := []displayField{
			{columnTitleName, details.Name},
			{summaryTitleID, details.ID},
			{summaryTitlePhase, displayStatus(details.Status)},
			{summaryTitleCreatedAt, field.TimeOrEmpty(details.CreatedAt)},
			{summaryTitleProject, details.Project},
			{summaryTitleSubmittedBy, details.SubmittedBy},
			{summaryTitlePriorityClass, details.PriorityClass},
		}
		for _, f := range fields {
			if f.value == "" {
				continue
			}
			if _, err := fmt.Fprintf(writer, "%-*s %s\n", summaryColumnPadding, f.name+":", f.value); err != nil {
				return err
			}
		}
		_, err = fmt.Fprintf(writer, "\n%s\n", rendered)
		return err
	}
}

type progressRow struct {
	name      string
	dependsOn string
	progressFields
}

type workflowTable struct {
	columns []tableColumn
	rows    []progressRow
}

func (t workflowTable) Subject() string { return "workflow progress" }

func (t workflowTable) Columns() []table.Column {
	columns := make([]table.Column, 0, len(t.columns))
	for _, column := range t.columns {
		columns = append(columns, table.Column{Title: column.title, Width: len(column.title)})
	}
	return columns
}

func (t workflowTable) Data() [][]string {
	data := make([][]string, 0, len(t.rows))
	for _, row := range t.rows {
		values := make([]string, 0, len(t.columns))
		for _, column := range t.columns {
			values = append(values, column.value(row))
		}
		data = append(data, values)
	}
	return data
}

func progressRows(details *Details) []progressRow {
	rows := make([]progressRow, 0, len(details.Groups))
	for _, group := range details.Groups {
		groupRow := progressRow{
			name:           group.Name,
			dependsOn:      strings.Join(group.DependsOn, ", "),
			progressFields: group.progressFields,
		}
		if !group.hasMultipleTasks && len(group.Attempts) == 1 && len(group.Attempts[0].Tasks) == 1 {
			task := group.Attempts[0].Tasks[0]
			groupRow.Message = cmp.Or(task.Message, group.Attempts[0].Message, group.Message)
			if task.Name != group.Name {
				groupRow.name = fmt.Sprintf("%s (%s)", group.Name, task.Name)
			}
			rows = append(rows, groupRow)
			continue
		}

		rows = append(rows, groupRow)
		for index, attempt := range group.Attempts {
			branch, indent := treePrefix(index == len(group.Attempts)-1)
			rows = append(rows, progressRow{
				name:           fmt.Sprintf("%sattempt %d", branch, attempt.Attempt),
				progressFields: attempt.progressFields,
			})
			for index, task := range attempt.Tasks {
				branch, _ := treePrefix(index == len(attempt.Tasks)-1)
				rows = append(rows, progressRow{
					name:           indent + branch + taskName(task.Name, group.Leader),
					progressFields: task.progressFields,
				})
			}
		}
	}
	return rows
}

func treePrefix(last bool) (branch, indent string) {
	if last {
		return "└─ ", "   "
	}
	return "├─ ", "│  "
}

func taskName(name, leader string) string {
	if name == leader {
		return name + " [leader]"
	}
	return name
}

func displayStatus(status string) string {
	if status == string(openapi.WORKFLOWPROGRESSENTRYSTATUS_NOT_STARTED) {
		return "Not started"
	}
	return status
}

func formatDuration(seconds *int64) string {
	if seconds == nil {
		return ""
	}
	return duration.ShortHumanDuration(time.Duration(*seconds) * time.Second)
}
