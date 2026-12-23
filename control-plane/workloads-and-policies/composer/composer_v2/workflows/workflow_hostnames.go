/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
)

// hostEnvVarPrefix begins the name of the variable with the DNS name of another task of the group, followed by the
// task's name in upper case, with its dashes replaced by underscores, as in RUNAI_HOST_SIM. Names of tasks can't have
// underscores, so two tasks can't get the same variable.
const hostEnvVarPrefix = "RUNAI_HOST_"

// composeGroupHostname gives the pod of a task in a group of several tasks the DNS name <task>.<workflow>-<group>, by
// which the other tasks of the group reach it. Kubernetes' DNS gives a pod such a name only when the pod sets its
// hostname, and sets its subdomain to the name of a headless Service that selects it, which is the group's Service. A
// task alone in its group has no other tasks to reach it, and its group has no Service.
func (wc *WorkflowComposer) composeGroupHostname(group *workloadsApi.WorkflowGroupsInner, name string, patch *podSpecPatch,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if len(group.Tasks) == 1 {
			return nil
		}
		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.CopyString(&name, &patch.Hostname, composer.StringToString, nil),
			wc.fc.CopyString(convutils.Ref(groupObjectName(wc.fc.WorkloadName, group)), &patch.Subdomain,
				composer.StringToString, nil),
		)
		return runner.Error()
	}
}

// composeGroupHostsEnvVars composes the DNS names of the other tasks of the group into the task's environment variables,
// so that the task's command can reach them without knowing the names that Run:ai gives the workflow and its Service.
// A task gets only the names of its own group's tasks, since only they run with it.
func (wc *WorkflowComposer) composeGroupHostsEnvVars(group *workloadsApi.WorkflowGroupsInner, name string, target any,
	setter composer.FnEnvVarSetter, cookie any,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		var envVars []composer.EnvVarInfo
		for index := range group.Tasks {
			otherName := taskName(group, &group.Tasks[index])
			if otherName == name {
				continue
			}
			envVars = append(envVars, composer.EnvVarInfo{
				Name:      hostEnvVarPrefix + strings.ToUpper(strings.ReplaceAll(otherName, "-", "_")),
				ValueType: composer.EnvValueText,
				ValueFrom: wc.groupTaskHost(group, otherName),
			})
		}
		return setter(envVars, target, cookie)
	}
}

// groupTaskHost is the DNS name of a task of a group of several tasks, <task>.<workflow>-<group>.
func (wc *WorkflowComposer) groupTaskHost(group *workloadsApi.WorkflowGroupsInner, name string) string {
	return name + "." + groupObjectName(wc.fc.WorkloadName, group)
}
