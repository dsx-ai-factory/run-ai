// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

// Command kit-helm-values reads the user-supplied values of a Helm release.
// The kits only need the read path for self-hosted credential discovery.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"helm.sh/helm/v4/pkg/action"
	"helm.sh/helm/v4/pkg/cli"
	_ "k8s.io/client-go/plugin/pkg/client/auth" // Register kubeconfig auth providers like the Helm CLI.
)

func run() error {
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: kit-helm-values RELEASE NAMESPACE")
	}
	settings := cli.New()
	settings.SetNamespace(os.Args[2])
	cfg := action.NewConfiguration()
	if err := cfg.Init(settings.RESTClientGetter(), settings.Namespace(), os.Getenv("HELM_DRIVER")); err != nil {
		return err
	}
	values, err := action.NewGetValues(cfg).Run(os.Args[1])
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(values)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
