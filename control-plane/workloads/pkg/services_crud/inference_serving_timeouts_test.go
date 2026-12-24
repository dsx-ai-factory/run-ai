/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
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

func int64Ref(v int64) *int64 { return &v }

// mergeServingTimeoutsUpdate merges a partial update into the stored spec, as the update endpoint does.
func mergeServingTimeoutsUpdate(stored, update string) *workloadsApi.SupersetSpec {
	var spec workloadsApi.SupersetSpec
	Expect(json.Unmarshal([]byte(stored), &spec)).To(Succeed())
	var partial api.InferenceUpdateSpecSpec
	Expect(json.Unmarshal([]byte(update), &partial)).To(Succeed())
	Expect(copyUpdateSpecIntoFullSpec(context.Background(), &spec, &partial)).To(BeNil())
	return &spec
}

// composeServingTimeoutsUpdate follows the update path: merge the partial update into the
// stored spec, project it to the inference spec and recompose the Knative Service.
func composeServingTimeoutsUpdate(stored, update string) (revisionTimeouts, *workloadsApi.Error) {
	inferenceSpec := &workloadsApi.InferenceSpecSpec{}
	Expect(convutils.CopySpecs(inferenceSpec, mergeServingTimeoutsUpdate(stored, update))).To(Succeed())
	c := inference_workloads.NewInferenceToKnativeComposer("my-llm", "team-a", "runai-team-a", "tester", nil, workloadsComposer.FieldsComposerOptions{})
	target := inference_workloads.NewMinimalKnativeServiceTarget()
	if err := c.Compose(context.Background(), inferenceSpec, target)(); err != nil {
		return revisionTimeouts{}, err
	}
	rs := target.Service.Spec.Template.Spec
	return revisionTimeouts{request: rs.TimeoutSeconds, responseStart: rs.ResponseStartTimeoutSeconds, idle: rs.IdleTimeoutSeconds}, nil
}

var _ = Describe("Inference response-start and idle timeouts", func() {
	DescribeTable("update sets the revision timeouts",
		func(stored, update string, want revisionTimeouts) {
			got, err := composeServingTimeoutsUpdate(stored, update)
			Expect(err).To(BeNil())
			Expect(got).To(Equal(want))
		},
		Entry("update without servingConfiguration keeps the stored timeouts",
			storedServingTimeoutsSpec, `{"image": "my-llm:v2"}`,
			revisionTimeouts{request: int64Ref(600), responseStart: int64Ref(60), idle: int64Ref(30)}),
		Entry("update changes both timeouts",
			storedServingTimeoutsSpec, `{"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 120, "idleTimeoutSeconds": 90}}`,
			revisionTimeouts{request: int64Ref(600), responseStart: int64Ref(120), idle: int64Ref(90)}),
		Entry("update adds the timeouts to a workload created without them",
			storedNoServingTimeoutsSpec, `{"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": 600, "idleTimeoutSeconds": 600}}`,
			revisionTimeouts{request: int64Ref(600), responseStart: int64Ref(600), idle: int64Ref(600)}),
		Entry("workload created without the timeouts composes as before",
			storedNoServingTimeoutsSpec, `{"image": "my-llm:v2"}`,
			revisionTimeouts{request: int64Ref(600)}),
		// servingConfiguration is replaced as a whole on update, so leaving the fields out clears them
		// and Knative's defaults apply again.
		Entry("update servingConfiguration without the timeouts clears them",
			storedServingTimeoutsSpec, `{"servingConfiguration": {"requestTimeoutSeconds": 300}}`,
			revisionTimeouts{request: int64Ref(300)}),
		Entry("update without a request timeout is not compared",
			storedNoServingTimeoutsSpec, `{"servingConfiguration": {"responseStartTimeoutSeconds": 900}}`,
			revisionTimeouts{responseStart: int64Ref(900)}),
	)

	DescribeTable("update rejects a timeout above the request timeout",
		func(stored, update, wantErr string) {
			_, err := composeServingTimeoutsUpdate(stored, update)
			Expect(err).NotTo(BeNil())
			Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(err.Message).To(Equal(wantErr))
		},
		Entry("update lowers the request timeout below the stored response start",
			storedServingTimeoutsSpec, `{"servingConfiguration": {"requestTimeoutSeconds": 50, "responseStartTimeoutSeconds": 60}}`,
			"servingConfiguration.responseStartTimeoutSeconds (60) must not be larger than servingConfiguration.requestTimeoutSeconds (50)"),
		Entry("update sets an idle timeout above the request timeout",
			storedNoServingTimeoutsSpec, `{"servingConfiguration": {"requestTimeoutSeconds": 600, "idleTimeoutSeconds": 601}}`,
			"servingConfiguration.idleTimeoutSeconds (601) must not be larger than servingConfiguration.requestTimeoutSeconds (600)"),
	)

	Context("with a policy that limits the timeouts", func() {
		BeforeEach(func() {
			originalPolicies := policies.Get()
			DeferCleanup(func() { policies.SetMock(originalPolicies) })
			var policy policyApi.InferencePolicyDefaultsAndRulesV2
			Expect(convutils.CopySpecs(&policy, map[string]interface{}{
				"rules": map[string]interface{}{"servingConfiguration": map[string]interface{}{
					"responseStartTimeoutSeconds": map[string]interface{}{"min": 10, "max": 300},
					"idleTimeoutSeconds":          map[string]interface{}{"min": 5, "max": 120},
				}},
			})).To(Succeed())
			policies.SetMock(policies.SimpleMockClientFactory{SimpleMockClient: policies.SimpleMockClient{EffectiveInferencePolicyV2: &policy}})
		})

		DescribeTable("validates the timeouts against the policy",
			func(sc, wantErr string) {
				spec := mergeServingTimeoutsUpdate(storedNoServingTimeoutsSpec, `{"servingConfiguration": `+sc+`}`)
				_, err := validatePolicy(context.Background(), &models_crud.Workload{ProjectId: "1", WorkloadType: Inference, Spec: spec})
				if wantErr == "" {
					Expect(err).To(BeNil())
					return
				}
				Expect(err).NotTo(BeNil())
				Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
				issues, marshalErr := json.Marshal(err.ComplianceIssues)
				Expect(marshalErr).NotTo(HaveOccurred())
				Expect(string(issues)).To(ContainSubstring(wantErr))
			},
			Entry("omitted", `{"requestTimeoutSeconds": 600}`, ""),
			Entry("policy minimums", `{"responseStartTimeoutSeconds": 10, "idleTimeoutSeconds": 5}`, ""),
			Entry("policy maximums", `{"responseStartTimeoutSeconds": 300, "idleTimeoutSeconds": 120}`, ""),
			Entry("response start below the policy minimum", `{"responseStartTimeoutSeconds": 9}`, "responseStartTimeoutSeconds"),
			Entry("response start above the policy maximum", `{"responseStartTimeoutSeconds": 301}`, "responseStartTimeoutSeconds"),
			Entry("idle below the policy minimum", `{"idleTimeoutSeconds": 4}`, "idleTimeoutSeconds"),
			Entry("idle above the policy maximum", `{"idleTimeoutSeconds": 121}`, "idleTimeoutSeconds"),
		)
	})

	DescribeTable("policy defaults fill omitted timeouts",
		func(request string, wantResponseStart, wantIdle int32) {
			defaults := map[string]interface{}{"servingConfiguration": map[string]interface{}{
				"responseStartTimeoutSeconds": 45,
				"idleTimeoutSeconds":          15,
			}}
			input, err := gojsonq.LoadJsonBytes([]byte(request))
			Expect(err).NotTo(HaveOccurred())
			policyDefaults, err := gojsonq.LoadJson(defaults)
			Expect(err).NotTo(HaveOccurred())

			mutated, mutateErr := MutateWorkload(input, policyDefaults, false, nil, nil)
			Expect(mutateErr).To(BeNil())

			var spec workloadsApi.SupersetSpec
			Expect(convutils.CopySpecs(&spec, mutated)).To(Succeed())
			sc := spec.ServingConfiguration.Get()
			Expect(sc).NotTo(BeNil())
			Expect(*sc.ResponseStartTimeoutSeconds.Get()).To(Equal(wantResponseStart))
			Expect(*sc.IdleTimeoutSeconds.Get()).To(Equal(wantIdle))
		},
		Entry("omitted values take the policy defaults", `{"servingConfiguration": {"requestTimeoutSeconds": 600}}`, int32(45), int32(15)),
		Entry("values in the request win over the defaults",
			`{"servingConfiguration": {"responseStartTimeoutSeconds": 90, "idleTimeoutSeconds": 60}}`, int32(90), int32(60)),
	)

	Context("on the native path", func() {
		const notSupported = "is not supported on this cluster version"

		DescribeTable("validates the timeouts",
			func(specJSON, wantErr string) {
				var spec workloadsApi.SupersetSpec
				Expect(json.Unmarshal([]byte(specJSON), &spec)).To(Succeed())

				err := validateNativeServingTimeouts(&spec)
				if wantErr == "" {
					Expect(err).To(BeNil())
					return
				}
				Expect(err).NotTo(BeNil())
				Expect(err.Code).To(BeEquivalentTo(http.StatusBadRequest))
				Expect(err.Message).To(Equal(wantErr))

				// the native create dispatcher rejects before composing the RunaiJob
				_, createErr := composeNative(context.Background(), &workloadContext{workloadType: Inference, workloadName: "my-llm", spec: &spec})
				Expect(createErr).NotTo(BeNil())
				Expect(createErr.Message).To(Equal(wantErr))
			},
			Entry("no servingConfiguration", `{"image": "my-llm:latest"}`, ""),
			Entry("only the request timeout", storedNoServingTimeoutsSpec, ""),
			Entry("explicit nulls",
				`{"servingConfiguration": {"requestTimeoutSeconds": 600, "responseStartTimeoutSeconds": null, "idleTimeoutSeconds": null}}`, ""),
			Entry("response start", `{"servingConfiguration": {"responseStartTimeoutSeconds": 60}}`,
				"servingConfiguration.responseStartTimeoutSeconds "+notSupported),
			Entry("idle", `{"servingConfiguration": {"idleTimeoutSeconds": 30}}`,
				"servingConfiguration.idleTimeoutSeconds "+notSupported),
		)

		It("accepts a nil spec", func() {
			Expect(validateNativeServingTimeouts(nil)).To(BeNil())
		})
	})
})
