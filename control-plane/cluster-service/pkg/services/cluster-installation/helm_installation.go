/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation

import (
	"bytes"
	"text/template"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

const (
	runaiRepoIdentifier                 = "runai"
	minVersionForDisplayingIngressClass = "2.24.0"
)

var installationTemplate, _ = template.New("InstallationStr").Parse(`helm repo add {{.RepositoryName}} {{.RepoURL}}{{if .HelmRegistryUsername}} \
--username='{{.HelmRegistryUsername}}' --password='{{.PasswordPlaceholder}}'{{end}} --force-update
helm repo update
helm upgrade -i runai-cluster {{.RepositoryName }}/runai-cluster -n runai \
--set controlPlane.url={{.Host}} \
--set controlPlane.bootstrapToken={{.BootstrapToken}} \
--set cluster.uid={{.Uuid}} \
--set cluster.url={{.RemoteClusterUrl}} --version="{{.Version}}" --create-namespace{{.IngressClassFlag}}{{.FipsModeFlag}}{{.CustomCAFlag}}`)

// HelmInstaller renders the manual helm commands.
type HelmInstaller struct{}

func (h HelmInstaller) Render(data *InstallationData) string {
	data.RepositoryName = runaiRepoIdentifier
	data.IngressClassFlag = buildIngressClassFlag(data.IngressClass, data.LastLiveness, data.Version)
	data.FipsModeFlag = buildFipsModeFlag(data.FipsMode)
	data.CustomCAFlag = buildCustomCAFlag(data.CustomCAEnabled)
	var buf bytes.Buffer
	_ = installationTemplate.Execute(&buf, data)
	return buf.String()
}

func buildFipsModeFlag(fipsMode string) string {
	if fipsMode == "" {
		return ""
	}
	return " \\\n--set global.fipsMode=" + fipsMode
}

func buildCustomCAFlag(customCAEnabled bool) string {
	if !customCAEnabled {
		return ""
	}
	return " \\\n--set global.customCA.enabled=true"
}

func buildIngressClassFlag(reportedIngressClass *string, lastLiveness *time.Time, desiredVersion string) string {
	isClusterAlreadyInstalled := lastLiveness != nil

	if isClusterAlreadyInstalled {
		if reportedIngressClass != nil && *reportedIngressClass != "" {
			return " \\\n--set clusterConfig.global.ingress.ingressClass=" + *reportedIngressClass
		}
		return ""
	}

	if shouldAddIngressClassFlag(desiredVersion) {
		return " \\\n--set clusterConfig.global.ingress.ingressClass=" + defaultIngressClass
	}
	return ""
}

func shouldAddIngressClassFlag(desiredVersion string) bool {
	minVer, err := semver.NewVersion(minVersionForDisplayingIngressClass)
	if err != nil {
		logging.Errorf("Failed to parse min version for haproxy ingress class: %s", err.Error())
		return false
	}

	ver, err := semver.NewVersion(desiredVersion)
	if err != nil {
		logging.Errorf("Failed to parse desired version: %s", err.Error())
		return false
	}

	return ver.GreaterThan(minVer) || ver.Equal(minVer)
}
