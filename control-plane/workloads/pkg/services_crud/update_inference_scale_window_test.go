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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/policies"
	workloadsComposer "github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2/inference_workloads"
	api "github.com/dsx-ai-factory/run-ai/control-plane/workloads/internal/generated/pkg/api"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
)

const (
	storedScaleWindowSpec = `{
	"image": "my-llm:latest",
	"servingPort": {"container": 8080, "authorizationType": "public"},
	"autoscaling": {"minReplicas": 1, "maxReplicas": 5, "metric": "concurrency", "metricThreshold": 10, "scaleWindowSeconds": 300}
}`
	scaleWindowAnnotation = "autoscaling.knative.dev/window"
	legacyScaleWindowErr  = "autoscaling: scaleWindowSeconds is not supported on this cluster version"
)

func storedScaleWindowSuperset() *workloadsApi.SupersetSpec {
	var spec workloadsApi.SupersetSpec
	Expect(json.Unmarshal([]byte(storedScaleWindowSpec), &spec)).To(Succeed())
	return &spec
}

// mergeScaleWindowUpdate merges a partial update into the stored spec, as the update endpoint does.
func mergeScaleWindowUpdate(update string) *workloadsApi.SupersetSpec {
	spec := storedScaleWindowSuperset()
	var partial api.InferenceUpdateSpecSpec
	Expect(json.Unmarshal([]byte(update), &partial)).To(Succeed())
	Expect(copyUpdateSpecIntoFullSpec(context.Background(), spec, &partial)).To(BeNil())
	return spec
}

// composeMergedInferenceUpdate follows the any-workload update path: merge the partial
// update into the stored spec, project it to the inference spec and recompose the Knative Service.
func composeMergedInferenceUpdate(update string) (map[string]string, *workloadsApi.Error) {
	inferenceSpec := &workloadsApi.InferenceSpecSpec{}
	Expect(convutils.CopySpecs(inferenceSpec, mergeScaleWindowUpdate(update))).To(Succeed())
	c := inference_workloads.NewInferenceToKnativeComposer("my-llm", "team-a", "runai-team-a", "tester", nil, workloadsComposer.FieldsComposerOptions{})
	target := inference_workloads.NewMinimalKnativeServiceTarget()
	if err := c.Compose(context.Background(), inferenceSpec, target)(); err != nil {
		return nil, err
	}
	return target.Service.Spec.Template.Annotations, nil
}

func expectBadRequest(err *workloadsApi.Error, message string) {
	Expect(err).NotTo(BeNil())
	Expect(err.Code).To(Equal(int32(http.StatusBadRequest)))
	Expect(err.Message).To(ContainSubstring(message))
}

var _ = Describe("Inference scaleWindowSeconds", func() {
	autoscaling := `{"autoscaling": {"minReplicas": 1, "maxReplicas": 5, "metric": "concurrency", "metricThreshold": 10, "scaleWindowSeconds": %s}}`

	DescribeTable("update sets the Knative window",
		func(update, want string) {
			ann, err := composeMergedInferenceUpdate(update)
			Expect(err).To(BeNil())
			if want == "" {
				Expect(ann).NotTo(HaveKey(scaleWindowAnnotation))
				return
			}
			Expect(ann).To(HaveKeyWithValue(scaleWindowAnnotation, want))
		},
		Entry("update without autoscaling keeps the stored window", `{"image": "my-llm:v2"}`, "300s"),
		Entry("update changes the window", fmt.Sprintf(autoscaling, "600"), "600s"),
		Entry("update to the minimum", fmt.Sprintf(autoscaling, "6"), "6s"),
		Entry("update to the maximum", fmt.Sprintf(autoscaling, "3600"), "3600s"),
		// autoscaling is replaced as a whole on update, so leaving the field out clears it.
		Entry("update autoscaling without the window clears it",
			`{"autoscaling": {"minReplicas": 2, "maxReplicas": 5, "metric": "concurrency", "metricThreshold": 10}}`, ""),
	)

	DescribeTable("update rejects a window out of range",
		func(value, message string) {
			_, err := composeMergedInferenceUpdate(fmt.Sprintf(autoscaling, value))
			expectBadRequest(err, message)
		},
		Entry("below the minimum", "5", "autoscaling: scaleWindowSeconds (5) must be between 6 and 3600"),
		Entry("above the maximum", "3601", "autoscaling: scaleWindowSeconds (3601) must be between 6 and 3600"),
	)

	Context("with a policy that limits the window", func() {
		BeforeEach(func() {
			originalPolicies := policies.Get()
			DeferCleanup(func() { policies.SetMock(originalPolicies) })
			var policy policyApi.InferencePolicyDefaultsAndRulesV2
			Expect(convutils.CopySpecs(&policy, map[string]interface{}{
				"rules": map[string]interface{}{"autoscaling": map[string]interface{}{
					"scaleWindowSeconds": map[string]interface{}{"min": 60, "max": 600},
				}},
			})).To(Succeed())
			policies.SetMock(policies.SimpleMockClientFactory{SimpleMockClient: policies.SimpleMockClient{EffectiveInferencePolicyV2: &policy}})
		})

		DescribeTable("validates the window against the policy",
			func(value string, wantErr bool) {
				spec := mergeScaleWindowUpdate(`{"autoscaling": {"minReplicas": 1, "maxReplicas": 5, "scaleWindowSeconds": ` + value + `}}`)
				_, err := validatePolicy(context.Background(), &models_crud.Workload{ProjectId: "1", WorkloadType: Inference, Spec: spec})
				if wantErr {
					Expect(err).NotTo(BeNil())
					Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
					return
				}
				Expect(err).To(BeNil())
			},
			Entry("policy minimum", "60", false),
			Entry("policy maximum", "600", false),
			Entry("below the policy minimum", "59", true),
			Entry("above the policy maximum", "601", true),
		)
	})

	Context("on the native path", func() {
		It("rejects the window on update, and composes as before without it", func() {
			spec := storedScaleWindowSuperset()
			workload := &models_crud.Workload{RequestedName: "my-llm", WorkloadType: Inference, Spec: spec}

			_, err := composeInferenceUpdateNative(context.Background(), workload, workloadsComposer.FieldsComposerOptions{})
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(ContainSubstring(legacyScaleWindowErr))

			spec.Autoscaling.Get().ScaleWindowSeconds.Unset()
			_, err = composeInferenceUpdateNative(context.Background(), workload, workloadsComposer.FieldsComposerOptions{})
			Expect(err).To(BeNil())
		})

		It("rejects the window on submit", func() {
			_, err := composeInferenceNative(context.Background(), &workloadContext{workloadType: Inference, workloadName: "my-llm", spec: storedScaleWindowSuperset()})
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(ContainSubstring(legacyScaleWindowErr))
		})

		It("passes an omitted window, absent autoscaling and a nil spec unchanged", func() {
			spec := storedScaleWindowSuperset()
			spec.Autoscaling.Get().ScaleWindowSeconds.Unset()
			Expect(validateNativeScaleWindow(spec)).To(BeNil())
			spec.Autoscaling.Unset()
			Expect(validateNativeScaleWindow(spec)).To(BeNil())
			Expect(validateNativeScaleWindow(nil)).To(BeNil())
		})
	})
})
