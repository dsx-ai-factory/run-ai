/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"testing"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/consts"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/common/shared_data"
	prometheus "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/prometheus"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/prometheus/resources"
	. "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/tests/utils"
	v1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	prometheusv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/prometheus"
	runv1_internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
)

// newPrometheusFixture enables the Prometheus operand for the test and re-enables it afterwards.
func newPrometheusFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)

	t.Cleanup(func() {
		f.runaiConfig.Spec.Prometheus.Enabled = ptr.To[bool](true)
		EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
		PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)
	})

	f.runaiConfig.Spec.Prometheus.Enabled = ptr.To[bool](true)
	EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
	PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)

	return f
}

func TestPrometheusOperand(t *testing.T) {
	t.Run("OpenShift configuration", func(t *testing.T) {
		newOpenShiftFixture := func(t *testing.T) *fixture {
			t.Helper()
			f := newPrometheusFixture(t)

			ns := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: consts.OpenshiftMonitoringNamespace,
				},
			}

			t.Cleanup(func() {
				f.runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1_internal.KubernetesFlavorOpenShift
				EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
				PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)

				DeleteAndPollUntilDeleted(t, f.k8s, ns)
			})

			ExpectCreateResource(t, f.k8s, ns)

			f.runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1_internal.KubernetesFlavorOpenShift
			EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
			PollForTrueCondition(t, f.k8s, v1.ConditionTypeDeployed, f.runaiConfig)

			return f
		}

		t.Run("should update openshift cluster-monitoring configmap", func(t *testing.T) {
			f := newOpenShiftFixture(t)
			res, err := resources.NewConfigMap("prometheus", f.hybridClient(), f.runaiConfig).Object(f.apiCtx)
			require.NoError(t, err)

			cm := res.(*corev1.ConfigMap)

			assert.Contains(t, cm.Data["config.yaml"], "externalLabels")
		})
	})

	t.Run("Resources", func(t *testing.T) {
		t.Run("should have resources", func(t *testing.T) {
			f := newPrometheusFixture(t)
			operand := prometheus.Operand(f.hybridClient(), f.runaiConfig, shared_data.NewSharedData())
			assert.NotEmpty(t, operand.Resources())
		})

		t.Run("should create desired resources", func(t *testing.T) {
			f := newPrometheusFixture(t)
			operand := prometheus.Operand(f.hybridClient(), f.runaiConfig, shared_data.NewSharedData())

			for _, resource := range operand.Resources() {
				res, err := resource.Object(f.apiCtx)
				require.NoError(t, err)
				ExpectGetResource(t, f.k8s, res)
			}
		})

		t.Run("should re-create deleted resources", func(t *testing.T) {
			f := newPrometheusFixture(t)
			operand := prometheus.Operand(f.hybridClient(), f.runaiConfig, shared_data.NewSharedData())
			resources := operand.Resources()

			for _, resource := range resources {
				res, err := resource.Object(f.apiCtx)
				require.NoError(t, err)
				DeleteAndPollUntilDeleted(t, f.k8s, res)
			}

			EventuallyWithTimeout(t, func() bool {
				reCreated := true
				for _, resource := range resources {
					res, err := resource.Object(f.apiCtx)
					if err != nil || !ResourceExists(f.k8s, res) {
						reCreated = false
					}
				}

				return reCreated
			})
		})
	})

	t.Run("Modified resources", func(t *testing.T) {
		t.Run("should reconcile a modified Prometheus resource", func(t *testing.T) {
			f := newPrometheusFixture(t)
			f.runaiConfig.Spec.Prometheus.Spec.RemoteWrite = []monitoringv1.RemoteWriteSpec{
				{
					RemoteTimeout: ptr.To(monitoringv1.Duration("10s")),
				},
			}
			EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
			WaitForOperatorToObserve(t, f.hybridClient(), f.runaiConfig)

			res, err := resources.NewPrometheusResource("prometheus", f.hybridClient(), f.runaiConfig).Object(f.apiCtx)
			require.NoError(t, err)

			prom := res.(*monitoringv1.Prometheus)
			prom.Spec.RemoteWrite[0].RemoteTimeout = ptr.To(monitoringv1.Duration("0s"))
			EventuallyUpdateResource(t, f.k8s, prom)

			// The original compared the two pointers, which could never be equal; compare the values.
			EventuallyWithTimeout(t, func() bool {
				if GetResourceE(f.k8s, prom) != nil || len(prom.Spec.RemoteWrite) == 0 ||
					prom.Spec.RemoteWrite[0].RemoteTimeout == nil {
					return false
				}
				return *prom.Spec.RemoteWrite[0].RemoteTimeout == monitoringv1.Duration("10s")
			})
		})

		t.Run("should reconcile a modified PrometheusRule resource", func(t *testing.T) {
			f := newPrometheusFixture(t)
			f.runaiConfig.Spec.Prometheus.RuleGroups = prometheusv1.RuleGroups{
				{
					Name:  "real-name",
					Rules: []monitoringv1.Rule{},
				},
			}
			EventuallyUpdateResource(t, f.hybridClient(), f.runaiConfig)
			WaitForDeployedCondition(t, f.hybridClient(), f.runaiConfig)

			res, err := resources.NewPrometheusRuleResource("prometheus", f.hybridClient(), f.runaiConfig).Object(f.apiCtx)
			require.NoError(t, err)

			originalRule := res.(*monitoringv1.PrometheusRule)
			rule := originalRule.DeepCopy()

			rule.Spec.Groups[0].Name = "test"
			EventuallyUpdateResource(t, f.k8s, rule)
			WaitForDeployedCondition(t, f.k8s, GetTestingRunaiConfig(t, f.k8s))

			// As in the original spec, the assertion reads the freshly built resource (res), not the
			// refreshed copy.
			EventuallyWithTimeout(t, func() bool {
				if GetResourceE(f.k8s, rule) != nil {
					return false
				}
				return res.(*monitoringv1.PrometheusRule).Spec.Groups[0].Name == "real-name"
			})
		})
	})
}
