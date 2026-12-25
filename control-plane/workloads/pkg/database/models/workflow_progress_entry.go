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
	WorkloadID uuid.UUID `gorm:"primaryKey"`
	Path       string    `gorm:"primaryKey"`
	TenantID   uint
	EntryType  string
	Name       string
	ParentPath *string
	DependsOn  *[]string `gorm:"serializer:json;type:jsonb"`
	Attempt    *int32
	Status     string
	Message    *string
	StartedAt  *time.Time
	FinishedAt *time.Time
	PodID      *uuid.UUID
	NodeName   *string
	ExitCode   *int32
	Action     *string
}

func (WorkflowProgressEntry) TableName() string {
	return WorkflowProgressEntriesTableName
}
