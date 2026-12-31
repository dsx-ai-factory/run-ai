/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package run

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"

	operandsmocks "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/mocks/pkg/operands"
)

const statusTestOperandName = "test-operand"

// statusFixture holds the per-subtest state that the former Ginkgo BeforeEach blocks built up.
type statusFixture struct {
	managedOperands *MockManagedOperands
	runaiConfig     *runv1.RunaiConfig
	operandMock     *operandsmocks.Operand
}

// newStatusFixture creates a fresh RunaiConfig whose operand was previously in the given state,
// and an operand mock that reports currentStatus.
func newStatusFixture(t *testing.T, previous runv1.OperandStatus, current runv1.OperandStatus, enabledTwice bool) *statusFixture {
	t.Helper()
	f := &statusFixture{managedOperands: NewMockManagedOperands(t)}

	f.runaiConfig = &runv1.RunaiConfig{}
	f.runaiConfig.SetDefaultsWhereNeeded()
	f.runaiConfig.Status.OperandStatuses = map[string]runv1.TimedOperandStatus{
		statusTestOperandName: {
			OperandStatus:      previous,
			LastTransitionTime: metav1.Unix(0, 0),
		},
	}

	f.operandMock = operandsmocks.NewOperand(t)
	f.operandMock.On("Name").Return(statusTestOperandName)
	f.operandMock.On("Enabled").Return(true)
	f.operandMock.On("Status", mock.Anything).Return(current, nil)
	if enabledTwice {
		f.operandMock.On("Enabled").Return(true)
	}
	f.managedOperands.On("GetRemoteClusterEnabled").Return([]operands.Operand{f.operandMock})
	return f
}

func (f *statusFixture) calculate(t *testing.T) map[string]runv1.TimedOperandStatus {
	t.Helper()
	operandStatusMap, err := calculateOperandStatusMap(context.Background(), f.runaiConfig, f.managedOperands.GetRemoteClusterEnabled())
	require.NoError(t, err)
	require.Len(t, operandStatusMap, 1)
	return operandStatusMap
}

func TestStatusCalculation_CalculateOperandStatusMap(t *testing.T) {
	notReady := runv1.OperandStatus{Ready: false, Reasons: []string{"reason1", "reason2"}}
	ready := runv1.OperandStatus{Ready: true}

	t.Run("an operand was previously ready", func(t *testing.T) {
		t.Run("the operand is still ready", func(t *testing.T) {
			t.Run("should return a map with a ready operand and the last transition time that is equal to the previous last transition time", func(t *testing.T) {
				f := newStatusFixture(t, ready, ready, true)

				operandStatusMap := f.calculate(t)

				assert.True(t, operandStatusMap[statusTestOperandName].Ready)
				assert.Equal(t, f.runaiConfig.Status.OperandStatuses[statusTestOperandName].LastTransitionTime, operandStatusMap[statusTestOperandName].LastTransitionTime)
			})
		})
		t.Run("the operand is not ready", func(t *testing.T) {
			t.Run("should return a map with a not ready operand and the last transition time that is after the previous last transition time", func(t *testing.T) {
				f := newStatusFixture(t, ready, notReady, false)

				operandStatusMap := f.calculate(t)

				assert.False(t, operandStatusMap[statusTestOperandName].Ready)
				assert.ElementsMatch(t, []string{"reason1", "reason2"}, operandStatusMap[statusTestOperandName].Reasons)
				assert.True(t, operandStatusMap[statusTestOperandName].LastTransitionTime.Time.After(f.runaiConfig.Status.OperandStatuses[statusTestOperandName].LastTransitionTime.Time))
			})
		})
	})

	t.Run("an operand was previously not ready", func(t *testing.T) {
		t.Run("the operand is still not ready", func(t *testing.T) {
			t.Run("should return a map with a not ready operand and the last transition time that is equal to the previous last transition time", func(t *testing.T) {
				f := newStatusFixture(t, notReady, notReady, false)

				operandStatusMap := f.calculate(t)

				assert.False(t, operandStatusMap[statusTestOperandName].Ready)
				assert.ElementsMatch(t, []string{"reason1", "reason2"}, operandStatusMap[statusTestOperandName].Reasons)
				assert.Equal(t, f.runaiConfig.Status.OperandStatuses[statusTestOperandName].LastTransitionTime, operandStatusMap[statusTestOperandName].LastTransitionTime)
			})
		})
		t.Run("the operand is ready", func(t *testing.T) {
			t.Run("should return a map with a ready operand and the last transition time that is after the previous last transition time", func(t *testing.T) {
				f := newStatusFixture(t, notReady, ready, false)

				operandStatusMap := f.calculate(t)

				assert.True(t, operandStatusMap[statusTestOperandName].Ready)
				assert.True(t, operandStatusMap[statusTestOperandName].LastTransitionTime.Time.After(f.runaiConfig.Status.OperandStatuses[statusTestOperandName].LastTransitionTime.Time))
			})
		})
	})
}
