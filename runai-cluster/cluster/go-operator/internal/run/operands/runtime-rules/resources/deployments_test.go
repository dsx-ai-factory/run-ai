/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	schemeinit "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestDeployment(t *testing.T) {
	t.Run("does not inject the cluster version", func(t *testing.T) {
		runaiConfig := utils.GetDefaultRunaiConfig()
		k8sClient := fake.NewClientBuilder().WithScheme(schemeinit.Scheme()).Build()

		object, err := NewDeploymentResource("runtime-rules", k8sClient, runaiConfig).Object(context.Background())
		require.NoError(t, err)

		deployment := object.(*appsv1.Deployment)
		require.Len(t, deployment.Spec.Template.Spec.Containers, 1)
		for _, env := range deployment.Spec.Template.Spec.Containers[0].Env {
			assert.NotEqual(t, "CLUSTER_VERSION", env.Name)
		}
	})
}
