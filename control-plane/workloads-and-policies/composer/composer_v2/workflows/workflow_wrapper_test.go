// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package workflows

import (
	"net/http"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

const testWrapperImage = "registry.example.com/workflow-wrapper@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func workflowWrapperTestConfig() composer.ClusterStorageConfig {
	reported := clusterApi.ClusterReportedConfig{}
	reported.SetWorkflowWrapperImage(testWrapperImage)
	status := clusterApi.ClusterDisplayedStatus{}
	status.SetConfig(reported)
	cluster := clusterApi.DisplayedCluster{}
	cluster.Status.Set(&status)
	return composer.NewClusterStorageConfigFromCluster(&cluster)
}

// The workflow wrapper's output and the mounts that it rejects are covered by the input VS expected tests. These cover
// only the setter's boundary, which no workflow spec reaches.
var _ = Describe("workflow wrapper", func() {
	DescribeTable("rejects invalid setter targets without panicking", func(target any) {
		err := workflowWrapperToTemplate(&composer.WorkflowWrapperInfo{Image: testWrapperImage}, target, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusInternalServerError)))
	},
		Entry("nil", nil),
		Entry("typed nil template", (*wfv1.Template)(nil)),
		Entry("a PodSpec instead of an Argo template", &corev1.PodSpec{}),
		Entry("a template without a container", &wfv1.Template{}),
	)

	It("rejects missing wrapper info at the setter boundary", func() {
		err := workflowWrapperToTemplate(nil, &wfv1.Template{Container: &corev1.Container{}}, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusInternalServerError)))
	})
})
