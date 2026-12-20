/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
)

// AdminKeySecretAnnotation names the Secret that holds SGLang's admin API key,
// under adminKeySecretKey. SGLang prepares at startup only with an admin key,
// and then its checkpoint routes ask for it.
const AdminKeySecretAnnotation = "run.ai/snapshot-admin-key-secret"

const (
	adminKeySecretKey = "key"
	adminKeyEnv       = "SGLANG_ADMIN_API_KEY"

	memorySaverArg   = "--enable-memory-saver"
	sglangHealthPath = "/health"
	// Set to false: the health route would otherwise run a generation, and a
	// prepared engine runs none.
	healthGenerationEnv = "SGLANG_ENABLE_HEALTH_ENDPOINT_GENERATION"

	resumeContainerName = "snapshot-resume"
	resumePort          = 8001
	resumePath          = "/resume"
	// Longer than resumeScript waits for the engine, so its answer gets back.
	resumeTimeoutSeconds = 30
)

// resumeScript answers a POST with the engine's own answer to a POST of its
// restore route, sent with the admin key. Snapshot retries what isn't a 2xx.
const resumeScript = `import http.server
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
`

// Sglang is SGLang's own checkpoint routes and prepare flag. Its routes ask
// for the admin key, which Snapshot's calls can't carry: the health route,
// which asks for none, says the engine is prepared, and a container beside a
// restored engine resumes it.
type Sglang struct{}

// Validate refuses a Snapshot from before it called HTTP routes, and a
// workload that doesn't name the admin key's Secret.
func (Sglang) Validate(annotations map[string]string, installedSnapshot string) error {
	if err := checkSnapshotVersion("SGLang", installedSnapshot, release030); err != nil {
		return err
	}
	secret := annotations[AdminKeySecretAnnotation]
	if len(validation.IsDNS1123Subdomain(secret)) > 0 {
		return fmt.Errorf("%s must name the Secret that holds SGLang's admin API key under %q, not %q",
			AdminKeySecretAnnotation, adminKeySecretKey, secret)
	}
	return nil
}

// EnrichCapture has the capture pod's engine prepare for a checkpoint as soon
// as it has loaded, and Snapshot capture it once its health route says it has.
// A replica restored from the snapshot is resumed through its resume container.
func (Sglang) EnrichCapture(snapshotJob *snapshotv1alpha1.SnapshotJob, annotations map[string]string) error {
	container := &snapshotJob.Spec.PodTemplate.Spec.Containers[0]
	port, err := signalPort(container, annotations[SignalPortAnnotation])
	if err != nil {
		return err
	}
	enginePort := portNumber(container, port)
	if enginePort == resumePort {
		return fmt.Errorf("container %s serves on port %d, which the resume container of a restored replica listens on",
			container.Name, resumePort)
	}

	secret := annotations[AdminKeySecretAnnotation]
	container.Env = append(container.Env, adminKey(secret), corev1.EnvVar{Name: healthGenerationEnv, Value: "false"})
	// A replica started with the flags would wait, prepared, for a resume
	// call that nothing sends.
	enrich(snapshotJob, []string{memorySaverArg, prepareOnStartupArg},
		signal{route: &route{port: port, path: sglangHealthPath}},
		// By number: Snapshot would look a name up in the engine's container.
		signal{route: &route{port: intstr.FromInt32(resumePort), path: resumePath}})

	template := &snapshotJob.Spec.PodSnapshotTemplate
	template.Containers[0].Lifecycle.PostRestore.TimeoutSeconds = resumeTimeoutSeconds
	// For EnrichRestore: the prepared engine keeps the key it started with, so its
	// replicas are resumed with the Secret this capture used.
	if template.Metadata == nil {
		template.Metadata = &snapshotv1alpha1.PodSnapshotTemplateMetadata{}
	}
	if template.Metadata.Annotations == nil {
		template.Metadata.Annotations = map[string]string{}
	}
	template.Metadata.Annotations[AdminKeySecretAnnotation] = secret
	template.Metadata.Annotations[SignalPortAnnotation] = strconv.Itoa(int(enginePort))
	return nil
}

// EnrichRestore gives a replica restored from the snapshot its resume
// container, built from the Secret and port EnrichCapture recorded. A cold
// replica never gets one.
func (Sglang) EnrichRestore(pod *corev1.Pod, target string, recorded map[string]string) error {
	secret := recorded[AdminKeySecretAnnotation]
	// The API server would refuse a container whose key names no Secret.
	if secret == "" {
		return fmt.Errorf("the snapshot records no %s", AdminKeySecretAnnotation)
	}
	enginePort, err := strconv.ParseUint(recorded[SignalPortAnnotation], 10, 16)
	if err != nil {
		return fmt.Errorf("the snapshot's %s is not a port number: %w", SignalPortAnnotation, err)
	}
	engine := slices.IndexFunc(pod.Spec.Containers, func(container corev1.Container) bool {
		return container.Name == target
	})
	if engine < 0 {
		return fmt.Errorf("the pod has no container %s", target)
	}
	// The API server would refuse the pod, and with it the replica.
	hasResumeName := func(container corev1.Container) bool {
		return container.Name == resumeContainerName
	}
	if slices.ContainsFunc(pod.Spec.Containers, hasResumeName) || slices.ContainsFunc(pod.Spec.InitContainers, hasResumeName) {
		return fmt.Errorf("the pod has a container named %s of its own", resumeContainerName)
	}
	pod.Spec.Containers = append(pod.Spec.Containers, resumeContainer(&pod.Spec.Containers[engine], secret, enginePort))
	return nil
}

// resumeContainer is what Snapshot calls to resume a restored engine.
func resumeContainer(engine *corev1.Container, secret string, enginePort uint64) corev1.Container {
	// localhost resolves both loopback families; the engine may listen on either.
	engineURL := url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort("localhost", strconv.FormatUint(enginePort, 10)),
		Path:   checkpointRestorePath,
	}
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse("100m"),
		corev1.ResourceMemory: resource.MustParse("64Mi"),
	}
	return corev1.Container{
		Name: resumeContainerName,
		// The engine's image has Python, and the node pulls it anyway.
		Image:           engine.Image,
		ImagePullPolicy: engine.ImagePullPolicy,
		Command: []string{
			"python3", "-c", resumeScript,
			engineURL.String(), strconv.Itoa(resumePort),
		},
		Env: []corev1.EnvVar{
			adminKey(secret),
			// The engine's image asks for every GPU, and this container uses none.
			{Name: "NVIDIA_VISIBLE_DEVICES", Value: "void"},
		},
		Ports:     []corev1.ContainerPort{{ContainerPort: resumePort}},
		Resources: corev1.ResourceRequirements{Requests: resources, Limits: resources},
	}
}

func adminKey(secret string) corev1.EnvVar {
	return corev1.EnvVar{Name: adminKeyEnv, ValueFrom: &corev1.EnvVarSource{
		SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: adminKeySecretKey,
		},
	}}
}

// portNumber is the number of a port signalPort returned: its own, or that of
// the container's port of that name.
func portNumber(container *corev1.Container, port intstr.IntOrString) int32 {
	if port.Type == intstr.Int {
		return port.IntVal
	}
	named := slices.IndexFunc(container.Ports, func(declared corev1.ContainerPort) bool {
		return declared.Name == port.StrVal
	})
	return container.Ports[named].ContainerPort
}
