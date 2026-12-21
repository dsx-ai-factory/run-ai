// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"

	"helm.sh/helm/v4/pkg/cli"
	"k8s.io/client-go/rest"
)

func TestOIDCKubeconfig(t *testing.T) {
	const kubeconfig = `apiVersion: v1
kind: Config
current-context: test
contexts:
- name: test
  context:
    cluster: test
    user: test
clusters:
- name: test
  cluster:
    server: https://cluster.example.com
users:
- name: test
  user:
    auth-provider:
      name: oidc
      config:
        idp-issuer-url: https://issuer.example.com
        client-id: kit-test
`
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(kubeconfig), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", path)

	cfg, err := cli.New().RESTClientGetter().ToRESTConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthProvider == nil || cfg.AuthProvider.Name != "oidc" {
		t.Fatal("expected Helm to load the OIDC auth provider")
	}
	// Client-go looks up the provider when building the transport, before any network request.
	if _, err := rest.TransportFor(cfg); err != nil {
		t.Fatalf("create OIDC transport: %v", err)
	}
}
