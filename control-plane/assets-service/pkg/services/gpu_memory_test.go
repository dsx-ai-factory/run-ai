/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
)

func TestGPUMemoryAssetSelectorCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, body  string
		reject      bool
		errContains string
	}{
		{"old", `{"gpuDevicesRequest":1,"gpuRequestType":"portion","gpuPortionRequest":0.25}`, false, ""},
		{"new", `{"gpuDevicesRequest":1,"gpuRequestType":"portion","gpuMemoryPortionRequest":0.25}`, false, ""},
		{"equal", `{"gpuDevicesRequest":1,"gpuRequestType":"portion","gpuPortionRequest":0.25,"gpuMemoryPortionRequest":0.25}`, false, ""},
		{"conflict", `{"gpuDevicesRequest":1,"gpuRequestType":"portion","gpuPortionRequest":0.25,"gpuMemoryPortionRequest":0.5}`, true, ""},
		{"portion missing", `{"gpuDevicesRequest":1,"gpuRequestType":"portion"}`, true, ""},
		{"wrong selector", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryPortionRequest":0.25}`, true, ""},
		{"selector omitted", `{"gpuDevicesRequest":1,"gpuMemoryPortionRequest":0.25}`, true, ""},
		{"invalid limit", `{"gpuDevicesRequest":1,"gpuRequestType":"portion","gpuMemoryPortionRequest":0.5,"gpuMemoryPortionLimit":0.25}`, true, ""},
		{"memory request valid, no limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"5M"}`, false, ""},
		{"memory request invalid, no limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"5MM"}`, true, ""},
		{"memory request invalid exponent, no limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"1e"}`, true, ""},
		{"memory request zero, no limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"0"}`, true, "gpuMemoryRequest"},
		{"memory limit zero", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"1G","gpuMemoryLimit":"0"}`, true, ""},
		{"memory request negative, no limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"-1"}`, true, ""},
		{"memory request negative, valid limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"-1","gpuMemoryLimit":"1G"}`, true, ""},
		{"memory request invalid, valid limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"5MM","gpuMemoryLimit":"10G"}`, true, ""},
		{"memory request equals limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"1G","gpuMemoryLimit":"1G"}`, false, ""},
		{"memory limit below request", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"1G","gpuMemoryLimit":"999M"}`, true, ""},
		{"memory request negative fraction, no limit", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"-500m"}`, true, "gpuMemoryRequest"},
		{"memory limit negative fraction", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"1G","gpuMemoryLimit":"-500m"}`, true, "gpuMemoryLimit"},
		{"memory request and limit both invalid", `{"gpuDevicesRequest":1,"gpuRequestType":"memory","gpuMemoryRequest":"5MM","gpuMemoryLimit":"10GG"}`, true, "gpuMemoryRequest (5MM)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec api.ComputeAssetSpec
			if err := json.Unmarshal([]byte(tc.body), &spec); err != nil {
				t.Fatal(err)
			}
			err := validateSingleComputeGpuRequest(spec, true)
			if (err != nil) != tc.reject {
				t.Fatalf("rejection=%v, error=%v", tc.reject, err)
			}
			if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
				t.Fatalf("error %q does not mention %q", err, tc.errContains)
			}
		})
	}
}
