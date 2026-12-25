/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation_test

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	clusterinstallation "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("NewInstallerFactory", func() {
	DescribeTable("returns the installer of the requested type",
		func(installationType api.ClusterInstallationTypeEnum, expected clusterinstallation.Installer) {
			installer, err := clusterinstallation.NewInstallerFactory(installationType)
			Expect(err).NotTo(HaveOccurred())
			Expect(installer).To(BeAssignableToTypeOf(expected))
		},
		Entry("helm", api.CLUSTERINSTALLATIONTYPEENUM_HELM, clusterinstallation.HelmInstaller{}),
		Entry("installer", api.CLUSTERINSTALLATIONTYPEENUM_INSTALLER, clusterinstallation.GuidedInstaller{}),
		Entry("empty defaults to helm", api.ClusterInstallationTypeEnum(""), clusterinstallation.HelmInstaller{}),
	)

	It("fails to render an unknown type through the service", func() {
		svc := clusterinstallation.NewClusterInstallService(nil)
		out, err := svc.GetInstallationString(api.ClusterInstallationTypeEnum("docker"), &clusterinstallation.InstallationData{})
		Expect(err).To(HaveOccurred())
		Expect(out).To(BeEmpty())
	})

	It("rejects an unknown type", func() {
		_, err := clusterinstallation.NewInstallerFactory(api.ClusterInstallationTypeEnum("docker"))
		Expect(err).To(HaveOccurred())
	})
})
