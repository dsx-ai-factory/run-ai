/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"maps"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/kai/schedulingshardargs"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	runai_scheduler "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-scheduler"
)

// withDefaults adds the args that buildShardArgs sets unless extraArgs overrides them.
func withDefaults(args map[string]string) map[string]string {
	all := map[string]string{schedulingshardargs.UpdatePodEvictionCondition: "true"}
	maps.Copy(all, args)
	return all
}

var _ = Describe("buildShardArgs", func() {
	Context("when both inputs are nil", func() {
		It("returns only the defaults", func() {
			Expect(buildShardArgs(nil, nil)).To(Equal(withDefaults(nil)))
		})
	})

	Context("node affinity", func() {
		It("translates RestrictScheduling into restrict-node-scheduling", func() {
			args := buildShardArgs(nil, &global.NodeAffinity{RestrictScheduling: true})
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.RestrictNodeScheduling, "true"))
		})

		It("records restrict-node-scheduling=false explicitly", func() {
			args := buildShardArgs(nil, &global.NodeAffinity{RestrictScheduling: false})
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.RestrictNodeScheduling, "false"))
		})

		It("does not translate NFDGPULabel (it has no scheduler arg)", func() {
			args := buildShardArgs(nil, &global.NodeAffinity{NFDGPULabel: "nvidia.com/gpu.present"})
			Expect(args).To(Equal(withDefaults(map[string]string{schedulingshardargs.RestrictNodeScheduling: "false"})))
		})
	})

	Context("RunAIScheduler top-level fields", func() {
		It("translates the SchedulingShard-facing booleans", func() {
			config := &runai_scheduler.RunAIScheduler{
				DetailedFitErrors:     ptr.To(true),
				AdvancedCSIScheduling: ptr.To(false),
				Profiling:             &runai_scheduler.Profiling{Enabled: true},
			}
			args := buildShardArgs(config, nil)
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.DetailedFitErrors, "true"))
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.ScheduleCSIStorage, "false"))
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.EnableProfiler, "true"))
		})

		It("omits unset fields", func() {
			Expect(buildShardArgs(&runai_scheduler.RunAIScheduler{}, nil)).To(Equal(withDefaults(nil)))
		})

		It("does not translate scheduler-deployment fields (resources, vpa, ...)", func() {
			config := &runai_scheduler.RunAIScheduler{
				Enabled:              ptr.To(true),
				GOGC:                 ptr.To(200),
				InferencePreemptible: ptr.To(true),
			}
			Expect(buildShardArgs(config, nil)).To(Equal(withDefaults(nil)))
		})
	})

	Context("RunAIScheduler.Args", func() {
		It("translates every arg into its KAI key", func() {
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

			Expect(buildShardArgs(config, nil)).To(Equal(withDefaults(map[string]string{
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
			})))
		})

		It("omits args that are unset", func() {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{Verbosity: ptr.To(6)}}
			args := buildShardArgs(config, nil)
			Expect(args).To(Equal(withDefaults(map[string]string{schedulingshardargs.Verbosity: "6"})))
		})
	})

	Context("RunAIScheduler.Args.ExtraArgs", func() {
		It("forwards extra args", func() {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{
				ExtraArgs: map[string]string{"other": "x"},
			}}
			Expect(buildShardArgs(config, nil)).To(Equal(withDefaults(map[string]string{"other": "x"})))
		})

		It("lets extra args turn the eviction condition off", func() {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{
				ExtraArgs: map[string]string{schedulingshardargs.UpdatePodEvictionCondition: "false"},
			}}
			Expect(buildShardArgs(config, nil)).To(Equal(map[string]string{
				schedulingshardargs.UpdatePodEvictionCondition: "false",
			}))
		})

		It("lets a typed field win over the same key in extra args", func() {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{
				Verbosity: ptr.To(5),
				ExtraArgs: map[string]string{schedulingshardargs.Verbosity: "9", "other": "x"},
			}}
			args := buildShardArgs(config, nil)
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.Verbosity, "5"))
			Expect(args).To(HaveKeyWithValue("other", "x"))
		})

		It("lets node affinity and top-level fields win over extra args", func() {
			config := &runai_scheduler.RunAIScheduler{
				DetailedFitErrors: ptr.To(true),
				Args: &runai_scheduler.Args{ExtraArgs: map[string]string{
					schedulingshardargs.RestrictNodeScheduling: "false",
					schedulingshardargs.DetailedFitErrors:      "false",
				}},
			}
			args := buildShardArgs(config, &global.NodeAffinity{RestrictScheduling: true})
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.RestrictNodeScheduling, "true"))
			Expect(args).To(HaveKeyWithValue(schedulingshardargs.DetailedFitErrors, "true"))
		})

		It("skips empty keys", func() {
			config := &runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{ExtraArgs: map[string]string{"": "x"}}}
			Expect(buildShardArgs(config, nil)).To(Equal(withDefaults(nil)))
		})

		It("is a no-op when nil or empty", func() {
			Expect(buildShardArgs(&runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{}}, nil)).To(Equal(withDefaults(nil)))
			Expect(buildShardArgs(&runai_scheduler.RunAIScheduler{Args: &runai_scheduler.Args{ExtraArgs: map[string]string{}}}, nil)).To(Equal(withDefaults(nil)))
		})
	})

	Context("full conversion", func() {
		It("combines the node-affinity policy with the scheduler config", func() {
			config := &runai_scheduler.RunAIScheduler{
				DetailedFitErrors: ptr.To(true),
				Args:              &runai_scheduler.Args{Verbosity: ptr.To(6)},
			}

			Expect(buildShardArgs(config, &global.NodeAffinity{RestrictScheduling: true})).To(Equal(withDefaults(map[string]string{
				schedulingshardargs.RestrictNodeScheduling: "true",
				schedulingshardargs.DetailedFitErrors:      "true",
				schedulingshardargs.Verbosity:              "6",
			})))
		})
	})
})
