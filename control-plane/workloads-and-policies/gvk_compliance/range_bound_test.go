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
	"testing"

	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
)

// A value equal to a range bound must pass the inclusive [min, max] check,
// even when the bound has no exact float32 representation (0.1, 0.7, 0.9).
// The policy is decoded from JSON through the generated client model, and the
// workload with decoder.UseNumber(), the same way workloads-manager gets both.
func TestRangeEnforcementBoundEqualValue(t *testing.T) {
	for _, tc := range []struct {
		name      string
		rng       string
		value     string
		wantError bool
	}{
		{name: "value equal to max 0.9", rng: `{"max": 0.9}`, value: "0.9"},
		{name: "value equal to max 0.7", rng: `{"max": 0.7}`, value: "0.7"},
		{name: "value equal to min 0.1", rng: `{"min": 0.1}`, value: "0.1"},
		{name: "value equal to min 1.1", rng: `{"min": 1.1}`, value: "1.1"},
		{name: "value inside min 0.1 max 0.9 step 0.1", rng: `{"min": 0.1, "max": 0.9, "step": 0.1}`, value: "0.9"},
		{name: "value equal to max 0.3", rng: `{"max": 0.3}`, value: "0.3"},
		{name: "value equal to min 0.3", rng: `{"min": 0.3}`, value: "0.3"},
		{name: "value on step 0.1 from min 0.1", rng: `{"min": 0.1, "step": 0.1}`, value: "0.7"},
		{name: "value equal to integer max 1073741824", rng: `{"max": 1073741824}`, value: "1073741824"},
		{name: "quantity value 1001m equal to max 1.001", rng: `{"max": 1.001}`, value: `"1001m"`},
		{name: "value equal to max 0.100000001", rng: `{"max": 0.100000001}`, value: "0.100000001"},
		{name: "value equal to min 0.89999999", rng: `{"min": 0.89999999}`, value: "0.89999999"},
		{name: "control: exact float32 bound 0.5", rng: `{"max": 0.5}`, value: "0.5"},
		{name: "control: value above max 0.9", rng: `{"max": 0.9}`, value: "0.95", wantError: true},
		{name: "control: value below min 0.1", rng: `{"min": 0.1}`, value: "0.05", wantError: true},
		{name: "control: quantity value 1002m above max 1.001", rng: `{"max": 1.001}`, value: `"1002m"`, wantError: true},
		{name: "control: value not a number", rng: `{"max": 1}`, value: `"abc"`, wantError: true},
		{name: "control: value off step 0.1", rng: `{"min": 0.1, "step": 0.1}`, value: "0.75", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policyJSON := fmt.Sprintf(`{
				"id": "p",
				"effectiveRules": [
					{"field": "f", "specSelector": "self", "enforcements": [{"range": %s}]}
				],
				"breakdown": {
					"fields": {"f": [{"specSelectors": ["self"], "specRef": "f", "formatter": {"builtin": "KeyValue"}}]},
					"specSelectors": {"self": {"query": "."}}
				}
			}`, tc.rng)

			var pol policyApi.GetGvkPolicyResp
			if err := json.Unmarshal([]byte(policyJSON), &pol); err != nil {
				t.Fatalf("decode policy: %v", err)
			}

			manifest := map[string]any{}
			dec := json.NewDecoder(bytes.NewReader([]byte(fmt.Sprintf(`{"apiVersion": "test/v1", "kind": "Synthetic", "f": %s}`, tc.value))))
			dec.UseNumber()
			if err := dec.Decode(&manifest); err != nil {
				t.Fatalf("decode workload: %v", err)
			}

			rules := ResolveRules(&pol)
			if len(rules) != 1 {
				t.Fatalf("expected 1 resolved rule, got %d", len(rules))
			}

			errs := RunRules(context.Background(), manifest, rules, testMaxErrors, AllCycles)
			if tc.wantError && len(errs) == 0 {
				t.Fatalf("range %s, value %s: expected a validation error, got none", tc.rng, tc.value)
			}
			if !tc.wantError && len(errs) != 0 {
				t.Fatalf("range %s, value %s: expected no error, got %q", tc.rng, tc.value, errs[0].Message)
			}
		})
	}
}
