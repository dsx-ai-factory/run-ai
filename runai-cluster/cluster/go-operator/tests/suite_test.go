/*
 * SPDX-FileCopyrightText: Copyright (c) 2022 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	runcontrollers "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/controllers/run"
	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	utils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

const (
	suite = "Integration Tests"

	// controllersSuiteEnvVar enables the RunaiConfig controller integration tests. The former Ginkgo
	// suite was never wired into `go test` (skipTestControllers was not called by any test), so these
	// tests stay opt-in to keep the default behavior unchanged.
	controllersSuiteEnvVar = "RUNAI_OPERATOR_CONTROLLERS_SUITE"
)

// sharedSuite holds the envtest control plane and the running RunaiConfig controller, which are shared by
// all controller tests (the equivalent of Ginkgo's BeforeSuite/AfterSuite).
type sharedSuite struct {
	k8s        kc.HybridClient
	apiCtx     context.Context
	testEnv    *envtest.Environment
	stopMgr    context.CancelFunc
	mgrStopped chan struct{}
}

var (
	suiteOnce  sync.Once
	suiteState *sharedSuite
)

func TestMain(m *testing.M) {
	code := m.Run()

	if suiteState != nil {
		suiteState.stopMgr()
		<-suiteState.mgrStopped

		if err := utils.EnvironmentTeardown(suiteState.testEnv, suite); err != nil {
			fmt.Fprintf(os.Stderr, "failed to tear down test environment: %v\n", err)
			if code == 0 {
				code = 1
			}
		}
	}

	os.Exit(code)
}

// startSuite lazily starts the shared environment on first use.
func startSuite(t *testing.T) *sharedSuite {
	t.Helper()

	suiteOnce.Do(func() {
		testEnv, k8s, apiCtx := utils.EnvironmentSetup(t, suite)
		s := &sharedSuite{testEnv: testEnv, k8s: k8s, apiCtx: apiCtx, mgrStopped: make(chan struct{})}

		mgr, err := ctrl.NewManager(testEnv.Config, ctrl.Options{Scheme: k8s.Scheme()})
		require.NoError(t, err)

		runaiConfigController := runcontrollers.NewRunAIConfigReconciler(kc.New(k8s, k8s, nil), nil, nil, nil, 0, false)
		require.NoError(t, runaiConfigController.SetupWithManager(mgr))

		managerCtx, cancel := context.WithCancel(context.Background())
		s.stopMgr = cancel

		go func() {
			defer close(s.mgrStopped)
			if err := mgr.Start(managerCtx); err != nil {
				fmt.Fprintf(os.Stderr, "manager exited with error: %v\n", err)
			}
		}()

		suiteState = s
	})

	require.NotNil(t, suiteState, "shared test suite failed to start")

	return suiteState
}

// fixture is the per-test state (the equivalent of the suite-level BeforeEach/AfterEach).
type fixture struct {
	k8s         kc.HybridClient
	apiCtx      context.Context
	runaiConfig *runaiv1.RunaiConfig
}

// skipTestControllers skips the test unless the controller integration suite was explicitly enabled.
func skipTestControllers(t *testing.T) {
	t.Helper()

	if os.Getenv(controllersSuiteEnvVar) == "" {
		t.Skipf("controller integration suite is disabled; set %s to enable", controllersSuiteEnvVar)
	}
}

// newFixture creates a fresh RunaiConfig, waits for it to be deployed and deletes it when the test ends.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	skipTestControllers(t)

	s := startSuite(t)
	f := &fixture{k8s: s.k8s, apiCtx: s.apiCtx}

	f.runaiConfig = utils.CreateTestingRunaiConfig(t, f.k8s)
	// Registered before the poll so a failed wait still cleans up (AfterEach semantics).
	t.Cleanup(func() {
		utils.DeleteAndPollUntilDeleted(t, f.k8s, f.runaiConfig)
	})
	utils.PollForTrueCondition(t, f.k8s, runaiv1.ConditionTypeDeployed, f.runaiConfig)

	return f
}

// hybridClient returns a fresh HybridClient over the shared k8s client.
func (f *fixture) hybridClient() kc.HybridClient {
	return kc.New(f.k8s, f.k8s, nil)
}
