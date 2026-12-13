/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation_test

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	clusterinstallation "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation/mocks"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = Describe("ClusterVersionList", func() {
	Context("getVersionList", func() {
		It("should return version list happy flow", func() {
			helmActions := mocks.NewHelmActions(GinkgoT())
			versionsList := clusterinstallation.VersionsList{{"2.18.0"}, {"2.18.22"}, {"2.15.33"}, {"2.13.44"}, {"2.13.55"}, {"2.19.22"}, {"2.20.22"}}
			helmActions.On("GetVersionListFromHelm", mock.Anything, mock.Anything).Return(versionsList, nil)
			service := clusterinstallation.NewClusterInstallService(helmActions)
			installationConfig := &config.Installation{
				HelmRegistryUrl: "test-url",
				Version:         "2.19.22",
				MinVersion:      "2.13",
				MaxVersion:      "",
				ExcludeVersions: []string{"2.15"},
			}
			versions, err := service.GetClusterSupportedVersions(context.Background(), installationConfig)

			// Assert
			Expect(err).To(BeNil())
			Expect(len(versions)).To(Equal(3))
		})
		It("should return current version empty url - airgapped", func() {
			helmActions := mocks.NewHelmActions(GinkgoT())
			service := clusterinstallation.NewClusterInstallService(helmActions)
			installationConfig := &config.Installation{
				HelmRegistryUrl: "",
				Version:         "2.19.22",
				MinVersion:      "2.13",
				MaxVersion:      "",
				ExcludeVersions: []string{"2.15"},
			}
			versions, err := service.GetClusterSupportedVersions(context.Background(), installationConfig)

			// Assert
			Expect(err).To(BeNil())
			Expect(len(versions)).To(Equal(1))
			Expect(versions["2.19"]).To(Equal("2.19.22"))
		})
		It("should return current version GetVersionListFromHelm returns an error", func() {
			helmActions := mocks.NewHelmActions(GinkgoT())
			helmActions.On("GetVersionListFromHelm", mock.Anything, mock.Anything).Return(nil, errors.New("error getting versions"))
			service := clusterinstallation.NewClusterInstallService(helmActions)
			installationConfig := &config.Installation{
				HelmRegistryUrl: "url",
				Version:         "2.19.22",
				MinVersion:      "2.13",
				MaxVersion:      "",
				ExcludeVersions: []string{"2.15"},
			}
			versions, err := service.GetClusterSupportedVersions(context.Background(), installationConfig)

			// Assert
			Expect(err).To(BeNil())
			Expect(len(versions)).To(Equal(1))
			Expect(versions["2.19"]).To(Equal("2.19.22"))
		})
	})

	Context("generateInstallationStr", func() {
		It("should generate a public NGC installation string without credentials", func() {
			// Arrange
			data := &clusterinstallation.InstallationData{
				RepoURL:          "https://helm.ngc.nvidia.com/nvidia/runai-oss",
				Host:             "test-url",
				BootstrapToken:   "test-secret",
				Uuid:             "test-uuid",
				RemoteClusterUrl: "test-cluster-url",
				Version:          "test-version",
			}

			expectedInstallationStr := `helm repo add runai https://helm.ngc.nvidia.com/nvidia/runai-oss --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="test-version" --create-namespace`

			helmActions := mocks.NewHelmActions(GinkgoT())
			versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
			actualInstallationStr := versionHandler.GetInstallationString(data)

			// Assert
			Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
		})

		It("should use the runai repository name regardless of the repository URL", func() {
			// Arrange
			data := &clusterinstallation.InstallationData{
				RepoURL:          "test-storage-staging-url",
				Host:             "test-url",
				BootstrapToken:   "test-secret",
				Uuid:             "test-uuid",
				RemoteClusterUrl: "test-cluster-url",
				Version:          ">0.0.0-0",
			}

			expectedInstallationStr := `helm repo add runai test-storage-staging-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version=">0.0.0-0" --create-namespace`
			helmActions := mocks.NewHelmActions(GinkgoT())
			versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
			actualInstallationStr := versionHandler.GetInstallationString(data)

			// Assert
			Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
		})
	})

	Context("helmRegistryUsername", func() {
		It("should include username and password placeholder when both are provided", func() {
			data := &clusterinstallation.InstallationData{
				RepoURL:              "test-storage-url",
				HelmRegistryUsername: "$oauthtoken",
				PasswordPlaceholder:  "<Registry password>",
				Host:                 "test-url",
				BootstrapToken:       "test-secret",
				Uuid:                 "test-uuid",
				RemoteClusterUrl:     "test-cluster-url",
				Version:              "2.24.0",
			}

			expectedInstallationStr := `helm repo add runai test-storage-url \
--username='$oauthtoken' --password='<Registry password>' --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

			helmActions := mocks.NewHelmActions(GinkgoT())
			versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
			actualInstallationStr := versionHandler.GetInstallationString(data)

			Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
		})

		It("should use custom password placeholder when provided", func() {
			data := &clusterinstallation.InstallationData{
				RepoURL:              "test-storage-url",
				HelmRegistryUsername: "$oauthtoken",
				PasswordPlaceholder:  "<NGC_API_KEY>",
				Host:                 "test-url",
				BootstrapToken:       "test-secret",
				Uuid:                 "test-uuid",
				RemoteClusterUrl:     "test-cluster-url",
				Version:              "2.24.0",
			}

			expectedInstallationStr := `helm repo add runai test-storage-url \
--username='$oauthtoken' --password='<NGC_API_KEY>' --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

			helmActions := mocks.NewHelmActions(GinkgoT())
			versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
			actualInstallationStr := versionHandler.GetInstallationString(data)

			Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
		})

		It("should not include username and password when username is empty", func() {
			data := &clusterinstallation.InstallationData{
				RepoURL:              "test-storage-url",
				HelmRegistryUsername: "",
				Host:                 "test-url",
				BootstrapToken:       "test-secret",
				Uuid:                 "test-uuid",
				RemoteClusterUrl:     "test-cluster-url",
				Version:              "2.24.0",
			}

			expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

			helmActions := mocks.NewHelmActions(GinkgoT())
			versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
			actualInstallationStr := versionHandler.GetInstallationString(data)

			Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
		})
	})

	Context("ingressClassFlag", func() {
		Context("new cluster installation", func() {
			It("should include haproxy ingress class for version 2.24.0", func() {
				// Arrange
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.24.0",
					LastLiveness:     nil,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should include haproxy ingress class for version greater than 2.24.0", func() {
				// Arrange
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.25.1",
					LastLiveness:     nil,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.25.1" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should not include ingress class flag for version less than 2.24.0", func() {
				// Arrange
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.23.0",
					LastLiveness:     nil,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.23.0" --create-namespace`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should not include ingress class flag for version 2.15.0 (less than 2.24.0)", func() {
				// Arrange
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.15.0",
					LastLiveness:     nil,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.15.0" --create-namespace`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})
		})

		Context("customCAFlag", func() {
			baseData := func(enabled bool) *clusterinstallation.InstallationData {
				return &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.24.0",
					CustomCAEnabled:  enabled,
				}
			}
			const prefix = `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

			It("should include the custom CA flag when the control plane uses a local CA", func() {
				svc := clusterinstallation.NewClusterInstallService(mocks.NewHelmActions(GinkgoT()))
				Expect(svc.GetInstallationString(baseData(true))).To(Equal(prefix + ` \
--set global.customCA.enabled=true`))
			})

			It("should not include the custom CA flag when the control plane has no local CA", func() {
				svc := clusterinstallation.NewClusterInstallService(mocks.NewHelmActions(GinkgoT()))
				Expect(svc.GetInstallationString(baseData(false))).To(Equal(prefix))
			})

			It("should place the custom CA flag after the fips mode flag", func() {
				data := baseData(true)
				data.FipsMode = "on"
				svc := clusterinstallation.NewClusterInstallService(mocks.NewHelmActions(GinkgoT()))
				Expect(svc.GetInstallationString(data)).To(Equal(prefix + ` \
--set global.fipsMode=on \
--set global.customCA.enabled=true`))
			})
		})

		Context("fipsModeFlag", func() {
			It("should include fips mode flag when fips mode is off", func() {
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.24.0",
					FipsMode:         "off",
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy \
--set global.fipsMode=off`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
				actualInstallationStr := versionHandler.GetInstallationString(data)

				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should include fips mode flag when fips mode is on", func() {
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.24.0",
					FipsMode:         "on",
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy \
--set global.fipsMode=on`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
				actualInstallationStr := versionHandler.GetInstallationString(data)

				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should include fips mode flag when fips mode is only", func() {
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.23.0",
					FipsMode:         "only",
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.23.0" --create-namespace \
--set global.fipsMode=only`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)
				actualInstallationStr := versionHandler.GetInstallationString(data)

				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})
		})

		Context("cluster upgrade", func() {
			It("should include reported ingress class when cluster reports specific ingress class", func() {
				// Arrange
				lastLiveness := time.Now()
				nginxIngressClass := "nginx"
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.24.0",
					LastLiveness:     &lastLiveness,
					IngressClass:     &nginxIngressClass,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=nginx`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should include haproxy when cluster reports haproxy ingress class", func() {
				// Arrange
				lastLiveness := time.Now()
				haproxyIngressClass := "haproxy"
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.23.0",
					LastLiveness:     &lastLiveness,
					IngressClass:     &haproxyIngressClass,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.23.0" --create-namespace \
--set clusterConfig.global.ingress.ingressClass=haproxy`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should not include ingress class flag when cluster does not report ingress class", func() {
				// Arrange
				lastLiveness := time.Now()
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.24.0",
					LastLiveness:     &lastLiveness,
					IngressClass:     nil,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.24.0" --create-namespace`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})

			It("should not include ingress class flag when cluster reports empty ingress class", func() {
				// Arrange
				lastLiveness := time.Now()
				emptyIngressClass := ""
				data := &clusterinstallation.InstallationData{
					RepoURL:          "test-storage-url",
					Host:             "test-url",
					BootstrapToken:   "test-secret",
					Uuid:             "test-uuid",
					RemoteClusterUrl: "test-cluster-url",
					Version:          "2.25.0",
					LastLiveness:     &lastLiveness,
					IngressClass:     &emptyIngressClass,
				}

				expectedInstallationStr := `helm repo add runai test-storage-url --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=test-url \
--set controlPlane.bootstrapToken=test-secret \
--set cluster.uid=test-uuid \
--set cluster.url=test-cluster-url --version="2.25.0" --create-namespace`

				helmActions := mocks.NewHelmActions(GinkgoT())
				versionHandler := clusterinstallation.NewClusterInstallService(helmActions)

				// Act
				actualInstallationStr := versionHandler.GetInstallationString(data)

				// Assert
				Expect(actualInstallationStr).To(Equal(expectedInstallationStr))
			})
		})
	})
})

var _ = Describe("GetGuidedInstallationString", func() {
	var service clusterinstallation.ClusterInstallService

	BeforeEach(func() {
		service = clusterinstallation.NewClusterInstallService(mocks.NewHelmActions(GinkgoT()))
	})

	It("fills in the per-cluster values and never embeds the bootstrap token", func() {
		data := &clusterinstallation.InstallationData{
			Version:          "3.1.0",
			ClusterName:      "my-cluster",
			Uuid:             "6b0f2c1e-1111-2222-3333-444455556666",
			Host:             "https://runai.example.com",
			RemoteClusterUrl: "https://cluster.example.com",
			BootstrapToken:   "secret-token",
		}

		result := service.GetGuidedInstallationString(data)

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
  bootstrapTokenPath: /path/to/bootstrap-token

prerequisites:
  gpuOperator:
    mode: install
EOF
./runai-installer install --config cluster.yaml --ngc-token-path /path/to/ngc-token --yes`))
		Expect(result).NotTo(ContainSubstring("secret-token"))
	})

	DescribeTable("version gate",
		func(version string, supported bool) {
			result := service.GetGuidedInstallationString(&clusterinstallation.InstallationData{Version: version})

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

	Context("GetGuidedInstallerDownloadString", func() {
		It("defaults to macOS ARM64 when no platform is requested", func() {
			result := service.GetGuidedInstallerDownloadString(&clusterinstallation.InstallationData{Version: "3.1.0"})

			Expect(result).To(Equal(`# macOS, ARM64 (Apple Silicon)
curl -Lo runai-installer https://github.com/dsx-ai-factory/run-ai/releases/download/3.1.0/runai-installer-darwin-arm64
chmod +x runai-installer`))
		})

		DescribeTable("renders only the requested platform",
			func(platform string, asset string, label string) {
				result := service.GetGuidedInstallerDownloadString(&clusterinstallation.InstallationData{Version: "3.1.0", InstallerPlatform: platform})

				Expect(result).To(Equal("# " + label + "\n" +
					"curl -Lo runai-installer https://github.com/dsx-ai-factory/run-ai/releases/download/3.1.0/runai-installer-" + asset + "\n" +
					"chmod +x runai-installer"))
			},
			Entry("linux-x86", "linux-x86", "linux-amd64", "Linux, AMD64 (x86_64)"),
			Entry("linux-arm", "linux-arm", "linux-arm64", "Linux, ARM64"),
			Entry("mac-x86", "mac-x86", "darwin-amd64", "macOS, AMD64 (Intel)"),
			Entry("mac-arm", "mac-arm", "darwin-arm64", "macOS, ARM64 (Apple Silicon)"),
		)

		It("recognizes supported platforms", func() {
			Expect(clusterinstallation.IsSupportedInstallerPlatform("")).To(BeTrue())
			Expect(clusterinstallation.IsSupportedInstallerPlatform("mac-arm")).To(BeTrue())
			Expect(clusterinstallation.IsSupportedInstallerPlatform("windows-x86")).To(BeFalse())
		})

		It("keeps a <VERSION> placeholder when the version is a 'latest' constraint", func() {
			result := service.GetGuidedInstallerDownloadString(&clusterinstallation.InstallationData{Version: ">0.0.0-0"})

			Expect(result).To(ContainSubstring("/releases/download/<VERSION>/runai-installer-darwin-arm64"))
		})

		It("is empty below 3.0", func() {
			Expect(service.GetGuidedInstallerDownloadString(&clusterinstallation.InstallationData{Version: "2.26.3"})).To(BeEmpty())
		})
	})

	It("leaves the FIPS values out when FIPS mode is off", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", FipsMode: "off"}

		Expect(service.GetGuidedInstallationString(data)).NotTo(ContainSubstring("fipsMode"))
	})

	It("quotes values that are not plain YAML scalars", func() {
		data := &clusterinstallation.InstallationData{
			Version:     ">0.0.0-0",
			ClusterName: "evil\nEOF\nrm -rf /",
		}

		result := service.GetGuidedInstallationString(data)

		Expect(result).To(ContainSubstring("  version: <VERSION>\n"))
		Expect(result).To(ContainSubstring(`  name: "evil\nEOF\nrm -rf /"`))
		Expect(strings.Count(result, "\nEOF\n")).To(Equal(1))
	})

	DescribeTable("quotes names that YAML would not read as a string",
		func(name string) {
			data := &clusterinstallation.InstallationData{Version: "3.1.0", ClusterName: name}

			Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring(`  name: "` + name + `"` + "\n"))
		},
		Entry("null", "null"),
		Entry("true", "true"),
		Entry("a number", "123"),
	)

	DescribeTable("renders the control plane as an https URL",
		func(host string, expected string) {
			data := &clusterinstallation.InstallationData{Version: "3.1.0", Host: host}

			Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring("  controlPlaneUrl: " + expected + "\n"))
		},
		Entry("bare host", "tenant.example.com", "https://tenant.example.com"),
		Entry("https URL", "https://tenant.example.com", "https://tenant.example.com"),
		Entry("no host", "", "https://runai.example.com"),
	)

	It("uses the ingress class reported by an installed cluster", func() {
		reported := "nginx"
		liveness := time.Now()
		data := &clusterinstallation.InstallationData{Version: "3.1.0", IngressClass: &reported, LastLiveness: &liveness}

		Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring("    className: nginx\n"))
	})

	DescribeTable("reads the domain from the cluster URL",
		func(clusterUrl string, expected string) {
			data := &clusterinstallation.InstallationData{Version: "3.1.0", RemoteClusterUrl: clusterUrl}

			Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring("  domain: " + expected + "\n"))
		},
		Entry("bare host", "tenant.example.com", "tenant.example.com"),
		Entry("https URL", "https://tenant.example.com", "tenant.example.com"),
	)

	It("writes the configured FIPS mode as a string", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", FipsMode: "only"}

		Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring("  bootstrapTokenPath: /path/to/bootstrap-token\n  customHelmValues:\n    global:\n      fipsMode: only\n"))
	})

	It("omits the FIPS block when no mode is configured", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0"}

		Expect(service.GetGuidedInstallationString(data)).NotTo(ContainSubstring("fipsMode"))
	})

	DescribeTable("resolves a non-concrete version to the control plane version",
		func(requested string, current string, expected string) {
			data := &clusterinstallation.InstallationData{Version: requested, CurrentVersion: current, InstallerPlatform: "linux-x86"}

			Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring("  version: " + expected + "\n"))
			Expect(service.GetGuidedInstallerDownloadString(data)).To(ContainSubstring("/download/" + expected + "/"))
		},
		Entry("latest constraint", ">0.0.0-0", "3.1.2", "3.1.2"),
		Entry("concrete version wins", "3.1.0", "3.1.2", "3.1.0"),
		Entry("current version is a dev build", ">0.0.0-0", "0.0.0-dev", "<VERSION>"),
		Entry("current version is unknown", ">0.0.0-0", "", "<VERSION>"),
	)

	It("falls back to a placeholder domain when the cluster URL has no host", func() {
		data := &clusterinstallation.InstallationData{Version: "3.1.0", RemoteClusterUrl: ""}

		Expect(service.GetGuidedInstallationString(data)).To(ContainSubstring("  domain: cluster.example.com\n"))
	})
})
