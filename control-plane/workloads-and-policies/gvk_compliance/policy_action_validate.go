/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package gvk_compliance

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/validation"
	"k8s.io/apimachinery/pkg/api/resource"
)

// StepMaxAllowedDiff is the float tolerance for step-boundary checks. Floating
// point arithmetic on quantities like 1.0 / 0.1 may yield 9.9999999 or
// 10.0000001 — values within this distance of a whole-number step count are
// considered on the boundary. Same semantics as RangeEnforcement / QuantityRangeEnforcement.
const StepMaxAllowedDiff = 0.0001

// OnStep reports whether value lies on a step boundary from minAnchor. A step of
// 0 disables the check (treated as valid). Shared with policy-service rule validation.
func OnStep(value, step, minAnchor float64) bool {
	if step == 0 {
		return true
	}
	steps := (value - minAnchor) / step
	diff := math.Abs(steps - math.Round(steps))
	return diff <= StepMaxAllowedDiff
}

// ValidateFloat32RangeBounds checks internal consistency of a numeric range enforcement
// (min <= max, step > 0, step <= max-min when all three set). Used by policy-service
// and mirrors validateFloatRangeBounds / validateRangeEnforcement in policy-service.
func ValidateFloat32RangeBounds(minVal, maxVal, stepVal *float32) error {
	if minVal != nil && maxVal != nil && *minVal > *maxVal {
		return fmt.Errorf("range.min (%v) must be less than or equal to range.max (%v)", *minVal, *maxVal)
	}
	if stepVal != nil && *stepVal <= 0 {
		return fmt.Errorf("range.step must be greater than 0, got %v", *stepVal)
	}
	if minVal != nil && maxVal != nil && stepVal != nil {
		if span := *maxVal - *minVal; *stepVal > span {
			return fmt.Errorf("range.step (%v) must be less than or equal to range.max-range.min (%v)", *stepVal, span)
		}
	}
	return nil
}

// ValidateNumericElementAgainstRange validates one scalar against range bounds
// (same semantics as RangeEnforcement.Exec).
func ValidateNumericElementAgainstRange(element any, minVal, maxVal, stepVal *float32) error {
	element = decimalElement(element)
	if minVal != nil {
		if err := validation.Min(minBound(*minVal)).Validate(element); err != nil {
			return err
		}
	}
	if maxVal != nil {
		if err := validation.Max(maxBound(*maxVal)).Validate(element); err != nil {
			return err
		}
	}
	if stepVal != nil {
		numeric, err := validation.ToFloat(element)
		if err != nil {
			return err
		}
		anchor := float64(0)
		if minVal != nil {
			anchor = decimalBound(*minVal)
		}
		if !OnStep(numeric, decimalBound(*stepVal), anchor) {
			return fmt.Errorf("value %v must be a multiple of %v from %v", numeric, *stepVal, anchor)
		}
	}
	return nil
}

// decimalBound widens a float32 bound through its shortest decimal form, so a
// bound of 0.9 compares as 0.9 and not as 0.8999999761581421. Integral bounds
// are already exact and are widened as is, since their shortest float32 form
// can drop digits (1073741824 prints as 1.0737418e+09).
func decimalBound(v float32) float64 {
	f := float64(v)
	if f == math.Trunc(f) {
		return f
	}
	if d, err := strconv.ParseFloat(strconv.FormatFloat(f, 'g', -1, 32), 64); err == nil {
		return d
	}
	return f
}

// minBound and maxBound take the looser of the bound as decoded and its
// shortest decimal form. A value equal to the bound as written then passes,
// and a bound with more digits than float32 keeps (max 0.100000001) is not
// made stricter than before.
func minBound(v float32) float64 {
	return math.Min(float64(v), decimalBound(v))
}

func maxBound(v float32) float64 {
	return math.Max(float64(v), decimalBound(v))
}

// decimalElement converts a numeric string or json.Number to float64 at
// decimal precision. validation.ToFloat reads them through the quantity's
// AsApproximateFloat64, which can be off in the last bit ("0.3" becomes
// 0.30000000000000004), so a value equal to a bound would fail. The string must
// still parse as a quantity first, as in validation.ToFloat: strconv.ParseFloat
// alone also takes Go syntax such as "1_0" and "0x1p0". Strings that are not a
// quantity are left for validation.ToFloat to reject.
func decimalElement(element any) any {
	var s string
	switch e := element.(type) {
	case json.Number:
		s = string(e)
	case string:
		s = e
	default:
		return element
	}
	q, err := resource.ParseQuantity(s)
	if err != nil {
		return element
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsInf(f, 0) {
		return f
	}
	return q.AsFloat64Slow()
}

// ValidateQuantityRangeBounds checks min <= max, step > 0, and step <= max-min when all three set.
func ValidateQuantityRangeBounds(minQty, maxQty, stepQty *resource.Quantity) error {
	if minQty != nil && maxQty != nil && minQty.Cmp(*maxQty) > 0 {
		return fmt.Errorf("quantityRange.min (%s) must be less than or equal to quantityRange.max (%s)", minQty.String(), maxQty.String())
	}
	if stepQty != nil && stepQty.Sign() <= 0 {
		return fmt.Errorf("quantityRange.step must be greater than 0, got %s", stepQty.String())
	}
	if minQty != nil && maxQty != nil && stepQty != nil {
		span := maxQty.DeepCopy()
		span.Sub(*minQty)
		if stepQty.Cmp(span) > 0 {
			return fmt.Errorf("quantityRange.step (%s) must be less than or equal to quantityRange.max-quantityRange.min (%s)", stepQty.String(), span.String())
		}
	}
	return nil
}

// ValidateQuantityValueAgainstRange validates one parsed quantity against bounds
// (same semantics as QuantityRangeEnforcement.Exec).
func ValidateQuantityValueAgainstRange(q resource.Quantity, minQty, maxQty, stepQty *resource.Quantity) error {
	if minQty != nil && q.Cmp(*minQty) < 0 {
		return fmt.Errorf("value %s is below minimum %s", q.String(), minQty.String())
	}
	if maxQty != nil && q.Cmp(*maxQty) > 0 {
		return fmt.Errorf("value %s exceeds maximum %s", q.String(), maxQty.String())
	}
	if stepQty != nil {
		stepFloat := stepQty.AsApproximateFloat64()
		anchor := float64(0)
		if minQty != nil {
			anchor = minQty.AsApproximateFloat64()
		}
		if !OnStep(q.AsApproximateFloat64(), stepFloat, anchor) {
			return fmt.Errorf("value %s must be a multiple of %s from %s", q.String(), stepQty.String(), QuantityAnchorString(minQty))
		}
	}
	return nil
}

// QuantityAnchorString renders the step anchor for error messages (0 when no min).
func QuantityAnchorString(minQty *resource.Quantity) string {
	if minQty == nil {
		return "0"
	}
	return minQty.String()
}

// ParseQuantityString parses val as a Kubernetes resource quantity when val is a string.
func ParseQuantityString(val any) (resource.Quantity, error) {
	s, ok := val.(string)
	if !ok {
		return resource.Quantity{}, fmt.Errorf("expected string quantity, got %T", val)
	}
	return resource.ParseQuantity(s)
}
