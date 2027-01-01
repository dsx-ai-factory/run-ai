/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package auth

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

func TestNewJWKSVerifierDiscoveryDoesNotWaitForever(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			// Hold the accepted connection and send no bytes.
			time.Sleep(time.Minute)
			_ = conn.Close()
		}
	}()

	previousTimeout := openIDDiscoveryTimeout
	openIDDiscoveryTimeout = 200 * time.Millisecond
	t.Cleanup(func() { openIDDiscoveryTimeout = previousTimeout })

	done := make(chan error, 1)
	go func() {
		_, discoverErr := NewJWKSVerifier(context.Background(), JWKSVerifierConfig{
			IssuerURL: "http://" + ln.Addr().String(),
			Logger:    zerolog.Nop(),
		})
		done <- discoverErr
	}()

	select {
	case discoverErr := <-done:
		if discoverErr == nil {
			t.Fatal("expected OpenID discovery to fail")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OpenID discovery did not return")
	}
}
