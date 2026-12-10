/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation

import (
	"bytes"
	"encoding/json"
	"net/url"
	"strings"
	"text/template"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

const (
	DefaultInstallerPlatform = "mac-arm"

	guidedVersionPlaceholder     = "<VERSION>"
	guidedBootstrapTokenPath     = "/path/to/bootstrap-token"
	guidedNgcTokenPath           = "/path/to/ngc-token"
	guidedDefaultControlPlaneUrl = "https://runai.example.com"
	guidedDefaultDomain          = "cluster.example.com"
)

type installerPlatform struct {
	label string
	asset string
}

var installerPlatforms = map[string]installerPlatform{
	"linux-x86": {label: "Linux, AMD64 (x86_64)", asset: "linux-amd64"},
	"linux-arm": {label: "Linux, ARM64", asset: "linux-arm64"},
	"mac-x86":   {label: "macOS, AMD64 (Intel)", asset: "darwin-amd64"},
	"mac-arm":   {label: "macOS, ARM64 (Apple Silicon)", asset: "darwin-arm64"},
}

var guidedInstallationTemplate = template.Must(template.New("GuidedInstallationStr").Parse(`cat > cluster.yaml <<'EOF'
install:
  mode: runai_cluster_only
  connectivity: connected

externalConnection: # if you use another ingress controller, change accordingly
  type: ingress
  ingress:
    className: {{.IngressClass}}

cluster:
  enabled: true
  name: {{.Name}}
  version: {{.Version}}
  domain: {{.Domain}}
  controlPlaneUrl: {{.ControlPlaneUrl}}
  uid: {{.Uuid}}
  bootstrapTokenPath: {{.BootstrapTokenPath}}{{if .FipsMode}}
  customHelmValues:
    global:
      fipsMode: {{.FipsMode}}{{end}}

prerequisites:
  gpuOperator:
    mode: install
    #version: "<gpu-operator-version>"
    #customHelmValues: {driver: {}}
EOF
./runai-installer install --config cluster.yaml --ngc-token-path {{.NgcTokenPath}} --yes`))

var guidedInstallerDownloadTemplate = template.Must(template.New("GuidedInstallerDownloadStr").Parse(`# {{.Label}}
curl -Lo runai-installer https://github.com/dsx-ai-factory/run-ai/releases/download/{{.Version}}/runai-installer-{{.Asset}}
chmod +x runai-installer`))

type guidedInstallationData struct {
	IngressClass       string
	Name               string
	Version            string
	Domain             string
	ControlPlaneUrl    string
	Uuid               string
	BootstrapTokenPath string
	NgcTokenPath       string
	FipsMode           string
}

type guidedInstallerDownloadData struct {
	Label   string
	Version string
	Asset   string
}

func IsSupportedInstallerPlatform(platform string) bool {
	if platform == "" {
		return true
	}
	_, ok := installerPlatforms[platform]
	return ok
}

func (v *ClusterInstallServiceImpl) GetGuidedInstallationString(data *InstallationData) string {
	if !supportsGuidedInstallation(data.Version) {
		return ""
	}
	ingressClass := defaultIngressClass
	if data.LastLiveness != nil && data.IngressClass != nil && *data.IngressClass != "" {
		ingressClass = *data.IngressClass
	}
	fipsModeValue := ""
	if data.FipsMode != "" {
		fipsModeValue = quoteYamlString(data.FipsMode)
	}
	return render(guidedInstallationTemplate, guidedInstallationData{
		IngressClass:       yamlScalar(ingressClass),
		Name:               yamlScalar(data.ClusterName),
		Version:            yamlScalar(releaseTag(data)),
		Domain:             yamlScalar(clusterDomain(data.RemoteClusterUrl)),
		ControlPlaneUrl:    yamlScalar(controlPlaneUrl(data.Host)),
		Uuid:               yamlScalar(data.Uuid),
		BootstrapTokenPath: guidedBootstrapTokenPath,
		NgcTokenPath:       guidedNgcTokenPath,
		FipsMode:           fipsModeValue,
	})
}

func (v *ClusterInstallServiceImpl) GetGuidedInstallerDownloadString(data *InstallationData) string {
	platform := data.InstallerPlatform
	if platform == "" {
		platform = DefaultInstallerPlatform
	}
	installer, supportedPlatform := installerPlatforms[platform]
	if !supportedPlatform || !supportsGuidedInstallation(data.Version) {
		return ""
	}
	return render(guidedInstallerDownloadTemplate, guidedInstallerDownloadData{
		Label:   installer.label,
		Version: releaseTag(data),
		Asset:   installer.asset,
	})
}

func render(tmpl *template.Template, data any) string {
	var buf bytes.Buffer
	_ = tmpl.Execute(&buf, data)
	return buf.String()
}

var minGuidedInstallationVersion = semver.MustParse(minVersionForGuidedInstallation)

// Unparseable versions ("latest" constraints) and dev builds (0.x.y) count as the newest release.
func supportsGuidedInstallation(desiredVersion string) bool {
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

// yamlScalar quotes non-plain values so a newline cannot end the heredoc early.
func yamlScalar(value string) string {
	if isPlainYamlScalar(value) {
		return value
	}
	return quoteYamlString(value)
}

func quoteYamlString(value string) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return strings.TrimSuffix(buf.String(), "\n")
}

func isPlainYamlScalar(value string) bool {
	for i, r := range value {
		alphanumeric := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !alphanumeric && (i == 0 || !strings.ContainsRune("._:/-", r)) {
			return false
		}
	}
	var decoded any
	return value != "" && yaml.Unmarshal([]byte(value), &decoded) == nil && decoded == value
}
