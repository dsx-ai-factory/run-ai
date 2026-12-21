/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package gvk_compliance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// A value equal to a range bound must pass the inclusive [min, max] check,
// even when the bound has no exact float32 representation (0.1, 0.7, 0.9).
// The policy is decoded from JSON through the generated client model, and the
// workload with decoder.UseNumber(), the same way workloads-manager gets both.
var _ = Describe("Range enforcement bounds", func() {
	DescribeTable("checks a value against the range through ResolveRules and RunRules",
		func(rng string, value string, wantError bool) {
			policyJSON := fmt.Sprintf(`{
				"id": "p",
				"effectiveRules": [
					{"field": "f", "specSelector": "self", "enforcements": [{"range": %s}]}
				],
				"breakdown": {
					"fields": {"f": [{"specSelectors": ["self"], "specRef": "f", "formatter": {"builtin": "KeyValue"}}]},
					"specSelectors": {"self": {"query": "."}}
				}
			}`, rng)

			var pol policyApi.GetGvkPolicyResp
			Expect(json.Unmarshal([]byte(policyJSON), &pol)).To(Succeed())

			manifest := map[string]any{}
			dec := json.NewDecoder(bytes.NewReader([]byte(fmt.Sprintf(`{"apiVersion": "test/v1", "kind": "Synthetic", "f": %s}`, value))))
			dec.UseNumber()
			Expect(dec.Decode(&manifest)).To(Succeed())

			rules := ResolveRules(&pol)
			Expect(rules).To(HaveLen(1))

			errs := RunRules(context.Background(), manifest, rules, testMaxErrors, AllCycles)
			if wantError {
				Expect(errs).NotTo(BeEmpty(), "range %s, value %s", rng, value)
			} else {
				Expect(errs).To(BeEmpty(), "range %s, value %s", rng, value)
			}
		},
		Entry("value equal to max 0.9", `{"max": 0.9}`, "0.9", false),
		Entry("value equal to max 0.7", `{"max": 0.7}`, "0.7", false),
		Entry("value equal to min 0.1", `{"min": 0.1}`, "0.1", false),
		Entry("value equal to min 1.1", `{"min": 1.1}`, "1.1", false),
		Entry("value inside min 0.1 max 0.9 step 0.1", `{"min": 0.1, "max": 0.9, "step": 0.1}`, "0.9", false),
		Entry("value equal to max 0.3", `{"max": 0.3}`, "0.3", false),
		Entry("value equal to min 0.3", `{"min": 0.3}`, "0.3", false),
		Entry("value on step 0.1 from min 0.1", `{"min": 0.1, "step": 0.1}`, "0.7", false),
		Entry("value equal to integer max 1073741824", `{"max": 1073741824}`, "1073741824", false),
		Entry("quantity value 1001m equal to max 1.001", `{"max": 1.001}`, `"1001m"`, false),
		Entry("value equal to max 0.100000001", `{"max": 0.100000001}`, "0.100000001", false),
		Entry("value equal to min 0.89999999", `{"min": 0.89999999}`, "0.89999999", false),
		Entry("exact float32 bound 0.5", `{"max": 0.5}`, "0.5", false),
		Entry("value above max 0.9", `{"max": 0.9}`, "0.95", true),
		Entry("value below min 0.1", `{"min": 0.1}`, "0.05", true),
		Entry("quantity value 1002m above max 1.001", `{"max": 1.001}`, `"1002m"`, true),
		Entry("value not a number", `{"max": 1}`, `"abc"`, true),
		Entry("value off step 0.1", `{"min": 0.1, "step": 0.1}`, "0.75", true),
		Entry("string with a digit separator is not a quantity", `{"max": 11}`, `"1_0"`, true),
		Entry("hexadecimal float string is not a quantity", `{"max": 11}`, `"0x1p0"`, true),
	)
})
