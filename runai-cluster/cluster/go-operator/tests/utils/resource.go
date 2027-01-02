/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package testing_utils

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	controller_utils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/controller-utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func hasTrueConditionType(runaiConfig *runaiv1.RunaiConfig,
	conditionType runaiv1.ConditionType) bool {
	conditions := runaiConfig.Status.Conditions
	for i := range conditions {
		if conditions[i].Type == string(conditionType) &&
			conditions[i].ObservedGeneration == runaiConfig.Generation &&
			conditions[i].Status == metav1.ConditionTrue {
			return true
		}
	}

	return false
}

func hasConditionType(runaiConfig *runaiv1.RunaiConfig,
	conditionType runaiv1.ConditionType) bool {
	conditions := runaiConfig.Status.Conditions
	for i := range conditions {
		if conditions[i].Type == string(conditionType) &&
			conditions[i].ObservedGeneration == runaiConfig.Generation {
			return true
		}
	}

	return false
}

// getTestingRunaiConfigE is the non-fatal variant of GetTestingRunaiConfig. It is safe to call from within
// an Eventually condition, which runs in its own goroutine.
func getTestingRunaiConfigE(k8sClient client.Client) (*runaiv1.RunaiConfig, error) {
	runaiConfig := TestingRunaiConfig()
	if err := k8sClient.Get(globalAPIContext, NamespacedNameFor(runaiConfig), runaiConfig); err != nil {
		return nil, err
	}

	return runaiConfig, nil
}

// GetResourceE is the non-fatal variant of ExpectGetResource. It is safe to call from within an Eventually
// condition, which runs in its own goroutine.
func GetResourceE(k8sClient client.Client, resource client.Object) error {
	return k8sClient.Get(globalAPIContext, NamespacedNameFor(resource), resource)
}

func WaitForOperatorToObserve(t *testing.T, k8s client.Client, runaiConfig *runaiv1.RunaiConfig) {
	t.Helper()
	generation := runaiConfig.Generation
	t.Log("waiting for operator to observe RunaiConfig")
	EventuallyWithTimeout(t, func() bool {
		newRunaiConfig, err := getTestingRunaiConfigE(k8s)
		return err == nil && newRunaiConfig.Status.ObservedGeneration == generation
	})
}

func PollForCondition(t *testing.T, k8sClient client.Client,
	conditionType runaiv1.ConditionType, runaiConfig *runaiv1.RunaiConfig) {
	t.Helper()
	generation := runaiConfig.Generation
	require.Eventually(t, func() bool {
		updatedRunaiConfig, err := getTestingRunaiConfigE(k8sClient)
		if err != nil {
			return false
		}
		*runaiConfig = *updatedRunaiConfig
		return hasConditionType(runaiConfig, conditionType) && runaiConfig.Generation == generation
	}, TimeoutUnit, PollingUnit)

	t.Log("runaiConfig reached condition")
}

func PollForTrueCondition(t *testing.T, k8sClient client.Client,
	conditionType runaiv1.ConditionType, runaiConfig *runaiv1.RunaiConfig) {
	t.Helper()
	generation := runaiConfig.Generation
	require.Eventually(t, func() bool {
		updatedRunaiConfig, err := getTestingRunaiConfigE(k8sClient)
		if err != nil {
			return false
		}
		*runaiConfig = *updatedRunaiConfig
		return hasTrueConditionType(runaiConfig, conditionType) && runaiConfig.Generation == generation
	}, TimeoutUnit, PollingUnit)

	t.Log("runaiConfig reached true condition")
}

func PollForFalseCondition(t *testing.T, k8sClient client.Client,
	conditionType runaiv1.ConditionType, runaiConfig *runaiv1.RunaiConfig) {
	t.Helper()
	require.Eventually(t, func() bool {
		updatedRunaiConfig, err := getTestingRunaiConfigE(k8sClient)
		if err != nil {
			return false
		}
		*runaiConfig = *updatedRunaiConfig
		return !hasTrueConditionType(runaiConfig, conditionType)
	}, TimeoutUnit, PollingUnit)
}

func NamespacedNameFor(resource client.Object) types.NamespacedName {
	return types.NamespacedName{
		Name:      resource.GetName(),
		Namespace: resource.GetNamespace(),
	}
}

func WaitForDeployedCondition(t *testing.T, k8sClient client.Client, runaiConfig *runaiv1.RunaiConfig) {
	t.Helper()
	require.Eventually(t, func() bool {
		updatedRunaiConfig, err := getTestingRunaiConfigE(k8sClient)
		if err != nil {
			return false
		}
		*runaiConfig = *updatedRunaiConfig
		return hasTrueConditionType(runaiConfig, runaiv1.ConditionTypeDeployed)
	}, TimeoutUnit, PollingUnit)
}

func TestingRunaiConfig() *runaiv1.RunaiConfig {
	runaiConfig := &runaiv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: TestingNamespace,
			Name:      TestingRunaiConfigName,
		},
	}

	runaiConfig.SetDefaultsWhereNeeded()

	return runaiConfig
}

func CreateTestingRunaiConfig(t *testing.T, k8sClient client.Client) *runaiv1.RunaiConfig {
	t.Helper()
	runaiConfig := TestingRunaiConfig()
	ExpectCreateResource(t, k8sClient, runaiConfig)

	return runaiConfig
}

func GetTestingRunaiConfig(t *testing.T, k8sClient client.Client) *runaiv1.RunaiConfig {
	t.Helper()
	runaiConfig := TestingRunaiConfig()
	ExpectGetResource(t, k8sClient, runaiConfig)

	return runaiConfig
}

func DeleteTestingRunaiConfig(t *testing.T, k8sClient client.Client) {
	t.Helper()
	DeleteAndPollUntilDeleted(t, k8sClient, TestingRunaiConfig())
}

func PollUntilDeleted(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("waiting for %s to be deleted...", utils.ResourceUniqueID(resource))

	require.Eventually(t, func() bool {
		err := k8sClient.Get(globalAPIContext, NamespacedNameFor(resource), resource)
		return errors.IsNotFound(err)
	}, TimeoutUnit, PollingUnit)

	t.Logf("resource %s was deleted", utils.ResourceUniqueID(resource))
}

func DeleteImmediatelyAndPollUntilDeleted(t *testing.T, k8sClient client.Client, resource client.Object, intervals ...time.Duration) {
	t.Helper()
	deleteAndPollUntilDeletedInner(t, k8sClient, resource, true, intervals...)
}

func DeleteAndPollUntilDeleted(t *testing.T, k8sClient client.Client, resource client.Object, intervals ...time.Duration) {
	t.Helper()
	deleteAndPollUntilDeletedInner(t, k8sClient, resource, false, intervals...)
}

func deleteAndPollUntilDeletedInner(t *testing.T, k8sClient client.Client, resource client.Object, immediately bool, intervals ...time.Duration) {
	t.Helper()
	t.Logf("waiting for %s to be deleted...", utils.ResourceUniqueID(resource))

	timeout := TimeoutUnit
	if len(intervals) > 0 {
		timeout = intervals[0]
	}

	require.NoError(t, deleteAndWait(k8sClient, resource, immediately, timeout))

	t.Logf("succesfully deleted resource %s", utils.ResourceUniqueID(resource))
}

func ExpectGetResource(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("getting resource %s...", utils.ResourceUniqueID(resource))

	require.NoError(t, k8sClient.Get(globalAPIContext, NamespacedNameFor(resource), resource))

	t.Logf("succesfully got resource %s", utils.ResourceUniqueID(resource))
}

func ExpectCreateResource(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("creating resource %s...", utils.ResourceUniqueID(resource))

	require.NoError(t, k8sClient.Create(globalAPIContext, resource))

	t.Logf("succesfully created resource %s", utils.ResourceUniqueID(resource))
}

func ExpectDeleteResource(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("deleting resource %s...", utils.ResourceUniqueID(resource))

	require.NoError(t, k8sClient.Delete(globalAPIContext, resource))

	t.Logf("succesfully deleted resource %s", utils.ResourceUniqueID(resource))
}

func ExpectUpdateResource(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("updating resource %s...", utils.ResourceUniqueID(resource))

	require.NoError(t, k8sClient.Update(globalAPIContext, resource))

	t.Logf("succesfully updated resource %s", utils.ResourceUniqueID(resource))
}

func EventuallyUpdateResource(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("eventually updating resource %s...", utils.ResourceUniqueID(resource))

	require.Eventually(t, func() bool {
		tmpResource := controller_utils.NewResource(resource)
		tmpResource.SetName(resource.GetName())
		tmpResource.SetNamespace(resource.GetNamespace())

		if err := k8sClient.Get(globalAPIContext, NamespacedNameFor(tmpResource), tmpResource); err != nil {
			return false
		}

		resource.SetResourceVersion(tmpResource.GetResourceVersion())
		resource.SetGeneration(tmpResource.GetGeneration())

		return k8sClient.Update(globalAPIContext, resource) == nil
	}, TimeoutUnit, PollingUnit)

	t.Logf("succesfully updated resource %s", utils.ResourceUniqueID(resource))
}

func ExpectCreateOrUpdateResource(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("updating resource %s...", utils.ResourceUniqueID(resource))

	err := k8sClient.Update(globalAPIContext, resource)
	if err != nil {
		if errors.IsNotFound(err) {
			ExpectCreateResource(t, k8sClient, resource)
		} else {
			require.NoError(t, err)
		}
	}

	t.Logf("succesfully updated resource %s", utils.ResourceUniqueID(resource))
}

func ExpectDoesNotExist(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	t.Logf("expecting resource %s to not exist...", utils.ResourceUniqueID(resource))

	err := k8sClient.Get(globalAPIContext, NamespacedNameFor(resource), resource)

	require.Error(t, err)
	assert.True(t, errors.IsNotFound(err))

	t.Logf("resource %s does not exist", utils.ResourceUniqueID(resource))
}

func TriggerController(t *testing.T, k8sClient client.Client, resource client.Object) {
	t.Helper()
	annotation := "run.ai/trigger"
	annotations := resource.GetAnnotations()

	if annotations == nil {
		annotations = map[string]string{}
	}

	annotations[annotation] = uuid.New().String()

	resource.SetAnnotations(annotations)

	EventuallyUpdateResource(t, k8sClient, resource)
}

// ResourceExists reports whether the resource exists. Any error other than NotFound is reported as
// "does not exist" so the helper can be used from within an Eventually condition (which runs in its own
// goroutine, where failing the test is not allowed); the surrounding Eventually will then time out.
func ResourceExists(k8sClient client.Client, resource client.Object) bool {
	return k8sClient.Get(globalAPIContext, NamespacedNameFor(resource), resource) == nil
}

// EventuallyWithTimeout polls the condition until it returns true or TimeoutUnit elapses.
// The condition runs in its own goroutine, so it must not call require/FailNow-style helpers.
func EventuallyWithTimeout(t *testing.T, condition func() bool, msgAndArgs ...interface{}) {
	t.Helper()
	require.Eventually(t, condition, TimeoutUnit, PollingUnit, msgAndArgs...)
}
