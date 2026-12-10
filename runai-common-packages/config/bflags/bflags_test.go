/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package bflags

import (
	"maps"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want map[string]string
	}{
		{"no build values", "", map[string]string{}},
		{"one flag", "use_mocks=true", map[string]string{"use_mocks": "true"}},
		{"several flags", "use_mocks=true,edition=enterprise", map[string]string{"use_mocks": "true", "edition": "enterprise"}},
		{"empty value", "edition=", map[string]string{"edition": ""}},
		{"spaces are trimmed", " use_mocks = true ", map[string]string{"use_mocks": "true"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := &Parser{rawBuildFlags: tt.raw}
			got, err := parser.Parse()
			if err != nil {
				t.Fatalf("Parse %q: %v", tt.raw, err)
			}
			if !maps.Equal(got, tt.want) {
				t.Fatalf("Parse %q: got %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"entry without equals", "use_mocks", "malformed entry"},
		{"entry without key", "=true", "malformed entry"},
		{"blank raw", "   ", "malformed entry"},
		{"duplicate flag", "use_mocks=true,use_mocks=false", "set twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser := &Parser{rawBuildFlags: tt.raw}
			_, err := parser.Parse()
			if err == nil {
				t.Fatalf("Parse %q: want an error containing %q, got nil", tt.raw, tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Parse %q: error = %q, want it to contain %q", tt.raw, err, tt.want)
			}
		})
	}
}

func TestNewParserUsesRaw(t *testing.T) {
	if raw != "" {
		t.Skipf("raw overridden at build time (%q)", raw)
	}
	got, err := NewParser().Parse()
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("a binary built without -ldflags must have no build flags, got %v", got)
	}
}
