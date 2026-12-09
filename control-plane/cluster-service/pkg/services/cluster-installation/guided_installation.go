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
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

const (
	DefaultInstallerPlatform = "linux-amd64"

	guidedVersionPlaceholder = "<VERSION>"
	guidedBootstrapTokenPath = "/path/to/bootstrap-token"
	guidedNgcTokenPath       = "/path/to/ngc-token"
	guidedDefaultDomain      = "cluster.example.com"
)

// installerPlatforms maps the supported platforms (the suffix of the installer release asset) to their label.
var installerPlatforms = map[string]string{
	"linux-amd64":  "Linux, AMD64 (x86_64)",
	"linux-arm64":  "Linux, ARM64",
	"darwin-amd64": "macOS, AMD64 (Intel)",
	"darwin-arm64": "macOS, ARM64 (Apple Silicon)",
}

// runai-installer takes the per-cluster values only through its --config file, so the command writes it first.
// The bootstrap token is not embedded: the config points to the file the admin saves it in.
var guidedInstallationTemplate, _ = template.New("GuidedInstallationStr").Parse(`cat > cluster.yaml <<'EOF'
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
  bootstrapTokenPath: {{.BootstrapTokenPath}}

prerequisites:
  gpuOperator:
    mode: install
    #version: "<gpu-operator-version>"
    #customHelmValues: {driver: {}}
EOF
./runai-installer install --config cluster.yaml --ngc-token-path {{.NgcTokenPath}} --yes`)

var guidedInstallerDownloadTemplate, _ = template.New("GuidedInstallerDownloadStr").Parse(`# {{.Label}}
curl -LO https://github.com/dsx-ai-factory/run-ai/releases/download/{{.Version}}/runai-installer-{{.Platform}}
chmod +x runai-installer-{{.Platform}}`)

type guidedInstallationData struct {
	IngressClass       string
	Name               string
	Version            string
	Domain             string
	ControlPlaneUrl    string
	Uuid               string
	BootstrapTokenPath string
	NgcTokenPath       string
}

type guidedInstallerDownloadData struct {
	Label    string
	Version  string
	Platform string
}

// IsSupportedInstallerPlatform reports whether platform names an installer release asset. The empty string is
// supported and means DefaultInstallerPlatform.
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
	return render(guidedInstallationTemplate, guidedInstallationData{
		IngressClass:       yamlScalar(ingressClass),
		Name:               yamlScalar(data.ClusterName),
		Version:            yamlScalar(data.Version),
		Domain:             yamlScalar(clusterDomain(data.RemoteClusterUrl)),
		ControlPlaneUrl:    yamlScalar(data.Host),
		Uuid:               yamlScalar(data.Uuid),
		BootstrapTokenPath: guidedBootstrapTokenPath,
		NgcTokenPath:       guidedNgcTokenPath,
	})
}

func (v *ClusterInstallServiceImpl) GetGuidedInstallerDownloadString(data *InstallationData) string {
	platform := data.InstallerPlatform
	if platform == "" {
		platform = DefaultInstallerPlatform
	}
	label, supportedPlatform := installerPlatforms[platform]
	if !supportedPlatform || !supportsGuidedInstallation(data.Version) {
		return ""
	}
	return render(guidedInstallerDownloadTemplate, guidedInstallerDownloadData{
		Label:    label,
		Version:  releaseTag(data.Version),
		Platform: platform,
	})
}

func render(tmpl *template.Template, data any) string {
	var buf bytes.Buffer
	_ = tmpl.Execute(&buf, data)
	return buf.String()
}

// supportsGuidedInstallation reports whether runai-installer can install the version. A version that cannot be
// parsed ("latest" constraints such as ">0.0.0-0") or a dev build (0.x.y) stands for the newest release.
func supportsGuidedInstallation(desiredVersion string) bool {
	minVer, err := semver.NewVersion(minVersionForGuidedInstallation)
	if err != nil {
		logging.Errorf("Failed to parse min version for guided installation: %s", err.Error())
		return false
	}

	ver, err := semver.NewVersion(desiredVersion)
	if err != nil {
		logging.Errorf("Failed to parse desired version: %s", err.Error())
		return true
	}

	return ver.Major() == 0 || ver.GreaterThan(minVer) || ver.Equal(minVer)
}

// releaseTag returns the version as an installer release tag. A "latest" constraint or a dev build cannot name a
// release, so the admin gets a placeholder to fill in.
func releaseTag(version string) string {
	if parsed, err := semver.NewVersion(version); err == nil && parsed.Major() != 0 {
		return version
	}
	return guidedVersionPlaceholder
}

func clusterDomain(clusterUrl string) string {
	parsed, err := url.Parse(clusterUrl)
	if err != nil || parsed.Hostname() == "" {
		return guidedDefaultDomain
	}
	return parsed.Hostname()
}

// yamlScalar quotes anything that is not a plain scalar, as a JSON string (valid YAML). Besides YAML indicators
// such as the ">" of a version constraint, this keeps a newline in a value from ending the heredoc early.
func yamlScalar(value string) string {
	if isPlainYamlScalar(value) {
		return value
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value) // encoding a string cannot fail
	return strings.TrimSuffix(buf.String(), "\n")
}

func isPlainYamlScalar(value string) bool {
	for i, r := range value {
		alphanumeric := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !alphanumeric && (i == 0 || !strings.ContainsRune("._:/-", r)) {
			return false
		}
	}
	return value != ""
}
