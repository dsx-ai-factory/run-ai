/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"path"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"
	//+kubebuilder:scaffold:imports
)

func TestOperandUtils(t *testing.T) {
	t.Run("GetAffinity", func(t *testing.T) {
		var (
			runaiConfig *runaiv1.RunaiConfig
		)

		beforeEach1 := func(t *testing.T) {
			runaiConfig = &runaiv1.RunaiConfig{
				Spec: runaiv1.RunaiConfigSpec{
					Global: &global.Global{},
				},
			}
		}

		t.Run("should return affinity by runai config global", func(t *testing.T) {
			beforeEach1(t)
			runaiConfig.Spec.Global.Affinity = &v1.Affinity{
				NodeAffinity: &v1.NodeAffinity{
					PreferredDuringSchedulingIgnoredDuringExecution: []v1.PreferredSchedulingTerm{
						{
							Weight: 1,
							Preference: v1.NodeSelectorTerm{
								MatchExpressions: []v1.NodeSelectorRequirement{
									{
										Key:      "test",
										Operator: v1.NodeSelectorOpExists,
									},
								},
							},
						},
					},
				},
			}
			result := GetAffinity(runaiConfig)
			assert.Equal(t, 1, len(result.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution))
			assert.Equal(t, 1, len(result.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].Preference.MatchExpressions))
			assert.Equal(t, "test", result.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].Preference.MatchExpressions[0].Key)
		})
	})

	t.Run("GlobalVolumes", func(t *testing.T) {
		var runaiConfig *runaiv1.RunaiConfig

		beforeEach2 := func(t *testing.T) {
			runaiConfig = &runaiv1.RunaiConfig{
				Spec: runaiv1.RunaiConfigSpec{
					Internal: &internal.Internal{
						Global: &internal.Global{
							CustomCA: &common.CustomCA{
								Enabled: ptr.To[bool](true),
								Secret: &v1.SecretKeySelector{
									LocalObjectReference: v1.LocalObjectReference{
										Name: "my-secret",
									},
									Key: "ca.crt",
								},
							},
						},
					},
				},
			}
		}

		t.Run("should return an empty list when custom CA is not enabled", func(t *testing.T) {
			beforeEach2(t)
			runaiConfig.Spec.Internal.Global.CustomCA.Enabled = ptr.To[bool](false)
			result := GlobalVolumes(runaiConfig)

			require.Len(t, result, 0)
		})

		t.Run("should return a single volume with Secret source", func(t *testing.T) {
			beforeEach2(t)
			result := GlobalVolumes(runaiConfig)

			require.Len(t, result, 1)
			assert.Equal(t, caVolumeName, result[0].Name)
			assert.Equal(t, "my-secret", result[0].VolumeSource.Secret.SecretName)
			require.Len(t, result[0].VolumeSource.Secret.Items, 1)
			assert.Equal(t, "ca.crt", result[0].VolumeSource.Secret.Items[0].Key)
			assert.Equal(t, caMountFile, result[0].VolumeSource.Secret.Items[0].Path)
			assert.Nil(t, result[0].VolumeSource.Secret.Optional)
		})
	})

	t.Run("GlobalVolumeMounts", func(t *testing.T) {
		var runaiConfig *runaiv1.RunaiConfig

		beforeEach3 := func(t *testing.T) {
			runaiConfig = &runaiv1.RunaiConfig{
				Spec: runaiv1.RunaiConfigSpec{
					Global: &global.Global{
						CustomCAGit: &common.CustomCA{
							Enabled: ptr.To[bool](true),
							Secret: &v1.SecretKeySelector{
								LocalObjectReference: v1.LocalObjectReference{
									Name: "my-secret-for-git",
								},
								Key: "ca-for-git.crt",
							},
						},
						CustomCAS3: &common.CustomCA{
							Enabled: ptr.To[bool](true),
							Secret: &v1.SecretKeySelector{
								LocalObjectReference: v1.LocalObjectReference{
									Name: "my-secret-for-s3",
								},
								Key: "ca-for-s3.crt",
							},
						},
					},
					Internal: &internal.Internal{
						Global: &internal.Global{
							CustomCA: &common.CustomCA{
								Enabled: ptr.To[bool](true),
								Secret: &v1.SecretKeySelector{
									LocalObjectReference: v1.LocalObjectReference{
										Name: "my-secret",
									},
									Key: "ca.crt",
								},
							},
						},
					},
				},
			}
		}

		t.Run("should return an empty list when custom CA is not enabled", func(t *testing.T) {
			beforeEach3(t)
			runaiConfig.Spec.Internal.Global.CustomCA.Enabled = ptr.To[bool](false)
			result := GlobalVolumeMounts(runaiConfig)

			require.Len(t, result, 0)
		})

		t.Run("should return a single volume mount with correct values", func(t *testing.T) {
			beforeEach3(t)
			result := GlobalVolumeMounts(runaiConfig)

			require.Len(t, result, 1)
			assert.Equal(t, caVolumeName, result[0].Name)
			assert.Equal(t, path.Join(caMountDir, caMountFile), result[0].MountPath)
			assert.Equal(t, caMountFile, result[0].SubPath)
		})
	})

	t.Run("ImagePullSecrets", func(t *testing.T) {
		var runaiConfig *runaiv1.RunaiConfig

		beforeEach4 := func(t *testing.T) {
			runaiConfig = &runaiv1.RunaiConfig{
				Spec: runaiv1.RunaiConfigSpec{
					Internal: &internal.Internal{
						Global: &internal.Global{},
					},
				},
			}
		}

		t.Run("should return an empty list when none are configured", func(t *testing.T) {
			beforeEach4(t)
			result := GetGlobalImagePullSecrets(runaiConfig)
			assert.Empty(t, result)
		})

		t.Run("should return exactly the configured image pull secrets", func(t *testing.T) {
			beforeEach4(t)
			// The chart delivers the control-plane registry secret (runai-reg-creds)
			// through this list by default, joined with any additional secrets.
			runaiConfig.Spec.Internal.Global.AdditionalImagePullSecrets = []string{"runai-reg-creds", "secret1", "secret2"}
			result := GetGlobalImagePullSecrets(runaiConfig)
			require.Len(t, result, 3)
			assert.Equal(t, "runai-reg-creds", result[0].Name)
			assert.Equal(t, "secret1", result[1].Name)
			assert.Equal(t, "secret2", result[2].Name)
		})
	})

	t.Run("mergeNodeSelectorTerms", func(t *testing.T) {
		cases := map[string]struct {
			inputTerms []v1.NodeSelectorTerm
			inputTerm  v1.NodeSelectorTerm
			expected   []v1.NodeSelectorTerm
		}{
			"empty terms": {
				inputTerms: []v1.NodeSelectorTerm{},
				inputTerm: v1.NodeSelectorTerm{
					MatchExpressions: []v1.NodeSelectorRequirement{
						{
							Key:      "test",
							Operator: v1.NodeSelectorOpIn,
							Values:   []string{"test"},
						},
					},
				},
				expected: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
						},
					},
				},
			},
			"an empty term": {
				inputTerms: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
						},
					},
				},
				inputTerm: v1.NodeSelectorTerm{},
				expected: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
						},
					},
				},
			},
			"a single term in the terms list": {
				inputTerms: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
						},
					},
				},
				inputTerm: v1.NodeSelectorTerm{
					MatchExpressions: []v1.NodeSelectorRequirement{
						{
							Key:      "test2",
							Operator: v1.NodeSelectorOpIn,
							Values:   []string{"test2"},
						},
					},
				},
				expected: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
							{
								Key:      "test2",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test2"},
							},
						},
					},
				},
			},
			"multiple terms in the terms list": {
				inputTerms: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
						},
					},
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test2",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test2"},
							},
						},
					},
				},
				inputTerm: v1.NodeSelectorTerm{
					MatchExpressions: []v1.NodeSelectorRequirement{
						{
							Key:      "test3",
							Operator: v1.NodeSelectorOpIn,
							Values:   []string{"test3"},
						},
					},
				},
				expected: []v1.NodeSelectorTerm{
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test"},
							},
							{
								Key:      "test3",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test3"},
							},
						},
					},
					{
						MatchExpressions: []v1.NodeSelectorRequirement{
							{
								Key:      "test2",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test2"},
							},
							{
								Key:      "test3",
								Operator: v1.NodeSelectorOpIn,
								Values:   []string{"test3"},
							},
						},
					},
				},
			},
		}

		for caseName, caseDetails := range cases {
			caseDetails := caseDetails
			t.Run(fmt.Sprintf("should merge node selector terms correctly in case of %s", caseName), func(t *testing.T) {
				result := mergeNodeSelectorTerms(caseDetails.inputTerms, caseDetails.inputTerm)
				assert.Equal(t, caseDetails.expected, result)
			})
		}
	})
}

func TestMergeAffinities(t *testing.T) {
	t.Run("should return globalAffinity when localAffinity is nil", func(t *testing.T) {
		globalAffinity := &v1.Affinity{
			NodeAffinity: &v1.NodeAffinity{},
		}
		result := MergeAffinities(nil, globalAffinity, nil, false)
		assert.Equal(t, globalAffinity, result)
	})

	t.Run("should return localAffinity when globalAffinity is nil", func(t *testing.T) {
		localAffinity := &v1.Affinity{
			NodeAffinity: &v1.NodeAffinity{},
		}
		result := MergeAffinities(localAffinity, nil, nil, false)
		assert.Equal(t, localAffinity, result)
	})

	t.Run("should prefer local NodeAffinity over global", func(t *testing.T) {
		local := &v1.NodeAffinity{}
		global := &v1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: &v1.NodeSelector{}}
		localAffinity := &v1.Affinity{NodeAffinity: local}
		globalAffinity := &v1.Affinity{NodeAffinity: global}
		result := MergeAffinities(localAffinity, globalAffinity, nil, false)
		assert.Equal(t, local, result.NodeAffinity)
	})

	t.Run("should prefer global NodeAffinity when local is nil", func(t *testing.T) {
		global := &v1.NodeAffinity{}
		localAffinity := &v1.Affinity{}
		globalAffinity := &v1.Affinity{NodeAffinity: global}
		result := MergeAffinities(localAffinity, globalAffinity, nil, false)
		assert.Equal(t, global, result.NodeAffinity)
	})

	t.Run("should prefer local PodAffinity over global", func(t *testing.T) {
		local := &v1.PodAffinity{}
		global := &v1.PodAffinity{}
		localAffinity := &v1.Affinity{PodAffinity: local}
		globalAffinity := &v1.Affinity{PodAffinity: global}
		result := MergeAffinities(localAffinity, globalAffinity, nil, false)
		assert.Equal(t, local, result.PodAffinity)
	})

	t.Run("should prefer global PodAffinity when local is nil", func(t *testing.T) {
		global := &v1.PodAffinity{}
		localAffinity := &v1.Affinity{}
		globalAffinity := &v1.Affinity{PodAffinity: global}
		result := MergeAffinities(localAffinity, globalAffinity, nil, false)
		assert.Equal(t, global, result.PodAffinity)
	})

	t.Run("should use local PodAntiAffinity if present", func(t *testing.T) {
		local := &v1.PodAntiAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: []v1.PodAffinityTerm{
				{TopologyKey: "foo"},
			},
		}
		localAffinity := &v1.Affinity{PodAntiAffinity: local}
		globalAffinity := &v1.Affinity{}
		result := MergeAffinities(localAffinity, globalAffinity, nil, false)
		assert.Equal(t, local, result.PodAntiAffinity)
	})

	t.Run("should use global PodAntiAffinity if local is nil", func(t *testing.T) {
		global := &v1.PodAntiAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: []v1.PodAffinityTerm{
				{TopologyKey: "bar"},
			},
		}
		localAffinity := &v1.Affinity{}
		globalAffinity := &v1.Affinity{PodAntiAffinity: global}
		result := MergeAffinities(localAffinity, globalAffinity, nil, false)
		assert.Equal(t, global, result.PodAntiAffinity)
	})

	t.Run("should add default preferred podAntiAffinity when both are nil and label exists", func(t *testing.T) {
		labelMap := map[string]string{"app": "my-app"}
		localAffinity := &v1.Affinity{}
		globalAffinity := &v1.Affinity{}
		result := MergeAffinities(localAffinity, globalAffinity, labelMap, true)
		assert.NotNil(t, result.PodAntiAffinity)
		require.Len(t, result.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution, 1)
		assert.Equal(t, int32(100), result.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].Weight)
		assert.Equal(t, labelMap, result.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].PodAffinityTerm.LabelSelector.MatchLabels)
		assert.Equal(t, "kubernetes.io/hostname", result.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution[0].PodAffinityTerm.TopologyKey)
	})

	t.Run("should reject invalid workload-injected container resources", func(t *testing.T) {
		globalConfig := &global.Global{
			WorkloadInjectedContainers: &global.WorkloadInjectedContainersConfig{
				OAuth2Proxy: &global.OAuth2ProxyContainerConfig{
					Resources: &global.WorkloadInjectedContainerResourceRequirements{
						Limits: v1.ResourceList{v1.ResourceCPU: resource.MustParse("-1m")},
					},
				},
			},
		}
		var envVars []v1.EnvVar

		err := AddWorkloadInjectedContainerResourcesEnvVarsIfConfigured(globalConfig, &envVars)

		require.ErrorContains(t, err, "must not be negative")
		assert.Empty(t, envVars)
	})
}
