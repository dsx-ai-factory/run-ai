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

type TestBuildFlagConfig struct {
	UseMocks bool   `mapstructure:"use_mocks" config:"bflag"`
	Edition  string `mapstructure:"edition" config:"bflag"`
	TestVal1 string `mapstructure:"test_val1"`
}

func (t *TestBuildFlagConfig) SetDefaults() {
	t.Edition = "community"
	t.TestVal1 = "test"
}

type TestInvalidBuildFlagConfig struct {
	Count int `mapstructure:"count" config:"bflag"`
}

func (t *TestInvalidBuildFlagConfig) SetDefaults() {}

func assertBuildFlagsNotSet(t *testing.T, r *registry) *TestBuildFlagConfig {
	t.Helper()
	conf := r.Get(&TestBuildFlagConfig{}).(*TestBuildFlagConfig)
	assert.False(t, conf.UseMocks)
	assert.Empty(t, conf.Edition)
	return conf
}

func TestBuildFlag_WontLoadFromEnv(t *testing.T) {
	t.Setenv("USE_MOCKS", "true")
	t.Setenv("EDITION", "enterprise")
	t.Setenv("TEST_VAL1", "val")

	r := newRegistry()
	require.NoError(t, r.Register(&TestBuildFlagConfig{}))
	conf := assertBuildFlagsNotSet(t, r)
	assert.Equal(t, "val", conf.TestVal1)
}

func TestBuildFlag_WontLoadFromEnvOnRegisterRoot(t *testing.T) {
	t.Setenv("TEST_BUILD_FLAG_USE_MOCKS", "true")
	t.Setenv("TEST_BUILD_FLAG_EDITION", "enterprise")

	r := newRegistry()
	require.NoError(t, r.RegisterRoot(&TestBuildFlagConfig{}))
	assertBuildFlagsNotSet(t, r)
}

func TestBuildFlag_WontLoadFromConfigFile(t *testing.T) {
	f, err := createTempFile(`
use_mocks: true
edition: enterprise
test_val1: val
`)
	require.NoError(t, err)

	r := newRegistry()
	require.NoError(t, r.SetConfigFiles(f.Name()))
	require.NoError(t, r.Register(&TestBuildFlagConfig{}))
	conf := assertBuildFlagsNotSet(t, r)
	assert.Equal(t, "val", conf.TestVal1)
}

func TestBuildFlag_WontLoadFromSecretConfigFile(t *testing.T) {
	f, err := createTempFile(`
use_mocks: true
edition: enterprise
`)
	require.NoError(t, err)

	r := newRegistry()
	require.NoError(t, r.SetSecretConfigFile(f.Name()))
	require.NoError(t, r.Register(&TestBuildFlagConfig{}))
	assertBuildFlagsNotSet(t, r)
}

func TestBuildFlag_SetOverridesStoresTheGivenValues(t *testing.T) {
	r := newRegistry()
	require.NoError(t, r.Register(&TestBuildFlagConfig{}))
	assertBuildFlagsNotSet(t, r)

	require.NoError(t, r.SetOverrides(&TestBuildFlagConfig{UseMocks: true, Edition: "enterprise", TestVal1: "val"}))
	conf := r.Get(&TestBuildFlagConfig{}).(*TestBuildFlagConfig)
	assert.True(t, conf.UseMocks)
	assert.Equal(t, "enterprise", conf.Edition)
	assert.Equal(t, "val", conf.TestVal1)
}

func TestBuildFlag_SetStoresTheGivenValues(t *testing.T) {
	r := newRegistry()
	require.NoError(t, r.Set(&TestBuildFlagConfig{UseMocks: true, Edition: "enterprise", TestVal1: "val"}))
	conf := r.Get(&TestBuildFlagConfig{}).(*TestBuildFlagConfig)
	assert.True(t, conf.UseMocks)
	assert.Equal(t, "enterprise", conf.Edition)
	assert.Equal(t, "val", conf.TestVal1)

	require.NoError(t, r.SetWithDefaults(&TestBuildFlagConfig{UseMocks: true, Edition: "enterprise"}))
	conf = r.Get(&TestBuildFlagConfig{}).(*TestBuildFlagConfig)
	assert.True(t, conf.UseMocks)
	assert.Equal(t, "enterprise", conf.Edition)
	assert.Equal(t, "test", conf.TestVal1)
}

func TestBuildFlag_InvalidFieldFailsRegistration(t *testing.T) {
	previous := BuildFlags
	t.Cleanup(func() { BuildFlags = previous })
	BuildFlags = "count=1"

	r := newRegistry()
	assert.ErrorContains(t, r.Register(&TestInvalidBuildFlagConfig{}), "unsupported type int")
	assert.ErrorContains(t, r.RegisterRoot(&TestInvalidBuildFlagConfig{}), "unsupported type int")
}

func TestBuildFlag_RegistryReadsBuildFlags(t *testing.T) {
	previous := BuildFlags
	t.Cleanup(func() { BuildFlags = previous })
	BuildFlags = "use_mocks=true,edition=enterprise"
	t.Setenv("USE_MOCKS", "false")
	t.Setenv("EDITION", "from-env")

	r := newRegistry()
	require.NoError(t, r.Register(&TestBuildFlagConfig{}))
	conf := r.Get(&TestBuildFlagConfig{}).(*TestBuildFlagConfig)
	assert.True(t, conf.UseMocks)
	assert.Equal(t, "enterprise", conf.Edition)
}

type stubBuildFlagTagsWalker struct {
	useMocks bool
	err      error
}

func (s *stubBuildFlagTagsWalker) Walk(c Configer) error {
	if conf, ok := c.(*TestBuildFlagConfig); ok {
		conf.UseMocks = s.useMocks
	}
	return s.err
}

func TestBuildFlag_RegistryUsesItsWalker(t *testing.T) {
	t.Setenv("USE_MOCKS", "false")

	r := newRegistry()
	r.buildFlagTagsWalker = &stubBuildFlagTagsWalker{useMocks: true}
	require.NoError(t, r.Register(&TestBuildFlagConfig{}))
	assert.True(t, r.Get(&TestBuildFlagConfig{}).(*TestBuildFlagConfig).UseMocks)

	r.buildFlagTagsWalker = &stubBuildFlagTagsWalker{err: assert.AnError}
	assert.ErrorIs(t, r.Register(&TestBuildFlagConfig{}), assert.AnError)
	assert.ErrorIs(t, r.RegisterRoot(&TestBuildFlagConfig{}), assert.AnError)
}
