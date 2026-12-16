/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"strings"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

var _ = Describe("Custom", func() {
	var job *snapshotv1alpha1.SnapshotJob

	BeforeEach(func() {
		job = captureOf(corev1.Container{
			Name:  "main",
			Args:  []string{"--model", "llama"},
			Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8000}},
		})
	})

	enrich := func(ready, resume, captureArgs string) error {
		return Custom{}.Enrich(job, map[string]string{
			ReadyAnnotation: ready, ResumeAnnotation: resume, CaptureArgsAnnotation: captureArgs,
		})
	}

	port8000, port9000, named := intstr.FromInt32(8000), intstr.FromInt32(9000), intstr.FromString("http")

	DescribeTable("maps the workload's two signals one to one onto Snapshot's hooks",
		func(ready, resume string, want []snapshotv1alpha1.ContainerSnapshotConfig) {
			Expect(enrich(ready, resume, "")).To(Succeed())

			Expect(job.Spec.PodSnapshotTemplate.Containers).To(Equal(want))
		},
		Entry("vLLM's routes", "http:8000/checkpoint/status", "http:8000/checkpoint/restore",
			hooksOf(getOn(port8000, "/checkpoint/status"), postOn(port8000, "/checkpoint/restore"))),
		Entry("its own port and paths", "http:9000/ready-to-checkpoint", "http:9000/resume",
			hooksOf(getOn(port9000, "/ready-to-checkpoint"), postOn(port9000, "/resume"))),
		Entry("files at its own paths", "file:/tmp/ready-to-checkpoint", "file:/tmp/resume",
			hooksOf(readyFile("/tmp/ready-to-checkpoint"), resumeFile("/tmp/resume"))),
		Entry("a port by its name, and no path", "http:http", "http:http", hooksOf(getOn(named, ""), postOn(named, ""))),
		Entry("Snapshot's file for the readiness only", "file", "http:8000/resume", hooksOf(nil, postOn(port8000, "/resume"))),
		Entry("Snapshot's file for the resume only", "http:8000/ready", "file", hooksOf(getOn(port8000, "/ready"), nil)),
		Entry("no resume call", "http:8000/ready", "none", hooksOf(getOn(port8000, "/ready"), nil)),
		Entry("Snapshot's files for both", "file", "file", nil),
	)

	It("starts the capture pod's engine with the capture args", func() {
		Expect(enrich("file", "none", "--my-prepare-flag  --level 2")).To(Succeed())

		Expect(job.Spec.PodTemplate.Spec.Containers[0].Args).To(Equal(
			[]string{"--model", "llama", "--my-prepare-flag", "--level", "2"}))
	})

	It("adds no args of its own", func() {
		Expect(enrich("http:8000/checkpoint/status", "http:8000/checkpoint/restore", "")).To(Succeed())

		Expect(job.Spec.PodTemplate.Spec.Containers[0].Args).To(Equal([]string{"--model", "llama"}))
	})

	DescribeTable("refuses a port name the container doesn't declare, naming the annotation",
		func(ready, resume, want string) {
			Expect(enrich(ready, resume, "")).To(MatchError(And(ContainSubstring(want), ContainSubstring(`"metrics"`))))
		},
		Entry("for the readiness", "http:metrics/ready", "none", ReadyAnnotation),
		Entry("for the resume", "file", "http:metrics/resume", ResumeAnnotation),
	)

	validate := func(ready, resume, installedSnapshot string) error {
		return Custom{}.Validate(map[string]string{ReadyAnnotation: ready, ResumeAnnotation: resume}, installedSnapshot)
	}

	// 4096 characters each, the longest path Snapshot takes.
	longestReady, longestResume := strings.Repeat("/ready-1", 512), strings.Repeat("/resume1", 512)

	DescribeTable("accepts signals Snapshot can use",
		func(ready, resume, installedSnapshot string) {
			Expect(validate(ready, resume, installedSnapshot)).To(Succeed())
		},
		Entry("from the first Snapshot that takes a workload's own", "http:8000/ready", "file:/tmp/resume", "v0.3.0"),
		Entry("when the operator reports no version", "http:8000/ready", "none", ""),
		Entry("routes with no path", "http:8000", "http:8000", ""),
		Entry("routes with an escape and a query", "http:8000/ready%20now", "http:8000/resume?wait=true", ""),
		Entry("files at the longest paths Snapshot takes", "file:"+longestReady, "file:"+longestResume, ""),
		Entry("the file the engine writes for Snapshot, as the readiness",
			"file:/snapshot-control/ready-for-snapshot", "none", ""),
		Entry("a file Snapshot writes, as the readiness it only reads", "file:/snapshot-control/restore-complete", "none", ""),
		Entry("the name of a file Snapshot writes, in another directory", "file", "file:/tmp/restore-complete", ""),
		Entry("a file of the engine's own beside Snapshot's", "file", "file:/snapshot-control/resume", ""),
	)

	DescribeTable("refuses a Snapshot from before it took a workload's own signals, whatever the workload's are",
		func(ready, resume string) {
			Expect(validate(ready, resume, "v0.2.0")).To(MatchError(
				"custom profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"))
		},
		Entry("a route", "http:8000/ready", "none"),
		Entry("files of its own", "file:/tmp/ready", "file:/tmp/resume"),
		Entry("Snapshot's files", "file", "file"),
	)

	DescribeTable("refuses a signal Snapshot couldn't use, naming its annotation",
		func(ready, resume, want string) {
			err := validate(ready, resume, "")

			Expect(err).To(MatchError(ContainSubstring(want)))
		},
		Entry("no readiness", "", "none", ReadyAnnotation),
		Entry("no resume", "file", "", ResumeAnnotation),
		Entry("none as the readiness", "none", "none", ReadyAnnotation),
		Entry("a readiness form it doesn't know", "exec:/bin/true", "none", ReadyAnnotation),
		Entry("a resume form it doesn't know", "file", "later", ResumeAnnotation),
		Entry("a file with no path", "file:", "none", ReadyAnnotation),
		Entry("a relative file", "file:tmp/ready", "none", ReadyAnnotation),
		Entry("the root as the file", "file:/", "none", ReadyAnnotation),
		Entry("a file with a trailing slash", "file:/tmp/ready/", "none", ReadyAnnotation),
		Entry("a file with an empty part", "file:/tmp//ready", "none", ReadyAnnotation),
		Entry("a file with .. in it", "file:/tmp/../ready", "none", ReadyAnnotation),
		Entry("a readiness file with a path longer than Snapshot takes", "file:"+longestReady+"x", "none",
			ReadyAnnotation+": the file's path must be at most 4096 characters, and has 4097"),
		Entry("a resume file with a path longer than Snapshot takes", "file", "file:"+longestResume+"x",
			ResumeAnnotation+": the file's path must be at most 4096 characters, and has 4097"),
		Entry("a resume file that is Snapshot's own sign of a restore", "file", "file:/snapshot-control/restore-complete",
			ResumeAnnotation+" must not name /snapshot-control/restore-complete"),
		Entry("a resume file that is Snapshot's own sign of a failed restore", "file", "file:/snapshot-control/restore-failed",
			ResumeAnnotation),
		Entry("a resume file that is Snapshot's restore proxy", "file", "file:/snapshot-control/snapshot-restore-proxy",
			ResumeAnnotation),
		Entry("a resume file that is Snapshot's CUDA job file", "file", "file:/snapshot-control/cuda-checkpoint-job",
			ResumeAnnotation),
		Entry("a route with no port", "file", "http:/resume", ResumeAnnotation),
		Entry("a readiness route whose path has a broken escape", "http:8000/ready%zz", "none",
			ReadyAnnotation+": the route's path doesn't parse"),
		Entry("a resume route whose path has a broken escape", "file", "http:8000/resume%zz",
			ResumeAnnotation+": the route's path doesn't parse"),
		Entry("a route whose path has a line break", "http:8000/ready\n", "none", ReadyAnnotation),
		Entry("port 0", "http:0/ready", "none", ReadyAnnotation),
		Entry("a port above the range", "http:65536/ready", "none", ReadyAnnotation),
		// 2^32 + 8000, which is 8000 once cut to 32 bits.
		Entry("a port too large to be a number", "http:4294975296/ready", "none", ReadyAnnotation),
		Entry("a port name Kubernetes wouldn't take", "http:Metrics/ready", "none", ReadyAnnotation),
		Entry("one file for both", "file:/tmp/signal", "file:/tmp/signal", "the same file"),
	)
})

// hooksOf is main's settings with those two hooks; nil leaves one to Snapshot.
func hooksOf(ready *snapshotv1alpha1.CheckpointReadinessProbeHandler,
	resume *snapshotv1alpha1.PostRestoreHandler) []snapshotv1alpha1.ContainerSnapshotConfig {
	config := snapshotv1alpha1.ContainerSnapshotConfig{Name: "main"}
	if ready != nil {
		config.CheckpointReadinessProbe = &snapshotv1alpha1.CheckpointReadinessProbe{CheckpointReadinessProbeHandler: *ready}
	}
	if resume != nil {
		config.Lifecycle = &snapshotv1alpha1.SnapshotLifecycle{
			PostRestore: &snapshotv1alpha1.PostRestoreAction{PostRestoreHandler: *resume},
		}
	}
	return []snapshotv1alpha1.ContainerSnapshotConfig{config}
}

func getOn(port intstr.IntOrString, path string) *snapshotv1alpha1.CheckpointReadinessProbeHandler {
	return &snapshotv1alpha1.CheckpointReadinessProbeHandler{HTTPGet: &snapshotv1alpha1.HTTPGetAction{Path: path, Port: port}}
}

func postOn(port intstr.IntOrString, path string) *snapshotv1alpha1.PostRestoreHandler {
	return &snapshotv1alpha1.PostRestoreHandler{HTTPPost: &snapshotv1alpha1.HTTPPostAction{Path: path, Port: port}}
}

func readyFile(path string) *snapshotv1alpha1.CheckpointReadinessProbeHandler {
	return &snapshotv1alpha1.CheckpointReadinessProbeHandler{File: &snapshotv1alpha1.ControlFileAction{Path: path}}
}

func resumeFile(path string) *snapshotv1alpha1.PostRestoreHandler {
	return &snapshotv1alpha1.PostRestoreHandler{File: &snapshotv1alpha1.ControlFileAction{Path: path}}
}
