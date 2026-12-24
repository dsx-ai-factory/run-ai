/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation_test

import (
	"context"
	"errors"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	clusterinstallation "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation/mocks"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

func instructions(svc clusterinstallation.ClusterInstallService, installationType api.ClusterInstallationTypeEnum, data *clusterinstallation.InstallationData) string {
	out, err := svc.GetInstallationString(installationType, data)
	Expect(err).NotTo(HaveOccurred())
	return out
}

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
})
