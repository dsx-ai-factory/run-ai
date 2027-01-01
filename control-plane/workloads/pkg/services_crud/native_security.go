/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"encoding/json"
	"net/http"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
)

// validateNativeDropCapabilities rejects security.dropCapabilities on the native
// submission path, which would otherwise ignore it and leave the capabilities in place.
func validateNativeDropCapabilities(spec any) *workloadsApi.SubmissionErrorV2 {
	data, err := json.Marshal(spec)
	if err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, "failed to load security settings")
	}
	var values any
	if err := json.Unmarshal(data, &values); err != nil {
		return workloadsApi.NewSubmissionErrorV2(http.StatusInternalServerError, "failed to load security settings")
	}
	if hasDropCapabilities(values) {
		return workloadsApi.NewSubmissionErrorV2(http.StatusBadRequest, "security.dropCapabilities requires workloads v2 submission")
	}
	return nil
}

// hasDropCapabilities looks at every level, since each replica role has its own security block.
func hasDropCapabilities(value any) bool {
	object, ok := value.(map[string]any)
	if !ok {
		return false
	}
	if security, ok := object["security"].(map[string]any); ok {
		if dropped, ok := security["dropCapabilities"].([]any); ok && len(dropped) > 0 {
			return true
		}
	}
	for _, child := range object {
		if hasDropCapabilities(child) {
			return true
		}
	}
	return false
}
