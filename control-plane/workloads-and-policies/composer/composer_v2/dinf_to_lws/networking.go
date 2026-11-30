/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dinf_to_lws

import (
	"fmt"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
)

func (dinfComposer *DistributedInferenceToLWSComposer) processNetworkingFields(
	src *workloadsApi.DistributedInferenceServingPort,
	target *LeaderWorkerSetTarget,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src == nil {
			return workloadsApi.NewError(http.StatusBadRequest, "servingPort is required for distributed inference workloads")
		}

		projected := workloadsApi.SupersetServingPort{}
		if err := convutils.CopySpecs(&projected, src); err != nil {
			return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("failed to project servingPort: %v", err))
		}

		config := dinfComposer.fc.ClusterStorageConfig
		if config == nil {
			config = composer.DefaultClusterStorageConfig()
		}

		cookie := lwsNetworkingCookie{
			config:       config,
			projectName:  dinfComposer.fc.ProjectName,
			workloadName: dinfComposer.fc.WorkloadName,
			lwsName:      dinfComposer.leaderWorkerSetName(),
			serviceName:  fmt.Sprintf("dinfw-%s-sp-0", dinfComposer.fc.WorkloadName),
		}

		return dinfComposer.composeServingPort(&projected, target, &cookie)()
	}
}

func (dinfComposer *DistributedInferenceToLWSComposer) composeServingPort(
	src *workloadsApi.SupersetServingPort,
	target *LeaderWorkerSetTarget,
	cookie *lwsNetworkingCookie,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src.Port.Get() == nil || *src.Port.Get() <= 0 {
			return workloadsApi.NewError(http.StatusBadRequest, "servingPort: mandatory port is not provided")
		}

		protocol := src.Protocol.Get()
		if protocol != nil && *protocol != string(workloadsApi.DISTRIBUTEDINFERENCESERVINGPORTPROTOCOL_HTTP) {
			return workloadsApi.NewError(http.StatusBadRequest,
				fmt.Sprintf("servingPort: unsupported protocol %q, only 'http' is supported", *protocol))
		}

		return dinfComposer.fc.ComposeServingPort(
			convutils.Ref(workloadsApi.REPLICATYPE_LEADER),
			src,
			target,
			servingPortToLWS,
			cookie,
			&composer.PortAuthInfo{},
		)()
	}
}
