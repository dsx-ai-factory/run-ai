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
