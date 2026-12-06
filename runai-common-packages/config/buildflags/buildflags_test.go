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

func loadRaw(t *testing.T, dst any, value string) error {
	t.Helper()
	original := raw
	t.Cleanup(func() { raw = original })
	raw = value
	return Load(dst)
}

func TestLoadBool(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    bool
		wantErr bool
	}{
		{"empty raw uses the default", "", false, false},
		{"blank raw uses the default", "   ", false, false},
		{"enabled", "use_mocks=true", true, false},
		{"enabled with 1", "use_mocks=1", true, false},
		{"disabled", "use_mocks=false", false, false},
		{"spaces are trimmed", " use_mocks = true ", true, false},
		{"empty value keeps the default", "use_mocks=", false, true},
		{"garbage keeps the default", "use_mocks=yes please", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var flags mockFlags
			err := loadRaw(t, &flags, tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Load with %q: error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if flags.UseMocks != tt.want {
				t.Fatalf("Load with %q: UseMocks = %v, want %v", tt.raw, flags.UseMocks, tt.want)
			}
		})
	}
}

func TestLoadMultipleFlags(t *testing.T) {
	var flags multiFlags
	if err := loadRaw(t, &flags, "use_mocks=true,edition=enterprise"); err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := multiFlags{UseMocks: true, Edition: "enterprise", Verbose: true}
	if flags != want {
		t.Fatalf("got %+v, want %+v", flags, want)
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	var flags multiFlags
	if err := loadRaw(t, &flags, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := multiFlags{Edition: "community", Verbose: true}
	if flags != want {
		t.Fatalf("got %+v, want %+v", flags, want)
	}
}

func TestLoadResetsTaggedFieldsOnly(t *testing.T) {
	flags := multiFlags{UseMocks: true, Edition: "stale", Verbose: false, NoDef: true, Untagged: true}
	if err := loadRaw(t, &flags, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := multiFlags{Edition: "community", Verbose: true, Untagged: true}
	if flags != want {
		t.Fatalf("got %+v, want %+v", flags, want)
	}
}

func TestLoadInvalidValueKeepsDefault(t *testing.T) {
	var flags multiFlags
	if err := loadRaw(t, &flags, "verbose=maybe,no_default=maybe"); err == nil {
		t.Fatal("want an error for unparsable values")
	}
	if !flags.Verbose {
		t.Fatal("Verbose must keep its default (true) when the value is invalid")
	}
	if flags.NoDef {
		t.Fatal("a flag without a default must stay false when the value is invalid")
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		dst  any
		raw  string
		want string
	}{
		{"unknown flag", &mockFlags{}, "use_mock=true", `unknown flag "use_mock"`},
		{"unknown flag next to a valid one", &mockFlags{}, "use_mocks=true,extra=1", `unknown flag "extra"`},
		{"entry without equals", &mockFlags{}, "use_mocks", "malformed entry"},
		{"entry without key", &mockFlags{}, "=true", "malformed entry"},
		{"duplicate flag", &mockFlags{}, "use_mocks=true,use_mocks=false", "set twice"},
		{"nil pointer", (*mockFlags)(nil), "", "non-nil pointer to a struct"},
		{"not a pointer", mockFlags{}, "", "non-nil pointer to a struct"},
		{"pointer to a non struct", new(bool), "", "non-nil pointer to a struct"},
		{"nil", nil, "", "non-nil pointer to a struct"},
		{"unsupported field type", &struct {
			Count int `buildflag:"count"`
		}{}, "", "unsupported type int"},
		{"unexported field", &struct {
			hidden bool `buildflag:"hidden"`
		}{}, "", "must be exported"},
		{"invalid default", &struct {
			Flag bool `buildflag:"flag" default:"nope"`
		}{}, "", "default of Flag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := loadRaw(t, tt.dst, tt.raw)
			if err == nil {
				t.Fatalf("Load with %q: want an error containing %q, got nil", tt.raw, tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Load with %q: error = %q, want it to contain %q", tt.raw, err, tt.want)
			}
		})
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	var flags multiFlags
	err := loadRaw(t, &flags, "verbose=maybe,nope=1")
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{`value of "verbose"`, `unknown flag "nope"`} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}
}

func TestRawDefaultsToEmpty(t *testing.T) {
	if raw != "" {
		t.Skipf("raw overridden at build time (%q)", raw)
	}
	var flags mockFlags
	if err := Load(&flags); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if flags.UseMocks {
		t.Fatal("a binary built without -ldflags must never use mocks")
	}
}
