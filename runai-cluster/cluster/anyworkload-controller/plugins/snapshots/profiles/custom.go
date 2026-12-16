/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package profiles

import (
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ai-dynamo/snapshot/api/podcontract"
	snapshotv1alpha1 "github.com/ai-dynamo/snapshot/api/v1alpha1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/validation"
)

// The custom profile's annotations.
const (
	// ReadyAnnotation is how Snapshot learns the engine is safe to capture.
	// Required.
	ReadyAnnotation = "run.ai/snapshot-ready"
	// ResumeAnnotation is how Snapshot tells a restored engine to resume.
	// Required.
	ResumeAnnotation = "run.ai/snapshot-resume"
	// CaptureArgsAnnotation is args, separated by spaces, that only the capture
	// pod's engine starts with.
	CaptureArgsAnnotation = "run.ai/snapshot-capture-args"
)

// What ReadyAnnotation and ResumeAnnotation can say.
const (
	// signalDefaultFile is Snapshot's own sentinel file, which takes no hook.
	signalDefaultFile = "file"
	// signalNone, for the resume only, is an engine that waits for nothing.
	signalNone     = "none"
	signalFileForm = "file:<path>"
	signalHTTPForm = "http:<port><path>"
	// maxFilePathLength is the longest file path Snapshot's CRDs take.
	maxFilePathLength = 4096
)

// customHooks reads the custom profile's two signals.
func customHooks(ready, resume string) (readySignal, resumeSignal signal, err error) {
	if readySignal, err = parseSignal(ReadyAnnotation, ready, signalDefaultFile); err != nil {
		return signal{}, signal{}, err
	}
	if resumeSignal, err = parseSignal(ResumeAnnotation, resume, signalDefaultFile, signalNone); err != nil {
		return signal{}, signal{}, err
	}
	// Snapshot refuses, at restore, to create a file it writes itself. It only
	// reads the readiness file, which can be any.
	if path.Dir(resumeSignal.file) == podcontract.SnapshotControlMountPath &&
		podcontract.IsReservedControlFile(path.Base(resumeSignal.file)) {
		return signal{}, signal{}, fmt.Errorf("%s must not name %s, a file Snapshot writes itself",
			ResumeAnnotation, resumeSignal.file)
	}
	// Snapshot refuses a capture that waits for the file it creates on restore.
	if readySignal.file != "" && readySignal.file == resumeSignal.file {
		return signal{}, signal{}, fmt.Errorf("%s and %s must not name the same file, %s",
			ReadyAnnotation, ResumeAnnotation, readySignal.file)
	}
	return readySignal, resumeSignal, nil
}

// parseSignal reads one annotation. Each of defaults leaves the signal to
// Snapshot, with no hook.
func parseSignal(annotation, value string, defaults ...string) (signal, error) {
	parsed := signal{annotation: annotation}
	if slices.Contains(defaults, value) {
		return parsed, nil
	}
	form, target, _ := strings.Cut(value, ":")
	switch form {
	case "file":
		// Checked first, so that no error quotes a path that long.
		if length := utf8.RuneCountInString(target); length > maxFilePathLength {
			return parsed, fmt.Errorf("%s: the file's path must be at most %d characters, and has %d",
				annotation, maxFilePathLength, length)
		}
		// Snapshot's rule for a path, under which equal files have equal paths.
		if !strings.HasPrefix(target, "/") || target == "/" || path.Clean(target) != target {
			return parsed, fmt.Errorf("%s: %q must be an absolute path with no trailing slash and no empty, . or .. parts",
				annotation, target)
		}
		parsed.file = target
		return parsed, nil
	case "http":
		// The path starts at the first slash. Without one, Snapshot calls "/".
		port, urlPath := target, ""
		if slash := strings.Index(target, "/"); slash >= 0 {
			port, urlPath = target[:slash], target[slash:]
		}
		parsedPort, valid := parsePort(port)
		if !valid {
			return parsed, fmt.Errorf("%s: %q must be a port from 1 to 65535 or the name of one of the container's ports",
				annotation, port)
		}
		// Snapshot parses the path at each call, and fails the call when it can't.
		if _, err := url.Parse(urlPath); err != nil {
			return parsed, fmt.Errorf("%s: the route's path doesn't parse: %w", annotation, err)
		}
		parsed.route = &route{port: parsedPort, path: urlPath}
		return parsed, nil
	}
	return parsed, fmt.Errorf("%s must be one of %q, not %q",
		annotation, append(defaults, signalFileForm, signalHTTPForm), value)
}

// parsePort reads a port as Snapshot takes one: a number, or a port name.
func parsePort(value string) (intstr.IntOrString, bool) {
	if number, err := strconv.ParseInt(value, 10, 32); err == nil {
		return intstr.FromInt32(int32(number)), number >= 1 && number <= 65535
	}
	return intstr.FromString(value), len(validation.IsValidPortName(value)) == 0
}

// Custom is the signals and capture args the workload names itself. It adds no
// args and no hooks of its own.
type Custom struct{}

// Validate refuses a Snapshot from before it took a workload's own signals,
// and a workload whose two signals Snapshot couldn't use.
func (Custom) Validate(annotations map[string]string, installedSnapshot string) error {
	if err := checkSnapshotVersion("custom", installedSnapshot, release030); err != nil {
		return err
	}
	_, _, err := customHooks(annotations[ReadyAnnotation], annotations[ResumeAnnotation])
	return err
}

// Enrich starts the capture pod's engine with the workload's capture args, and
// has Snapshot use the workload's own two signals.
func (Custom) Enrich(sj *snapshotv1alpha1.SnapshotJob, annotations map[string]string) error {
	ready, resume, err := customHooks(annotations[ReadyAnnotation], annotations[ResumeAnnotation])
	if err != nil {
		return err
	}
	container := &sj.Spec.PodTemplate.Spec.Containers[0]
	for _, s := range []signal{ready, resume} {
		// Snapshot resolves a name against the container's ports, and would
		// retry one that isn't there until the capture times out.
		if s.route != nil && s.route.port.Type == intstr.String && !declaresPort(container, s.route.port.StrVal) {
			return fmt.Errorf("%s: container %s declares no port named %q",
				s.annotation, container.Name, s.route.port.StrVal)
		}
	}
	enrich(sj, strings.Fields(annotations[CaptureArgsAnnotation]), ready, resume)
	return nil
}
