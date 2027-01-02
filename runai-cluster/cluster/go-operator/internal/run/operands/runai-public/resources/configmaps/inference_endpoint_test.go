/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package configmaps

import (
	"context"
	"testing"

	kcfake "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client/fake"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v2"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestInferenceEndpointCapabilityPublication(t *testing.T) {
	t.Run("advertises the transport only when all participating operands are enabled", func(t *testing.T) {
		cases := []struct {
			name     string
			disabled string
		}{
			{"all enabled", ""},
			{"agent disabled", "agent"},
			{"anyworkload disabled", "anyworkload-controller"},
			{"endpoint controller disabled", "inference-endpoint-controller"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				disabled := tc.disabled
				config := getRunaiConfig()
				config.Spec.Agent.Enabled = ptr.To(disabled != "agent")
				config.Spec.AnyworkloadController.Enabled = ptr.To(disabled != "anyworkload-controller")
				config.Spec.InferenceEndpointController.Enabled = ptr.To(disabled != "inference-endpoint-controller")
				kbClient := createKubeClientMock(inferenceCapabilityDeployments(&config)...)
				kc := kcfake.New(kbClient, kbClient, createDynamicClient())
				obj, err := NewRunaiPublic("test", kc, config).Object(context.Background())
				require.NoError(t, err)
				var public struct {
					Configuration map[string]interface{} `yaml:"configuration"`
				}
				require.NoError(t, yaml.Unmarshal([]byte(obj.(*corev1.ConfigMap).Data["runai-public"]), &public))
				if disabled == "" {
					assert.Contains(t, public.Configuration, "inferenceEndpointSchemaVersion")
					assert.Equal(t, "v1", public.Configuration["inferenceEndpointSchemaVersion"])
				} else {
					assert.NotContains(t, public.Configuration, "inferenceEndpointSchemaVersion")
				}
			})
		}
	})

	t.Run("reads the agent from the local cluster and the controllers from the remote cluster", func(t *testing.T) {
		config := getRunaiConfig()
		config.Spec.Agent.Enabled = ptr.To(true)
		config.Spec.AnyworkloadController.Enabled = ptr.To(true)
		config.Spec.InferenceEndpointController.Enabled = ptr.To(true)
		objects := inferenceCapabilityDeployments(&config)
		localClient := createKubeClientMock(objects[0])
		remoteClient := createKubeClientMock(append([]client.Object{}, objects[1:]...)...)
		kc := kcfake.New(remoteClient, remoteClient, createDynamicClient())
		obj, err := NewRunaiPublic("test", kc, config).WithLocalClusterReader(localClient).Object(context.Background())
		require.NoError(t, err)
		var public struct {
			Configuration map[string]interface{} `yaml:"configuration"`
		}
		require.NoError(t, yaml.Unmarshal([]byte(obj.(*corev1.ConfigMap).Data["runai-public"]), &public))
		assert.Contains(t, public.Configuration, "inferenceEndpointSchemaVersion")
		assert.Equal(t, "v1", public.Configuration["inferenceEndpointSchemaVersion"])
	})

	t.Run("withholds capability until every desired component has rolled out", func(t *testing.T) {
		cases := []struct {
			name   string
			index  int
			change func(*appsv1.Deployment)
		}{
			{"Agent still uses the previous image", 0, func(d *appsv1.Deployment) { d.Spec.Template.Spec.Containers[0].Image = "old-agent:v0" }},
			{"Agent is available only through old pods", 0, func(d *appsv1.Deployment) { d.Status.UpdatedReplicas = 0 }},
			{"Anyworkload generation has not been observed", 1, func(d *appsv1.Deployment) { d.Status.ObservedGeneration-- }},
			{"Anyworkload still has an old replica", 1, func(d *appsv1.Deployment) { d.Status.Replicas++ }},
			{"endpoint controller is unavailable", 2, func(d *appsv1.Deployment) { d.Status.AvailableReplicas = 0 }},
			{"Agent scaled to zero", 0, func(d *appsv1.Deployment) {
				d.Spec.Replicas = ptr.To(int32(0))
				d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation}
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				config := getRunaiConfig()
				config.Spec.Agent.Enabled = ptr.To(true)
				config.Spec.AnyworkloadController.Enabled = ptr.To(true)
				config.Spec.InferenceEndpointController.Enabled = ptr.To(true)
				objects := inferenceCapabilityDeployments(&config)
				tc.change(objects[tc.index].(*appsv1.Deployment))
				kbClient := createKubeClientMock(objects...)
				kc := kcfake.New(kbClient, kbClient, createDynamicClient())
				obj, err := NewRunaiPublic("test", kc, config).Object(context.Background())
				require.NoError(t, err)
				var public struct {
					Configuration map[string]interface{} `yaml:"configuration"`
				}
				require.NoError(t, yaml.Unmarshal([]byte(obj.(*corev1.ConfigMap).Data["runai-public"]), &public))
				assert.NotContains(t, public.Configuration, "inferenceEndpointSchemaVersion")
			})
		}
	})
}

func inferenceCapabilityDeployments(config *runv1.RunaiConfig) []client.Object {
	objects := []client.Object{}
	for i, name := range []string{operands.RunaiAgentName, operands.RunaiAnyworkloadControllerName, operands.RunaiInferenceEndpointControllerName} {
		images := []*string{formatImageRef(config.Spec.Agent.Image), formatImageRef(config.Spec.AnyworkloadController.Image), formatImageRef(config.Spec.InferenceEndpointController.Image)}
		objects = append(objects, &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: config.Namespace, Generation: 2},
			Spec:       appsv1.DeploymentSpec{Replicas: ptr.To(int32(1)), Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: name, Image: *images[i]}}}}},
			Status: appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1, ReadyReplicas: 1,
				Conditions: []appsv1.DeploymentCondition{{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue}}},
		})
	}
	return append(objects, getTrainingOperatorCm())
}
