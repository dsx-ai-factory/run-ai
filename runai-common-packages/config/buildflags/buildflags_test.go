/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import (
	"strings"
	"testing"
)

type flags struct {
	UseMocks bool   `mapstructure:"use_mocks" config:"buildflag"`
	Edition  string `mapstructure:"edition,omitempty" config:"buildflag"`
	Verbose  bool   `mapstructure:"verbose" config:"buildflag"`
	Runtime  string `mapstructure:"runtime"`
	Untagged bool
}

type nested struct {
	Inner    flags
	Ptr      *flags
	NilPtr   *flags
	Port     *int
	internal flags
}

func applierFor(rawBuildFlags string) Applier {
	return &buildFlagsApplier{rawBuildFlags: rawBuildFlags}
}

func defaultFlags() *flags {
	return &flags{Edition: "community", Verbose: true, Runtime: "default"}
}

func TestApply(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want flags
	}{
		{"no build values uses the defaults", "", flags{Edition: "community", Verbose: true}},
		{"bool enabled", "use_mocks=true", flags{UseMocks: true, Edition: "community", Verbose: true}},
		{"bool enabled with 1", "use_mocks=1", flags{UseMocks: true, Edition: "community", Verbose: true}},
		{"bool disabled over a true default", "verbose=false", flags{Edition: "community"}},
		{"string", "edition=enterprise", flags{Edition: "enterprise", Verbose: true}},
		{"empty string replaces the default", "edition=", flags{Verbose: true}},
		{"several flags", "use_mocks=true,edition=enterprise", flags{UseMocks: true, Edition: "enterprise", Verbose: true}},
		{"spaces are trimmed", " use_mocks = true ", flags{UseMocks: true, Edition: "community", Verbose: true}},
		{"a key no field claims is ignored", "other=1", flags{Edition: "community", Verbose: true}},
		{"a key of an untagged field is ignored", "runtime=built", flags{Edition: "community", Verbose: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := flags{}
			if err := applierFor(tt.raw).Apply(&conf, defaultFlags()); err != nil {
				t.Fatalf("Apply with %q: %v", tt.raw, err)
			}
			if conf != tt.want {
				t.Fatalf("Apply with %q: got %+v, want %+v", tt.raw, conf, tt.want)
			}
		})
	}
}

func TestApplyDropsWhatTheConfigHeld(t *testing.T) {
	conf := flags{UseMocks: true, Edition: "from-env", Verbose: false, Runtime: "from-env", Untagged: true}
	if err := applierFor("").Apply(&conf, defaultFlags()); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := flags{Edition: "community", Verbose: true, Runtime: "from-env", Untagged: true}
	if conf != want {
		t.Fatalf("got %+v, want %+v", conf, want)
	}
}

func TestApplyNestedStructs(t *testing.T) {
	conf := nested{
		Inner:    flags{UseMocks: true},
		Ptr:      &flags{UseMocks: true},
		internal: flags{UseMocks: true},
	}
	defaults := nested{Inner: *defaultFlags()}
	if err := applierFor("edition=enterprise").Apply(&conf, &defaults); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if want := (flags{Edition: "enterprise", Verbose: true}); conf.Inner != want {
		t.Fatalf("Inner: got %+v, want %+v", conf.Inner, want)
	}
	if want := (flags{Edition: "enterprise"}); *conf.Ptr != want {
		t.Fatalf("Ptr without a default: got %+v, want %+v", *conf.Ptr, want)
	}

	conf.Ptr = &flags{UseMocks: true}
	defaults.Ptr = defaultFlags()
	if err := applierFor("").Apply(&conf, &defaults); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if want := (flags{Edition: "community", Verbose: true}); *conf.Ptr != want {
		t.Fatalf("Ptr with a default: got %+v, want %+v", *conf.Ptr, want)
	}
	if conf.NilPtr != nil {
		t.Fatalf("NilPtr: got %+v, want nil", conf.NilPtr)
	}
	if !conf.internal.UseMocks {
		t.Fatal("an unexported field must be left alone")
	}
}

func TestApplyErrors(t *testing.T) {
	tests := []struct {
		name     string
		conf     any
		defaults any
		raw      string
		want     string
	}{
		{"invalid value", &flags{}, &flags{}, "use_mocks=maybe", `value of "use_mocks": "maybe" is not a boolean`},
		{"empty bool value", &flags{}, &flags{}, "use_mocks=", `"" is not a boolean`},
		{"entry without equals", &flags{}, &flags{}, "use_mocks", "malformed entry"},
		{"entry without key", &flags{}, &flags{}, "=true", "malformed entry"},
		{"blank raw", &flags{}, &flags{}, "   ", "malformed entry"},
		{"duplicate flag", &flags{}, &flags{}, "use_mocks=true,use_mocks=false", "set twice"},
		{"not a pointer", flags{}, &flags{}, "", "two pointers to the same struct type"},
		{"nil pointer", (*flags)(nil), &flags{}, "", "two pointers to the same struct type"},
		{"pointer to a non struct", new(bool), new(bool), "", "two pointers to the same struct type"},
		{"different types", &flags{}, &nested{}, "", "two pointers to the same struct type"},
		{"unsupported field type", &struct {
			Count int `mapstructure:"count" config:"buildflag"`
		}{}, &struct {
			Count int `mapstructure:"count" config:"buildflag"`
		}{}, "", "unsupported type int"},
		{"missing mapstructure tag", &struct {
			Flag bool `config:"buildflag"`
		}{}, &struct {
			Flag bool `config:"buildflag"`
		}{}, "", "needs a mapstructure tag"},
		{"error in a nested struct", &nested{}, &nested{}, "use_mocks=maybe", "is not a boolean"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := applierFor(tt.raw).Apply(tt.conf, tt.defaults)
			if err == nil {
				t.Fatalf("Apply with %q: want an error containing %q, got nil", tt.raw, tt.want)
			}
			if !strings.HasPrefix(err.Error(), "buildflags: ") {
				t.Fatalf("Apply with %q: error = %q, want the buildflags prefix", tt.raw, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Apply with %q: error = %q, want it to contain %q", tt.raw, err, tt.want)
			}
		})
	}
}

func TestApplyUsesRaw(t *testing.T) {
	if raw != "" {
		t.Skipf("raw overridden at build time (%q)", raw)
	}
	conf := flags{UseMocks: true}
	if err := NewApplier().Apply(&conf, &flags{}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if conf.UseMocks {
		t.Fatal("a binary built without -ldflags must never use mocks")
	}
}
