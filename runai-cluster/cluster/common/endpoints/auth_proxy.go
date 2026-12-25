/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package endpoints

import (
	"crypto/sha256"
	"fmt"
)

// The networking plugin creates the auth proxy and other components address it
// (the external-workload-integrator publishes its URL), so the naming rule and
// the Service port live here, where both modules read them.
const (
	// AuthProxySuffix ends the name of every auth proxy Service and Deployment.
	AuthProxySuffix = "-auth-proxy"
	// AuthProxyServicePort is the port of every auth proxy Service.
	AuthProxyServicePort = 80
)

// AuthProxyName returns the name of the auth proxy Service and Deployment in
// front of a protected Service of the run.ai/endpoints annotation.
func AuthProxyName(serviceName string) string {
	name := serviceName + AuthProxySuffix
	const (
		maxResourceNameLength = 63
		hashLength            = 10
	)
	if len(name) <= maxResourceNameLength {
		return name
	}

	// Preserve existing names whenever Kubernetes accepts them. For longer
	// derived names, retain the resource-type suffix and hash the complete
	// original name so reconciliation stays deterministic without collisions.
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))[:hashLength]
	baseLength := maxResourceNameLength - len(AuthProxySuffix) - hashLength - 1
	return fmt.Sprintf("%s-%s%s", serviceName[:baseLength], digest, AuthProxySuffix)
}
