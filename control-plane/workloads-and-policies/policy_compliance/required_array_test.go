/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package policy_compliance

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("required rule on array fields", func() {
	const missing = "security.capabilities -> [required] value must be provided for required fields"

	DescribeTable("should require at least one item",
		func(required bool, value []interface{}, defaults map[string]interface{}, expected []string) {
			rules := map[string]interface{}{
				"security": map[string]interface{}{
					"capabilities": map[string]interface{}{"required": required},
				},
			}
			spec := map[string]interface{}{
				"security": map[string]interface{}{"capabilities": value},
			}
			fieldsWithCantEditRule := make([]string, 0)
			complianceErrors := ComplianceErrors{}

			ValidateCompliance("", rules, defaults, spec, nil, &fieldsWithCantEditRule, nil, &complianceErrors)

			Expect(complianceErrors.AsSortedArray()).To(Equal(expected))
		},
		Entry("empty array", true, []interface{}{}, nil, []string{missing}),
		Entry("empty array overriding a non-empty default", true, []interface{}{},
			map[string]interface{}{
				"security": map[string]interface{}{"capabilities": []interface{}{"CHOWN"}},
			},
			[]string{missing}),
		Entry("array with one item", true, []interface{}{"CHOWN"}, nil, []string{}),
		Entry("empty array on an optional field", false, []interface{}{}, nil, []string{}),
	)
})
