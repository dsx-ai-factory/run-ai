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

var _ = Describe("workflow wrapper", func() {
	It("installs the cluster-reported image and preserves command arguments and nonconflicting mounts", func() {
		template := &wfv1.Template{Container: &corev1.Container{
			Command: []string{"sh", "-c"}, Args: []string{`printf '%s' "$1"`, "sh", "two words"},
			VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/runai/data"}},
		}}
		original := template.Container.DeepCopy()
		wc := NewWorkflowComposer("Workflow", "wf", "test", "runai-test", "tester", nil, composer.FieldsComposerOptions{}, nil).
			WithClusterStorageConfig(workflowWrapperTestConfig())
		Expect(wc.composeWrapper(template)()).To(BeNil())
		Expect(template.Container.Command).To(Equal([]string{wrapperPath}))
		Expect(template.Container.Args).To(Equal(append(append([]string{"--"}, original.Command...), original.Args...)))
		Expect(template.Container.VolumeMounts).To(ContainElement(original.VolumeMounts[0]))
		Expect(template.Container.VolumeMounts).To(ContainElement(corev1.VolumeMount{Name: wrapperVolume, MountPath: wrapperMountPath, ReadOnly: true}))
		Expect(template.Volumes).To(HaveLen(1))
		Expect(template.Volumes[0].EmptyDir).NotTo(BeNil())
		Expect(template.InitContainers).To(HaveLen(1))
		Expect(template.InitContainers[0].Image).To(Equal(testWrapperImage))
		Expect(template.InitContainers[0].Args).To(Equal([]string{"--install", wrapperPath, "--require-command-handover"}))
		Expect(*template.InitContainers[0].SecurityContext.RunAsUser).To(Equal(int64(0)))
	})

	DescribeTable("rejects missing reported images", func(config composer.ClusterStorageConfig) {
		wc := NewWorkflowComposer("Workflow", "wf", "test", "runai-test", "tester", nil, composer.FieldsComposerOptions{}, nil).
			WithClusterStorageConfig(config)
		err := wc.composeWrapper(&wfv1.Template{Container: &corev1.Container{}})()
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusServiceUnavailable)))
	},
		Entry("without cluster configuration", nil),
		Entry("without a cluster-reported image", composer.NewClusterStorageConfigFromCluster(nil)),
	)

	DescribeTable("rejects mounts that hide the wrapper", func(path string) {
		template := &wfv1.Template{Container: &corev1.Container{
			VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: path}},
		}}
		err := wrapperToTemplate(testWrapperImage, template, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
	}, Entry("the shared directory", "/runai"), Entry("the binary directory", "/runai/bin"),
		Entry("the binary", wrapperPath), Entry("a normalized conflicting path", "/runai/data/../bin"))
})
