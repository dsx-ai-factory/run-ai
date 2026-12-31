/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
)

func TestConfigMaps(t *testing.T) {
	t.Run("should return a configmap", func(t *testing.T) {
		k8s := fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
		runaiConfig := &runv1.RunaiConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "runai",
				Namespace: "runai",
			},
		}
		runaiConfig.SetDefaultsWhereNeeded()

		res, err := ConfigMapForRunaiConfig(context.Background(), k8s, runaiConfig)
		require.NoError(t, err)
		cm := res.(*v1.ConfigMap)
		require.NotNil(t, cm)
		assert.Len(t, cm.Annotations, 1)
	})
}
