/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type LoadOrderConfig struct {
	Value   string `mapstructure:"value"`
	Secret  string `mapstructure:"secret" config:"secret"`
	Pinned  string `mapstructure:"pinned" config:"secret"`
	Edition string `mapstructure:"edition" config:"bflag"`
}

func (*LoadOrderConfig) SetDefaults() {}

func TestRegistryLoadOrder(t *testing.T) {
	previous := BuildFlags
	t.Cleanup(func() { BuildFlags = previous })
	BuildFlags = "edition:build"

	for _, tc := range []struct {
		name     string
		prefix   string
		register func(*registry, Configer) error
	}{
		{name: "Register", register: (*registry).Register},
		{name: "RegisterRoot", prefix: "load_order.", register: (*registry).RegisterRoot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRegistry()
			r.v.Set(tc.prefix+"value", "regular")
			r.v.Set(tc.prefix+"secret", "regular")
			r.secretV.Set(tc.prefix+"secret", "secret")
			r.secretV.Set(tc.prefix+"pinned", "secret")
			require.NoError(t, r.SetOverrides(&LoadOrderConfig{Pinned: "override", Edition: "override"}))

			require.NoError(t, tc.register(r, &LoadOrderConfig{}))
			want := &LoadOrderConfig{Value: "regular", Secret: "secret", Pinned: "override", Edition: "build"}
			assert.Equal(t, want, r.Get(&LoadOrderConfig{}))

			r.v.Set(tc.prefix+"value", "updated")
			r.secretV.Set(tc.prefix+"secret", "rotated")
			r.reloadRegistry()
			want.Value, want.Secret = "updated", "rotated"
			assert.Equal(t, want, r.Get(&LoadOrderConfig{}))
		})
	}
}
