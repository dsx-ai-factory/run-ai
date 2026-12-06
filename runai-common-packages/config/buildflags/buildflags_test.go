/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import (
	"strings"
	"testing"
)

type mockFlags struct {
	UseMocks bool `buildflag:"use_mocks" default:"false"`
}

type multiFlags struct {
	UseMocks bool   `buildflag:"use_mocks" default:"false"`
	Edition  string `buildflag:"edition" default:"community"`
	Verbose  bool   `buildflag:"verbose" default:"true"`
	NoDef    bool   `buildflag:"no_default"`
	Untagged bool
}

func TestLoadBool(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    bool
		wantErr bool
	}{
		{"empty raw uses the default", "", false, false},
		{"enabled", "use_mocks=true", true, false},
		{"enabled with 1", "use_mocks=1", true, false},
		{"disabled", "use_mocks=false", false, false},
		{"spaces are trimmed", " use_mocks = true ", true, false},
		{"empty value is rejected", "use_mocks=", false, true},
		{"garbage is rejected", "use_mocks=yes please", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags, err := load[mockFlags](tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("load with %q: error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if flags.UseMocks != tt.want {
				t.Fatalf("load with %q: UseMocks = %v, want %v", tt.raw, flags.UseMocks, tt.want)
			}
		})
	}
}

func TestLoadMultipleFlags(t *testing.T) {
	flags, err := load[multiFlags]("use_mocks=true,edition=enterprise")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	want := multiFlags{UseMocks: true, Edition: "enterprise", Verbose: true}
	if flags != want {
		t.Fatalf("got %+v, want %+v", flags, want)
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	flags, err := load[multiFlags]("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	want := multiFlags{Edition: "community", Verbose: true}
	if flags != want {
		t.Fatalf("got %+v, want %+v", flags, want)
	}
}

func TestLoadReturnsZeroValueOnError(t *testing.T) {
	flags, err := load[multiFlags]("use_mocks=true,edition=enterprise,verbose=maybe")
	if err == nil {
		t.Fatal("want an error for an unparsable value")
	}
	if flags != (multiFlags{}) {
		t.Fatalf("got %+v, want the zero value", flags)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		load func(raw string) error
		raw  string
		want string
	}{
		{"unknown flag", loadErr[mockFlags], "use_mock=true", "unknown flags: use_mock"},
		{"unknown flags next to a valid one", loadErr[mockFlags], "use_mocks=true,zeta=1,extra=1", "unknown flags: extra, zeta"},
		{"invalid value", loadErr[mockFlags], "use_mocks=maybe", `value of "use_mocks": "maybe" is not a boolean`},
		{"entry without equals", loadErr[mockFlags], "use_mocks", "malformed entry"},
		{"entry without key", loadErr[mockFlags], "=true", "malformed entry"},
		{"blank raw", loadErr[mockFlags], "   ", "malformed entry"},
		{"duplicate flag", loadErr[mockFlags], "use_mocks=true,use_mocks=false", "set twice"},
		{"not a struct", loadErr[bool], "", "bool is not a struct"},
		{"pointer to a struct", loadErr[*mockFlags], "", "is not a struct"},
		{"unsupported field type", loadErr[struct {
			Count int `buildflag:"count"`
		}], "", "unsupported type int"},
		{"unexported field", loadErr[struct {
			hidden bool `buildflag:"hidden"`
		}], "", "must be exported"},
		{"invalid default", loadErr[struct {
			Flag bool `buildflag:"flag" default:"nope"`
		}], "", "default of Flag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.load(tt.raw)
			if err == nil {
				t.Fatalf("load with %q: want an error containing %q, got nil", tt.raw, tt.want)
			}
			if !strings.HasPrefix(err.Error(), "buildflags: ") {
				t.Fatalf("load with %q: error = %q, want the buildflags prefix", tt.raw, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("load with %q: error = %q, want it to contain %q", tt.raw, err, tt.want)
			}
		})
	}
}

func TestLoadUsesRaw(t *testing.T) {
	if raw != "" {
		t.Skipf("raw overridden at build time (%q)", raw)
	}
	flags, err := Load[mockFlags]()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if flags.UseMocks {
		t.Fatal("a binary built without -ldflags must never use mocks")
	}
}

func TestMustLoad(t *testing.T) {
	original := raw
	t.Cleanup(func() { raw = original })

	raw = "use_mocks=true"
	if flags := MustLoad[mockFlags](); !flags.UseMocks {
		t.Fatal("MustLoad must return the value set at build time")
	}
}

func TestMustLoadPanicsOnInvalidBuild(t *testing.T) {
	original := raw
	t.Cleanup(func() { raw = original })

	for _, value := range []string{"use_mocks=maybe", "use_mock=true"} {
		raw = value
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("MustLoad with %q must panic", value)
				}
			}()
			MustLoad[mockFlags]()
		}()
	}
}

func loadErr[T any](raw string) error {
	_, err := load[T](raw)
	return err
}
