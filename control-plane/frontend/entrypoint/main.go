// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"
)

const (
	defaultIfInet6Path = "/proc/net/if_inet6"
	ipv6ConfPath       = "/nginx-run/pid/listen-ipv6.conf"
	ipv6ListenLine     = "listen [::]:8080;\n"
)

func canListenIPv6() bool {
	ln, err := net.Listen("tcp6", "[::]:0")
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func hasIPv6(ifInet6Path string, listenCheck func() bool) bool {
	// Check /proc/net/if_inet6 first: it is missing when ipv6.disable=1
	// and empty when net.ipv6.conf.all.disable_ipv6=1.
	data, err := os.ReadFile(ifInet6Path)
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return false
	}

	return listenCheck()
}

func writeIPv6Config(confPath string, ipv6 bool) error {
	var content []byte
	if ipv6 {
		content = []byte(ipv6ListenLine)
	}
	return os.WriteFile(confPath, content, 0o644)
}

func main() {
	ipv6 := hasIPv6(defaultIfInet6Path, canListenIPv6)
	if ipv6 {
		fmt.Fprintln(os.Stderr, "entrypoint: IPv6 detected, enabling listen [::]:8080")
	} else {
		fmt.Fprintln(os.Stderr, "entrypoint: IPv6 not detected, listening on IPv4 only")
	}

	if err := writeIPv6Config(ipv6ConfPath, ipv6); err != nil {
		fmt.Fprintf(os.Stderr, "entrypoint: failed to write %s: %v\n", ipv6ConfPath, err)
		os.Exit(1)
	}

	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"nginx", "-g", "daemon off;"}
	}

	bin, err := exec.LookPath(args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "entrypoint: failed to find %s: %v\n", args[0], err)
		os.Exit(1)
	}

	if err := syscall.Exec(bin, args, os.Environ()); err != nil {
		fmt.Fprintf(os.Stderr, "entrypoint: failed to exec %s: %v\n", bin, err)
		os.Exit(1)
	}
}
