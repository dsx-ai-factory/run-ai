/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package login

import "testing"

func TestListenAddress_Hostname(t *testing.T) {
	assertListenAddress(t, "localhost", 43121, "localhost:43121")
}

func TestListenAddress_IPv4(t *testing.T) {
	assertListenAddress(t, "127.0.0.1", 43121, "127.0.0.1:43121")
}

func TestListenAddress_IPv6(t *testing.T) {
	assertListenAddress(t, "::1", 43121, "[::1]:43121")
}

func TestListenAddress_BracketedIPv6(t *testing.T) {
	assertListenAddress(t, "[::1]", 43121, "[::1]:43121")
}

func assertListenAddress(t *testing.T, host string, port int, want string) {
	t.Helper()
	if got := listenAddress(host, port); got != want {
		t.Fatalf("listenAddress(%q, %d) = %q, want %q", host, port, got, want)
	}
}
