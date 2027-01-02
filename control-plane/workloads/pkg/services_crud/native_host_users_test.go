/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"net/http"
	"testing"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

func TestNativeSubmissionRejectsHostUsersFalse(t *testing.T) {
	spec := func(hostUsers bool) *workloadsApi.SupersetSpec {
		security := &workloadsApi.WorkspaceSpecSpecAllOfSecurity{}
		security.SetHostUsers(hostUsers)
		return &workloadsApi.SupersetSpec{Security: *workloadsApi.NewNullableWorkspaceSpecSpecAllOfSecurity(security)}
	}
	masterSecurity := &workloadsApi.WorkspaceSpecSpecAllOfSecurity{}
	masterSecurity.SetHostUsers(false)
	roleSecurity := &workloadsApi.DistributedInferenceLeaderWorkerSpecSecurity{}
	roleSecurity.SetHostUsers(false)
	role := &workloadsApi.DistributedInferenceLeaderWorkerSpec{
		Security: *workloadsApi.NewNullableDistributedInferenceLeaderWorkerSpecSecurity(roleSecurity),
	}

	for name, wc := range map[string]*workloadContext{
		"workload": {spec: spec(false)},
		"master":   {masterSpec: &workloadsApi.MasterSpec{Security: *workloadsApi.NewNullableWorkspaceSpecSpecAllOfSecurity(masterSecurity)}},
		"superset leader": {spec: &workloadsApi.SupersetSpec{
			Leader: *workloadsApi.NewNullableDistributedInferenceLeaderWorkerSpec(role)}},
		"superset worker": {spec: &workloadsApi.SupersetSpec{
			Worker: *workloadsApi.NewNullableDistributedInferenceLeaderWorkerSpec(role)}},
		"leader": {distributedInferenceSpec: &workloadsApi.DistributedInferenceSpecSpec{
			Leader: *workloadsApi.NewNullableDistributedInferenceLeaderWorkerSpec(role)}},
		"worker": {distributedInferenceSpec: &workloadsApi.DistributedInferenceSpecSpec{
			Worker: *workloadsApi.NewNullableDistributedInferenceLeaderWorkerSpec(role)}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := composeNative(context.Background(), wc)

			require.NotNil(t, err)
			require.EqualValues(t, http.StatusBadRequest, err.Code)
			require.Contains(t, err.Message, "security.hostUsers")
		})
	}

	t.Run("accepts the host user namespace", func(t *testing.T) {
		require.Nil(t, validateNativeHostUsers(&workloadContext{spec: spec(true)}))
		require.Nil(t, validateNativeHostUsers(&workloadContext{spec: &workloadsApi.SupersetSpec{
			Security: *workloadsApi.NewNullableWorkspaceSpecSpecAllOfSecurity(&workloadsApi.WorkspaceSpecSpecAllOfSecurity{HostUsers: *workloadsApi.NewNullableBool(nil)}),
		}}))
		require.Nil(t, validateNativeHostUsers(&workloadContext{spec: &workloadsApi.SupersetSpec{}}))
	})
}
