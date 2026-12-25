/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package models_crud

import (
	"encoding/json"
	"time"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/google/uuid"
)

const (
	WorkloadV2SnapshotsTableName                = "workloads_v2_snapshots"
	WorkloadV2SnapshotsColumnId                 = "id"
	WorkloadV2SnapshotsColumnUpdateCount        = "update_count"
	WorkloadV2SnapshotsColumnSnapshotKind       = "snapshot_kind"
	WorkloadV2SnapshotsColumnTenantId           = "tenant_id"
	WorkloadV2SnapshotsColumnClusterId          = "cluster_id"
	WorkloadV2SnapshotsColumnDepartmentId       = "department_id"
	WorkloadV2SnapshotsColumnProjectId          = "project_id"
	WorkloadV2SnapshotsColumnType               = "workload_type"
	WorkloadV2SnapshotsColumnRequestedName      = "requested_name"
	WorkloadV2SnapshotsColumnName               = "name"
	WorkloadV2SnapshotsColumnNamespace          = "namespace"
	WorkloadV2SnapshotsColumnCreatedAt          = "created_at"
	WorkloadV2SnapshotsColumnCreatedBy          = "created_by"
	WorkloadV2SnapshotsColumnUpdatedAt          = "updated_at"
	WorkloadV2SnapshotsColumnUpdatedBy          = "updated_by"
	WorkloadV2SnapshotsColumnSpec               = "spec"
	WorkloadV2SnapshotsColumnMasterSpec         = "master_spec"
	WorkloadV2SnapshotsColumnMasterSameAsWorker = "master_same_as_worker"
	WorkloadV2SnapshotsColumnAssetsMapping      = "assets_mapping"

	SnapshotKindSupersetSpec = "superset_spec"
	SnapshotKindWorkflowSpec = "workflow_spec"
	SnapshotKindManifest     = "manifest"
)

type ManifestSnapshot struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	UpdateCount  int64     `gorm:"primaryKey;autoIncrement:false"`
	SnapshotKind string
	TenantId     uint
	ClusterId    string
	DepartmentId string
	ProjectId    string
	WorkloadType string
	Name         string
	CreatedAt    time.Time `gorm:"autoCreateTime:false"`
	CreatedBy    string
	UpdatedAt    time.Time `gorm:"autoUpdateTime:false"`
	UpdatedBy    string
	Spec         ManifestSnapshotSpec `gorm:"serializer:json;type:jsonb"`
}

type ManifestSnapshotSpec struct {
	RawManifest       json.RawMessage `json:"raw_manifest"`
	EffectiveManifest json.RawMessage `json:"effective_manifest"`
	Configuration     json.RawMessage `json:"configuration"`
}

func (ManifestSnapshot) TableName() string {
	return WorkloadV2SnapshotsTableName
}

type WorkloadV2Snapshot struct {
	SnapshotBase `gorm:"embedded"`

	Spec       *workloadsApi.SupersetSpec `gorm:"serializer:json; type:jsonb"`
	MasterSpec *workloadsApi.MasterSpec   `gorm:"serializer:json; type:jsonb"`

	MasterSameAsWorker *bool

	AssetsMapping []workloadsApi.AssetsMapping `gorm:"serializer:json; type:jsonb"`
	SnapshotKind  string                       `gorm:"default:superset_spec"`
}

type SnapshotBase struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	UpdateCount int64     `gorm:"primaryKey;autoIncrement:false"`

	CreatedAt time.Time
	CreatedBy string
	UpdatedAt time.Time `gorm:"autoUpdateTime:false"`
	UpdatedBy string

	TenantId     int32
	ClusterId    string
	DepartmentId string
	ProjectId    string

	WorkloadType string

	RequestedName string

	Name      string
	Namespace string
}

func (WorkloadV2Snapshot) TableName() string {
	return WorkloadV2SnapshotsTableName
}

// WorkflowSnapshot is a workflow's row in the workloads_v2_snapshots table, with the workflow spec in the spec column.
// Snapshot reads filter by snapshot kind, so a workflow's spec is never decoded as a SupersetSpec.
type WorkflowSnapshot struct {
	SnapshotBase `gorm:"embedded"`

	Spec *workloadsApi.WorkflowSpecSpec `gorm:"serializer:json; type:jsonb"`

	AssetsMapping []workloadsApi.AssetsMapping `gorm:"serializer:json; type:jsonb"`
	SnapshotKind  string                       `gorm:"default:workflow_spec"`
}

func (WorkflowSnapshot) TableName() string {
	return WorkloadV2SnapshotsTableName
}

func (s WorkloadV2Snapshot) ToWorkload() *Workload {
	return &Workload{
		ID:                 s.ID,
		CreatedAt:          s.CreatedAt,
		CreatedBy:          s.CreatedBy,
		UpdatedAt:          s.UpdatedAt,
		UpdatedBy:          s.UpdatedBy,
		TenantId:           s.TenantId,
		ClusterId:          s.ClusterId,
		DepartmentId:       s.DepartmentId,
		ProjectId:          s.ProjectId,
		WorkloadType:       s.WorkloadType,
		RequestedName:      s.RequestedName,
		Name:               s.Name,
		Namespace:          s.Namespace,
		Spec:               s.Spec,
		MasterSpec:         s.MasterSpec,
		MasterSameAsWorker: s.MasterSameAsWorker,
		AssetsMapping:      s.AssetsMapping,
	}
}
