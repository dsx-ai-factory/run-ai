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

	"github.com/stretchr/testify/require"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/policies"
	workloadsComposer "github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2/inference_workloads"
	api "github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/gojsonq"
	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
)

const storedServingTimeoutsSpec = `{
	"image": "my-llm:latest",
	"servingPort": {"container": 8080, "authorizationType": "public"},
	"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 60, "idleTimeoutSeconds": 30}
}`

const storedNoServingTimeoutsSpec = `{
	"image": "my-llm:latest",
	"servingPort": {"container": 8080, "authorizationType": "public"},
	"servingConfiguration": {"requestTimeoutSeconds": 600}
}`

type revisionTimeouts struct {
	request, responseStart, idle *int64
}

// composeServingTimeoutsUpdate follows the update path: merge the partial update into the
// stored spec, project it to the inference spec and recompose the Knative Service.
func composeServingTimeoutsUpdate(t *testing.T, stored, update string) (revisionTimeouts, *workloadsApi.Error) {
	t.Helper()
	var spec workloadsApi.SupersetSpec
	require.NoError(t, json.Unmarshal([]byte(stored), &spec))
	var partial api.InferenceUpdateSpecSpec
	require.NoError(t, json.Unmarshal([]byte(update), &partial))
	require.Nil(t, copyUpdateSpecIntoFullSpec(context.Background(), &spec, &partial))

	inferenceSpec := &workloadsApi.InferenceSpecSpec{}
	require.NoError(t, convutils.CopySpecs(inferenceSpec, &spec))
	c := inference_workloads.NewInferenceToKnativeComposer("my-llm", "team-a", "runai-team-a", "tester", nil, workloadsComposer.FieldsComposerOptions{})
	target := inference_workloads.NewMinimalKnativeServiceTarget()
	if err := c.Compose(context.Background(), inferenceSpec, target)(); err != nil {
		return revisionTimeouts{}, err
	}
	rs := target.Service.Spec.Template.Spec
	return revisionTimeouts{request: rs.TimeoutSeconds, responseStart: rs.ResponseStartTimeoutSeconds, idle: rs.IdleTimeoutSeconds}, nil
}

func TestInferenceUpdateServingTimeouts(t *testing.T) {
	ref := func(v int64) *int64 { return &v }

	for _, tc := range []struct {
		name    string
		stored  string
		update  string
		want    revisionTimeouts
		wantErr string
	}{
		{
			name:   "update without servingConfiguration keeps the stored timeouts",
			stored: storedServingTimeoutsSpec,
			update: `{"image": "my-llm:v2"}`,
			want:   revisionTimeouts{request: ref(600), responseStart: ref(60), idle: ref(30)},
		},
		{
			name:   "update changes both timeouts",
			stored: storedServingTimeoutsSpec,
			update: `{"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 120, "idleTimeoutSeconds": 90}}`,
			want:   revisionTimeouts{request: ref(600), responseStart: ref(120), idle: ref(90)},
		},
		{
			name:   "update adds the timeouts to a workload created without them",
			stored: storedNoServingTimeoutsSpec,
			update: `{"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 600, "idleTimeoutSeconds": 600}}`,
			want:   revisionTimeouts{request: ref(600), responseStart: ref(600), idle: ref(600)},
		},
		{
			name:   "workload created without the timeouts composes as before",
			stored: storedNoServingTimeoutsSpec,
			update: `{"image": "my-llm:v2"}`,
			want:   revisionTimeouts{request: ref(600)},
		},
		// servingConfiguration is replaced as a whole on update, so leaving the fields out clears them
		// and Knative's defaults apply again.
		{
			name:   "update servingConfiguration without the timeouts clears them",
			stored: storedServingTimeoutsSpec,
			update: `{"servingConfiguration": {"requestTimeoutSeconds": 300}}`,
			want:   revisionTimeouts{request: ref(300)},
		},
		{
			name:    "update lowers the request timeout below the stored response start",
			stored:  storedServingTimeoutsSpec,
			update:  `{"servingConfiguration": {"requestTimeoutSeconds": 50, "responseStartTimeoutSeconds": 60}}`,
			wantErr: "servingConfiguration.responseStartTimeoutSeconds (60) must not be larger than servingConfiguration.requestTimeoutSeconds (50)",
		},
		{
			name:    "update sets an idle timeout above the request timeout",
			stored:  storedNoServingTimeoutsSpec,
			update:  `{"servingConfiguration": {"requestTimeoutSeconds": 600, "idleTimeoutSeconds": 601}}`,
			wantErr: "servingConfiguration.idleTimeoutSeconds (601) must not be larger than servingConfiguration.requestTimeoutSeconds (600)",
		},
		{
			name:   "update without a request timeout is not compared",
			stored: storedNoServingTimeoutsSpec,
			update: `{"servingConfiguration": {"responseStartTimeoutSeconds": 900}}`,
			want:   revisionTimeouts{responseStart: ref(900)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := composeServingTimeoutsUpdate(t, tc.stored, tc.update)
			if tc.wantErr != "" {
				require.NotNil(t, err)
				require.Equal(t, int32(http.StatusBadRequest), err.Code)
				require.Equal(t, tc.wantErr, err.Message)
				return
			}
			require.Nil(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestInferenceServingTimeoutsPolicy(t *testing.T) {
	originalPolicies := policies.Get()
	t.Cleanup(func() { policies.SetMock(originalPolicies) })
	var policy policyApi.InferencePolicyDefaultsAndRulesV2
	require.NoError(t, convutils.CopySpecs(&policy, map[string]interface{}{
		"rules": map[string]interface{}{"servingConfiguration": map[string]interface{}{
			"responseStartTimeoutSeconds": map[string]interface{}{"min": 10, "max": 300},
			"idleTimeoutSeconds":          map[string]interface{}{"min": 5, "max": 120},
		}},
	}))
	policies.SetMock(policies.SimpleMockClientFactory{SimpleMockClient: policies.SimpleMockClient{EffectiveInferencePolicyV2: &policy}})

	for _, tc := range []struct {
		name    string
		sc      string
		wantErr string
	}{
		{name: "omitted", sc: `{"requestTimeoutSeconds": 600}`},
		{name: "policy minimums", sc: `{"responseStartTimeoutSeconds": 10, "idleTimeoutSeconds": 5}`},
		{name: "policy maximums", sc: `{"responseStartTimeoutSeconds": 300, "idleTimeoutSeconds": 120}`},
		{name: "response start below the policy minimum", sc: `{"responseStartTimeoutSeconds": 9}`, wantErr: "responseStartTimeoutSeconds"},
		{name: "response start above the policy maximum", sc: `{"responseStartTimeoutSeconds": 301}`, wantErr: "responseStartTimeoutSeconds"},
		{name: "idle below the policy minimum", sc: `{"idleTimeoutSeconds": 4}`, wantErr: "idleTimeoutSeconds"},
		{name: "idle above the policy maximum", sc: `{"idleTimeoutSeconds": 121}`, wantErr: "idleTimeoutSeconds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec workloadsApi.SupersetSpec
			require.NoError(t, json.Unmarshal([]byte(storedNoServingTimeoutsSpec), &spec))
			var partial api.InferenceUpdateSpecSpec
			require.NoError(t, json.Unmarshal([]byte(`{"servingConfiguration": `+tc.sc+`}`), &partial))
			require.Nil(t, copyUpdateSpecIntoFullSpec(context.Background(), &spec, &partial))

			_, err := validatePolicy(context.Background(), &models_crud.Workload{ProjectId: "1", WorkloadType: Inference, Spec: &spec})
			if tc.wantErr != "" {
				require.NotNil(t, err)
				require.Equal(t, int32(http.StatusBadRequest), err.Code)
				issues, _ := json.Marshal(err.ComplianceIssues)
				require.Contains(t, string(issues), tc.wantErr)
				return
			}
			require.Nil(t, err)
		})
	}
}

func TestInferenceServingTimeoutsPolicyDefaults(t *testing.T) {
	defaults := map[string]interface{}{"servingConfiguration": map[string]interface{}{
		"responseStartTimeoutSeconds": 45,
		"idleTimeoutSeconds":          15,
	}}

	for _, tc := range []struct {
		name              string
		request           string
		wantResponseStart float64
		wantIdle          float64
	}{
		{name: "omitted values take the policy defaults", request: `{"servingConfiguration": {"requestTimeoutSeconds": 600}}`, wantResponseStart: 45, wantIdle: 15},
		{name: "values in the request win over the defaults", request: `{"servingConfiguration": {"responseStartTimeoutSeconds": 90, "idleTimeoutSeconds": 60}}`, wantResponseStart: 90, wantIdle: 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, err := gojsonq.LoadJsonBytes([]byte(tc.request))
			require.NoError(t, err)
			policyDefaults, err := gojsonq.LoadJson(defaults)
			require.NoError(t, err)

			mutated, mutateErr := MutateWorkload(input, policyDefaults, false, nil, nil)
			require.Nil(t, mutateErr)

			var spec workloadsApi.SupersetSpec
			require.NoError(t, convutils.CopySpecs(&spec, mutated))
			sc := spec.ServingConfiguration.Get()
			require.NotNil(t, sc)
			require.Equal(t, int32(tc.wantResponseStart), *sc.ResponseStartTimeoutSeconds.Get())
			require.Equal(t, int32(tc.wantIdle), *sc.IdleTimeoutSeconds.Get())
		})
	}
}

func TestNativeInferenceServingTimeouts(t *testing.T) {
	const notSupported = "is not supported on this cluster version"

	for _, tc := range []struct {
		name    string
		spec    string
		wantErr string
	}{
		{name: "no servingConfiguration", spec: `{"image": "my-llm:latest"}`},
		{name: "only the request timeout", spec: storedNoServingTimeoutsSpec},
		{name: "explicit nulls", spec: `{"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": null, "idleTimeoutSeconds": null}}`},
		{name: "response start", spec: `{"servingConfiguration": {"responseStartTimeoutSeconds": 60}}`, wantErr: "servingConfiguration.responseStartTimeoutSeconds " + notSupported},
		{name: "idle", spec: `{"servingConfiguration": {"idleTimeoutSeconds": 30}}`, wantErr: "servingConfiguration.idleTimeoutSeconds " + notSupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec workloadsApi.SupersetSpec
			require.NoError(t, json.Unmarshal([]byte(tc.spec), &spec))

			err := validateNativeServingTimeouts(&spec)
			if tc.wantErr == "" {
				require.Nil(t, err)
				return
			}
			require.NotNil(t, err)
			require.Equal(t, int32(http.StatusBadRequest), err.Code)
			require.Equal(t, tc.wantErr, err.Message)

			// the native create dispatcher rejects before composing the RunaiJob
			_, createErr := composeNative(context.Background(), &workloadContext{workloadType: Inference, workloadName: "my-llm", spec: &spec})
			require.NotNil(t, createErr)
			require.Equal(t, tc.wantErr, createErr.Message)
		})
	}
	require.Nil(t, validateNativeServingTimeouts(nil))
}
