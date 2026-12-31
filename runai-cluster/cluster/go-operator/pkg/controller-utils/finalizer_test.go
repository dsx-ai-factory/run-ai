/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller_utils

import (
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestFinalizer(t *testing.T) {
	var (
		resource *runaiv1.RunaiConfig
	)

	beforeEach1 := func(t *testing.T) {
		resource = &runaiv1.RunaiConfig{}
	}

	t.Run("HasFinalizer()", func(t *testing.T) {
		t.Run("should return false when a finalizer is missing", func(t *testing.T) {
			beforeEach1(t)
			assert.False(t, HasFinalizer(resource, runaiv1.Finalizer))
		})

		t.Run("should return true when a finalizer exists", func(t *testing.T) {
			beforeEach1(t)
			resource.SetFinalizers([]string{runaiv1.Finalizer})
			assert.True(t, HasFinalizer(resource, runaiv1.Finalizer))
		})
	})

	t.Run("AddFinalizer()", func(t *testing.T) {
		t.Run("should add a finalizer", func(t *testing.T) {
			beforeEach1(t)
			assert.Empty(t, resource.GetFinalizers())
			AddFinalizer(resource, runaiv1.Finalizer)
			assert.Contains(t, resource.GetFinalizers(), runaiv1.Finalizer)
		})
	})

	t.Run("RemoveFinalizer()", func(t *testing.T) {
		t.Run("should remove a finalizer", func(t *testing.T) {
			beforeEach1(t)
			AddFinalizer(resource, runaiv1.Finalizer)
			RemoveFinalizer(resource, runaiv1.Finalizer)
			assert.Empty(t, resource.GetFinalizers())
		})
	})
}
