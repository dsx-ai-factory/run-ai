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

	// signals is the two annotations. An empty resume is a workload that doesn't set it.
	signals := func(ready, resume string) map[string]string {
		annotations := map[string]string{ReadyAnnotation: ready}
		if resume != "" {
			annotations[ResumeAnnotation] = resume
		}
		return annotations
	}

	enrich := func(ready, resume, captureArgs string) error {
		annotations := signals(ready, resume)
		annotations[CaptureArgsAnnotation] = captureArgs
		return Custom{}.EnrichCapture(job, annotations)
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
		Entry("a route for the readiness and a file for the resume", "http:8000/ready", "file:/tmp/resume",
			hooksOf(getOn(port8000, "/ready"), resumeFile("/tmp/resume"))),
		Entry("no resume", "http:8000/ready", "", hooksOf(getOn(port8000, "/ready"), nil)),
	)

	It("starts the capture pod's engine with the capture args", func() {
		Expect(enrich("http:8000/ready", "", "--my-prepare-flag  --level 2")).To(Succeed())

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
		Entry("for the readiness", "http:metrics/ready", "", ReadyAnnotation),
		Entry("for the resume", "http:8000/ready", "http:metrics/resume", ResumeAnnotation),
	)

	validate := func(ready, resume, installedSnapshot string) error {
		return Custom{}.Validate(signals(ready, resume), installedSnapshot)
	}

	// 4096 characters each, the longest path Snapshot takes.
	longestReady, longestResume := strings.Repeat("/ready-1", 512), strings.Repeat("/resume1", 512)

	DescribeTable("accepts signals Snapshot can use",
		func(ready, resume, installedSnapshot string) {
			Expect(validate(ready, resume, installedSnapshot)).To(Succeed())
		},
		Entry("from the first Snapshot that takes a workload's own", "http:8000/ready", "file:/tmp/resume", "v0.3.0"),
		Entry("when the operator reports no version", "http:8000/ready", "http:8000/resume", ""),
		Entry("with no resume", "http:8000/ready", "", ""),
		Entry("routes with no path", "http:8000", "http:8000", ""),
		Entry("routes with an escape and a query", "http:8000/ready%20now", "http:8000/resume?wait=true", ""),
		Entry("files at the longest paths Snapshot takes", "file:"+longestReady, "file:"+longestResume, ""),
		Entry("the file the engine writes for Snapshot, as the readiness",
			"file:/snapshot-control/ready-for-snapshot", "", ""),
		Entry("a file Snapshot writes, as the readiness it only reads", "file:/snapshot-control/restore-complete", "", ""),
		Entry("the name of a file Snapshot writes, in another directory",
			"http:8000/ready", "file:/tmp/restore-complete", ""),
		Entry("a file of the engine's own beside Snapshot's", "http:8000/ready", "file:/snapshot-control/resume", ""),
	)

	DescribeTable("refuses a Snapshot from before it took a workload's own signals, whatever the workload's are",
		func(ready, resume string) {
			Expect(validate(ready, resume, "v0.2.0")).To(MatchError(
				"custom profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"))
		},
		Entry("a route and no resume", "http:8000/ready", ""),
		Entry("files of its own", "file:/tmp/ready", "file:/tmp/resume"),
		Entry("signals it couldn't use anyway", "file", "none"),
	)

	DescribeTable("refuses a signal Snapshot couldn't use, naming its annotation",
		func(ready, resume, want string) {
			err := validate(ready, resume, "")

			Expect(err).To(MatchError(ContainSubstring(want)))
		},
		Entry("no readiness", "", "", ReadyAnnotation),
		Entry("no readiness, with a resume", "", "http:8000/resume", ReadyAnnotation),
		Entry("a file with no path as the readiness", "file", "", ReadyAnnotation),
		Entry("a file with no path as the resume", "http:8000/ready", "file", ResumeAnnotation),
		Entry("none as the readiness", "none", "", ReadyAnnotation),
		Entry("none as the resume", "http:8000/ready", "none",
			ResumeAnnotation+` must be one of ["file:<path>" "http:<port><path>"], not "none"`),
		Entry("a readiness form it doesn't know", "exec:/bin/true", "", ReadyAnnotation),
		Entry("a resume form it doesn't know", "http:8000/ready", "later", ResumeAnnotation),
		Entry("a file with a colon and no path", "file:", "", ReadyAnnotation),
		Entry("a relative file", "file:tmp/ready", "", ReadyAnnotation),
		Entry("the root as the file", "file:/", "", ReadyAnnotation),
		Entry("a file with a trailing slash", "file:/tmp/ready/", "", ReadyAnnotation),
		Entry("a file with an empty part", "file:/tmp//ready", "", ReadyAnnotation),
		Entry("a file with .. in it", "file:/tmp/../ready", "", ReadyAnnotation),
		Entry("a readiness file with a path longer than Snapshot takes", "file:"+longestReady+"x", "",
			ReadyAnnotation+": the file's path must be at most 4096 characters, and has 4097"),
		Entry("a resume file with a path longer than Snapshot takes", "http:8000/ready", "file:"+longestResume+"x",
			ResumeAnnotation+": the file's path must be at most 4096 characters, and has 4097"),
		Entry("a resume file that is Snapshot's own sign of a restore",
			"http:8000/ready", "file:/snapshot-control/restore-complete",
			ResumeAnnotation+" must not name /snapshot-control/restore-complete"),
		Entry("a resume file that is Snapshot's own sign of a failed restore",
			"http:8000/ready", "file:/snapshot-control/restore-failed", ResumeAnnotation),
		Entry("a resume file that is Snapshot's restore proxy",
			"http:8000/ready", "file:/snapshot-control/snapshot-restore-proxy", ResumeAnnotation),
		Entry("a resume file that is Snapshot's CUDA job file",
			"http:8000/ready", "file:/snapshot-control/cuda-checkpoint-job", ResumeAnnotation),
		Entry("a route with no port", "http:8000/ready", "http:/resume", ResumeAnnotation),
		Entry("a readiness route whose path has a broken escape", "http:8000/ready%zz", "",
			ReadyAnnotation+": the route's path doesn't parse"),
		Entry("a resume route whose path has a broken escape", "http:8000/ready", "http:8000/resume%zz",
			ResumeAnnotation+": the route's path doesn't parse"),
		Entry("a route whose path has a line break", "http:8000/ready\n", "", ReadyAnnotation),
		Entry("port 0", "http:0/ready", "", ReadyAnnotation),
		Entry("a port above the range", "http:65536/ready", "", ReadyAnnotation),
		// 2^32 + 8000, which is 8000 once cut to 32 bits.
		Entry("a port too large to be a number", "http:4294975296/ready", "", ReadyAnnotation),
		Entry("a port name Kubernetes wouldn't take", "http:Metrics/ready", "", ReadyAnnotation),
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
