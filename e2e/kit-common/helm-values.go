// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

// Command kit-helm-values reads release values for credential discovery
// and chart versions for the prerequisite checks.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"helm.sh/helm/v4/pkg/action"
	"helm.sh/helm/v4/pkg/chart"
	"helm.sh/helm/v4/pkg/cli"
	"helm.sh/helm/v4/pkg/release"
	_ "k8s.io/client-go/plugin/pkg/client/auth" // Register kubeconfig auth providers like the Helm CLI.
)

// listCharts returns only the two fields used by the preflight probe.
func listCharts(cfg *action.Configuration) error {
	list := action.NewList(cfg)
	list.AllNamespaces = true
	list.Limit = 256 // Match helm list -A.
	list.SetStateMask()
	releases, err := list.Run()
	if err != nil {
		return fmt.Errorf("list releases: %w", err)
	}
	type chartVersion struct {
		Chart      string `json:"chart"`
		AppVersion string `json:"app_version"`
	}
	versions := make([]chartVersion, 0, len(releases))
	for _, item := range releases {
		rel, err := release.NewAccessor(item)
		if err != nil {
			return fmt.Errorf("read release: %w", err)
		}
		ch, err := chart.NewAccessor(rel.Chart())
		if err != nil {
			return fmt.Errorf("read chart: %w", err)
		}
		meta := ch.MetadataAsMap()
		// MetadataAsMap uses Go field names, including for the optional AppVersion.
		version, _ := meta["Version"].(string)
		if version == "" {
			return fmt.Errorf("missing version for chart %q", ch.Name())
		}
		appVersion, _ := meta["AppVersion"].(string)
		versions = append(versions, chartVersion{Chart: ch.Name() + "-" + version, AppVersion: appVersion})
	}
	return json.NewEncoder(os.Stdout).Encode(versions)
}

func run() error {
	settings := cli.New()
	namespace := ""
	switch {
	case len(os.Args) == 2 && os.Args[1] == "--list":
		// An empty storage namespace lets Helm list across namespaces.
	case len(os.Args) == 3:
		settings.SetNamespace(os.Args[2])
		namespace = settings.Namespace()
	default:
		return fmt.Errorf("usage: kit-helm-values RELEASE NAMESPACE | --list")
	}
	cfg := action.NewConfiguration()
	if err := cfg.Init(settings.RESTClientGetter(), namespace, os.Getenv("HELM_DRIVER")); err != nil {
		return fmt.Errorf("initialize Helm: %w", err)
	}
	if len(os.Args) == 2 {
		return listCharts(cfg)
	}
	values, err := action.NewGetValues(cfg).Run(os.Args[1])
	if err != nil {
		return fmt.Errorf("read release values: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(values)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
