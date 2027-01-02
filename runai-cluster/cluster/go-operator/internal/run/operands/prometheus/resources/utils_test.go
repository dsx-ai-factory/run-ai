/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"testing"

	"github.com/openshift/cluster-monitoring-operator/pkg/manifests"
	"github.com/stretchr/testify/assert"
)

func TestUtilityFunctions(t *testing.T) {
	t.Run("verify itemExist function for remoteWrite", func(t *testing.T) {
		t.Run("should return true if the item exists in the list", func(t *testing.T) {
			remoteWrites := []manifests.RemoteWriteSpec{
				{
					URL:  "http://localhost:9090",
					Name: "test1",
				},
				{
					URL:  "http://localhost:9091",
					Name: "test2",
				},
			}
			remoteWrite := manifests.RemoteWriteSpec{
				URL:  "http://localhost:9090",
				Name: "test1",
			}
			exist, index := findRemoteWrite(remoteWrites, remoteWrite)
			assert.True(t, exist)
			assert.Equal(t, 0, index)
		})
		t.Run("should return false if the item does not exist in the list", func(t *testing.T) {
			remoteWrites := []manifests.RemoteWriteSpec{
				{
					URL:  "http://localhost:9090",
					Name: "test1",
				},
				{
					URL:  "http://localhost:9091",
					Name: "test2",
				},
			}
			remoteWrite := manifests.RemoteWriteSpec{
				URL:  "http://localhost:9092",
				Name: "test3",
			}
			exist, index := findRemoteWrite(remoteWrites, remoteWrite)
			assert.False(t, exist)
			assert.Equal(t, -1, index)
		})
	})
}
