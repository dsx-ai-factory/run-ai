/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package models

import (
	"time"

	"github.com/google/uuid"
)

const WorkflowProgressEntriesTableName = "workflow_progress_entries"

// WorkflowProgressEntry is a group of a workflow, an attempt of the group, or a task of the attempt, as the cluster
// reported it.
type WorkflowProgressEntry struct {
	WorkloadID uuid.UUID  `gorm:"column:workload_id;primaryKey"`
	Path       string     `gorm:"column:path;primaryKey"`
	TenantID   uint       `gorm:"column:tenant_id"`
	EntryType  string     `gorm:"column:entry_type"`
	Name       string     `gorm:"column:name"`
	ParentPath *string    `gorm:"column:parent_path"`
	DependsOn  *[]string  `gorm:"column:depends_on;serializer:json;type:jsonb"`
	Attempt    *int32     `gorm:"column:attempt"`
	Status     string     `gorm:"column:status"`
	Message    *string    `gorm:"column:message"`
	StartedAt  *time.Time `gorm:"column:started_at"`
	FinishedAt *time.Time `gorm:"column:finished_at"`
	PodID      *uuid.UUID `gorm:"column:pod_id"`
	NodeName   *string    `gorm:"column:node_name"`
	ExitCode   *int32     `gorm:"column:exit_code"`
	Action     *string    `gorm:"column:action"`
}

func (WorkflowProgressEntry) TableName() string {
	return WorkflowProgressEntriesTableName
}
