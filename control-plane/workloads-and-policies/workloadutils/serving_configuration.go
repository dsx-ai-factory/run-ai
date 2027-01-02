/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workloadutils

import (
	"context"
	"errors"
	"fmt"

	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
)

func ValidateAndHandelServingConfigurationFields(ctx context.Context, responseSpec *workloadsApi.SupersetSpec, clusterId string) error {
	servingConfiguration := responseSpec.ServingConfiguration.Get()

	// we only validate the serving configuration RequestTimeoutSeconds vs the cluster version.
	// for InitializationTimeoutSeconds is handled for old cluster versions in the synchronizeInitializationTimeouts function
	// we set the InitializationTimeoutSeconds in the Autoscaling section
	if servingConfiguration != nil && servingConfiguration.RequestTimeoutSeconds.IsSet() {
		clusterCapabilityChecker := checker.NewClusterCapabilitiesChecker(clusterId)
		clusterSupportMin, err := clusterCapabilityChecker.ValidateClusterCapability(ctx, checker.MinVersionOfInferenceServingConfiguration)
		if err != nil {
			return err
		}

		if !clusterSupportMin {
			return errors.New("RequestTimeoutSeconds is not supported in this cluster (minimal supported cluster version: 2.22)")
		}
	}

	SynchronizeInitializationTimeouts(responseSpec)
	return nil
}

// ValidateServingTimeouts rejects a responseStartTimeoutSeconds or idleTimeoutSeconds that is
// larger than an explicitly set requestTimeoutSeconds, since the request timeout would always
// fire first. When requestTimeoutSeconds is not set, Knative's revision timeout applies and
// the values are not compared here.
func ValidateServingTimeouts(sc *workloadsApi.ServingConfiguration) error {
	if sc == nil {
		return nil
	}
	requestTimeout := sc.RequestTimeoutSeconds.Get()
	if requestTimeout == nil {
		return nil
	}
	for _, t := range []struct {
		name  string
		value *int32
	}{
		{"responseStartTimeoutSeconds", sc.ResponseStartTimeoutSeconds.Get()},
		{"idleTimeoutSeconds", sc.IdleTimeoutSeconds.Get()},
	} {
		if t.value != nil && *t.value > *requestTimeout {
			return fmt.Errorf("servingConfiguration.%s (%d) must not be larger than servingConfiguration.requestTimeoutSeconds (%d)",
				t.name, *t.value, *requestTimeout)
		}
	}
	return nil
}

// SynchronizeInitializationTimeouts synchronizes InitializationTimeoutSeconds between Autoscaling and ServingConfiguration.
// 1. If ServingConfiguration.InitializationTimeoutSeconds is set, it overrides Autoscaling.InitializationTimeoutSeconds.
// 2. Else, if Autoscaling.InitializationTimeoutSeconds is set, it's used for ServingConfiguration.InitializationTimeoutSeconds.
func SynchronizeInitializationTimeouts(responseSpec *workloadsApi.SupersetSpec) {
	autoscalingFields := responseSpec.Autoscaling.Get()
	servingConfiguration := responseSpec.ServingConfiguration.Get()

	if servingConfiguration != nil && servingConfiguration.InitializationTimeoutSeconds.IsSet() {
		// Case 1: ServingConfiguration's timeout is set; apply it to Autoscaling.
		scTimeoutVal := servingConfiguration.InitializationTimeoutSeconds.Get()
		if autoscalingFields != nil {
			autoscalingFields.InitializationTimeoutSeconds.Set(scTimeoutVal)
		} else {
			// If Autoscaling doesn't exist, create it. and set the InitializationTimeoutSeconds.
			newAutoscalingConfig := workloadsApi.AutoScaling{}
			newAutoscalingConfig.InitializationTimeoutSeconds.Set(scTimeoutVal)
			responseSpec.Autoscaling.Set(&newAutoscalingConfig)
		}
	} else {
		// Case 2: ServingConfiguration's timeout is NOT set.
		// If Autoscaling's timeout IS set, apply it to ServingConfiguration.
		if autoscalingFields != nil && autoscalingFields.InitializationTimeoutSeconds.IsSet() {
			asTimeoutVal := autoscalingFields.InitializationTimeoutSeconds.Get()
			if servingConfiguration == nil {
				// If ServingConfiguration doesn't exist, create it.
				newServingConfig := workloadsApi.ServingConfiguration{}
				newServingConfig.InitializationTimeoutSeconds.Set(asTimeoutVal)
				responseSpec.ServingConfiguration.Set(&newServingConfig)
			} else {
				// ServingConfiguration exists, set its timeout.
				servingConfiguration.InitializationTimeoutSeconds.Set(asTimeoutVal)
			}
		}
	}
}
