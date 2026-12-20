/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"fmt"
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
	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
)

const storedScaleWindowSpec = `{
	"image": "my-llm:latest",
	"servingPort": {"container": 8080, "authorizationType": "public"},
	"autoscaling": {"minReplicas": 1, "maxReplicas": 5, "metric": "concurrency", "metricThreshold": 10, "scaleWindowSeconds": 300}
}`

// composeMergedInferenceUpdate follows the any-workload update path: merge the partial
// update into the stored spec, project it to the inference spec and recompose the Knative Service.
func composeMergedInferenceUpdate(t *testing.T, update string) (map[string]string, *workloadsApi.Error) {
	t.Helper()
	var spec workloadsApi.SupersetSpec
	require.NoError(t, json.Unmarshal([]byte(storedScaleWindowSpec), &spec))
	var partial api.InferenceUpdateSpecSpec
	require.NoError(t, json.Unmarshal([]byte(update), &partial))
	require.Nil(t, copyUpdateSpecIntoFullSpec(context.Background(), &spec, &partial))

	inferenceSpec := &workloadsApi.InferenceSpecSpec{}
	require.NoError(t, convutils.CopySpecs(inferenceSpec, &spec))
	c := inference_workloads.NewInferenceToKnativeComposer("my-llm", "team-a", "runai-team-a", "tester", nil, workloadsComposer.FieldsComposerOptions{})
	target := inference_workloads.NewMinimalKnativeServiceTarget()
	if err := c.Compose(context.Background(), inferenceSpec, target)(); err != nil {
		return nil, err
	}
	return target.Service.Spec.Template.Annotations, nil
}

func TestInferenceUpdateScaleWindow(t *testing.T) {
	const window = "autoscaling.knative.dev/window"
	autoscaling := `{"autoscaling": {"minReplicas": 1, "maxReplicas": 5, "metric": "concurrency", "metricThreshold": 10, "scaleWindowSeconds": %s}}`

	for _, tc := range []struct {
		name    string
		update  string
		want    string
		wantErr string
	}{
		{name: "update without autoscaling keeps the stored window", update: `{"image": "my-llm:v2"}`, want: "300s"},
		{name: "update changes the window", update: fmt.Sprintf(autoscaling, "600"), want: "600s"},
		{name: "update to the minimum", update: fmt.Sprintf(autoscaling, "6"), want: "6s"},
		{name: "update to the maximum", update: fmt.Sprintf(autoscaling, "3600"), want: "3600s"},
		{name: "update below the minimum", update: fmt.Sprintf(autoscaling, "5"), wantErr: "autoscaling: scaleWindowSeconds (5) must be between 6 and 3600"},
		{name: "update above the maximum", update: fmt.Sprintf(autoscaling, "3601"), wantErr: "autoscaling: scaleWindowSeconds (3601) must be between 6 and 3600"},
		// autoscaling is replaced as a whole on update, so leaving the field out clears it.
		{name: "update autoscaling without the window clears it", update: `{"autoscaling": {"minReplicas": 2, "maxReplicas": 5, "metric": "concurrency", "metricThreshold": 10}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ann, err := composeMergedInferenceUpdate(t, tc.update)
			if tc.wantErr != "" {
				require.NotNil(t, err)
				require.Equal(t, int32(http.StatusBadRequest), err.Code)
				require.Contains(t, err.Message, tc.wantErr)
				return
			}
			require.Nil(t, err)
			if tc.want == "" {
				require.NotContains(t, ann, window)
				return
			}
			require.Equal(t, tc.want, ann[window])
		})
	}
}

func TestInferenceUpdateScaleWindowPolicy(t *testing.T) {
	originalPolicies := policies.Get()
	t.Cleanup(func() { policies.SetMock(originalPolicies) })
	var policy policyApi.InferencePolicyDefaultsAndRulesV2
	require.NoError(t, convutils.CopySpecs(&policy, map[string]interface{}{
		"rules": map[string]interface{}{"autoscaling": map[string]interface{}{
			"scaleWindowSeconds": map[string]interface{}{"min": 60, "max": 600},
		}},
	}))
	policies.SetMock(policies.SimpleMockClientFactory{SimpleMockClient: policies.SimpleMockClient{EffectiveInferencePolicyV2: &policy}})

	for _, tc := range []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "policy minimum", value: "60"},
		{name: "policy maximum", value: "600"},
		{name: "below the policy minimum", value: "59", wantErr: true},
		{name: "above the policy maximum", value: "601", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec workloadsApi.SupersetSpec
			require.NoError(t, json.Unmarshal([]byte(storedScaleWindowSpec), &spec))
			var partial api.InferenceUpdateSpecSpec
			require.NoError(t, json.Unmarshal([]byte(`{"autoscaling": {"minReplicas": 1, "maxReplicas": 5, "scaleWindowSeconds": `+tc.value+`}}`), &partial))
			require.Nil(t, copyUpdateSpecIntoFullSpec(context.Background(), &spec, &partial))

			_, err := validatePolicy(context.Background(), &models_crud.Workload{ProjectId: "1", WorkloadType: Inference, Spec: &spec})
			if tc.wantErr {
				require.NotNil(t, err)
				require.Equal(t, int32(http.StatusBadRequest), err.Code)
				return
			}
			require.Nil(t, err)
		})
	}
}

const legacyScaleWindowErr = "autoscaling: scaleWindowSeconds is not supported on this cluster version"

func TestInferenceUpdateScaleWindowNativePath(t *testing.T) {
	var spec workloadsApi.SupersetSpec
	require.NoError(t, json.Unmarshal([]byte(storedScaleWindowSpec), &spec))

	_, err := composeInferenceUpdateNative(context.Background(), &models_crud.Workload{RequestedName: "my-llm", WorkloadType: Inference, Spec: &spec}, workloadsComposer.FieldsComposerOptions{})
	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusBadRequest), err.Code)
	require.Contains(t, err.Message, legacyScaleWindowErr)

	// Without the window the native update composes as before.
	spec.Autoscaling.Get().ScaleWindowSeconds.Unset()
	_, err = composeInferenceUpdateNative(context.Background(), &models_crud.Workload{RequestedName: "my-llm", WorkloadType: Inference, Spec: &spec}, workloadsComposer.FieldsComposerOptions{})
	require.Nil(t, err)
}

func TestInferenceSubmitScaleWindowNativePath(t *testing.T) {
	var spec workloadsApi.SupersetSpec
	require.NoError(t, json.Unmarshal([]byte(storedScaleWindowSpec), &spec))

	_, err := composeInferenceNative(context.Background(), &workloadContext{workloadType: Inference, workloadName: "my-llm", spec: &spec})
	require.NotNil(t, err)
	require.Equal(t, int32(http.StatusBadRequest), err.Code)
	require.Contains(t, err.Message, legacyScaleWindowErr)

	// Omitted, absent autoscaling and a nil spec pass the check unchanged.
	spec.Autoscaling.Get().ScaleWindowSeconds.Unset()
	require.Nil(t, validateNativeScaleWindow(&spec))
	spec.Autoscaling.Unset()
	require.Nil(t, validateNativeScaleWindow(&spec))
	require.Nil(t, validateNativeScaleWindow(nil))
}
