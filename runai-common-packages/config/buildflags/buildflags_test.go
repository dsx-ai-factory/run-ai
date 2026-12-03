/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import "testing"

func TestUseMocks(t *testing.T) {
	original := useMocks
	t.Cleanup(func() { useMocks = original })

	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{"default release value", "false", false},
		{"enabled", "true", true},
		{"empty", "", false},
		{"garbage", "yes please", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMocks = tt.value
			if got := UseMocks(); got != tt.want {
				t.Fatalf("UseMocks() with %q = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

// A binary built without -ldflags must never use mocks.
func TestUseMocksDefaultsToFalse(t *testing.T) {
	if original := "false"; useMocks != original {
		t.Skipf("useMocks overridden at build time (%q)", useMocks)
	}
	if UseMocks() {
		t.Fatal("UseMocks() must be false by default")
	}
}
