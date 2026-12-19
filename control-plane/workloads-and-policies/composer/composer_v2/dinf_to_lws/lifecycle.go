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
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	lwsv1 "sigs.k8s.io/lws/api/leaderworkerset/v1"
)

func (dinfComposer *DistributedInferenceToLWSComposer) composeTopology(
	workers *int32,
	worker *workloadsApi.DistributedInferenceLeaderWorkerSpec,
	target **int32,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		workerCount := convutils.Deref(workers, int32(0))
		if workerCount == 0 && worker != nil && !composer.IsEmpty(*worker) {
			return workloadsApi.NewError(http.StatusBadRequest, "worker spec requires workers field to be set to a positive value")
		}
		size := workerCount + 1
		return dinfComposer.fc.CopyInt(&size, target, composer.IntToInt[int64], nil)()
	}
}

func (dinfComposer *DistributedInferenceToLWSComposer) composeStartupPolicy(
	src *workloadsApi.DistributedInferenceStartupPolicy,
	target *lwsv1.StartupPolicyType,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		policy := convutils.Deref(src, workloadsApi.DISTRIBUTEDINFERENCESTARTUPPOLICY_LEADER_CREATED)
		if policy != workloadsApi.DISTRIBUTEDINFERENCESTARTUPPOLICY_LEADER_CREATED &&
			policy != workloadsApi.DISTRIBUTEDINFERENCESTARTUPPOLICY_LEADER_READY {
			return workloadsApi.NewError(http.StatusBadRequest, fmt.Sprintf("invalid startup policy: %s", policy))
		}
		return startupPolicyToLWS(convutils.Ref(string(policy)), target, nil)
	}
}

// rollingUpdateInfo is the validated, fully defaulted form of the rollout
// strategy that rollingUpdateConfigurationToLWS writes into the LWS.
type rollingUpdateInfo struct {
	maxUnavailable int32
	maxSurge       int32
}

// LWS defaults, applied by its webhook only when rollingUpdateConfiguration is
// absent. Once we set the struct, a field we leave out would be read as 0, so
// we fill in the missing one ourselves.
const (
	lwsDefaultMaxUnavailable = int32(1)
	lwsDefaultMaxSurge       = int32(0)
)

func (dinfComposer *DistributedInferenceToLWSComposer) composeRolloutStrategy(
	src *workloadsApi.DistributedInferenceRolloutStrategy,
	replicas *int32,
	target **lwsv1.RollingUpdateConfiguration,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		// Unset keeps the LWS exactly as before, so its webhook defaults apply.
		if src == nil || (src.MaxUnavailable.Get() == nil && src.MaxSurge.Get() == nil) {
			return nil
		}
		info := rollingUpdateInfo{
			maxUnavailable: convutils.Deref(src.MaxUnavailable.Get(), lwsDefaultMaxUnavailable),
			maxSurge:       convutils.Deref(src.MaxSurge.Get(), lwsDefaultMaxSurge),
		}
		if info.maxUnavailable < 0 || info.maxSurge < 0 {
			return workloadsApi.NewError(http.StatusBadRequest,
				"rolloutStrategy: maxUnavailable and maxSurge must not be negative")
		}
		// With zero replicas there is nothing to roll; LWS skips these checks too,
		// and enforcing them would block scaling a workload down to zero.
		replicaCount := convutils.Deref(replicas, int32(constants.DefaultDistributedInferenceReplicas))
		if replicaCount > 0 {
			if info.maxUnavailable+info.maxSurge == 0 {
				return workloadsApi.NewError(http.StatusBadRequest,
					"rolloutStrategy: maxUnavailable and maxSurge cannot both be 0")
			}
			if info.maxUnavailable > replicaCount || info.maxSurge > replicaCount {
				return workloadsApi.NewError(http.StatusBadRequest, fmt.Sprintf(
					"rolloutStrategy: maxUnavailable (%d) and maxSurge (%d) must not be greater than replicas (%d)",
					info.maxUnavailable, info.maxSurge, replicaCount))
			}
		}
		return rollingUpdateConfigurationToLWS(&info, target, nil)
	}
}

func (dinfComposer *DistributedInferenceToLWSComposer) composeRestartPolicy(
	src *workloadsApi.DistributedInferenceRestartPolicy,
	target *lwsv1.RestartPolicyType,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		policy := convutils.Deref(src, workloadsApi.DISTRIBUTEDINFERENCERESTARTPOLICY_RECREATE_GROUP_ON_POD_RESTART)
		if policy != workloadsApi.DISTRIBUTEDINFERENCERESTARTPOLICY_RECREATE_GROUP_ON_POD_RESTART &&
			policy != workloadsApi.DISTRIBUTEDINFERENCERESTARTPOLICY_NONE {
			return workloadsApi.NewError(http.StatusBadRequest, fmt.Sprintf("invalid restart policy: %s", policy))
		}
		return restartPolicyToLWS(convutils.Ref(string(policy)), target, nil)
	}
}
