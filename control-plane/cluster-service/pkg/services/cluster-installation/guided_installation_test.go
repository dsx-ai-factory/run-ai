/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation_test

import (
	"strings"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	clusterinstallation "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation/mocks"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func guidedInstructions(svc clusterinstallation.ClusterInstallService, data *clusterinstallation.InstallationData) string {
	return instructions(svc, api.CLUSTERINSTALLATIONTYPEENUM_INSTALLER, data)
}

var _ = Describe("GuidedInstaller", func() {
	var service clusterinstallation.ClusterInstallService

	BeforeEach(func() {
		service = clusterinstallation.NewClusterInstallService(mocks.NewHelmActions(GinkgoT()))
	})

	It("fills in the per-cluster values and writes the bootstrap token into the config", func() {
		data := &clusterinstallation.InstallationData{
			Version:          "3.1.0",
			ClusterName:      "my-cluster",
			Uuid:             "6b0f2c1e-1111-2222-3333-444455556666",
			Host:             "https://runai.example.com",
			RemoteClusterUrl: "https://cluster.example.com",
			BootstrapToken:   "secret-token",
		}

		result := guidedInstructions(service, data)

		Expect(result).To(Equal(`cat > cluster.yaml <<'EOF'
install:
  mode: runai_cluster_only
  connectivity: connected

externalConnection:
  type: ingress
  ingress:
    className: haproxy

cluster:
  enabled: true
  name: my-cluster
  version: 3.1.0
  domain: cluster.example.com
  controlPlaneUrl: https://runai.example.com
  uid: 6b0f2c1e-1111-2222-3333-444455556666
  bootstrapToken: secret-token

prerequisites:
  gpuOperator:
    mode: install
EOF
./runai-installer install --config cluster.yaml --yes`))
	})

	DescribeTable("version gate",
		func(version string, supported bool) {
			result := guidedInstructions(service, &clusterinstallation.InstallationData{Version: version})

			if supported {
				Expect(result).To(ContainSubstring("./runai-installer install"))
			} else {
				Expect(result).To(BeEmpty())
			}
		},
		Entry("3.0.0 is supported", "3.0.0", true),
		Entry("3.0.9 is supported", "3.0.9", true),
		Entry("3.1.0 is supported", "3.1.0", true),
		Entry("3.1.4 is supported", "3.1.4", true),
		Entry("3.2.0 is supported", "3.2.0", true),
		Entry("4.0.0 is supported", "4.0.0", true),
		Entry("2.99.9 is not supported", "2.99.9", false),
		Entry("2.26.3 is not supported", "2.26.3", false),
		Entry("latest constraint is treated as newest", ">0.0.0-0", true),
		Entry("dev build is treated as newest", "0.0.0-latest", true),
		Entry("unparseable version is treated as newest", "not-a-version", true),
	)

	It("leaves the FIPS values out when FIPS mode is off", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", FipsMode: "off"}

		Expect(guidedInstructions(service, data)).NotTo(ContainSubstring("fipsMode"))
	})

	It("quotes values that are not plain YAML scalars", func() {
		data := &clusterinstallation.InstallationData{
			Version:     ">0.0.0-0",
			ClusterName: "evil\nEOF\nrm -rf /",
		}

		result := guidedInstructions(service, data)

		Expect(result).To(ContainSubstring("  version: <VERSION>\n"))
		Expect(result).To(ContainSubstring(`  name: "evil\nEOF\nrm -rf /"`))
		Expect(strings.Count(result, "\nEOF\n")).To(Equal(1))
	})

	DescribeTable("quotes names that YAML would not read as a string",
		func(name string) {
			data := &clusterinstallation.InstallationData{Version: "3.1.0", ClusterName: name}

			Expect(guidedInstructions(service, data)).To(ContainSubstring(`  name: "` + name + `"` + "\n"))
		},
		Entry("null", "null"),
		Entry("true", "true"),
		Entry("a number", "123"),
	)

	DescribeTable("renders the control plane as an https URL",
		func(host string, expected string) {
			data := &clusterinstallation.InstallationData{Version: "3.1.0", Host: host}

			Expect(guidedInstructions(service, data)).To(ContainSubstring("  controlPlaneUrl: " + expected + "\n"))
		},
		Entry("bare host", "tenant.example.com", "https://tenant.example.com"),
		Entry("https URL", "https://tenant.example.com", "https://tenant.example.com"),
		Entry("no host", "", "https://runai.example.com"),
	)

	It("uses the ingress class reported by an installed cluster", func() {
		reported := "nginx"
		liveness := time.Now()
		data := &clusterinstallation.InstallationData{Version: "3.1.0", IngressClass: &reported, LastLiveness: &liveness}

		Expect(guidedInstructions(service, data)).To(ContainSubstring("    className: nginx\n"))
	})

	It("uses the control plane ingress class for a cluster that has not reported one", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", ControlPlaneIngressClass: "nginx"}

		Expect(guidedInstructions(service, data)).To(ContainSubstring("    className: nginx\n"))
	})

	It("prefers the reported ingress class over the control plane one", func() {
		reported := "traefik"
		liveness := time.Now()
		data := &clusterinstallation.InstallationData{Version: "3.1.0", ControlPlaneIngressClass: "nginx", IngressClass: &reported, LastLiveness: &liveness}

		Expect(guidedInstructions(service, data)).To(ContainSubstring("    className: traefik\n"))
	})

	It("falls back to haproxy when no ingress class is known", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0"}

		Expect(guidedInstructions(service, data)).To(ContainSubstring("    className: haproxy\n"))
	})

	DescribeTable("reads the domain from the cluster URL",
		func(clusterUrl string, expected string) {
			data := &clusterinstallation.InstallationData{Version: "3.1.0", RemoteClusterUrl: clusterUrl}

			Expect(guidedInstructions(service, data)).To(ContainSubstring("  domain: " + expected + "\n"))
		},
		Entry("bare host", "tenant.example.com", "tenant.example.com"),
		Entry("https URL", "https://tenant.example.com", "tenant.example.com"),
	)

	It("writes the configured FIPS mode as a string", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", FipsMode: "only", BootstrapToken: "secret-token"}

		Expect(guidedInstructions(service, data)).To(ContainSubstring("  bootstrapToken: secret-token\n  customHelmValues:\n    global:\n      fipsMode: only\n"))
	})

	It("omits the FIPS block when no mode is configured", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0"}

		Expect(guidedInstructions(service, data)).NotTo(ContainSubstring("fipsMode"))
	})

	DescribeTable("resolves a non-concrete version to the control plane version",
		func(requested string, current string, expected string) {
			data := &clusterinstallation.InstallationData{Version: requested, CurrentVersion: current}

			Expect(guidedInstructions(service, data)).To(ContainSubstring("  version: " + expected + "\n"))
		},
		Entry("latest constraint", ">0.0.0-0", "3.1.2", "3.1.2"),
		Entry("concrete version wins", "3.1.0", "3.1.2", "3.1.0"),
		Entry("current version is a dev build", ">0.0.0-0", "0.0.0-dev", "<VERSION>"),
		Entry("current version is unknown", ">0.0.0-0", "", "<VERSION>"),
	)

	It("falls back to a placeholder domain when the cluster URL has no host", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", RemoteClusterUrl: ""}

		Expect(guidedInstructions(service, data)).To(ContainSubstring("  domain: cluster.example.com\n"))
	})
})
