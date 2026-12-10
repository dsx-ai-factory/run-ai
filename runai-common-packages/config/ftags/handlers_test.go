/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"errors"
	"strings"
	"testing"
)

type secretNested struct {
	Token string `mapstructure:"token" config:"secret"`
	Host  string `mapstructure:"host"`
}

type secretConf struct {
	Password string `mapstructure:"password" config:"secret"`
	Name     string `mapstructure:"name"`
	Nested   secretNested
	Ptr      *secretNested
}

func (c *secretConf) SetDefaults() {
	c.Password = "default-password"
}

func TestSecretTagsWalkerClearsSecretFields(t *testing.T) {
	conf := &secretConf{
		Password: "from-env",
		Name:     "name",
		Nested:   secretNested{Token: "from-env", Host: "host"},
		Ptr:      &secretNested{Token: "from-env", Host: "host"},
	}

	if err := NewSecretTagsWalker[defaultsSetter]().Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if conf.Password != "" || conf.Nested.Token != "" || conf.Ptr.Token != "" {
		t.Errorf("secret fields must be cleared, even from their default: %+v, %+v", conf, conf.Ptr)
	}
	if conf.Name != "name" || conf.Nested.Host != "host" || conf.Ptr.Host != "host" {
		t.Errorf("fields that are not secrets must stay as they were: %+v, %+v", conf, conf.Ptr)
	}
}

type stubParser struct {
	flagValues map[string]string
	err        error
}

func (p *stubParser) Parse() (map[string]string, error) {
	return p.flagValues, p.err
}

type buildFlagNested struct {
	Edition string `mapstructure:"edition,omitempty" config:"bflag"`
}

type buildFlagConf struct {
	UseMocks     bool   `mapstructure:"use_mocks" config:"bflag"`
	Channel      string `mapstructure:"channel" config:"bflag"`
	Name         string `mapstructure:"name"`
	Nested       buildFlagNested
	Ptr          *buildFlagNested
	PtrNoDefault *buildFlagNested
}

func (c *buildFlagConf) SetDefaults() {
	c.Channel = "stable"
	c.Nested.Edition = "community"
	c.Ptr = &buildFlagNested{Edition: "community"}
}

func newBuildFlagWalker(flagValues map[string]string) *Walker[defaultsSetter] {
	return &Walker[defaultsSetter]{handler: &buildFlagHandler{parser: &stubParser{flagValues: flagValues}}}
}

func TestBuildFlagTagsWalkerSetsBuildValues(t *testing.T) {
	conf := &buildFlagConf{Name: "name"}
	walker := newBuildFlagWalker(map[string]string{"use_mocks": "true", "channel": "beta", "edition": "enterprise", "name": "ignored"})

	if err := walker.Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if !conf.UseMocks || conf.Channel != "beta" || conf.Nested.Edition != "enterprise" {
		t.Errorf("build values were not applied: %+v", conf)
	}
	if conf.Name != "name" {
		t.Errorf("a field without the bflag tag must not take a build value, got %q", conf.Name)
	}
}

func TestBuildFlagTagsWalkerFallsBackToDefaults(t *testing.T) {
	conf := &buildFlagConf{
		UseMocks:     true,
		Channel:      "from-env",
		Nested:       buildFlagNested{Edition: "from-env"},
		Ptr:          &buildFlagNested{Edition: "from-env"},
		PtrNoDefault: &buildFlagNested{Edition: "from-env"},
	}

	if err := newBuildFlagWalker(map[string]string{}).Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if conf.UseMocks || conf.Channel != "stable" || conf.Nested.Edition != "community" || conf.Ptr.Edition != "community" {
		t.Errorf("without a build value a bflag field must hold its default, whatever was there: %+v, %+v", conf, conf.Ptr)
	}
	if conf.PtrNoDefault.Edition != "" {
		t.Errorf("a bflag field under a pointer that has no default must be empty, got %q", conf.PtrNoDefault.Edition)
	}
}

func TestNewBuildFlagTagsWalkerWithoutBuildFlags(t *testing.T) {
	conf := &buildFlagConf{UseMocks: true, Channel: "from-env"}

	if err := NewBuildFlagTagsWalker[defaultsSetter]().Walk(conf); err != nil {
		t.Skipf("the test binary was linked with build flags: %v", err)
	}

	if conf.UseMocks || conf.Channel != "stable" {
		t.Errorf("a binary built without build flags must hold the defaults: %+v", conf)
	}
}

type missingKeyConf struct {
	UseMocks bool `config:"bflag"`
}

func (c *missingKeyConf) SetDefaults() {}

type unsupportedTypeConf struct {
	Replicas int `mapstructure:"replicas" config:"bflag"`
}

func (c *unsupportedTypeConf) SetDefaults() {}

type nestedErrorConf struct {
	Nested unsupportedTypeConf
}

func (c *nestedErrorConf) SetDefaults() {}

func TestBuildFlagTagsWalkerErrors(t *testing.T) {
	parseErr := errors.New("malformed entry")
	tests := []struct {
		name   string
		walker *Walker[defaultsSetter]
		conf   defaultsSetter
		want   string
	}{
		{"parser fails", &Walker[defaultsSetter]{handler: &buildFlagHandler{parser: &stubParser{err: parseErr}}}, &buildFlagConf{}, "ftags: build flags: malformed entry"},
		{"value is not a boolean", newBuildFlagWalker(map[string]string{"use_mocks": "yes"}), &buildFlagConf{}, `ftags: build flags: value of "use_mocks": "yes" is not a boolean`},
		{"no mapstructure tag", newBuildFlagWalker(nil), &missingKeyConf{}, "field UseMocks needs a mapstructure tag"},
		{"unsupported type", newBuildFlagWalker(nil), &unsupportedTypeConf{}, "field Replicas has unsupported type int"},
		{"unsupported type in a nested struct", newBuildFlagWalker(nil), &nestedErrorConf{}, "ftags: build flags: field Replicas has unsupported type int"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.walker.Walk(tt.conf)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Walk error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}
