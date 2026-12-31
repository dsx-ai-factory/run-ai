/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"strings"
	"testing"

	kaiv1 "github.com/kai-scheduler/api/kai/v1"
	kaicommon "github.com/kai-scheduler/api/kai/v1/common"
	"github.com/kai-scheduler/api/kai/v1/numa_placement_exporter"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	vpav1 "k8s.io/autoscaler/vertical-pod-autoscaler/pkg/apis/autoscaling.k8s.io/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	admission_controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/admission-controller"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/binder"
	runaicommon "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/engine"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const controlPlaneImagePullSecretName = "runai-reg-creds"

func defaultRunaiConfig() *runaiv1.RunaiConfig {
	runaiConfig := &runaiv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{Namespace: "runai"},
	}
	runaiConfig.SetDefaultsWhereNeeded()
	return runaiConfig
}

func TestKAIConfigForRunaiConfig(t *testing.T) {
	t.Run("passes sanity with default runai config and populates all components", func(t *testing.T) {
		require.NoError(t, kaiv1.AddToScheme(scheme.Scheme))
		k8sClient := fake.NewClientBuilder().WithScheme(scheme.Scheme).Build()

		resource, err := KAIConfigForRunaiConfig(context.TODO(), k8sClient, defaultRunaiConfig())
		require.NoError(t, err)
		require.NotNil(t, resource)

		kaiConfig := resource.(*kaiv1.Config)
		assert.Equal(t, kaiConfigCRName, kaiConfig.GetName())
		assert.Equal(t, "runai", kaiConfig.Spec.Namespace)

		require.NotNil(t, kaiConfig.Spec.Global)
		require.NotNil(t, kaiConfig.Spec.Binder)
		require.NotNil(t, kaiConfig.Spec.PodGrouper)
		require.NotNil(t, kaiConfig.Spec.QueueController)
		require.NotNil(t, kaiConfig.Spec.PodGroupController)
		require.NotNil(t, kaiConfig.Spec.Scheduler)
		require.NotNil(t, kaiConfig.Spec.NodeScaleAdjuster)
		assert.Equal(t, ptr.To(false), kaiConfig.Spec.NodeScaleAdjuster.Service.Enabled)
		assert.Nil(t, kaiConfig.Spec.NumaPlacementExporter)
		require.NotNil(t, kaiConfig.Spec.Admission)
		require.NotNil(t, kaiConfig.Spec.Prometheus)

		// RunaiConfig defaulting must not materialize KAI image overrides.
		assert.Nil(t, kaiConfig.Spec.Admission.Service.Image)
		assert.Nil(t, kaiConfig.Spec.Scheduler.Service.Image)
		assert.Nil(t, kaiConfig.Spec.Binder.Service.Image)
		assert.Equal(t, &kaicommon.Image{Name: ptr.To("resourcereservation")}, kaiConfig.Spec.Binder.ResourceReservation.Image)
		assert.Nil(t, kaiConfig.Spec.PodGrouper.Service.Image)
		assert.Nil(t, kaiConfig.Spec.PodGroupController.Service.Image)
		assert.Nil(t, kaiConfig.Spec.QueueController.Service.Image)
		assert.Nil(t, kaiConfig.Spec.NodeScaleAdjuster.Service.Image)
		assert.Nil(t, kaiConfig.Spec.NodeScaleAdjuster.Args.ScalingPodImage)
	})

	t.Run("ignores deprecated Engine and Core compatibility data", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		expected := buildKAIConfig(t, runaiConfig)

		runaiConfig.Spec.Engine = &engine.Engine{Enabled: ptr.To(true)}
		//nolint:staticcheck // Core is deprecated by design; this test exists to prove it is ignored.
		runaiConfig.Spec.Global.Core = &global.Core{}
		runaiConfig.Spec.AdmissionController.Args = &admission_controller.Args{
			RunAIFractionalMinAllocationEnforcementBytes: 1234,
		}
		runaiConfig.Spec.Binder.Args = &binder.Args{}
		runaiConfig.Spec.Binder.Args.RunAIFractionalMinAllocationEnforcementBytes = ptr.To(5678)
		runaiConfig.Spec.Binder.Args.NodeLevelScheduler = ptr.To(true)

		actual := buildKAIConfig(t, runaiConfig)
		assert.Equal(t, expected.Spec, actual.Spec)
	})

	t.Run("preserves explicit node scale adjuster enablement", func(t *testing.T) {
		for _, enabled := range []bool{false, true} {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.NodeScaleAdjuster.Enabled = ptr.To(enabled)

			service := buildKAIConfig(t, runaiConfig).Spec.NodeScaleAdjuster.Service
			assert.Equal(t, ptr.To(enabled), service.Enabled)
		}
	})

	t.Run("preserves NUMA placement exporter configuration", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.NumaPlacementExporter = &numa_placement_exporter.NumaPlacementExporter{}
		runaiConfig.Spec.NumaPlacementExporter.NodeSelector = map[string]string{"accelerator": "gpu"}
		config := buildKAIConfig(t, runaiConfig)
		assert.Equal(t, map[string]string{"accelerator": "gpu"}, config.Spec.NumaPlacementExporter.NodeSelector)
	})

	t.Run("clears existing NUMA placement exporter configuration when unset", func(t *testing.T) {
		require.NoError(t, kaiv1.AddToScheme(scheme.Scheme))
		existing := &kaiv1.Config{ObjectMeta: metav1.ObjectMeta{Name: kaiConfigCRName}}
		existing.Spec.NumaPlacementExporter = &numa_placement_exporter.NumaPlacementExporter{
			NodeSelector: map[string]string{"accelerator": "gpu"},
		}
		k8sClient := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(existing).Build()

		resource, err := KAIConfigForRunaiConfig(context.TODO(), k8sClient, defaultRunaiConfig())
		require.NoError(t, err)
		assert.Nil(t, resource.(*kaiv1.Config).Spec.NumaPlacementExporter)
	})

	t.Run("maps explicit custom scheduler-stack image overrides to KAI exactly", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		custom := func(name string) *runaicommon.Image {
			return &runaicommon.Image{
				Registry: ptr.To("registry.example.com/team"),
				Name:     ptr.To(name), Tag: ptr.To("kai-compatible"), PullPolicy: v1.PullNever,
			}
		}
		runaiConfig.Spec.RunAIScheduler.Image = custom("scheduler-custom")
		runaiConfig.Spec.Binder.Image = custom("binder-custom")
		runaiConfig.Spec.Binder.ResourceReservation = &binder.ResourceReservation{Image: custom("reservation-custom")}
		runaiConfig.Spec.PodGrouper.Image = custom("podgrouper-custom")
		runaiConfig.Spec.PodGroupController.Image = custom("podgroupcontroller-custom")
		runaiConfig.Spec.QueueController.Image = custom("queuecontroller-custom")
		runaiConfig.Spec.NodeScaleAdjuster.Image = custom("nodescaleadjuster-custom")
		runaiConfig.Spec.NodeScaleAdjuster.ScalingPodImage = custom("scalingpod-custom")
		// Re-run the same defaulting path used by reconciliation after images
		// have been provided by the user.
		runaiConfig.SetDefaultsWhereNeeded()

		config := buildKAIConfig(t, runaiConfig)
		images := map[string]*kaicommon.Image{
			"scheduler-custom":          config.Spec.Scheduler.Service.Image,
			"binder-custom":             config.Spec.Binder.Service.Image,
			"reservation-custom":        config.Spec.Binder.ResourceReservation.Image,
			"podgrouper-custom":         config.Spec.PodGrouper.Service.Image,
			"podgroupcontroller-custom": config.Spec.PodGroupController.Service.Image,
			"queuecontroller-custom":    config.Spec.QueueController.Service.Image,
			"nodescaleadjuster-custom":  config.Spec.NodeScaleAdjuster.Service.Image,
			"scalingpod-custom":         config.Spec.NodeScaleAdjuster.Args.ScalingPodImage,
		}
		for name, image := range images {
			require.NotNil(t, image)
			assert.Equal(t, ptr.To("registry.example.com/team"), image.Repository)
			assert.Equal(t, ptr.To(name), image.Name)
			assert.Equal(t, ptr.To("kai-compatible"), image.Tag)
			assert.Equal(t, ptr.To(v1.PullNever), image.PullPolicy)
		}
	})

	t.Run("preserves partial image overrides without filling missing fields", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.RunAIScheduler.Image = &runaicommon.Image{Tag: ptr.To("custom-tag")}
		runaiConfig.SetDefaultsWhereNeeded()

		image := buildKAIConfig(t, runaiConfig).Spec.Scheduler.Service.Image
		require.NotNil(t, image)
		assert.Nil(t, image.Repository)
		assert.Nil(t, image.Name)
		assert.Equal(t, ptr.To("custom-tag"), image.Tag)
		assert.Nil(t, image.PullPolicy)
	})

	t.Run("carries a digest on the tag, since KAI's image has no digest field", func(t *testing.T) {
		digest := "sha256:" + strings.Repeat("b", 64)
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.RunAIScheduler.Image = &runaicommon.Image{
			Tag: ptr.To("custom-tag"), Digest: ptr.To(digest),
		}
		runaiConfig.SetDefaultsWhereNeeded()

		image := buildKAIConfig(t, runaiConfig).Spec.Scheduler.Service.Image
		require.NotNil(t, image)
		assert.Equal(t, ptr.To("custom-tag@"+digest), image.Tag)
	})

	// KAI renders repository/name:tag, so a digest alone must not become
	// repository/name:@sha256:..., which is not a valid reference.
	t.Run("gives a digest-only image a valid tag", func(t *testing.T) {
		digest := "sha256:" + strings.Repeat("d", 64)
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.RunAIScheduler.Image = &runaicommon.Image{Digest: ptr.To(digest)}
		runaiConfig.SetDefaultsWhereNeeded()

		image := buildKAIConfig(t, runaiConfig).Spec.Scheduler.Service.Image
		require.NotNil(t, image)
		assert.Equal(t, ptr.To(runaicommon.DigestOnlyTag+"@"+digest), image.Tag)
		assert.False(t, strings.HasPrefix(*image.Tag, "@"))
	})

	t.Run("preserves an explicit image even when it matches the former stock tuple", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.Internal.Global.ImageRegistry = "runai.example.com/stock"
		runaiConfig.Spec.Internal.Global.Version = "2.26.99"
		runaiConfig.Spec.RunAIScheduler.Image = &runaicommon.Image{
			Registry: ptr.To("runai.example.com/stock"), Name: ptr.To("runai-scheduler"),
			Tag: ptr.To("2.26.99"), PullPolicy: v1.PullAlways,
		}

		image := buildKAIConfig(t, runaiConfig).Spec.Scheduler.Service.Image
		require.NotNil(t, image)
		assert.Equal(t, ptr.To("runai.example.com/stock"), image.Repository)
		assert.Equal(t, ptr.To("runai-scheduler"), image.Name)
		assert.Equal(t, ptr.To("2.26.99"), image.Tag)
		assert.Equal(t, ptr.To(v1.PullAlways), image.PullPolicy)
	})

	t.Run("does not use the standalone RunAI admission controller as KAI admission configuration", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		require.NotNil(t, runaiConfig.Spec.AdmissionController.Image)
		runaiConfig.Spec.AdmissionController.Image = &runaicommon.Image{
			Registry: ptr.To("registry.example.com/runai"),
			Name:     ptr.To("runai-admission-custom"),
			Tag:      ptr.To("custom"),
		}

		admission := buildKAIConfig(t, runaiConfig).Spec.Admission
		require.NotNil(t, admission.Service)
		assert.Nil(t, admission.Service.Image)
		assert.Nil(t, admission.Service.Enabled)
		assert.Nil(t, admission.Service.Resources)
		assert.Nil(t, admission.Service.Affinity)
		assert.Nil(t, admission.Replicas)
	})

	t.Run("leaves component replicas unset so KAI derives them from the global value", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.Global.ReplicaCount = ptr.To(int32(3))
		runaiConfig.Spec.AdmissionController.Replicas = ptr.To(int32(2))
		config := buildKAIConfig(t, runaiConfig)
		assert.Equal(t, ptr.To(int32(3)), config.Spec.Global.ReplicaCount)
		assert.Nil(t, config.Spec.Scheduler.Replicas)
		assert.Nil(t, config.Spec.Binder.Replicas)
		assert.Nil(t, config.Spec.PodGrouper.Replicas)
		assert.Nil(t, config.Spec.QueueController.Replicas)
		assert.Nil(t, config.Spec.PodGroupController.Replicas)
		assert.Nil(t, config.Spec.Admission.Replicas)
	})

	t.Run("points KAI's dedicated namespaces at the RunAI namespaces", func(t *testing.T) {
		kaiConfig := buildKAIConfig(t, defaultRunaiConfig())
		require.NotNil(t, kaiConfig.Spec.NodeScaleAdjuster.Args)
		assert.Equal(t, ptr.To(runaiv1.ScaleAdjustNamespace), kaiConfig.Spec.NodeScaleAdjuster.Args.NodeScaleNamespace)
		require.NotNil(t, kaiConfig.Spec.Binder.ResourceReservation)
		assert.Equal(t, ptr.To(runaiv1.ReservationNamespace), kaiConfig.Spec.Binder.ResourceReservation.Namespace)
	})

	t.Run("sets the queue label key to the RunAI queue label", func(t *testing.T) {
		kaiConfig := buildKAIConfig(t, defaultRunaiConfig())
		assert.Equal(t, ptr.To(RunaiQueueLabel), kaiConfig.Spec.Global.QueueLabelKey)
	})

	t.Run("selects the CUDA-native fractions mode on a cluster that can do fractions", func(t *testing.T) {
		kaiConfig := buildKAIConfig(t, defaultRunaiConfig())
		assert.Equal(t, ptr.To(kaicommon.GpuSharingModeNvFractions), kaiConfig.Spec.Global.GpuSharingMode)
	})

	t.Run("sets the RunAI scheduler vocabulary on global, matching the engine adapter", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		// The chart delivers the control-plane pull secret through this list.
		runaiConfig.Spec.Internal.Global.AdditionalImagePullSecrets = []string{controlPlaneImagePullSecretName}
		kaiConfig := buildKAIConfig(t, runaiConfig)
		assert.Equal(t, ptr.To(RunaiScheduler), kaiConfig.Spec.Global.SchedulerName)
		assert.Equal(t, ptr.To(NodePoolNameLabel), kaiConfig.Spec.Global.NodePoolLabelKey)
		assert.Equal(t, ptr.To(false), kaiConfig.Spec.Global.RequireDefaultPodAntiAffinityTerm)
		// pull secrets come from the chart-configured list; deprecated singular field unset
		assert.Nil(t, kaiConfig.Spec.Global.ImagePullSecret) //nolint:staticcheck // asserts the deprecated singular field stays unset
		assert.Contains(t, kaiConfig.Spec.Global.ImagePullSecrets, controlPlaneImagePullSecretName)
	})

	// The chart puts KAI on -fips images for both "on" and "only", so this flag is
	// the only thing separating the two: without it "only" silently degrades to the
	// image default on every operator-managed KAI pod.
	t.Run("carries FIPS run-time strictness onto the CR", func(t *testing.T) {
		cases := []struct {
			name     string
			fipsMode string
			expected bool
		}{
			{"only", "only", true},
			{"on", "on", false},
			{"off", "off", false},
			{"unset", "", false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				runaiConfig := defaultRunaiConfig()
				runaiConfig.Spec.Internal.Global.FipsMode = tc.fipsMode

				assert.Equal(t, ptr.To(tc.expected), buildKAIConfig(t, runaiConfig).Spec.Global.FIPSOnly)
			})
		}
	})

	t.Run("sets reservation identity and admission/webhook fields like the engine adapter", func(t *testing.T) {
		kaiConfig := buildKAIConfig(t, defaultRunaiConfig())

		rr := kaiConfig.Spec.Binder.ResourceReservation
		assert.Equal(t, ptr.To(ResourceReservationServiceAccountName), rr.ServiceAccountName)
		assert.Equal(t, ptr.To(ResourceReservationAppLabelValue), rr.AppLabel)
		assert.Equal(t, ptr.To(""), rr.RuntimeClassName)

		adm := kaiConfig.Spec.Admission
		assert.Equal(t, ptr.To("engine-admission"), adm.ServiceName)
		assert.Nil(t, adm.GPUSharing)
		assert.Equal(t, ptr.To(true), adm.QueueLabelSelector)
		assert.Equal(t, ptr.To("validating-engine-admission"), adm.ValidatingWebhookConfigurationName)
		assert.Equal(t, ptr.To("mutating-engine-admission"), adm.MutatingWebhookConfigurationName)

		require.NotNil(t, kaiConfig.Spec.QueueController.Webhooks)
		assert.Equal(t, ptr.To("runai-queue-validation-"), kaiConfig.Spec.QueueController.Webhooks.WebhookConfigurationNamePrefix)
		require.NotNil(t, kaiConfig.Spec.PodGroupController.Webhooks)
		assert.Equal(t, ptr.To("runai-podgroup-validation-"), kaiConfig.Spec.PodGroupController.Webhooks.WebhookConfigurationNamePrefix)
		assert.Equal(t, ptr.To(true), kaiConfig.Spec.PodGroupController.Webhooks.EnableValidation)
	})

	t.Run("passes resources through 1:1 to the nested KAI service", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		binderResources := &binder.Resources{
			Requests: v1.ResourceList{v1.ResourceCPU: resource.MustParse("250m")},
			Limits:   v1.ResourceList{v1.ResourceMemory: resource.MustParse("512Mi")},
		}
		runaiConfig.Spec.Binder.Resources = binderResources

		kaiConfig := buildKAIConfig(t, runaiConfig)
		require.NotNil(t, kaiConfig.Spec.Binder.Service)
		require.NotNil(t, kaiConfig.Spec.Binder.Service.Resources)
		assert.Equal(t, (*v1.ResourceRequirements)(binderResources), (*v1.ResourceRequirements)(kaiConfig.Spec.Binder.Service.Resources))
	})

	t.Run("defaults prometheus persistent storage to false", func(t *testing.T) {
		kaiConfig := buildKAIConfig(t, defaultRunaiConfig())
		require.NotNil(t, kaiConfig.Spec.Prometheus.EnablePersistentStorage)
		assert.False(t, *kaiConfig.Spec.Prometheus.EnablePersistentStorage)
	})

	t.Run("propagates the scheduler GOGC value", func(t *testing.T) {
		runaiConfig := defaultRunaiConfig()
		runaiConfig.Spec.RunAIScheduler.GOGC = ptr.To(123)
		kaiConfig := buildKAIConfig(t, runaiConfig)
		assert.Equal(t, ptr.To(123), kaiConfig.Spec.Scheduler.GOGC)
	})
}

func TestConvertVPA(t *testing.T) {
	t.Run("returns nil for nil input", func(t *testing.T) {
		assert.Nil(t, convertVPA(nil))
	})

	t.Run("converts all fields", func(t *testing.T) {
		mode := vpav1.UpdateModeAuto
		vpa := &global.VPASpec{
			Enabled:      ptr.To(true),
			UpdatePolicy: &vpav1.PodUpdatePolicy{UpdateMode: &mode},
		}
		result := convertVPA(vpa)
		require.NotNil(t, result)
		assert.True(t, *result.Enabled)
		assert.Equal(t, vpav1.UpdateModeAuto, *result.UpdatePolicy.UpdateMode)
	})
}

func TestKAIConfigStatus(t *testing.T) {
	t.Run("reports NotReady when the kai-config is missing", func(t *testing.T) {
		require.NoError(t, kaiv1.AddToScheme(scheme.Scheme))
		k8sClient := fake.NewClientBuilder().WithScheme(scheme.Scheme).Build()

		status, err := KAIConfigStatus(context.TODO(), k8sClient, defaultRunaiConfig())
		require.NoError(t, err)
		assert.False(t, status.Ready)
	})

	t.Run("reports Ready when the kai-config has reached the Available condition", func(t *testing.T) {
		require.NoError(t, kaiv1.AddToScheme(scheme.Scheme))
		existing := &kaiv1.Config{
			ObjectMeta: metav1.ObjectMeta{Name: kaiConfigCRName, UID: "kai-config-uid"},
			Status: kaiv1.ConfigStatus{
				Conditions: []metav1.Condition{{
					Type:   string(kaiv1.ConditionTypeAvailable),
					Status: metav1.ConditionTrue,
				}},
			},
		}
		k8sClient := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(existing).Build()

		status, err := KAIConfigStatus(context.TODO(), k8sClient, defaultRunaiConfig())
		require.NoError(t, err)
		assert.True(t, status.Ready)
	})
}

// buildKAIConfig renders kai-config on a ClusterPolicy cluster: the fractioning API is installed and
// there is no GPUCluster.
func buildKAIConfig(t *testing.T, runaiConfig *runaiv1.RunaiConfig) *kaiv1.Config {
	t.Helper()
	return buildKAIConfigWith(
		t,
		gpuSharingTestClient(t, gpuAPIs{gpuClusterAPI: true, fractioningAPI: true, fractioningConfig: true}),
		runaiConfig)
}
