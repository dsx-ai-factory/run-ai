/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"fmt"
	"path"
	"slices"
	"strings"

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

// Validate refuses nothing: the port is checked against a replica's container,
// which only a capture has.
func (Vllm) Validate(map[string]string) error {
	return nil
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
	// Refused here: its engine would never prepare, and the capture would hold
	// its GPU until it timed out.
	if dropsAddedArgs(container) {
		return fmt.Errorf("container %s runs a shell's -c script with nothing after it, so %s can't reach the engine: "+
			"run the engine directly, or end the script with \"$@\" and put -- after it", container.Name, prepareOnStartupArg)
	}
	// On the capture pod only: a replica started with it would wait, prepared,
	// for a resume call that nothing sends.
	container.Args = append(container.Args, prepareOnStartupArg)
	snapshotJob.Spec.PodSnapshotTemplate.Containers = []snapshotv1alpha1.ContainerSnapshotConfig{{
		Name: container.Name,
		CheckpointReadinessProbe: &snapshotv1alpha1.CheckpointReadinessProbe{
			CheckpointReadinessProbeHandler: snapshotv1alpha1.CheckpointReadinessProbeHandler{
				HTTPGet: &snapshotv1alpha1.HTTPGetAction{Path: checkpointStatusPath, Port: port},
			},
		},
		Lifecycle: &snapshotv1alpha1.SnapshotLifecycle{
			PostRestore: &snapshotv1alpha1.PostRestoreAction{
				PostRestoreHandler: snapshotv1alpha1.PostRestoreHandler{
					HTTPPost: &snapshotv1alpha1.HTTPPostAction{Path: checkpointRestorePath, Port: port},
				},
			},
		},
	}}
	return nil
}

// shells take the words after a -c script as its $0, $1 and so on.
var shells = []string{"sh", "bash", "dash", "ash", "zsh", "ksh"}

// dropsAddedArgs reports whether the container runs a shell's -c script with
// nothing after it. An arg added there is the script's $0, which "$@" leaves
// out, so the script can't pass it on to the engine.
func dropsAddedArgs(container *corev1.Container) bool {
	argv := slices.Concat(container.Command, container.Args)
	if len(argv) < 3 || !slices.Contains(shells, path.Base(argv[0])) {
		return false
	}
	// The script is the last word when the one before it is the options with c.
	options := argv[len(argv)-2]
	return strings.HasPrefix(options, "-") && !strings.HasPrefix(options, "--") && strings.Contains(options, "c")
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
	valid := port.IntVal >= 1 && port.IntVal <= 65535
	if port.Type == intstr.String {
		valid = declaresPort(container, annotated)
	}
	if !valid {
		return port, fmt.Errorf("%s must be a port from 1 to 65535 or the name of one of container %s's ports, not %q",
			SignalPortAnnotation, container.Name, annotated)
	}
	return port, nil
}

// declaresPort reports whether the container has a port of that name, which
// is what Snapshot resolves a named port against.
func declaresPort(container *corev1.Container, name string) bool {
	return slices.ContainsFunc(container.Ports, func(declared corev1.ContainerPort) bool {
		return declared.Name == name
	})
}
