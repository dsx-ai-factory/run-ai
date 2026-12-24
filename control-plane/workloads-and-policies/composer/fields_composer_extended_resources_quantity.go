/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"fmt"
	"net/http"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	k8shelper "k8s.io/kubernetes/pkg/apis/core/v1/helper"
)

// validateExtendedResourceQuantity checks the quantity of a non-excluded
// compute.extendedResources entry. It returns a 400 when the quantity does not
// parse, and, when resourceName is a Kubernetes extended resource name, when the
// quantity is not a whole number. Kubernetes only accepts integer quantities for
// extended resources, so without this check a value such as "0.5" is accepted by
// the API and the pod is rejected later, at creation. Native resource names keep
// the Kubernetes rules, which allow fractions.
func validateExtendedResourceQuantity(resourceName, quantity string) *workloadsApi.Error {
	parsed, err := resource.ParseQuantity(quantity)
	if err != nil {
		return workloadsApi.NewError(http.StatusBadRequest, fmt.Sprintf("malformed quantity: %v", err.Error()))
	}
	if !k8shelper.IsExtendedResourceName(corev1.ResourceName(resourceName)) {
		return nil
	}
	// Same rule the Kubernetes API server applies to integer resources.
	if parsed.MilliValue()%1000 != 0 {
		return workloadsApi.NewError(http.StatusBadRequest,
			fmt.Sprintf("compute.extendedResources: quantity %q for %q must be a whole number", quantity, resourceName))
	}
	return nil
}
