/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"net/http"

	clustersApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func workflowWrapperConfig(image string) ClusterStorageConfig {
	reported := clustersApi.ClusterReportedConfig{}
	reported.SetWorkflowWrapperImage(image)
	return NewClusterStorageConfigFromCluster(ClusterWithConfig(reported))
}

var _ = Describe("ComposeWorkflowWrapper", func() {
	It("passes the reported image and the exit-code options to the setter", func() {
		image := "registry.example.com/workflow-wrapper@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		fc := &FieldsComposer{ClusterStorageConfig: workflowWrapperConfig(image)}
		exitCodeOptions := []string{"--complete", "1-2"}
		var received *WorkflowWrapperInfo
		setter := func(src *WorkflowWrapperInfo, _ any, _ any) *workloadsApi.Error {
			received = src
			return nil
		}
		Expect(fc.ComposeWorkflowWrapper(exitCodeOptions, nil, setter, nil)()).To(BeNil())
		Expect(received).To(Equal(&WorkflowWrapperInfo{Image: image, ExitCodeOptions: exitCodeOptions}))
	})

	DescribeTable("rejects missing cluster images before invoking the setter", func(config ClusterStorageConfig) {
		fc := &FieldsComposer{ClusterStorageConfig: config}
		called := false
		setter := func(_ *WorkflowWrapperInfo, _ any, _ any) *workloadsApi.Error {
			called = true
			return nil
		}
		err := fc.ComposeWorkflowWrapper(nil, nil, setter, nil)()
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusServiceUnavailable)))
		Expect(err.Message).To(Equal(ErrClusterValueMissing("workflowWrapperImage").Message))
		Expect(called).To(BeFalse())
	},
		Entry("without cluster configuration", nil),
		Entry("without a reported image", workflowWrapperConfig("")),
		Entry("with a blank reported image", workflowWrapperConfig(" \t")),
	)
})
