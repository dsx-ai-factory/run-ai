/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package trainingoperator

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNonMPISchemes(t *testing.T) {
	for _, tc := range []struct {
		version string
		jax     bool
	}{
		{version: "v1.8.1"},
		{version: "v1.9.0-rc.1"},
		{version: "v1.9.0", jax: true},
		{version: "v1.9.4", jax: true},
		{version: "1.9.4", jax: true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			args, err := NonMPISchemes(tc.version)
			require.NoError(t, err)

			expected := []string{"--enable-scheme=tfjob", "--enable-scheme=pytorchjob", "--enable-scheme=xgboostjob"}
			if tc.jax {
				expected = append(expected, "--enable-scheme=jaxjob")
			}

			require.Equal(t, expected, args)
		})
	}
}

func TestNonMPISchemes_InvalidVersion(t *testing.T) {
	_, err := NonMPISchemes("invalid")
	require.ErrorContains(t, err, "parse training operator version")
}

func TestNonMPISchemesForImage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		image     string
		jax       bool
		wantError bool
	}{
		{name: "older upstream image", image: "ghcr.io/kubeflow/training-v1/training-operator:v1-04f9f13"},
		{name: "current upstream image", image: "ghcr.io/kubeflow/training-v1/training-operator:v1-93c5489", jax: true},
		{name: "mirrored image", image: "registry.example.test:5000/operator:v1-93c5489", jax: true},
		{name: "release tag", image: "registry.example.test/operator:v1.9.4", jax: true},
		{name: "missing tag", image: "registry.example.test/operator", wantError: true},
		{name: "unknown hash tag", image: "registry.example.test/operator:v1-unknown", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, err := NonMPISchemesForImage(tc.image)
			if tc.wantError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			if tc.jax {
				require.Contains(t, args, "--enable-scheme=jaxjob")
			} else {
				require.NotContains(t, args, "--enable-scheme=jaxjob")
			}
		})
	}
}
