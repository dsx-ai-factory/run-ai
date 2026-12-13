/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation

import (
	"bytes"
	_ "embed"
	"net/url"
	"strconv"
	"strings"
	"text/template"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

const (
	fipsModeOff                  = "off"
	guidedVersionPlaceholder     = "<VERSION>"
	guidedBootstrapTokenPath     = "./bootstrap-token"
	guidedNgcTokenPath           = "/path/to/ngc-token"
	guidedDefaultControlPlaneUrl = "https://runai.example.com"
	guidedDefaultDomain          = "cluster.example.com"
)

//go:embed templates/guided_installation.yaml.tmpl
var guidedInstallationText string

var guidedInstallationTemplate = template.Must(template.New("GuidedInstallationStr").Parse(strings.TrimSuffix(guidedInstallationText, "\n")))

type guidedInstallationData struct {
	IngressClass       string
	Name               string
	Version            string
	Domain             string
	ControlPlaneUrl    string
	Uuid               string
	BootstrapToken     string
	BootstrapTokenPath string
	NgcTokenPath       string
	FipsMode           string
}

func (v *ClusterInstallServiceImpl) GetGuidedInstallationString(data *InstallationData) string {
	if !SupportsGuidedInstallation(data.Version) {
		return ""
	}
	ingressClass := defaultIngressClass
	if data.LastLiveness != nil && data.IngressClass != nil && *data.IngressClass != "" {
		ingressClass = *data.IngressClass
	}
	fipsModeValue := ""
	if data.FipsMode != "" && data.FipsMode != fipsModeOff {
		fipsModeValue = yamlScalar(data.FipsMode)
	}
	return render(guidedInstallationTemplate, guidedInstallationData{
		IngressClass:       yamlScalar(ingressClass),
		Name:               yamlScalar(data.ClusterName),
		Version:            yamlScalar(releaseTag(data)),
		Domain:             yamlScalar(clusterDomain(data.RemoteClusterUrl)),
		ControlPlaneUrl:    yamlScalar(controlPlaneUrl(data.Host)),
		Uuid:               yamlScalar(data.Uuid),
		BootstrapToken:     data.BootstrapToken,
		BootstrapTokenPath: guidedBootstrapTokenPath,
		NgcTokenPath:       guidedNgcTokenPath,
		FipsMode:           fipsModeValue,
	})
}

func render(tmpl *template.Template, data any) string {
	var buf bytes.Buffer
	_ = tmpl.Execute(&buf, data)
	return buf.String()
}

var minGuidedInstallationVersion = semver.MustParse(MinVersionForGuidedInstallation)

// Unparseable versions ("latest" constraints) and dev builds (0.x.y) count as the newest release.
func SupportsGuidedInstallation(desiredVersion string) bool {
	ver, err := semver.NewVersion(desiredVersion)
	if err != nil {
		logging.Errorf("Failed to parse desired version: %s", err.Error())
		return true
	}

	return ver.Major() == 0 || !ver.LessThan(minGuidedInstallationVersion)
}

func releaseTag(data *InstallationData) string {
	for _, candidate := range []string{data.Version, data.CurrentVersion} {
		if parsed, err := semver.NewVersion(candidate); err == nil && parsed.Major() != 0 {
			return candidate
		}
	}
	return guidedVersionPlaceholder
}

func clusterDomain(clusterUrl string) string {
	if clusterUrl != "" && !strings.Contains(clusterUrl, "://") {
		clusterUrl = "https://" + clusterUrl
	}
	parsed, err := url.Parse(clusterUrl)
	if err != nil || parsed.Hostname() == "" {
		return guidedDefaultDomain
	}
	return parsed.Hostname()
}

func controlPlaneUrl(host string) string {
	if host == "" {
		return guidedDefaultControlPlaneUrl
	}
	if strings.HasPrefix(host, "https://") {
		return host
	}
	return "https://" + host
}

// yamlScalar renders value as a one-line YAML scalar. A newline is escaped so it cannot end the heredoc early.
func yamlScalar(value string) string {
	if strings.ContainsAny(value, "\r\n") {
		return strconv.Quote(value)
	}
	out, _ := yaml.Marshal(value)
	return strings.TrimSuffix(string(out), "\n")
}
