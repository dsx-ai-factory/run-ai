/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
)

const (
	// The API's defaults, which the generated client doesn't apply.
	defaultGroupPort          = 9900
	defaultSyncTimeoutSeconds = 600

	// argoNodeNameEnvVar holds Argo's node name of the task's pod, such as wf.hil(1).sim, whose part before the last dot
	// is the group's attempt.
	argoNodeNameEnvVar     = "RUNAI_ARGO_NODE_NAME"
	argoNodeNameAnnotation = "workflows.argoproj.io/node-name"
)

// wrapperGroupOptions are the wrapper's options for the group's port, on which the wrappers of the tasks of a group of
// several tasks reach each other: to start their commands together (synchronizedStart), and, in a group without a
// leader that can restart, to stop the group's other tasks when one of them is rescheduled, so that Argo restarts the
// group right away.
func (wc *WorkflowComposer) wrapperGroupOptions(group *workloadsApi.WorkflowGroupsInner, name string) []string {
	if !usesGroupPort(group) {
		return nil
	}
	var peers []string
	for index := range group.Tasks {
		if otherName := taskName(group, &group.Tasks[index]); otherName != name {
			peers = append(peers, wc.groupTaskHost(group, otherName))
		}
	}
	options := []string{
		"--group-port", strconv.Itoa(int(convutils.Deref(group.GroupPort.Get(), defaultGroupPort))),
		"--group-peers", strings.Join(peers, ","),
	}
	if timeout, synchronizedStart := syncStartTimeout(group); synchronizedStart {
		options = append(options, "--sync-timeout", strconv.Itoa(int(timeout)))
	}
	if stopsGroup(group) {
		options = append(options, "--stop-group")
	}
	return options
}

// composeArgoNodeNameEnvVar composes Argo's node name of the task's pod into the environment variables of a task whose
// wrapper uses the group's port. After a restart of a group with a leader, a task's DNS name can also reach its pod of
// the previous attempt, which is still stopping, so the wrapper tells the attempts apart by the node name.
func (wc *WorkflowComposer) composeArgoNodeNameEnvVar(group *workloadsApi.WorkflowGroupsInner, target any,
	setter composer.FnEnvVarSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if !usesGroupPort(group) {
			return nil
		}
		return setter([]composer.EnvVarInfo{{
			Name:      argoNodeNameEnvVar,
			ValueType: composer.EnvValuePodFieldRef,
			ValueFrom: fmt.Sprintf("metadata.annotations['%s']", argoNodeNameAnnotation),
		}}, target, cookie)
	}
}

// usesGroupPort is whether the wrappers of the group's tasks reach each other on the group's port.
func usesGroupPort(group *workloadsApi.WorkflowGroupsInner) bool {
	_, synchronizedStart := syncStartTimeout(group)
	return synchronizedStart || stopsGroup(group)
}

// syncStartTimeout returns how long each task of the group waits for the group's other tasks, and whether the group
// starts its tasks together. A group of a single task has no other task to wait for.
func syncStartTimeout(group *workloadsApi.WorkflowGroupsInner) (int32, bool) {
	start := group.SynchronizedStart.Get()
	if len(group.Tasks) == 1 || start == nil || !convutils.Deref(start.Enabled.Get(), false) {
		return 0, false
	}
	return convutils.Deref(start.TimeoutSeconds.Get(), defaultSyncTimeoutSeconds), true
}

// stopsGroup is whether a task of the group that is rescheduled stops the group's other tasks: in a group of several
// tasks without a leader that can restart. A group with a leader ends once its leader ends, and Argo stops its other
// tasks.
func stopsGroup(group *workloadsApi.WorkflowGroupsInner) bool {
	return len(group.Tasks) > 1 && convutils.Deref(group.Leader.Get(), "") == "" && wholeGroupRetry(group).GetLimit() > 0
}
