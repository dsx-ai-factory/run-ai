/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/utils/ptr"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type serviceMonitorFixture struct {
	k8s         rclient.Client
	runaiConfig *runv1.RunaiConfig
	ctx         context.Context
}

func newServiceMonitorFixture(createServiceMonitors *bool) *serviceMonitorFixture {
	runaiConfig := &runv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "runai",
			Namespace: "runai",
		},
	}
	runaiConfig.SetDefaultsWhereNeeded()
	runaiConfig.Spec.Knative.CreateServiceMonitors = createServiceMonitors
	return &serviceMonitorFixture{
		k8s:         fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build(),
		runaiConfig: runaiConfig,
		ctx:         context.Background(),
	}
}

func TestServiceMonitors(t *testing.T) {
	t.Run("shouldCreateServiceMonitors", func(t *testing.T) {
		t.Run("when CreateServiceMonitors is enabled should return true", func(t *testing.T) {
			f := newServiceMonitorFixture(ptr.To(true))
			assert.True(t, shouldCreateServiceMonitors(f.runaiConfig))
		})

		t.Run("when CreateServiceMonitors is disabled should return false", func(t *testing.T) {
			f := newServiceMonitorFixture(ptr.To(false))
			assert.False(t, shouldCreateServiceMonitors(f.runaiConfig))
		})

		t.Run("when CreateServiceMonitors is nil should return false", func(t *testing.T) {
			f := newServiceMonitorFixture(nil)
			assert.False(t, shouldCreateServiceMonitors(f.runaiConfig))
		})
	})

	t.Run("ServiceMonitorResource", func(t *testing.T) {
		t.Run("when CreateServiceMonitors is enabled", func(t *testing.T) {
			t.Run("controller resource should be enabled and return a service monitor", func(t *testing.T) {
				f := newServiceMonitorFixture(ptr.To(true))
				resource := NewServiceMonitorResource("knative", f.k8s, f.runaiConfig, "controller")
				assert.True(t, resource.Enabled())
				assert.Equal(t, "knative", resource.OperandName())

				obj, err := resource.Object(f.ctx)
				require.NoError(t, err)
				require.NotNil(t, obj)

				sm := obj.(*monitoringv1.ServiceMonitor)
				assert.Equal(t, "knative-serving-controller", sm.Name)
				assert.Equal(t, "runai", sm.Namespace)
				assert.Equal(t, "controller", sm.Spec.Selector.MatchLabels["app"])
			})

			for _, app := range []string{"autoscaler", "activator", "webhook"} {
				t.Run(app+" resource should be enabled and return a service monitor", func(t *testing.T) {
					f := newServiceMonitorFixture(ptr.To(true))
					resource := NewServiceMonitorResource("knative", f.k8s, f.runaiConfig, app)
					assert.True(t, resource.Enabled())

					obj, err := resource.Object(f.ctx)
					require.NoError(t, err)

					sm := obj.(*monitoringv1.ServiceMonitor)
					assert.Equal(t, "knative-serving-"+app, sm.Name)
					assert.Equal(t, "runai", sm.Namespace)
					assert.Equal(t, app, sm.Spec.Selector.MatchLabels["app"])
				})
			}

			t.Run("status should return error when service monitor doesn't exist", func(t *testing.T) {
				f := newServiceMonitorFixture(ptr.To(true))
				resource := NewServiceMonitorResource("knative", f.k8s, f.runaiConfig, "controller")
				err := resource.Status(f.ctx)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "is missing")
			})
		})

		t.Run("when CreateServiceMonitors is disabled", func(t *testing.T) {
			for _, app := range []string{"controller", "autoscaler", "activator", "webhook"} {
				t.Run(app+" resource should be disabled", func(t *testing.T) {
					f := newServiceMonitorFixture(ptr.To(false))
					resource := NewServiceMonitorResource("knative", f.k8s, f.runaiConfig, app)
					assert.False(t, resource.Enabled())
				})
			}

			t.Run("should still return object even when disabled", func(t *testing.T) {
				f := newServiceMonitorFixture(ptr.To(false))
				resource := NewServiceMonitorResource("knative", f.k8s, f.runaiConfig, "controller")
				obj, err := resource.Object(f.ctx)
				require.NoError(t, err)
				require.NotNil(t, obj)

				sm := obj.(*monitoringv1.ServiceMonitor)
				assert.Equal(t, "knative-serving-controller", sm.Name)
			})
		})
	})
}
