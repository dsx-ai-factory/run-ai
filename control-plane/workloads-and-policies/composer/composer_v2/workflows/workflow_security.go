/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	corev1 "k8s.io/api/core/v1"
)

// composeSecurity composes the task's security into its container and pod. The user and group are set on the main
// container only, so that Argo's containers in the pod keep their own. The pod's fields that the template has no field
// for are composed into the patch.
func (wc *WorkflowComposer) composeSecurity(src *workloadsApi.WorkspaceSpecSpecAllOfSecurity, template *wfv1.Template,
	patch *podSpecPatch,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src == nil {
			return nil
		}

		podSecurity := &corev1.PodSecurityContext{}
		containerSecurity := &corev1.SecurityContext{}
		runner := &composer.StepRunner{}
		runner.Batch(
			wc.fc.CopyBoolean(src.HostIpc.Get(), &patch.HostIPC, composer.BoolToBool, nil),
			wc.fc.CopyBoolean(src.HostNetwork.Get(), &patch.HostNetwork, composer.BoolToBool, nil),
			wc.fc.ComposeDnsPolicy(src.HostNetwork.Get(), &patch.DNSPolicy, composer.StringToString, nil),
			wc.fc.CopyBoolean(src.Privileged.Get(), &containerSecurity.Privileged, composer.BoolToBool, nil),
			wc.fc.CopyBoolean(src.ReadOnlyRootFilesystem.Get(), &containerSecurity.ReadOnlyRootFilesystem, composer.BoolToBool, nil),
			wc.fc.ComposeAllowPrivilegeEscalation(src.AllowPrivilegeEscalation.Get(), src.Privileged.Get(), &containerSecurity.AllowPrivilegeEscalation,
				composer.BoolToBool, nil),
			wc.fc.ComposeRunAsNonRoot(src.RunAsNonRoot.Get(), src.Privileged.Get(), &containerSecurity.RunAsNonRoot, composer.BoolToBool, nil),
			wc.fc.ComposeCapabilities(src.Capabilities, &containerSecurity.Capabilities, composer.MapToK8sCapabilities, nil),
			wc.fc.ComposeDropCapabilities(src.DropCapabilities, &containerSecurity.Capabilities, composer.MapToK8sDropCapabilities, nil),
			wc.fc.ComposeSeccompProfile(src.SeccompProfileType.Get(), nil, &containerSecurity.SeccompProfile, composer.StringToSeccompProfile, nil),
		)

		var runAsUser bool
		runner.Run(wc.fc.ComposeRunAsUser(composer.EnumToString(src.UidGidSource.Get()), &runAsUser, composer.BoolToBool, nil))
		if runAsUser {
			runner.Batch(
				wc.fc.CopyInt(src.RunAsUid.Get(), &containerSecurity.RunAsUser, composer.IntToInt, nil),
				wc.fc.CopyInt(src.RunAsGid.Get(), &containerSecurity.RunAsGroup, composer.IntToInt, nil),
				wc.fc.ComposeSupplementalGroups(src.SupplementalGroups.Get(), &podSecurity.SupplementalGroups, composer.StringToSupplementalGroups, nil),
				wc.fc.CopyInt(src.RunAsGid.Get(), &podSecurity.FSGroup, composer.IntToInt, nil),
			)
		}
		if err := runner.Error(); err != nil {
			return err
		}

		if !composer.IsEmpty(*podSecurity) {
			template.SecurityContext = podSecurity
		}
		if !composer.IsEmpty(*containerSecurity) {
			template.Container.SecurityContext = containerSecurity
		}
		return nil
	}
}
