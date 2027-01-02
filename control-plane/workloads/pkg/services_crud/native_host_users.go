/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"net/http"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

// validateNativeHostUsers rejects security.hostUsers=false on the native submission
// path, which would otherwise ignore it and run the pod in the host user namespace.
func validateNativeHostUsers(wc *workloadContext) *workloadsApi.SubmissionErrorV2 {
	var requested []*bool
	addRole := func(role workloadsApi.DistributedInferenceLeaderWorkerSpec) {
		security := role.GetSecurity()
		requested = append(requested, security.HostUsers.Get())
	}
	// The getters are not nil-safe on the specs themselves, which depend on the workload type.
	if wc.spec != nil {
		security := wc.spec.GetSecurity()
		requested = append(requested, security.HostUsers.Get())
		addRole(wc.spec.GetLeader())
		addRole(wc.spec.GetWorker())
	}
	if wc.masterSpec != nil {
		security := wc.masterSpec.GetSecurity()
		requested = append(requested, security.HostUsers.Get())
	}
	if wc.distributedInferenceSpec != nil {
		addRole(wc.distributedInferenceSpec.GetLeader())
		addRole(wc.distributedInferenceSpec.GetWorker())
	}

	for _, hostUsers := range requested {
		if hostUsers != nil && !*hostUsers {
			return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, "security.hostUsers=false requires workloads v2 submission")
		}
	}
	return nil
}
