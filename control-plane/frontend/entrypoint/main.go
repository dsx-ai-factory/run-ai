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

const ipv6ConfPath = "/nginx-run/listen-ipv6.conf"

func hasIPv6() bool {
	// Check /proc/net/if_inet6 first: it is missing when ipv6.disable=1
	// and empty when net.ipv6.conf.all.disable_ipv6=1.
	data, err := os.ReadFile("/proc/net/if_inet6")
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return false
	}

	ln, err := net.Listen("tcp6", "[::]:0")
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func main() {
	var content []byte
	if hasIPv6() {
		content = []byte("listen [::]:8080;\n")
	}

	if err := os.WriteFile(ipv6ConfPath, content, 0o644); err != nil {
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
