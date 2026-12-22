/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

var _ = Describe("Triton", func() {
	var job *snapshotv1alpha1.SnapshotJob

	args := []string{"--model-repository=/models", "--allow-gpu-metrics=false"}
	// The ports Triton serves on, as its own manifests declare them.
	tritonPorts := []corev1.ContainerPort{
		{Name: "http", ContainerPort: 8000}, {Name: "grpc", ContainerPort: 8001}, {Name: "metrics", ContainerPort: 8002},
	}

	BeforeEach(func() {
		job = captureOf(corev1.Container{
			Name:  "main",
			Args:  args,
			Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8000}},
		})
	})

	enrich := func(port string) error {
		return Triton{}.EnrichCapture(job, map[string]string{SignalPortAnnotation: port})
	}

	DescribeTable("has Snapshot capture once Triton is ready, and call nothing to resume it",
		func(ports []corev1.ContainerPort, annotated string, want intstr.IntOrString) {
			job.Spec.PodTemplate.Spec.Containers[0].Ports = ports

			Expect(enrich(annotated)).To(Succeed())

			Expect(job.Spec.PodSnapshotTemplate.Containers).To(Equal(hooksOf(getOn(want, "/v2/health/ready"), nil)))
		},
		Entry("on the container's only port", []corev1.ContainerPort{{ContainerPort: 8000}}, "", intstr.FromInt32(8000)),
		Entry("on the port the workload names", tritonPorts, "8000", intstr.FromInt32(8000)),
		Entry("on the port the workload names by its name", tritonPorts, "http", intstr.FromString("http")),
	)

	It("adds no args", func() {
		Expect(enrich("")).To(Succeed())

		Expect(job.Spec.PodTemplate.Spec.Containers[0].Args).To(Equal(args))
	})

	DescribeTable("refuses a port Snapshot couldn't call, naming the annotation",
		func(ports []corev1.ContainerPort, annotated, want string) {
			job.Spec.PodTemplate.Spec.Containers[0].Ports = ports

			Expect(enrich(annotated)).To(MatchError(ContainSubstring(want)))
		},
		Entry("several declared and none named", tritonPorts, "", "set "+SignalPortAnnotation),
		Entry("none declared", nil, "", "set "+SignalPortAnnotation),
		Entry("a name the container doesn't declare", tritonPorts, "admin", SignalPortAnnotation+" must be"),
	)

	DescribeTable("accepts a Snapshot that calls HTTP routes",
		func(installedSnapshot string) {
			Expect(Triton{}.Validate(nil, installedSnapshot)).To(Succeed())
		},
		Entry("the first that does", "v0.3.0"),
		Entry("when the operator reports no version", ""),
	)

	It("refuses a Snapshot from before it called HTTP routes", func() {
		Expect(Triton{}.Validate(nil, "v0.2.0")).To(MatchError(
			"Triton profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"))
	})
})
