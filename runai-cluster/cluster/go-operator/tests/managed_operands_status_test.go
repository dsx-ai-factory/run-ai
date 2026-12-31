/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"k8s.io/utils/ptr"

	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	v1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

func TestRunaiConfigManagedOperandsStatus(t *testing.T) {
	const operandName = "cluster-sync"

	t.Run("an operand is not ready", func(t *testing.T) {
		t.Run("should report the operand as not ready, including the reason", func(t *testing.T) {
			f := newFixture(t)
			f.runaiConfig.Spec.ClusterSync.Image.PullPolicy = "invalid"
			EventuallyUpdateResource(t, f.k8s, f.runaiConfig)
			PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)

			eventuallyExpectOperandStatusReadiness(t, f, operandName, false)
		})
	})

	t.Run("an operand is ready", func(t *testing.T) {
		t.Run("should report the operand as ready, without a reason", func(t *testing.T) {
			f := newFixture(t)
			f.runaiConfig.Spec.ClusterSync.Image.PullPolicy = "Always"
			EventuallyUpdateResource(t, f.k8s, f.runaiConfig)
			PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)

			eventuallyExpectOperandStatusReadiness(t, f, operandName, true)
		})
	})

	t.Run("an operand is disabled", func(t *testing.T) {
		t.Run("should not report the operand's status", func(t *testing.T) {
			f := newFixture(t)
			f.runaiConfig.Spec.ClusterSync.Enabled = ptr.To(false)
			EventuallyUpdateResource(t, f.k8s, f.runaiConfig)
			PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)

			assert.Eventually(t, func() bool { return !operandStatusExists(f, operandName) }, 20*time.Second, 500*time.Millisecond)
			assert.Never(t, func() bool { return operandStatusExists(f, operandName) }, 5*time.Second, 500*time.Millisecond)
		})
	})
}

// eventuallyExpectOperandStatusReadiness waits for the operand status to match. The original helper called
// Eventually without a matcher, so it never asserted anything; here the intended assertion is enforced.
func eventuallyExpectOperandStatusReadiness(t *testing.T, f *fixture, operandName string, expectedReadiness bool) {
	t.Helper()

	EventuallyWithTimeout(t, func() bool {
		runaiConfig, err := getRunaiConfig(f)
		if err != nil {
			return false
		}
		opStatus, ok := runaiConfig.Status.OperandStatuses[operandName]

		if expectedReadiness {
			return ok && opStatus.Ready && opStatus.Reasons == nil
		}
		return ok && !opStatus.Ready && opStatus.Reasons != nil
	})
}

func operandStatusExists(f *fixture, operandName string) bool {
	runaiConfig, err := getRunaiConfig(f)
	if err != nil {
		return false
	}
	_, ok := runaiConfig.Status.OperandStatuses[operandName]
	return ok
}

func getRunaiConfig(f *fixture) (*v1.RunaiConfig, error) {
	runaiConfig := TestingRunaiConfig()
	if err := GetResourceE(f.k8s, runaiConfig); err != nil {
		return nil, err
	}
	return runaiConfig, nil
}
