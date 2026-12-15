// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package workflows

import (
	"net/http"
	"slices"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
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
		exitCodeOptions := []string{"--complete", "1-2", "--reschedule", "5-7"}
		Expect(wc.fc.ComposeWorkflowWrapperImage(template, workflowWrapperImageToTemplate, exitCodeOptions)()).To(BeNil())
		Expect(template.Container.Command).To(Equal([]string{wrapperPath}))
		wrapperArgs := append(slices.Clone(exitCodeOptions), "--exit-markers-dir", wrapperMountPath, "--")
		Expect(template.Container.Args).To(Equal(append(append(wrapperArgs, original.Command...), original.Args...)))
		Expect(template.Outputs.Parameters).To(HaveLen(2))
		Expect(template.Outputs.Parameters[0].Name).To(Equal(exitCodeParameter))
		Expect(template.Outputs.Parameters[0].ValueFrom.Path).To(Equal(wrapperMountPath + "/exit-code"))
		Expect(template.Outputs.Parameters[0].ValueFrom.Default).NotTo(BeNil())
		Expect(template.Outputs.Parameters[1].Name).To(Equal(dontRescheduleParameter))
		Expect(template.Outputs.Parameters[1].ValueFrom.Path).To(Equal(wrapperMountPath + "/dont-reschedule"))
		Expect(template.Outputs.Parameters[1].ValueFrom.Default).To(BeNil())
		Expect(template.Container.VolumeMounts).To(ContainElement(original.VolumeMounts[0]))
		Expect(template.Container.VolumeMounts).To(ContainElement(corev1.VolumeMount{Name: wrapperVolume, MountPath: wrapperMountPath}))
		Expect(template.Volumes).To(HaveLen(1))
		Expect(template.Volumes[0].EmptyDir).NotTo(BeNil())
		Expect(template.InitContainers).To(HaveLen(1))
		Expect(template.InitContainers[0].Image).To(Equal(testWrapperImage))
		Expect(template.InitContainers[0].Args).To(Equal([]string{"--install", wrapperPath, "--require-command-handover"}))
		Expect(*template.InitContainers[0].SecurityContext.RunAsNonRoot).To(BeTrue())
		Expect(template.InitContainers[0].SecurityContext.RunAsUser).To(BeNil())
	})

	DescribeTable("rejects invalid setter targets without panicking", func(target any) {
		err := workflowWrapperImageToTemplate(convutils.Ref(testWrapperImage), target, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusInternalServerError)))
	},
		Entry("nil", nil),
		Entry("typed nil template", (*wfv1.Template)(nil)),
		Entry("a PodSpec instead of an Argo template", &corev1.PodSpec{}),
		Entry("a template without a container", &wfv1.Template{}),
	)

	It("rejects a missing image at the setter boundary", func() {
		err := workflowWrapperImageToTemplate(nil, &wfv1.Template{Container: &corev1.Container{}}, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusInternalServerError)))
	})

	It("rejects a cookie that isn't the wrapper's options", func() {
		err := workflowWrapperImageToTemplate(convutils.Ref(testWrapperImage), &wfv1.Template{Container: &corev1.Container{}}, "--complete")
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusInternalServerError)))
	})

	DescribeTable("rejects mounts that hide the wrapper", func(path string) {
		template := &wfv1.Template{Container: &corev1.Container{
			VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: path}},
		}}
		err := workflowWrapperImageToTemplate(convutils.Ref(testWrapperImage), template, nil)
		Expect(err).NotTo(BeNil())
		Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
	}, Entry("the shared directory", "/runai"), Entry("the binary directory", "/runai/bin"),
		Entry("the binary", wrapperPath), Entry("a normalized conflicting path", "/runai/data/../bin"))
})
