/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package forward

import "testing"

func TestGetAddressUrl_IPv4Loopback(t *testing.T) {
	assertAddressUrl(t, "127.0.0.1", 8080, "127.0.0.1:8080")
}

func TestGetAddressUrl_Hostname(t *testing.T) {
	assertAddressUrl(t, "localhost", 18082, "localhost:18082")
}

func TestGetAddressUrl_IPv6Loopback(t *testing.T) {
	assertAddressUrl(t, "::1", 18082, "[::1]:18082")
}

func TestGetAddressUrl_IPv6Any(t *testing.T) {
	assertAddressUrl(t, "::", 80, "[::]:80")
}

func TestGetAddressUrl_BracketedIPv6Loopback(t *testing.T) {
	assertAddressUrl(t, "[::1]", 18082, "[::1]:18082")
}

func assertAddressUrl(t *testing.T, address string, port int32, want string) {
	t.Helper()
	if got := getAddressUrl(address, port); got != want {
		t.Fatalf("getAddressUrl(%q, %d) = %q, want %q", address, port, got, want)
	}
}
