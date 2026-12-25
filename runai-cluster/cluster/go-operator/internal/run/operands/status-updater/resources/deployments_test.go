/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	v1 "k8s.io/api/apps/v1"
	"k8s.io/utils/ptr"
)

func TestDeployment(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Status Updater Deployment")
}

var _ = Describe("Deployment", func() {

	var runaiConfig *runaiv1.RunaiConfig

	BeforeEach(func() {
		runaiConfig = utils.GetDefaultRunaiConfig()
	})

	DescribeTable("renders verbosity as a zap log level", func(verbosity int, level string) {
		runaiConfig.Spec.StatusUpdater.Args.Verbosity = ptr.To(verbosity)
		deployment := &v1.Deployment{}
		deploymentForRunaiConfig(runaiConfig, deployment)
		Expect(deployment.Spec.Template.Spec.Containers[0].Args).To(ContainElement("--zap-log-level=" + level))
	},
		Entry("info", 0, "info"),
		Entry("debug", -1, "debug"),
	)

	Context("Change Default Image", func() {

		deployment := &v1.Deployment{}

		It("update image and tag", func() {
			deploymentForRunaiConfig(runaiConfig, deployment)
			image := runaiConfig.Spec.StatusUpdater.Image
			Expect(deployment.Spec.Template.Spec.Containers[0].Image).To(Equal(image.Reference()))

			image.Tag = ptr.To("tag")
			image.Name = ptr.To("name")

			deploymentForRunaiConfig(runaiConfig, deployment)
			Expect(deployment.Spec.Template.Spec.Containers[0].Image).To(Equal(*image.Registry + "/name:tag"))
		})
	})
})
