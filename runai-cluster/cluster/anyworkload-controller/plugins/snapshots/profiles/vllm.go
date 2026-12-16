/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"fmt"
	"math"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// SignalPortAnnotation is the port of the engine's checkpoint routes: a number,
// or the name of one of the container's ports. Unset, it is the container's
// only port.
const SignalPortAnnotation = "run.ai/snapshot-signal-port"

// The checkpoint routes and flag that vLLM and SGLang share.
const (
	checkpointStatusPath  = "/checkpoint/status"
	checkpointRestorePath = "/checkpoint/restore"
	prepareOnStartupArg   = "--checkpoint-prepare-on-startup"
)

// Vllm is vLLM's own checkpoint routes and prepare flag.
type Vllm struct{}

// Validate refuses a Snapshot from before it called HTTP routes: it would drop
// them from the capture, which then waits for sentinel files the engine never
// writes. Pods are labelled by it too, so a workload rolls when Snapshot
// crosses that release. The port is not checked here, but against a replica's
// container, which only a capture has.
func (Vllm) Validate(annotations map[string]string, installedSnapshot string) error {
	return checkSnapshotVersion("vLLM", installedSnapshot, release030)
}

// Enrich has the capture pod's engine prepare for a checkpoint as soon as it
// has loaded, and Snapshot call its checkpoint routes: the status route to
// learn it is prepared, and the restore route to resume a replica restored from
// the snapshot.
func (Vllm) Enrich(snapshotJob *snapshotv1alpha1.SnapshotJob, annotations map[string]string) error {
	container := &snapshotJob.Spec.PodTemplate.Spec.Containers[0]
	port, err := signalPort(container, annotations[SignalPortAnnotation])
	if err != nil {
		return err
	}
	// A replica started with the flag would wait, prepared, for a resume call
	// that nothing sends.
	enrich(snapshotJob, []string{prepareOnStartupArg},
		signal{route: &route{port: port, path: checkpointStatusPath}},
		signal{route: &route{port: port, path: checkpointRestorePath}})
	return nil
}

func signalPort(container *corev1.Container, annotated string) (intstr.IntOrString, error) {
	if annotated == "" {
		if len(container.Ports) != 1 {
			return intstr.IntOrString{}, fmt.Errorf("set %s: container %s declares %d ports, not one",
				SignalPortAnnotation, container.Name, len(container.Ports))
		}
		return intstr.FromInt32(container.Ports[0].ContainerPort), nil
	}
	port := intstr.Parse(annotated)
	valid := port.IntVal >= 1 && port.IntVal <= math.MaxUint16
	if port.Type == intstr.String {
		valid = declaresPort(container, annotated)
	}
	if !valid {
		return port, fmt.Errorf("%s must be a port from 1 to 65535 or the name of one of container %s's ports, not %q",
			SignalPortAnnotation, container.Name, annotated)
	}
	return port, nil
}
