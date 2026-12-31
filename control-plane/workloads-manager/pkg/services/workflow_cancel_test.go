/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/dbmodels"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/models"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/gomega"
)

func TestWorkflowCancelEligibility(t *testing.T) {
	for _, tc := range []struct {
		name    string
		group   string
		kind    string
		phase   workloadsApi.Phase
		desired api.DesiredPhase
		allowed bool
	}{
		{"Creating workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_CREATING, api.DESIREDPHASE_RUNNING, true},
		{"Creating job", "batch", "Job", workloadsApi.PHASE_CREATING, api.DESIREDPHASE_RUNNING, false},
		{"unrelated Workflow kind", "example.com", "Workflow", workloadsApi.PHASE_CREATING, api.DESIREDPHASE_RUNNING, false},
		{"ScheduledWorkflow", "argoproj.io", "ScheduledWorkflow", workloadsApi.PHASE_CREATING, api.DESIREDPHASE_RUNNING, false},
		{"Pending workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_PENDING, api.DESIREDPHASE_RUNNING, true},
		{"Running workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_RUNNING, api.DESIREDPHASE_RUNNING, true},
		{"Stopped workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_STOPPED, api.DESIREDPHASE_STOPPED, false},
		{"Completed workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_COMPLETED, api.DESIREDPHASE_RUNNING, false},
		{"Failed workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_FAILED, api.DESIREDPHASE_RUNNING, false},
		{"Stopping workflow", "argoproj.io", "Workflow", workloadsApi.PHASE_STOPPING, api.DESIREDPHASE_STOPPED, false},
		{"unsynced workflow", "argoproj.io", "Workflow", "", api.DESIREDPHASE_RUNNING, true},
		{"unsynced stopped workflow", "argoproj.io", "Workflow", "", api.DESIREDPHASE_STOPPED, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			record := &models.WorkloadsQueueRecord{TranslatedFromV1: true, ResourceGroup: tc.group, ResourceKind: tc.kind, DesiredPhase: string(tc.desired)}
			err := validateSuspendAllowed(record, tc.phase)
			if tc.allowed {
				g.Expect(err).To(BeNil())
			} else {
				g.Expect(err).NotTo(BeNil())
				g.Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
			}
		})
	}
}

func TestWorkflowCancelDeletionEligibility(t *testing.T) {
	for _, phase := range []workloadsApi.Phase{workloadsApi.PHASE_CREATING, workloadsApi.PHASE_PENDING, workloadsApi.PHASE_RUNNING, ""} {
		for _, softDeleted := range []bool{false, true} {
			name := fmt.Sprintf("%s/deletion intent", phase)
			if softDeleted {
				name = fmt.Sprintf("%s/soft deleted", phase)
			}
			t.Run(name, func(t *testing.T) {
				g := NewWithT(t)
				record := &models.WorkloadsQueueRecord{TranslatedFromV1: true, ResourceGroup: "argoproj.io", ResourceKind: "Workflow", DesiredPhase: string(api.DESIREDPHASE_DELETED)}
				if softDeleted {
					record.DesiredPhase = string(api.DESIREDPHASE_RUNNING)
					record.DeletedAt.Valid = true
				}
				g.Expect(validateSuspendAllowed(record, phase)).To(HaveField("Code", int32(http.StatusBadRequest)))
			})
		}
	}
}

func TestYAMLWorkflowEligibility(t *testing.T) {
	g := NewWithT(t)
	record := &models.WorkloadsQueueRecord{ResourceGroup: "argoproj.io", ResourceKind: "Workflow", DesiredPhase: string(api.DESIREDPHASE_RUNNING)}
	g.Expect(isNativeArgoWorkflow(record)).To(BeFalse())
	g.Expect(validateSuspendAllowed(record, workloadsApi.PHASE_CREATING)).NotTo(BeNil())
	record.DesiredPhase = string(api.DESIREDPHASE_STOPPED)
	g.Expect(validateResumeAllowed(record, workloadsApi.PHASE_STOPPED)).To(BeNil())
}

func TestPatchWorkflowCancel(t *testing.T) {
	g := NewWithT(t)
	manifest := dbmodels.JsonBMap{
		"metadata": map[string]interface{}{"labels": map[string]interface{}{"owner": "team"}},
		"spec": map[string]interface{}{
			"entrypoint": "main", "shutdown": "Stop",
			"templates": []interface{}{map[string]interface{}{"name": "main", "image": "test:latest"}},
		},
	}
	before := manifest.Clone()
	updated, err := patchWorkflowCancel(manifest)
	g.Expect(err).To(BeNil())
	g.Expect(updated["spec"]).To(HaveKeyWithValue("shutdown", "Terminate"))
	g.Expect(updated["spec"]).To(HaveKeyWithValue("entrypoint", "main"))
	g.Expect(updated["spec"]).To(HaveKeyWithValue("templates", manifest["spec"].(map[string]interface{})["templates"]))
	g.Expect(updated["metadata"]).To(Equal(manifest["metadata"]))
	g.Expect(manifest).To(Equal(before))
	again, err := patchWorkflowCancel(updated)
	g.Expect(err).To(BeNil())
	g.Expect(again).To(Equal(updated))
}

func TestPatchWorkflowCancelRejectsInvalidManifest(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest dbmodels.JsonBMap
	}{
		{name: "missing manifest"},
		{name: "missing spec", manifest: dbmodels.JsonBMap{}},
		{name: "invalid spec", manifest: dbmodels.JsonBMap{"spec": "invalid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			_, err := patchWorkflowCancel(tc.manifest)
			g.Expect(err).NotTo(BeNil())
			g.Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
		})
	}
}

func TestGenericSuspendDeletionEligibilityUnchanged(t *testing.T) {
	g := NewWithT(t)
	record := &models.WorkloadsQueueRecord{ResourceGroup: "argoproj.io", ResourceKind: "Workflow", DesiredPhase: string(api.DESIREDPHASE_DELETED)}
	g.Expect(validateSuspendAllowed(record, workloadsApi.PHASE_RUNNING)).To(BeNil())
}

// Workflow cancellation reuses suspend validation, so its rejection must say
// cancel, while a generic suspend keeps the suspend wording.
func TestSuspendValidationWording(t *testing.T) {
	for _, tc := range []struct {
		name    string
		record  *models.WorkloadsQueueRecord
		phase   workloadsApi.Phase
		message string
	}{
		{
			name:    "stopped workflow cancellation",
			record:  &models.WorkloadsQueueRecord{TranslatedFromV1: true, ResourceGroup: "argoproj.io", ResourceKind: "Workflow", DesiredPhase: string(api.DESIREDPHASE_STOPPED)},
			phase:   workloadsApi.PHASE_STOPPED,
			message: "cancellation request is not permitted for Stopped workloads",
		},
		{
			name:    "stopped generic suspend",
			record:  &models.WorkloadsQueueRecord{ResourceGroup: "batch", ResourceKind: "Job", DesiredPhase: string(api.DESIREDPHASE_STOPPED)},
			phase:   workloadsApi.PHASE_STOPPED,
			message: "suspend request is not permitted for Stopped workloads",
		},
		{
			name:    "unsynced stopped workflow cancellation",
			record:  &models.WorkloadsQueueRecord{TranslatedFromV1: true, ResourceGroup: "argoproj.io", ResourceKind: "Workflow", DesiredPhase: string(api.DESIREDPHASE_STOPPED)},
			phase:   "",
			message: `cannot cancel workload in desired phase "Stopped"; only Running workloads can be canceled`,
		},
		{
			name:    "unsynced stopped generic suspend",
			record:  &models.WorkloadsQueueRecord{ResourceGroup: "batch", ResourceKind: "Job", DesiredPhase: string(api.DESIREDPHASE_STOPPED)},
			phase:   "",
			message: `cannot suspend workload in desired phase "Stopped"; only Running workloads can be suspended`,
		},
		{
			name:    "workflow cancellation marked for deletion",
			record:  &models.WorkloadsQueueRecord{TranslatedFromV1: true, ResourceGroup: "argoproj.io", ResourceKind: "Workflow", DesiredPhase: string(api.DESIREDPHASE_DELETED)},
			phase:   workloadsApi.PHASE_RUNNING,
			message: "cannot cancel workload marked for deletion",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			err := validateSuspendAllowed(tc.record, tc.phase)
			g.Expect(err).NotTo(BeNil())
			g.Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
			g.Expect(err.Message).To(Equal(tc.message))
		})
	}
}
