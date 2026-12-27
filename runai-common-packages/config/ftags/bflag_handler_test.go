/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"maps"
	"strings"
	"testing"
)

type buildFlagNested struct {
	Edition string `mapstructure:"edition,omitempty" config:"bflag"`
}

type buildFlagConf struct {
	UseMocks bool   `mapstructure:"use_mocks" config:"bflag"`
	Channel  string `mapstructure:"channel" config:"bflag"`
	Name     string `mapstructure:"name"`
	Nested   buildFlagNested
	Ptr      *buildFlagNested
}

func newBuildFlagWalker(rawBuildFlags string) *Walker[any] {
	return NewBuildFlagTagsWalker[any](rawBuildFlags)
}

func TestBuildFlagTagsWalkerSetsBuildValues(t *testing.T) {
	conf := &buildFlagConf{Name: "name", Channel: "from-env", Ptr: &buildFlagNested{Edition: "from-env"}}
	walker := newBuildFlagWalker("use_mocks:true,channel:beta,edition:enterprise,name:ignored")

	if err := walker.Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if !conf.UseMocks || conf.Channel != "beta" || conf.Nested.Edition != "enterprise" || conf.Ptr.Edition != "enterprise" {
		t.Errorf("build values were not applied: %+v, %+v", conf, conf.Ptr)
	}
	if conf.Name != "name" {
		t.Errorf("a field without the bflag tag must not take a build value, got %q", conf.Name)
	}
}

func TestBuildFlagTagsWalkerClearsFieldsTheBuildDoesNotSet(t *testing.T) {
	conf := &buildFlagConf{
		UseMocks: true,
		Channel:  "from-env",
		Name:     "name",
		Nested:   buildFlagNested{Edition: "from-env"},
		Ptr:      &buildFlagNested{Edition: "from-env"},
	}

	if err := newBuildFlagWalker("").Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if conf.UseMocks || conf.Channel != "" || conf.Nested.Edition != "" || conf.Ptr.Edition != "" {
		t.Errorf("without a build value a bflag field must be empty, whatever was there: %+v, %+v", conf, conf.Ptr)
	}
	if conf.Name != "name" {
		t.Errorf("a field without the bflag tag must stay as it was, got %q", conf.Name)
	}
}

func TestBuildFlagTagsWalkerClearsFieldsMissingFromTheBuildFlags(t *testing.T) {
	conf := &buildFlagConf{Channel: "from-env"}

	if err := newBuildFlagWalker("use_mocks:true").Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if !conf.UseMocks || conf.Channel != "" {
		t.Errorf("a bflag field the build does not set must be empty: %+v", conf)
	}
}

func TestParseBuildFlags(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want map[string]string
	}{
		{"one flag", "use_mocks:true", map[string]string{"use_mocks": "true"}},
		{"several flags", "use_mocks:true,edition:enterprise", map[string]string{"use_mocks": "true", "edition": "enterprise"}},
		{"empty value", "edition:", map[string]string{"edition": ""}},
		{"spaces are trimmed", " use_mocks : true ", map[string]string{"use_mocks": "true"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBuildFlags(tt.raw)
			if err != nil {
				t.Fatalf("parseBuildFlags %q: %v", tt.raw, err)
			}
			if !maps.Equal(got, tt.want) {
				t.Fatalf("parseBuildFlags %q: got %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

type missingKeyConf struct {
	UseMocks bool `config:"bflag"`
}

type unsupportedTypeConf struct {
	Replicas int `mapstructure:"replicas" config:"bflag"`
}

type nestedErrorConf struct {
	Nested unsupportedTypeConf
}

func TestBuildFlagTagsWalkerErrors(t *testing.T) {
	tests := []struct {
		name   string
		walker *Walker[any]
		conf   any
		want   string
	}{
		{"entry without separator", newBuildFlagWalker("use_mocks"), &buildFlagConf{}, `build flags error: malformed entry "use_mocks"`},
		{"entry without key", newBuildFlagWalker(":true"), &buildFlagConf{}, "malformed entry"},
		{"blank flags", newBuildFlagWalker("   "), &buildFlagConf{}, "malformed entry"},
		{"flag set twice", newBuildFlagWalker("use_mocks:true,use_mocks:false"), &buildFlagConf{}, `flag "use_mocks" is set twice`},
		{"value is not a boolean", newBuildFlagWalker("use_mocks:yes"), &buildFlagConf{}, `build flags error: value of "use_mocks": "yes" is not a boolean`},
		{"no mapstructure tag", newBuildFlagWalker("edition:enterprise"), &missingKeyConf{}, "field UseMocks needs a mapstructure tag"},
		{"unsupported type", newBuildFlagWalker("edition:enterprise"), &unsupportedTypeConf{}, "field Replicas has unsupported type int"},
		{"unsupported type without build flags", newBuildFlagWalker(""), &unsupportedTypeConf{}, "field Replicas has unsupported type int"},
		{"no mapstructure tag without build flags", newBuildFlagWalker(""), &missingKeyConf{}, "field UseMocks needs a mapstructure tag"},
		{"unsupported type in a nested struct", newBuildFlagWalker("edition:enterprise"), &nestedErrorConf{}, "build flags error: field Replicas has unsupported type int"},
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
