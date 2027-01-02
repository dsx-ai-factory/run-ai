/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	runv1_internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	osv1 "github.com/openshift/api/route/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestResearcherServiceRoutes(t *testing.T) {
	t.Run("cluster api route", func(t *testing.T) {
		t.Run("should create researcher route when running in openshift", func(t *testing.T) {
			kubeClient := fake.NewClientBuilder().Build()
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1_internal.KubernetesFlavorOpenShift

			route := &osv1.Route{}
			err := initClusterApiRoute(context.Background(), kubeClient, route, runaiConfig)
			require.NoError(t, err)
			assert.NotNil(t, route)
		})

		t.Run("should propagate tls secret to researcher route", func(t *testing.T) {
			kubeClient := fake.NewClientBuilder().Build()
			runaiConfig := utils.GetDefaultRunaiConfig()
			runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1_internal.KubernetesFlavorOpenShift
			runaiConfig.Spec.ClusterApi.Route.TlsSecret = "tls-secret"

			err := kubeClient.Create(context.Background(), &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "tls-secret",
					Namespace: runaiConfig.Namespace,
				},
				Data: map[string][]byte{
					"tls.crt": []byte("tls-cert"),
					"tls.key": []byte("tls-key"),
				},
			})
			require.NoError(t, err)

			route := &osv1.Route{}
			err = initClusterApiRoute(context.Background(), kubeClient, route, runaiConfig)
			require.NoError(t, err)
			require.NotNil(t, route.Spec.TLS)
			assert.Equal(t, "tls-cert", route.Spec.TLS.Certificate)
			assert.Equal(t, "tls-key", route.Spec.TLS.Key)
		})
	})
}
