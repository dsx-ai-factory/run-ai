/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inferenceendpoint

import (
	"errors"
	"fmt"

	clustersapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

// EPPProfileLLMDRouterV11 is the endpoint picker profile backed by the pinned
// llm-d-router v1.1 image, which filters the replicas by prompt cache and then
// picks the least loaded one; it is the only profile the control plane accepts.
const EPPProfileLLMDRouterV11 = "llm-d-router-v1.1"

// GatewayClusterRequiredMessage is returned when a workload opts in on a cluster
// that has no administrator-enabled Gateway, for example an Ingress-only cluster.
const GatewayClusterRequiredMessage = "requires a Gateway cluster, but this cluster has no administrator-enabled Gateway"

// PrimaryContainerPortMessage is returned when a load-aware serving Service does
// not target a port of the primary leader container, for example when it targets
// a sidecar. The endpoint picker sends requests to that port directly.
const PrimaryContainerPortMessage = "distributed inference target port must address the primary leader container directly; proxy routing is unsupported"

// Defaults are cluster administrator choices shared by supported workload
// adapters. They do not establish runtime, authentication or URL compatibility.
type Defaults struct {
	GatewayName      string
	GatewayNamespace string
	EPPProfile       string
}

// ResolveDefaults returns nil for clusters that do not declare this integration.
// A declared but unavailable or misconfigured integration returns an error;
// callers must not silently fall back after selecting inference routing.
func ResolveDefaults(status *clustersapi.ClusterReportedStatus) (*Defaults, error) {
	return resolveDefaults(status, false)
}

// ResolveDefaultsForUpdate is ResolveDefaults for a workload that already
// opted in. It does not require the operands to be ready: an operand that
// restarts or rolls out must not block ordinary updates of a running workload,
// and the update is queued for the cluster either way. The cluster does not
// report the integration version while one of its components rolls out, so a
// missing version is accepted here; a version other than v1 and the Gateway
// settings are still rejected, because the update rebuilds the block.
func ResolveDefaultsForUpdate(status *clustersapi.ClusterReportedStatus) (*Defaults, error) {
	return resolveDefaults(status, true)
}

func resolveDefaults(status *clustersapi.ClusterReportedStatus, forUpdate bool) (*Defaults, error) {
	if status == nil || status.Config.Get() == nil {
		return nil, nil
	}
	config := status.Config.Get()
	if enabled := config.GatewayAPIEnabled.Get(); enabled == nil || !*enabled {
		return nil, errors.New(GatewayClusterRequiredMessage)
	}
	version := config.InferenceEndpointSchemaVersion.Get()
	if version == nil && !forUpdate {
		return nil, nil
	}
	if version != nil && *version != runv1.InferenceEndpointIntegrationV1 {
		return nil, fmt.Errorf("unsupported inference endpoint integration %q", *version)
	}
	// Operand status is keyed by the operator's operand name, not the Deployment
	// name: the agent reports as "agent" while its Deployment is runai-agent.
	if !forUpdate {
		operands := status.GetOperands()
		for _, name := range []string{"agent", "anyworkload-controller", "inference-endpoint-controller"} {
			if operand, found := operands[name]; !found || !operand.Ready {
				return nil, fmt.Errorf("inference endpoint integration requires ready operand %s", name)
			}
		}
	}
	name, namespace := config.GetGatewayName(), config.GetGatewayNamespace()
	if name == "" || len(validation.IsDNS1123Subdomain(name)) != 0 || namespace == "" || len(validation.IsDNS1123Label(namespace)) != 0 {
		return nil, fmt.Errorf("inference endpoint integration requires a valid administrator Gateway name and namespace")
	}
	return &Defaults{GatewayName: name, GatewayNamespace: namespace, EPPProfile: EPPProfileLLMDRouterV11}, nil
}
