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
	"sigs.k8s.io/yaml"
)

var _ = Describe("Sglang", func() {
	var job *snapshotv1alpha1.SnapshotJob

	// Based on the Qwen capture and one-GPU restore recipes in
	// https://github.com/ai-dynamo/snapshot/pull/1436.
	Describe("before and after YAML", func() {
		It("enriches the capture job", func() {
			const before = `
apiVersion: nvidia.com/v1alpha1
kind: SnapshotJob
metadata:
  name: sglang-qwen3-0-6b-snapshot
spec:
  podSnapshotTemplate:
    metadata:
      labels:
        app: sglang
      annotations:
        run.ai/snapshot-profile: sglang
    targetContainers:
      - main
  podTemplate:
    spec:
      restartPolicy: Never
      nodeSelector:
        nvidia.com/gpu.present: "true"
      containers:
        - name: main
          image: lmsysorg/sglang:nightly-dev-20261209-3517ced1@sha256:99e48a9e3a54a4161552257891a21054aeb94d1881bd735ea78decc336b31c9c
          imagePullPolicy: IfNotPresent
          command: [python3, -m, sglang.launch_server]
          args:
            - --model-path
            - Qwen/Qwen3-0.6B
            - --host
            - 0.0.0.0
            - --port
            - "8000"
            - --context-length
            - "10240"
            - --page-size
            - "16"
          env:
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_OFFLINE
              value: "1"
          ports:
            - name: api
              containerPort: 8000
          resources:
            limits:
              nvidia.com/gpu: "1"
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
            - name: shm
              mountPath: /dev/shm
      volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: model-cache
        - name: shm
          emptyDir:
            medium: Memory
            sizeLimit: 1Gi
`
			const after = `
apiVersion: nvidia.com/v1alpha1
kind: SnapshotJob
metadata:
  name: sglang-qwen3-0-6b-snapshot
spec:
  podSnapshotTemplate:
    metadata:
      labels:
        app: sglang
      annotations:
        run.ai/snapshot-profile: sglang
        run.ai/snapshot-admin-key-secret: sglang-admin-api-key
        run.ai/snapshot-signal-port: "8000"
    targetContainers:
      - main
    containers:
      - name: main
        checkpointReadinessProbe:
          httpGet:
            path: /health
            port: api
        lifecycle:
          postRestore:
            httpPost:
              path: /resume
              port: 8001
            timeoutSeconds: 30
  podTemplate:
    spec:
      restartPolicy: Never
      nodeSelector:
        nvidia.com/gpu.present: "true"
      containers:
        - name: main
          image: lmsysorg/sglang:nightly-dev-20261209-3517ced1@sha256:99e48a9e3a54a4161552257891a21054aeb94d1881bd735ea78decc336b31c9c
          imagePullPolicy: IfNotPresent
          command: [python3, -m, sglang.launch_server]
          args:
            - --model-path
            - Qwen/Qwen3-0.6B
            - --host
            - 0.0.0.0
            - --port
            - "8000"
            - --context-length
            - "10240"
            - --page-size
            - "16"
            - --enable-memory-saver
            - --checkpoint-prepare-on-startup
          env:
            - name: HF_HOME
              value: /hf-cache
            - name: HF_HUB_OFFLINE
              value: "1"
            - name: SGLANG_ADMIN_API_KEY
              valueFrom:
                secretKeyRef:
                  name: sglang-admin-api-key
                  key: key
            - name: SGLANG_ENABLE_HEALTH_ENDPOINT_GENERATION
              value: "false"
          ports:
            - name: api
              containerPort: 8000
          resources:
            limits:
              nvidia.com/gpu: "1"
          volumeMounts:
            - name: model-cache
              mountPath: /hf-cache
            - name: shm
              mountPath: /dev/shm
      volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: model-cache
        - name: shm
          emptyDir:
            medium: Memory
            sizeLimit: 1Gi
`
			var actual, expected snapshotv1alpha1.SnapshotJob
			Expect(yaml.UnmarshalStrict([]byte(before), &actual)).To(Succeed())
			Expect(yaml.UnmarshalStrict([]byte(after), &expected)).To(Succeed())

			Expect(Sglang{}.EnrichCapture(&actual, map[string]string{
				AdminKeySecretAnnotation: "sglang-admin-api-key",
				SignalPortAnnotation:     "api",
			})).To(Succeed())

			Expect(actual).To(Equal(expected))
		})

		It("enriches the restore pod", func() {
			const before = `
apiVersion: v1
kind: Pod
metadata:
  name: sglang-qwen3-0-6b-restore
  labels:
    app: sglang
spec:
  nodeSelector:
    nvidia.com/gpu.present: "true"
  containers:
    - name: main
      image: lmsysorg/sglang:nightly-dev-20261209-3517ced1@sha256:99e48a9e3a54a4161552257891a21054aeb94d1881bd735ea78decc336b31c9c
      imagePullPolicy: IfNotPresent
      command: [python3, -m, sglang.launch_server]
      env:
        - name: SNAPSHOT_CONTROL_DIR
          value: /snapshot-control
      ports:
        - name: api
          containerPort: 8000
      resources:
        limits:
          nvidia.com/gpu: "1"
      startupProbe:
        exec:
          command: [cat, /snapshot-control/restore-complete]
        periodSeconds: 1
        failureThreshold: 1800
      readinessProbe:
        httpGet:
          path: /ready
          port: api
        periodSeconds: 1
      volumeMounts:
        - name: model-cache
          mountPath: /hf-cache
        - name: snapshot-control
          mountPath: /snapshot-control
          subPath: main
        - name: shm
          mountPath: /dev/shm
  volumes:
    - name: model-cache
      persistentVolumeClaim:
        claimName: model-cache
    - name: snapshot-control
      emptyDir:
        medium: Memory
    - name: shm
      emptyDir:
        medium: Memory
        sizeLimit: 1Gi
`
			const after = `
apiVersion: v1
kind: Pod
metadata:
  name: sglang-qwen3-0-6b-restore
  labels:
    app: sglang
spec:
  nodeSelector:
    nvidia.com/gpu.present: "true"
  containers:
    - name: main
      image: lmsysorg/sglang:nightly-dev-20261209-3517ced1@sha256:99e48a9e3a54a4161552257891a21054aeb94d1881bd735ea78decc336b31c9c
      imagePullPolicy: IfNotPresent
      command: [python3, -m, sglang.launch_server]
      env:
        - name: SNAPSHOT_CONTROL_DIR
          value: /snapshot-control
      ports:
        - name: api
          containerPort: 8000
      resources:
        limits:
          nvidia.com/gpu: "1"
      startupProbe:
        exec:
          command: [cat, /snapshot-control/restore-complete]
        periodSeconds: 1
        failureThreshold: 1800
      readinessProbe:
        httpGet:
          path: /ready
          port: api
        periodSeconds: 1
      volumeMounts:
        - name: model-cache
          mountPath: /hf-cache
        - name: snapshot-control
          mountPath: /snapshot-control
          subPath: main
        - name: shm
          mountPath: /dev/shm
    - name: snapshot-resume
      image: lmsysorg/sglang:nightly-dev-20261209-3517ced1@sha256:99e48a9e3a54a4161552257891a21054aeb94d1881bd735ea78decc336b31c9c
      imagePullPolicy: IfNotPresent
      command:
        - python3
        - -c
        - |
          import http.server
          import os
          import socket
          import sys
          import urllib.error
          import urllib.request

          class Resume(http.server.BaseHTTPRequestHandler):
              def do_POST(self):
                  request = urllib.request.Request(
                      sys.argv[1],
                      method="POST",
                      headers={"Authorization": "Bearer " + os.environ["SGLANG_ADMIN_API_KEY"]},
                  )
                  try:
                      with urllib.request.urlopen(request, timeout=25) as response:
                          status, body = response.status, response.read()
                  except urllib.error.HTTPError as error:
                      status, body = error.code, error.read()
                  except OSError as error:
                      status, body = 503, str(error).encode()
                  print(status, body.decode(), flush=True)
                  self.send_response(status)
                  self.end_headers()
                  self.wfile.write(body)

          class ResumeServer(http.server.HTTPServer):
              def server_bind(self):
                  if self.address_family == socket.AF_INET6:
                      self.socket.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
                  super().server_bind()

          # Accept both families when supported, retaining IPv4 on kernels without IPv6.
          if socket.has_dualstack_ipv6():
              ResumeServer.address_family = socket.AF_INET6

          ResumeServer(("", int(sys.argv[2])), Resume).serve_forever()
        - http://localhost:8000/checkpoint/restore
        - "8001"
      env:
        - name: SGLANG_ADMIN_API_KEY
          valueFrom:
            secretKeyRef:
              name: sglang-admin-api-key
              key: key
        - name: NVIDIA_VISIBLE_DEVICES
          value: void
      ports:
        - containerPort: 8001
      resources:
        requests:
          cpu: 100m
          memory: 64Mi
        limits:
          cpu: 100m
          memory: 64Mi
  volumes:
    - name: model-cache
      persistentVolumeClaim:
        claimName: model-cache
    - name: snapshot-control
      emptyDir:
        medium: Memory
    - name: shm
      emptyDir:
        medium: Memory
        sizeLimit: 1Gi
`
			var actual, expected corev1.Pod
			Expect(yaml.UnmarshalStrict([]byte(before), &actual)).To(Succeed())
			Expect(yaml.UnmarshalStrict([]byte(after), &expected)).To(Succeed())

			Expect(Sglang{}.EnrichRestore(&actual, "main", map[string]string{
				AdminKeySecretAnnotation: "sglang-admin-api-key",
				SignalPortAnnotation:     "8000",
			})).To(Succeed())

			Expect(actual).To(Equal(expected))
		})
	})

	adminKey := corev1.EnvVar{Name: "SGLANG_ADMIN_API_KEY", ValueFrom: &corev1.EnvVarSource{
		SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: "sglang-admin"}, Key: "key",
		},
	}}

	BeforeEach(func() {
		job = captureOf(corev1.Container{
			Name:  "main",
			Args:  []string{"--model-path", "qwen", "--port", "8000"},
			Env:   []corev1.EnvVar{{Name: "HF_HOME", Value: "/hf-cache"}},
			Ports: []corev1.ContainerPort{{Name: "api", ContainerPort: 8000}},
		})
	})

	enrich := func(port string) error {
		return Sglang{}.EnrichCapture(job, map[string]string{
			AdminKeySecretAnnotation: "sglang-admin", SignalPortAnnotation: port,
		})
	}

	// The resume call goes to the resume container, which a port's name wouldn't find.
	resumeCall := &snapshotv1alpha1.SnapshotLifecycle{PostRestore: &snapshotv1alpha1.PostRestoreAction{
		PostRestoreHandler: snapshotv1alpha1.PostRestoreHandler{
			HTTPPost: &snapshotv1alpha1.HTTPPostAction{Path: "/resume", Port: intstr.FromInt32(8001)},
		},
		TimeoutSeconds: 30,
	}}

	DescribeTable("has Snapshot capture once the engine is prepared, and resume it through the resume container",
		func(annotated string, want intstr.IntOrString) {
			Expect(enrich(annotated)).To(Succeed())

			Expect(job.Spec.PodSnapshotTemplate.Containers).To(Equal([]snapshotv1alpha1.ContainerSnapshotConfig{{
				Name: "main",
				CheckpointReadinessProbe: &snapshotv1alpha1.CheckpointReadinessProbe{
					CheckpointReadinessProbeHandler: *getOn(want, "/health"),
				},
				Lifecycle: resumeCall,
			}}))
		},
		Entry("on the container's only port", "", intstr.FromInt32(8000)),
		Entry("on the port the workload names by its name", "api", intstr.FromString("api")),
	)

	It("prepares the capture pod's engine, with the admin key that takes", func() {
		Expect(enrich("")).To(Succeed())

		engine := job.Spec.PodTemplate.Spec.Containers[0]
		Expect(engine.Args).To(Equal([]string{
			"--model-path", "qwen", "--port", "8000", "--enable-memory-saver", "--checkpoint-prepare-on-startup",
		}))
		Expect(engine.Env).To(Equal([]corev1.EnvVar{
			{Name: "HF_HOME", Value: "/hf-cache"},
			adminKey,
			{Name: "SGLANG_ENABLE_HEALTH_ENDPOINT_GENERATION", Value: "false"},
		}))
	})

	DescribeTable("records on the snapshot what resumes a replica restored from it",
		func(annotated string) {
			job.Spec.PodSnapshotTemplate.Metadata = &snapshotv1alpha1.PodSnapshotTemplateMetadata{
				Annotations: map[string]string{"example.com/kept": "yes"},
			}

			Expect(enrich(annotated)).To(Succeed())

			Expect(job.Spec.PodSnapshotTemplate.Metadata.Annotations).To(Equal(map[string]string{
				"example.com/kept":       "yes",
				AdminKeySecretAnnotation: "sglang-admin",
				// The number, which the resume container calls.
				SignalPortAnnotation: "8000",
			}))
		},
		Entry("the container's only port", ""),
		Entry("a port the workload names by its name", "api"),
	)

	DescribeTable("refuses a port it couldn't use",
		func(ports []corev1.ContainerPort, annotated, want string) {
			job.Spec.PodTemplate.Spec.Containers[0].Ports = ports

			Expect(enrich(annotated)).To(MatchError(ContainSubstring(want)))
			Expect(job.Spec.PodSnapshotTemplate.Containers).To(BeEmpty())
		},
		Entry("several declared and none named",
			[]corev1.ContainerPort{{ContainerPort: 8000}, {ContainerPort: 9090}}, "", "set "+SignalPortAnnotation),
		Entry("the one the resume container listens on",
			[]corev1.ContainerPort{{ContainerPort: 8001}}, "", "8001"),
	)

	validate := func(secret, installedSnapshot string) error {
		return Sglang{}.Validate(map[string]string{AdminKeySecretAnnotation: secret}, installedSnapshot)
	}

	DescribeTable("accepts a workload that names the admin key's Secret",
		func(installedSnapshot string) {
			Expect(validate("sglang-admin", installedSnapshot)).To(Succeed())
		},
		Entry("on the first Snapshot that calls HTTP routes", "v0.3.0"),
		Entry("when the operator reports no version", ""),
	)

	It("refuses a Snapshot from before it called HTTP routes", func() {
		Expect(validate("sglang-admin", "v0.2.0")).To(MatchError(
			"SGLang profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"))
	})

	DescribeTable("refuses a workload that doesn't name the admin key's Secret, naming the annotation",
		func(secret string) {
			Expect(validate(secret, "")).To(MatchError(ContainSubstring(AdminKeySecretAnnotation)))
		},
		Entry("no Secret", ""),
		Entry("what couldn't be a Secret's name", "SGLang Admin"),
	)

	Describe("a replica restored from its snapshot", func() {
		var pod *corev1.Pod

		engine := corev1.Container{Name: "main", Image: "lmsysorg/sglang:v1.1.0", ImagePullPolicy: corev1.PullIfNotPresent}
		recorded := map[string]string{AdminKeySecretAnnotation: "sglang-admin", SignalPortAnnotation: "8000"}

		BeforeEach(func() {
			pod = &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{engine}}}
		})

		It("gets a container that resumes the engine with the admin key", func() {
			Expect(Sglang{}.EnrichRestore(pod, "main", recorded)).To(Succeed())

			Expect(pod.Spec.Containers).To(HaveLen(2))
			Expect(pod.Spec.Containers[0]).To(Equal(engine))
			resume := pod.Spec.Containers[1]
			// The engine's image, which has Python and is pulled anyway.
			Expect(resume.Image).To(Equal(engine.Image))
			Expect(resume.ImagePullPolicy).To(Equal(engine.ImagePullPolicy))
			Expect(resume.Command[:2]).To(Equal([]string{"python3", "-c"}))
			// What it calls, and where Snapshot calls it.
			Expect(resume.Command[3:]).To(Equal([]string{"http://localhost:8000/checkpoint/restore", "8001"}))
			Expect(resume.Env).To(Equal([]corev1.EnvVar{adminKey, {Name: "NVIDIA_VISIBLE_DEVICES", Value: "void"}}))
			Expect(resume.Ports).To(Equal([]corev1.ContainerPort{{ContainerPort: 8001}}))
			Expect(resume.Resources.Limits).To(HaveKey(corev1.ResourceMemory))
			Expect(resume.Resources.Limits).NotTo(HaveKey(corev1.ResourceName("nvidia.com/gpu")))
		})

		DescribeTable("is refused when a container already has the resume name, and left as it is",
			func(init bool) {
				container := corev1.Container{Name: "snapshot-resume", Image: "busybox"}
				if init {
					pod.Spec.InitContainers = []corev1.Container{container}
				} else {
					pod.Spec.Containers = append(pod.Spec.Containers, container)
				}
				before := pod.DeepCopy()

				Expect(Sglang{}.EnrichRestore(pod, "main", recorded)).To(MatchError(ContainSubstring("snapshot-resume")))
				Expect(pod).To(Equal(before))
			},
			Entry("a regular container", false),
			Entry("an init container", true),
		)

		DescribeTable("is refused when the container can't be added, and left as it is",
			func(target, secret, port string) {
				before := pod.DeepCopy()

				err := Sglang{}.EnrichRestore(pod, target, map[string]string{AdminKeySecretAnnotation: secret, SignalPortAnnotation: port})

				Expect(err).To(HaveOccurred())
				Expect(pod).To(Equal(before))
			},
			Entry("no Secret was recorded", "main", "", "8000"),
			Entry("the recorded port is not a number", "main", "sglang-admin", "api"),
			Entry("no port was recorded", "main", "sglang-admin", ""),
			Entry("the engine is not in the pod", "engine", "sglang-admin", "8000"),
		)
	})
})
