/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package displayer

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/field"
)

const (
	FieldRevisionName        = "Name"
	FieldRevisionPhase       = "Phase"
	FieldRevisionImage       = "Image"
	FieldRevisionCreated     = "Created"
	FieldRevisionMinReplicas = "Min Replicas"
	FieldRevisionMaxReplicas = "Max Replicas"
	FieldRevisionRunningPods = "Running Pods"

	RevisionNameColumnWidth     = 40
	RevisionPhaseColumnWidth    = 14
	RevisionImageColumnWidth    = 40
	RevisionCreatedColumnWidth  = 25
	RevisionReplicasColumnWidth = 14

	// LatestReadyMarker is appended to the name of the latest ready revision.
	LatestReadyMarker = " (latest ready)"

	TitleRevisions = "Revisions"
)

type Revision struct {
	Name        string    `json:"name"`
	Phase       string    `json:"phase"`
	Images      []string  `json:"images,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	MinReplicas *int32    `json:"minReplicas,omitempty"`
	MaxReplicas *int32    `json:"maxReplicas,omitempty"`
	RunningPods *int32    `json:"runningPods,omitempty"`
	LatestReady bool      `json:"latestReady"`
}

type RevisionsDisplayer struct {
	revisions []Revision
}

func NewRevisionsSection(revisions []Revision) *Section {
	return &Section{Displayer: &RevisionsDisplayer{revisions: revisions}}
}

func (r *RevisionsDisplayer) Subject() string {
	return TitleRevisions
}

func (r *RevisionsDisplayer) Columns() []table.Column {
	return []table.Column{
		{Title: FieldRevisionName, Width: RevisionNameColumnWidth},
		{Title: FieldRevisionPhase, Width: RevisionPhaseColumnWidth},
		{Title: FieldRevisionImage, Width: RevisionImageColumnWidth},
		{Title: FieldRevisionCreated, Width: RevisionCreatedColumnWidth},
		{Title: FieldRevisionMinReplicas, Width: RevisionReplicasColumnWidth},
		{Title: FieldRevisionMaxReplicas, Width: RevisionReplicasColumnWidth},
		{Title: FieldRevisionRunningPods, Width: RevisionReplicasColumnWidth},
	}
}

func (r *RevisionsDisplayer) Data() [][]string {
	var data [][]string
	for _, revision := range r.revisions {
		name := revision.Name
		if revision.LatestReady {
			name += LatestReadyMarker
		}
		data = append(data, []string{
			name,
			revision.Phase,
			strings.Join(revision.Images, ", "),
			revision.CreatedAt.Format(DateFormat),
			field.Int32OrEmpty(revision.MinReplicas),
			field.Int32OrEmpty(revision.MaxReplicas),
			field.Int32OrEmpty(revision.RunningPods),
		})
	}
	return data
}
