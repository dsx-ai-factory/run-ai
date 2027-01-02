/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"testing"

	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/kai/schedulingshardargs"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	runai_scheduler "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-scheduler"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildShardArgs(t *testing.T) {
	t.Run("when both inputs are nil", func(t *testing.T) {
		t.Run("returns an empty map", func(t *testing.T) {
			assert.Empty(t, buildShardArgs(nil, nil))
		})
	})

	t.Run("node affinity", func(t *testing.T) {
		t.Run("translates RestrictScheduling into restrict-node-scheduling", func(t *testing.T) {
			args := buildShardArgs(nil, &global.NodeAffinity{RestrictScheduling: true})
			assert.Equal(t, "true", args[schedulingshardargs.RestrictNodeScheduling])
			assert.Contains(t, args, schedulingshardargs.RestrictNodeScheduling)
		})

		t.Run("records restrict-node-scheduling=false explicitly", func(t *testing.T) {
			args := buildShardArgs(nil, &global.NodeAffinity{RestrictScheduling: false})
			assert.Contains(t, args, schedulingshardargs.RestrictNodeScheduling)
			assert.Equal(t, "false", args[schedulingshardargs.RestrictNodeScheduling])
		})

		t.Run("does not translate NFDGPULabel (it has no scheduler arg)", func(t *testing.T) {
			args := buildShardArgs(nil, &global.NodeAffinity{NFDGPULabel: "nvidia.com/gpu.present"})
			assert.Len(t, args, 1)
			assert.Contains(t, args, schedulingshardargs.RestrictNodeScheduling)
		})
	})

	t.Run("RunAIScheduler top-level fields", func(t *testing.T) {
		t.Run("translates the SchedulingShard-facing booleans", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{
				DetailedFitErrors:     ptr.To(true),
				AdvancedCSIScheduling: ptr.To(false),
				Profiling:             &runai_scheduler.Profiling{Enabled: true},
			}
			args := buildShardArgs(config, nil)
			assertHasArg(t, args, schedulingshardargs.DetailedFitErrors, "true")
			assertHasArg(t, args, schedulingshardargs.ScheduleCSIStorage, "false")
			assertHasArg(t, args, schedulingshardargs.EnableProfiler, "true")
		})

		t.Run("omits unset fields", func(t *testing.T) {
			assert.Empty(t, buildShardArgs(&runai_scheduler.RunAIScheduler{}, nil))
		})

		t.Run("does not translate scheduler-deployment fields (resources, vpa, ...)", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{
				Enabled:              ptr.To(true),
				GOGC:                 ptr.To(200),
				InferencePreemptible: ptr.To(true),
			}
			assert.Empty(t, buildShardArgs(config, nil))
		})
	})

	t.Run("RunAIScheduler.Args", func(t *testing.T) {
		t.Run("translates every arg into its KAI key", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{
				Args: &runai_scheduler.Args{
					Verbosity:                        ptr.To(6),
					DefaultSchedulerName:             ptr.To("kai-scheduler"),
					DefaultSchedulerPeriod:           ptr.To("1s"),
					MaxNumberConsolidationPreemptees: ptr.To(4),
					ClientQPS:                        ptr.To(50),
					ClientBurst:                      ptr.To(100),
					UseSchedulingSignatures:          ptr.To(true),
					FullHierarchyFairness:            ptr.To(false),
					AllowConsolidatingReclaim:        ptr.To(true),
					DefaultStalenessGracePeriod:      ptr.To("60s"),
					NumOfStatusRecordingWorkers:      ptr.To(5),
				},
			}

			assert.Equal(t, map[string]string{
				schedulingshardargs.Verbosity:                   "6",
				schedulingshardargs.SchedulerName:               "kai-scheduler",
				schedulingshardargs.SchedulePeriod:              "1s",
				schedulingshardargs.MaxConsolidationPreemptees:  "4",
				schedulingshardargs.QPS:                         "50",
				schedulingshardargs.Burst:                       "100",
				schedulingshardargs.UseSchedulingSignatures:     "true",
				schedulingshardargs.FullHierarchyFairness:       "false",
				schedulingshardargs.AllowConsolidatingReclaim:   "true",
				schedulingshardargs.DefaultStalenessGracePeriod: "60s",
				schedulingshardargs.NumOfStatusRecordingWorkers: "5",
			}, buildShardArgs(config, nil))
		})

		t.Run("omits args that are unset", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{Verbosity: ptr.To(6)}}
			args := buildShardArgs(config, nil)
			assert.Len(t, args, 1)
			assertHasArg(t, args, schedulingshardargs.Verbosity, "6")
		})
	})

	t.Run("RunAIScheduler.Args.ExtraArgs", func(t *testing.T) {
		t.Run("forwards extra args", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{
				ExtraArgs: map[string]string{"update-pod-eviction-condition": "true"},
			}}
			assert.Equal(t, map[string]string{"update-pod-eviction-condition": "true"}, buildShardArgs(config, nil))
		})

		t.Run("lets a typed field win over the same key in extra args", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{
				Verbosity: ptr.To(5),
				ExtraArgs: map[string]string{schedulingshardargs.Verbosity: "9", "other": "x"},
			}}
			args := buildShardArgs(config, nil)
			assertHasArg(t, args, schedulingshardargs.Verbosity, "5")
			assertHasArg(t, args, "other", "x")
		})

		t.Run("lets node affinity and top-level fields win over extra args", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{
				DetailedFitErrors: ptr.To(true),
				Args: &runai_scheduler.Args{ExtraArgs: map[string]string{
					schedulingshardargs.RestrictNodeScheduling: "false",
					schedulingshardargs.DetailedFitErrors:      "false",
				}},
			}
			args := buildShardArgs(config, &global.NodeAffinity{RestrictScheduling: true})
			assertHasArg(t, args, schedulingshardargs.RestrictNodeScheduling, "true")
			assertHasArg(t, args, schedulingshardargs.DetailedFitErrors, "true")
		})

		t.Run("skips empty keys", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{ExtraArgs: map[string]string{"": "x"}}}
			assert.Empty(t, buildShardArgs(config, nil))
		})

		t.Run("is a no-op when nil or empty", func(t *testing.T) {
			assert.Empty(t, buildShardArgs(&runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{}}, nil))
			assert.Empty(t, buildShardArgs(&runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{ExtraArgs: map[string]string{}}}, nil))
		})
	})

	t.Run("full conversion", func(t *testing.T) {
		t.Run("combines the node-affinity policy with the scheduler config", func(t *testing.T) {
			config := &runai_scheduler.RunAIScheduler{
				DetailedFitErrors: ptr.To(true),
				Args:              &runai_scheduler.Args{Verbosity: ptr.To(6)},
			}

			assert.Equal(t, map[string]string{
				schedulingshardargs.RestrictNodeScheduling: "true",
				schedulingshardargs.DetailedFitErrors:      "true",
				schedulingshardargs.Verbosity:              "6",
			}, buildShardArgs(config, &global.NodeAffinity{RestrictScheduling: true}))
		})
	})
}

// assertHasArg asserts args holds key with the given value.
func assertHasArg(t *testing.T, args map[string]string, key, value string) {
	t.Helper()
	got, ok := args[key]
	require.True(t, ok, "expected key %q in %v", key, args)
	assert.Equal(t, value, got)
}
