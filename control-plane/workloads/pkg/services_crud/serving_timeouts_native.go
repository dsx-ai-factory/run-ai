/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"fmt"
	"net/http"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

// validateNativeServingTimeouts rejects servingConfiguration.responseStartTimeoutSeconds and
// idleTimeoutSeconds on the native (RunaiJob) inference path, which has no field to carry them,
// instead of dropping them.
func validateNativeServingTimeouts(spec *workloadsApi.SupersetSpec) *workloadsApi.SubmissionErrorV2 {
	if spec == nil {
		return nil
	}
	sc := spec.ServingConfiguration.Get()
	if sc == nil {
		return nil
	}
	for _, t := range []struct {
		name  string
		value *int32
	}{
		{"responseStartTimeoutSeconds", sc.ResponseStartTimeoutSeconds.Get()},
		{"idleTimeoutSeconds", sc.IdleTimeoutSeconds.Get()},
	} {
		if t.value != nil {
			return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest,
				fmt.Sprintf("servingConfiguration.%s is not supported on this cluster version", t.name))
		}
	}
	return nil
}
