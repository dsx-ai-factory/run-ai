/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"fmt"
	"math"
	"slices"
	"strings"

	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/version"
)

const (
	// unreleasedBuild is how Snapshot versions what it builds between releases,
	// from main or a branch, whatever release the build follows.
	unreleasedBuild = "v0.0.0-"

	release030 = "0.3.0"
)

// SignalPortAnnotation is the port of the routes a profile has Snapshot call on
// the engine: a number, or the name of one of the container's ports. Unset, it
// is the container's only port.
const SignalPortAnnotation = "run.ai/snapshot-signal-port"

// signal is how Snapshot learns the engine is safe to capture, or tells a
// restored one to resume: a file, an HTTP route, or neither, which leaves it to
// Snapshot's default.
type signal struct {
	// annotation is where the workload named it, if it did.
	annotation string
	file       string
	route      *route
}

type route struct {
	port intstr.IntOrString
	path string
}

// readinessProbe is the signal as Snapshot's checkpointReadinessProbe, or nil
// for Snapshot's default.
func (s signal) readinessProbe() *snapshotv1alpha1.CheckpointReadinessProbe {
	var handler snapshotv1alpha1.CheckpointReadinessProbeHandler
	switch {
	case s.file != "":
		handler.File = &snapshotv1alpha1.ControlFileAction{Path: s.file}
	case s.route != nil:
		handler.HTTPGet = &snapshotv1alpha1.HTTPGetAction{Path: s.route.path, Port: s.route.port}
	default:
		return nil
	}
	return &snapshotv1alpha1.CheckpointReadinessProbe{CheckpointReadinessProbeHandler: handler}
}

// postRestore is the signal as Snapshot's lifecycle.postRestore, or nil for
// Snapshot's default.
func (s signal) postRestore() *snapshotv1alpha1.SnapshotLifecycle {
	var handler snapshotv1alpha1.PostRestoreHandler
	switch {
	case s.file != "":
		handler.File = &snapshotv1alpha1.ControlFileAction{Path: s.file}
	case s.route != nil:
		handler.HTTPPost = &snapshotv1alpha1.HTTPPostAction{Path: s.route.path, Port: s.route.port}
	default:
		return nil
	}
	return &snapshotv1alpha1.SnapshotLifecycle{
		PostRestore: &snapshotv1alpha1.PostRestoreAction{PostRestoreHandler: handler},
	}
}

// enrich starts the capture pod's engine with those args too, and has Snapshot
// use those two signals. The args go on the capture pod only: a replica never
// starts with them.
func enrich(snapshotJob *snapshotv1alpha1.SnapshotJob, captureArgs []string, ready, resume signal) {
	container := &snapshotJob.Spec.PodTemplate.Spec.Containers[0]
	container.Args = append(container.Args, captureArgs...)

	config := snapshotv1alpha1.ContainerSnapshotConfig{
		Name:                     container.Name,
		CheckpointReadinessProbe: ready.readinessProbe(),
		Lifecycle:                resume.postRestore(),
	}
	if config.CheckpointReadinessProbe != nil || config.Lifecycle != nil {
		snapshotJob.Spec.PodSnapshotTemplate.Containers = []snapshotv1alpha1.ContainerSnapshotConfig{config}
	}
}

// signalPort is the port SignalPortAnnotation names, or the container's only one.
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

// declaresPort reports whether the container has a port of that name, which
// is what Snapshot resolves a named port against.
func declaresPort(container *corev1.Container, name string) bool {
	return slices.ContainsFunc(container.Ports, func(declared corev1.ContainerPort) bool {
		return declared.Name == name
	})
}

// checkSnapshotVersion refuses a profile when the installed Snapshot is from
// before the release it needs.
func checkSnapshotVersion(profile, installedSnapshot, requiredVersion string) error {
	if installedSnapshotBefore(installedSnapshot, requiredVersion) {
		return fmt.Errorf("%s profile needs Snapshot %s or later, and %s is installed",
			profile, requiredVersion, installedSnapshot)
	}
	return nil
}

// installedSnapshotBefore is false for what tells nothing: no version, not a
// version, or an unreleased build.
func installedSnapshotBefore(installedSnapshot, requiredVersion string) bool {
	if strings.HasPrefix(installedSnapshot, unreleasedBuild) {
		return false
	}
	installed, err := version.ParseSemantic(installedSnapshot)
	if err != nil {
		return false
	}
	return installed.LessThan(version.MustParseSemantic(requiredVersion))
}
