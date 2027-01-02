/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"fmt"
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/apps/v1"
	"k8s.io/utils/ptr"
)

func TestDeployment(t *testing.T) {
	t.Run("Change Default Image", func(t *testing.T) {
		t.Run("update image and tag", func(t *testing.T) {
			runaiConfig := utils.GetDefaultRunaiConfig()
			deployment := &v1.Deployment{}

			deploymentForRunaiConfig(runaiConfig, deployment)
			tag := runaiConfig.Spec.StatusUpdater.Image.Tag
			name := runaiConfig.Spec.StatusUpdater.Image.Name
			repository := runaiConfig.Spec.StatusUpdater.Image.Registry
			assert.Equal(t, fmt.Sprintf("%s/%s:%s", *repository, *name, *tag),
				deployment.Spec.Template.Spec.Containers[0].Image)

			runaiConfig.Spec.StatusUpdater.Image.Tag = ptr.To[string]("tag")
			runaiConfig.Spec.StatusUpdater.Image.Name = ptr.To[string]("name")

			deploymentForRunaiConfig(runaiConfig, deployment)
			assert.Equal(t, fmt.Sprintf("%s/name:tag", *repository), deployment.Spec.Template.Spec.Containers[0].Image)
		})
	})
}
