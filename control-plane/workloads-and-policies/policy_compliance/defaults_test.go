/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package policy_compliance

import (
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/testutils"
	"github.com/ghodss/yaml"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/assert"
)

var _ = Describe("defaults patching validations", func() {

	BeforeEach(func() {
	})

	Context("defaults itemized patching", func() {
		It("should add missing names to instances", func() {
			specYaml, err := testutils.LoadInputFile("defaults_rich", ".")
			Expect(err).To(BeNil())
			Expect(specYaml).NotTo(BeNil())

			defaults := make(map[string]interface{})
			marshalError := yaml.Unmarshal(specYaml, &defaults)
			Expect(marshalError).To(BeNil())

			attrDefaults := PrepareDefaultsForMutation(defaults)
			expectedAttrDefaults := map[PerReplicaField]interface{}{
				PerReplicaField{openapi.REPLICATYPE_WORKER, "storage.s3"}: map[string]interface{}{
					"bucket": "/default/bucket",
				},
			}
			Expect(attrDefaults).To(Equal(expectedAttrDefaults))

			actualYaml, _ := yaml.Marshal(defaults)

			expectedYaml := testutils.LoadExpectedFile("defaults_rich", actualYaml, ".")

			assert.Equal(GinkgoT(), string(expectedYaml), string(actualYaml))
		})
	})

	Context("defaults itemized patching for distributed", func() {
		It("should add missing names to instances", func() {
			specYaml, err := testutils.LoadInputFile("defaults_dist", ".")
			Expect(err).To(BeNil())
			Expect(specYaml).NotTo(BeNil())

			defaults := make(map[string]interface{})
			marshalError := yaml.Unmarshal(specYaml, &defaults)
			Expect(marshalError).To(BeNil())

			attrDefaults := PrepareDefaultsForMutation(defaults)
			expectedAttrDefaults := map[PerReplicaField]interface{}{
				PerReplicaField{openapi.REPLICATYPE_WORKER, "storage.s3"}: map[string]interface{}{
					"bucket": "/default/worker/bucket",
				},
				PerReplicaField{openapi.REPLICATYPE_MASTER, "storage.s3"}: map[string]interface{}{
					"bucket": "/default/master/bucket",
				},
			}
			Expect(attrDefaults).To(Equal(expectedAttrDefaults))

			actualYaml, _ := yaml.Marshal(defaults)

			expectedYaml := testutils.LoadExpectedFile("defaults_dist", actualYaml, ".")

			assert.Equal(GinkgoT(), string(expectedYaml), string(actualYaml))
		})
	})

	Context("defaults apply to workload", func() {
		It("instances must be correct", func() {
			defaultsYaml, err := testutils.LoadInputFile("defaults_rich", ".")
			Expect(err).To(BeNil())

			defaults := make(map[string]interface{})
			marshalError := yaml.Unmarshal(defaultsYaml, &defaults)
			Expect(marshalError).To(BeNil())

			workloadYaml, err := testutils.LoadInputFile("defaults_rich_w1", ".")
			Expect(err).To(BeNil())

			workload := make(map[string]interface{})
			marshalError = yaml.Unmarshal(workloadYaml, &workload)
			Expect(marshalError).To(BeNil())

			attributesDefaults := PrepareDefaultsForMutation(defaults)

			errApply := ApplyDefaults(workload, defaults, attributesDefaults)
			Expect(errApply).To(BeNil())

			actualYaml, _ := yaml.Marshal(defaults)

			expectedYaml := testutils.LoadExpectedFile("defaults_rich_w1", actualYaml, ".")

			assert.Equal(GinkgoT(), string(expectedYaml), string(actualYaml))
		})
	})

	Context("defaults apply to distributed workload", func() {
		It("instances must be correct", func() {
			defaultsYaml, err := testutils.LoadInputFile("defaults_dist", ".")
			Expect(err).To(BeNil())

			defaults := make(map[string]interface{})
			marshalError := yaml.Unmarshal(defaultsYaml, &defaults)
			Expect(marshalError).To(BeNil())

			workloadYaml, err := testutils.LoadInputFile("defaults_dist_w1", ".")
			Expect(err).To(BeNil())

			workload := make(map[string]interface{})
			marshalError = yaml.Unmarshal(workloadYaml, &workload)
			Expect(marshalError).To(BeNil())

			attributesDefaults := PrepareDefaultsForMutation(defaults)

			errApply := ApplyDefaults(workload, defaults, attributesDefaults)
			Expect(errApply).To(BeNil())

			actualYaml, _ := yaml.Marshal(defaults)

			expectedYaml := testutils.LoadExpectedFile("defaults_dist_w1", actualYaml, ".")

			assert.Equal(GinkgoT(), string(expectedYaml), string(actualYaml))
		})
	})

	Context("defaults apply to inference autoscaling.scaleWindowSeconds", func() {
		policyYaml := []byte("defaults:\n  autoscaling:\n    scaleWindowSeconds: 300\nrules:\n  autoscaling:\n    scaleWindowSeconds:\n      min: 60\n      max: 600\n")

		applyAndValidate := func(workloadYaml string) (map[string]interface{}, ComplianceErrors) {
			policy := make(map[string]interface{})
			Expect(yaml.Unmarshal(policyYaml, &policy)).To(Succeed())
			workload := make(map[string]interface{})
			Expect(yaml.Unmarshal([]byte(workloadYaml), &workload)).To(Succeed())

			// ApplyDefaults merges the workload into the defaults map, so it gets its own copy.
			merged := make(map[string]interface{})
			Expect(yaml.Unmarshal(policyYaml, &merged)).To(Succeed())
			defaults := convutils.MapMe(merged["defaults"])
			Expect(ApplyDefaults(workload, defaults, PrepareDefaultsForMutation(defaults))).To(BeNil())

			rules := convutils.MapMe(policy["rules"])
			order, err := NewDefaultsFromOrder(rules)
			Expect(err).To(BeNil())
			fieldsWithCanEdit := make([]string, 0)
			var complianceErrors ComplianceErrors
			ValidateCompliance("", rules, convutils.MapMe(policy["defaults"]), defaults, order, &fieldsWithCanEdit, &ValidateComplianceOptions{}, &complianceErrors)
			return defaults, complianceErrors
		}

		It("sets the policy default when the workload omits it", func() {
			merged, complianceErrors := applyAndValidate("image: my-llm\nautoscaling:\n  minReplicas: 1\n")
			Expect(complianceErrors).To(BeEmpty())
			autoscaling := convutils.MapMe(merged["autoscaling"])
			Expect(autoscaling).To(HaveKeyWithValue("scaleWindowSeconds", BeNumerically("==", 300)))
			Expect(autoscaling).To(HaveKeyWithValue("minReplicas", BeNumerically("==", 1)))
		})

		It("keeps the workload value over the policy default", func() {
			merged, complianceErrors := applyAndValidate("image: my-llm\nautoscaling:\n  scaleWindowSeconds: 120\n")
			Expect(complianceErrors).To(BeEmpty())
			Expect(convutils.MapMe(merged["autoscaling"])).To(HaveKeyWithValue("scaleWindowSeconds", BeNumerically("==", 120)))
		})

		It("still checks the workload value against the policy range", func() {
			_, complianceErrors := applyAndValidate("image: my-llm\nautoscaling:\n  scaleWindowSeconds: 900\n")
			Expect(complianceErrors).To(HaveLen(1))
		})
	})

})
