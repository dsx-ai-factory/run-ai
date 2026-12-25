// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasIPv6(t *testing.T) {
	t.Run("IPv6 present", func(t *testing.T) {
		ifInet6 := filepath.Join(t.TempDir(), "if_inet6")
		if err := os.WriteFile(ifInet6, []byte("00000000000000000000000000000001 01 80 10 80       lo\n"), 0o644); err != nil {
			t.Fatalf("failed to write temp if_inet6: %v", err)
		}

		if !hasIPv6(ifInet6, func() bool { return true }) {
			t.Fatal("expected hasIPv6 to return true when if_inet6 is non-empty and listen succeeds")
		}
	})

	t.Run("IPv6 absent - missing file", func(t *testing.T) {
		ifInet6 := filepath.Join(t.TempDir(), "missing_if_inet6")
		if hasIPv6(ifInet6, func() bool { return true }) {
			t.Fatal("expected hasIPv6 to return false when if_inet6 is missing")
		}
	})

	t.Run("IPv6 absent - empty file", func(t *testing.T) {
		ifInet6 := filepath.Join(t.TempDir(), "if_inet6")
		if err := os.WriteFile(ifInet6, []byte("   \n"), 0o644); err != nil {
			t.Fatalf("failed to write temp if_inet6: %v", err)
		}

		if hasIPv6(ifInet6, func() bool { return true }) {
			t.Fatal("expected hasIPv6 to return false when if_inet6 is empty")
		}
	})

	t.Run("IPv6 absent - listen fails", func(t *testing.T) {
		ifInet6 := filepath.Join(t.TempDir(), "if_inet6")
		if err := os.WriteFile(ifInet6, []byte("00000000000000000000000000000001 01 80 10 80       lo\n"), 0o644); err != nil {
			t.Fatalf("failed to write temp if_inet6: %v", err)
		}

		if hasIPv6(ifInet6, func() bool { return false }) {
			t.Fatal("expected hasIPv6 to return false when listenCheck fails")
		}
	})
}

func TestWriteIPv6Config(t *testing.T) {
	t.Run("writes listen directive when IPv6 enabled", func(t *testing.T) {
		confPath := filepath.Join(t.TempDir(), "listen-ipv6.conf")
		if err := writeIPv6Config(confPath, true); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got, err := os.ReadFile(confPath)
		if err != nil {
			t.Fatalf("failed to read config: %v", err)
		}
		if string(got) != ipv6ListenLine {
			t.Fatalf("got %q, want %q", string(got), ipv6ListenLine)
		}
	})

	t.Run("writes empty file when IPv6 disabled", func(t *testing.T) {
		confPath := filepath.Join(t.TempDir(), "listen-ipv6.conf")
		if err := writeIPv6Config(confPath, false); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		got, err := os.ReadFile(confPath)
		if err != nil {
			t.Fatalf("failed to read config: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("expected empty file, got %q", string(got))
		}
	})

	t.Run("returns error on unwritable path", func(t *testing.T) {
		confPath := filepath.Join(t.TempDir(), "nonexistent-dir", "listen-ipv6.conf")
		if err := writeIPv6Config(confPath, true); err == nil {
			t.Fatal("expected error when writing to unwritable/nonexistent path, got nil")
		}
	})
}
