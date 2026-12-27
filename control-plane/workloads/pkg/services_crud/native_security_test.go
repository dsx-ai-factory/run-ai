/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/stretchr/testify/require"
)

func TestNativeSubmissionRejectsDropCapabilities(t *testing.T) {
	const drop = `{"security":{"dropCapabilities":["ALL"]}}`

	decode := func(t *testing.T, data string, target any) {
		t.Helper()
		require.NoError(t, json.Unmarshal([]byte(data), target))
	}

	for _, tc := range []struct {
		name string
		wc   func(t *testing.T) *workloadContext
	}{
		{name: "workload", wc: func(t *testing.T) *workloadContext {
			wc := &workloadContext{spec: &workloadsApi.SupersetSpec{}}
			decode(t, drop, wc.spec)
			return wc
		}},
		{name: "master", wc: func(t *testing.T) *workloadContext {
			wc := &workloadContext{masterSpec: &workloadsApi.MasterSpec{}}
			decode(t, drop, wc.masterSpec)
			return wc
		}},
		{name: "inference", wc: func(t *testing.T) *workloadContext {
			wc := &workloadContext{inferenceSpec: &workloadsApi.InferenceSpecSpec{}}
			decode(t, drop, wc.inferenceSpec)
			return wc
		}},
		{name: "distributed inference worker", wc: func(t *testing.T) *workloadContext {
			wc := &workloadContext{distributedInferenceSpec: &workloadsApi.DistributedInferenceSpecSpec{}}
			decode(t, `{"worker":`+drop+`}`, wc.distributedInferenceSpec)
			return wc
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := composeNative(context.Background(), tc.wc(t))

			require.NotNil(t, err)
			require.EqualValues(t, http.StatusBadRequest, err.Code)
			require.Contains(t, err.Message, "security.dropCapabilities")
		})
	}

	t.Run("accepts a spec that drops nothing", func(t *testing.T) {
		spec := &workloadsApi.SupersetSpec{}
		decode(t, `{"security":{"capabilities":["CHOWN"],"dropCapabilities":[]}}`, spec)

		require.Nil(t, validateNativeDropCapabilities(spec))
	})
}
