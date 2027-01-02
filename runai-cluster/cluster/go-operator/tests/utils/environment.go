/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package testing_utils

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"

	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	logf "sigs.k8s.io/controller-runtime/pkg/log"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/consts"
	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	kcfake "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client/fake"
)

func EnvironmentSetup(t *testing.T, suite string) (*envtest.Environment, kc.HybridClient, context.Context) {
	t.Helper()
	logf.SetLogger(zap.New(zap.WriteTo(os.Stderr), zap.UseDevMode(true),
		func(o *zap.Options) {
			o.TimeEncoder = zapcore.ISO8601TimeEncoder
		}))

	t.Logf("bootstrapping test environment for [%s]", suite)
	testEnv := &envtest.Environment{
		CRDDirectoryPaths:       findCRDsPaths(),
		ErrorIfCRDPathMissing:   true,
		ControlPlaneStopTimeout: 10 * TimeoutUnit,
		CRDInstallOptions: envtest.CRDInstallOptions{
			CleanUpAfterUse: true,
		},
	}

	cfg, err := testEnv.Start()
	require.NoError(t, err)
	require.NotNil(t, cfg)

	k8sClient, err := client.New(cfg, client.Options{Scheme: scheme_init.Scheme()})
	require.NoError(t, err)
	require.NotNil(t, k8sClient)

	hybridClient := kcfake.New(k8sClient, k8sClient, nil)

	t.Log("creating testing namespaces")
	runaiNamespace := &v1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: TestingNamespace,
			Annotations: map[string]string{
				"suite": suite,
			},
		},
	}

	ExpectCreateResource(t, k8sClient, runaiNamespace)

	t.Log("waiting for dcgm-exporter to be ready")
	EventuallyWithTimeout(t, func() bool {
		ds := &appsv1.DaemonSet{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "nvidia-dcgm-exporter",
				Namespace: consts.GPUOperatorNamespace,
			},
		}
		if err := GetResourceE(k8sClient, ds); err != nil {
			return false
		}

		return ds.Status.CurrentNumberScheduled == ds.Status.DesiredNumberScheduled
	})

	return testEnv, hybridClient, context.Background()
}

// EnvironmentTeardown deletes the testing namespace and stops the envtest control plane. It takes no
// *testing.T so it can be used from TestMain, after all tests have finished.
func EnvironmentTeardown(testEnv *envtest.Environment, suite string) error {
	fmt.Fprintf(os.Stderr, "tearing down the test environment for [%s]\n", suite)
	k8sClient, err := client.New(testEnv.Config, client.Options{Scheme: scheme_init.Scheme()})
	if err != nil {
		return fmt.Errorf("creating client for teardown: %w", err)
	}

	fmt.Fprintln(os.Stderr, "deleting testing namespaces")
	testingNamespace := &v1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: TestingNamespace,
		},
	}

	if err := deleteAndWait(k8sClient, testingNamespace, false, 20*TimeoutUnit); err != nil {
		return err
	}

	return testEnv.Stop()
}

// deleteAndWait deletes the resource and waits until it is gone. It does not depend on *testing.T.
func deleteAndWait(k8sClient client.Client, resource client.Object, immediately bool, timeout time.Duration) error {
	deleteOptions := &client.DeleteOptions{}
	var gracePeriodSeconds int64 = 0
	if immediately {
		deleteOptions.GracePeriodSeconds = &gracePeriodSeconds
	}

	if err := k8sClient.Delete(globalAPIContext, resource, deleteOptions); err != nil && !errors.IsNotFound(err) {
		return err
	}

	deadline := time.Now().Add(timeout)
	for {
		err := k8sClient.Get(globalAPIContext, NamespacedNameFor(resource), resource)
		if errors.IsNotFound(err) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out after %s waiting for %s to be deleted", timeout, resource.GetName())
		}
		time.Sleep(PollingUnit)
	}
}

func findCRDsPaths() []string {
	crdsBasePath := []string{"config", "crd"}

	for i := 0; i < 5; i++ {
		if _, err := os.ReadDir(filepath.Join(crdsBasePath...)); err != nil {
			if os.IsNotExist(err) {
				crdsBasePath = append([]string{".."}, crdsBasePath...)
			} else {
				panic(fmt.Errorf("could not find CRD definitions"))
			}
		} else {
			break
		}
	}

	return []string{
		filepath.Join(append(crdsBasePath, "bases")...),
	}
}
