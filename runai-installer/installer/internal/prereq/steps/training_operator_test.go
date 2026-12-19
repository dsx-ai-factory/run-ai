/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package steps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/config"
	"github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/model"
	stepsmocks "github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/prereq/steps/mocks"
	k8smocks "github.com/dsx-ai-factory/run-ai/runai-installer/installer/internal/utils/k8sclient/mocks"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestPatchDeployment_UsesDeployedOperatorImage(t *testing.T) {
	const olderOperatorTag = "v1-04f9f13"

	for _, tc := range []struct {
		name         string
		tag          string
		jax          bool
		stalePatches int
		forbidden    bool
		invalid      bool
		wantError    bool
		wantAttempts int
	}{
		{name: "older operator", tag: olderOperatorTag, wantAttempts: 1},
		{name: "current operator", tag: "v1-93c5489", jax: true, wantAttempts: 1},
		{name: "stale version refreshes image", tag: olderOperatorTag, stalePatches: 1, jax: true, wantAttempts: 2},
		{name: "stale retries are bounded", tag: olderOperatorTag, stalePatches: retry.DefaultRetry.Steps, wantError: true, wantAttempts: retry.DefaultRetry.Steps},
		{name: "permission error is not retried", tag: olderOperatorTag, forbidden: true, wantError: true, wantAttempts: 1},
		{name: "non-stale invalid patch is not retried", tag: olderOperatorTag, invalid: true, wantError: true, wantAttempts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type patchOperation struct {
				Path  string          `json:"path"`
				Value json.RawMessage `json:"value"`
			}

			patches := make(chan []patchOperation, retry.DefaultRetry.Steps)

			var attempts atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				if r.Method == http.MethodPatch {
					attempt := attempts.Add(1)

					var patch []patchOperation

					if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}

					patches <- patch

					if tc.forbidden || tc.invalid || int(attempt) <= tc.stalePatches {
						code := http.StatusUnprocessableEntity
						reason := metav1.StatusReasonInvalid

						if tc.forbidden {
							code = http.StatusForbidden
							reason = metav1.StatusReasonForbidden
						}

						w.WriteHeader(code)

						if err := json.NewEncoder(w).Encode(&metav1.Status{
							TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"},
							Status:   metav1.StatusFailure, Reason: reason, Code: int32(code), Message: "patch rejected",
						}); err != nil {
							t.Error(err)
						}

						return
					}
				}

				imageTag := tc.tag
				if tc.stalePatches > 0 && attempts.Load() > 0 {
					imageTag = "v1-93c5489"
				}

				resourceVersion := fmt.Sprint(attempts.Load() + 1)
				if tc.invalid {
					resourceVersion = "1"
				}

				deployment := &appsv1.Deployment{
					TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
					ObjectMeta: metav1.ObjectMeta{Name: trainingOperatorContainerName, ResourceVersion: resourceVersion},
					Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{Name: "sidecar", Image: "sidecar:latest"},
							{Name: trainingOperatorContainerName, Image: "ghcr.io/kubeflow/training-v1/training-operator:" + imageTag},
						},
					}}},
				}
				if err := json.NewEncoder(w).Encode(deployment); err != nil {
					t.Error(err)
				}
			}))

			defer server.Close()

			clients := k8smocks.NewMockK8sClients(t)
			clients.On("GetConfig").Return(&rest.Config{Host: server.URL})

			err := patchDeployment(clients)

			require.Equal(t, int32(tc.wantAttempts), attempts.Load())

			if tc.wantError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			var patch []patchOperation

			for range tc.wantAttempts {
				patch = <-patches
			}

			require.Len(t, patch, 2)
			require.Equal(t, "/metadata/resourceVersion", patch[0].Path)
			require.Equal(t, "/spec/template/spec/containers/1/args", patch[1].Path)
			require.JSONEq(t, fmt.Sprintf("%q", fmt.Sprint(tc.wantAttempts)), string(patch[0].Value))

			var args []string

			require.NoError(t, json.Unmarshal(patch[1].Value, &args))
			require.NotContains(t, args, "--enable-scheme=mpijob")

			if tc.jax {
				require.Contains(t, args, "--enable-scheme=jaxjob")
			} else {
				require.NotContains(t, args, "--enable-scheme=jaxjob")
			}
		})
	}
}

func setupMockK8sClientsForTraining(t *testing.T, objects ...client.Object) *k8smocks.MockK8sClients {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = appsv1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objects...).
		Build()

	mockClients := k8smocks.NewMockK8sClients(t)
	mockClients.On("GetClient").Return(fakeClient).Maybe()
	mockClients.On("GetConfig").Return(&rest.Config{}).Maybe()

	return mockClients
}

func newTestRunAIInstallDataForTraining() *model.RunAIInstallData {
	opts := &config.InstallConfig{
		DevMode:     false,
		StepTimeout: 10 * time.Minute,
		GPUType:     config.GPUTypeReal,
		LogsDir:     "/tmp",
	}
	data, _ := model.NewRunAIInstallData(opts)
	return data
}

func TestNewTrainingOperatorInstallStep(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)

	step := NewTrainingOperatorInstallStep(mockClients, "v1.8.1")

	if step.GetName() != TrainingOperatorStepName {
		t.Errorf("expected name '%s', got %s", TrainingOperatorStepName, step.GetName())
	}

	trainingOp := step.(*TrainingOperatorInstallStep)
	if trainingOp.version != "v1.8.1" {
		t.Errorf("expected version 'v1.8.1', got %s", trainingOp.version)
	}
}

func TestTrainingOperatorInstallStep_GetStatus_NotInstalled(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1")

	status := trainingOp.GetStatusAsync(runaiData)
	if status != model.NotInstalled {
		t.Errorf("expected NotInstalled status when training operator not found, got %v", status)
	}
}

func TestTrainingOperatorInstallStep_GetStatus_InstalledWithDeployment(t *testing.T) {
	// Create namespace
	namespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "kubeflow",
		},
	}

	// Create a deployment that matches training operator pattern
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "training-operator",
			Namespace: "kubeflow",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32Ptr(1),
		},
	}

	mockClients := setupMockK8sClientsForTraining(t, namespace, deployment)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Mock CRD checker to return false for all CRDs
	// Even with deployment, without CRDs it should be NotInstalled
	trainingOp.crdChecker = &mockCRDChecker{
		isCRDInstalledFunc: func(cfg *rest.Config, crdName string) bool {
			return false
		},
	}

	status := trainingOp.GetStatusAsync(runaiData)
	if status != model.NotInstalled {
		t.Errorf("expected NotInstalled status without CRDs, got %v", status)
	}
}

func TestTrainingOperatorInstallStep_GetStatus_InstalledWithCRD(t *testing.T) {
	// Create namespace
	namespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "kubeflow",
		},
	}

	// Create a deployment that matches training operator pattern
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "training-operator",
			Namespace: "kubeflow",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32Ptr(1),
		},
	}

	mockClients := setupMockK8sClientsForTraining(t, namespace, deployment)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Mock CRD checker to return true for at least one CRD
	trainingOp.crdChecker = &mockCRDChecker{
		isCRDInstalledFunc: func(cfg *rest.Config, crdName string) bool {
			if crdName == "tfjobs.kubeflow.org" {
				return true
			}
			return false
		},
	}

	// GetStatus now runs probe in background, poll until status changes
	var status model.InstallPhase
	for i := 0; i < 50; i++ {
		status = trainingOp.GetStatusAsync(runaiData)
		if status == model.Installed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status != model.Installed {
		t.Errorf("expected Installed status with deployment and CRD, got %v", status)
	}
}

func TestTrainingOperatorInstallStep_GetStatus_TerminalStatus(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Set a terminal status
	trainingOp.SetStatus(model.Installed, nil)

	status := trainingOp.GetStatusAsync(runaiData)
	if status != model.Installed {
		t.Errorf("expected Installed status to be returned as terminal, got %v", status)
	}
}

func TestTrainingOperatorInstallStep_Execute(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Create a mock executor using mockery-generated mock
	mockExecutor := stepsmocks.NewMockTrainingOperatorExecutor(t)
	mockExecutor.On("ApplyTrainingOperatorKubectl", "v1.8.1").Return(nil)
	mockExecutor.On("PatchDeployment", mockClients).Return(nil)
	mockExecutor.On("DeleteCRD", mockClients).Return(nil)
	mockExecutor.On("ApplyMPIOperator").Return(nil)

	// Inject the mock executor
	trainingOp.executor = mockExecutor

	ctx := context.Background()
	err := trainingOp.Execute(ctx, runaiData)

	// Should succeed with mocked operations
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	// Verify that status was set to Installing (since we don't set it to Installed in Execute)
	if trainingOp.GetCachedStatus() != model.Installing {
		t.Errorf("expected Installing status, got %v", trainingOp.GetCachedStatus())
	}
}

func TestTrainingOperatorInstallStep_Execute_Error(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Create a mock executor that fails on the first operation
	expectedErr := fmt.Errorf("kubectl apply failed")
	mockExecutor := stepsmocks.NewMockTrainingOperatorExecutor(t)
	mockExecutor.On("ApplyTrainingOperatorKubectl", "v1.8.1").Return(expectedErr)

	// Inject the mock executor
	trainingOp.executor = mockExecutor

	ctx := context.Background()
	err := trainingOp.Execute(ctx, runaiData)

	// Should fail with the expected error
	if err == nil {
		t.Error("expected error, got nil")
	}

	if err.Error() != expectedErr.Error() {
		t.Errorf("expected error '%v', got '%v'", expectedErr, err)
	}

	// Verify that status was set to Failed
	if trainingOp.GetCachedStatus() != model.Failed {
		t.Errorf("expected Failed status, got %v", trainingOp.GetCachedStatus())
	}
}

func TestTrainingOperatorInstallStep_Execute_ErrorOnPatchDeployment(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)
	runaiData := newTestRunAIInstallDataForTraining()

	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Create a mock executor that fails on PatchDeployment
	expectedErr := fmt.Errorf("patch deployment failed")
	mockExecutor := stepsmocks.NewMockTrainingOperatorExecutor(t)
	mockExecutor.On("ApplyTrainingOperatorKubectl", "v1.8.1").Return(nil)
	mockExecutor.On("PatchDeployment", mockClients).Return(expectedErr)

	// Inject the mock executor
	trainingOp.executor = mockExecutor

	ctx := context.Background()
	err := trainingOp.Execute(ctx, runaiData)

	// Should fail with the expected error
	if err == nil {
		t.Error("expected error, got nil")
	}

	if err.Error() != expectedErr.Error() {
		t.Errorf("expected error '%v', got '%v'", expectedErr, err)
	}

	// Verify that status was set to Failed
	if trainingOp.GetCachedStatus() != model.Failed {
		t.Errorf("expected Failed status, got %v", trainingOp.GetCachedStatus())
	}

	// Verify that both methods were called (mockery will assert this)
	mockExecutor.AssertCalled(t, "ApplyTrainingOperatorKubectl", "v1.8.1")
	mockExecutor.AssertCalled(t, "PatchDeployment", mockClients)
	mockExecutor.AssertNotCalled(t, "DeleteCRD", mockClients)
	mockExecutor.AssertNotCalled(t, "ApplyMPIOperator")
}

func TestTrainingOperatorInstallStep_getInstallationPhaseWithClientAndCRDChecker_NoDeployment(t *testing.T) {
	mockClients := setupMockK8sClientsForTraining(t)
	runaiData := newTestRunAIInstallDataForTraining()
	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	mockCRDCheckerFunc := func(cfg *rest.Config, crdName string) bool {
		return true
	}

	status := trainingOp.getInstallationPhaseWithClientAndCRDChecker(
		mockClients.GetClient(),
		mockClients.GetConfig(),
		mockCRDCheckerFunc,
		runaiData,
	)

	// Without deployment, should be NotInstalled
	if status != model.NotInstalled {
		t.Errorf("expected NotInstalled without deployment, got %v", status)
	}
}

func TestTrainingOperatorInstallStep_getInstallationPhaseWithClientAndCRDChecker_WithDeployment(t *testing.T) {
	// Create namespace
	namespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "kubeflow",
		},
	}

	// Create a deployment
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "training-operator",
			Namespace: "kubeflow",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32Ptr(1),
		},
	}

	mockClients := setupMockK8sClientsForTraining(t, namespace, deployment)
	runaiData := newTestRunAIInstallDataForTraining()
	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	mockCRDCheckerFunc := func(cfg *rest.Config, crdName string) bool {
		return crdName == "pytorchjobs.kubeflow.org"
	}

	status := trainingOp.getInstallationPhaseWithClientAndCRDChecker(
		mockClients.GetClient(),
		mockClients.GetConfig(),
		mockCRDCheckerFunc,
		runaiData,
	)

	// With deployment and at least one CRD, should be Installed
	if status != model.Installed {
		t.Errorf("expected Installed with deployment and CRD, got %v", status)
	}
}

func TestTrainingOperatorInstallStep_getInstallationPhaseWithClientAndCRDChecker_MultipleCRDs(t *testing.T) {
	// Create namespace
	namespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "kubeflow",
		},
	}

	// Create a deployment
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "training-operator",
			Namespace: "kubeflow",
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: int32Ptr(1),
		},
	}

	mockClients := setupMockK8sClientsForTraining(t, namespace, deployment)
	runaiData := newTestRunAIInstallDataForTraining()
	trainingOp := NewTrainingOperatorInstallStep(mockClients, "v1.8.1").(*TrainingOperatorInstallStep)

	// Test with different CRDs
	testCases := []struct {
		name        string
		crdName     string
		shouldMatch bool
	}{
		{"TFJob CRD", "tfjobs.kubeflow.org", true},
		{"PyTorchJob CRD", "pytorchjobs.kubeflow.org", true},
		{"MPIJob CRD", "mpijobs.kubeflow.org", true},
		{"XGBoostJob CRD", "xgboostjobs.kubeflow.org", true},
		{"MXJob CRD", "mxjobs.kubeflow.org", true},
		{"PaddleJob CRD", "paddlejobs.kubeflow.org", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mockCRDCheckerFunc := func(cfg *rest.Config, crdName string) bool {
				return crdName == tc.crdName
			}

			status := trainingOp.getInstallationPhaseWithClientAndCRDChecker(
				mockClients.GetClient(),
				mockClients.GetConfig(),
				mockCRDCheckerFunc,
				runaiData,
			)

			if tc.shouldMatch && status != model.Installed {
				t.Errorf("expected Installed with %s, got %v", tc.crdName, status)
			}
		})
	}
}
