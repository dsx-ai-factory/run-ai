/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package distributed

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"gopkg.in/yaml.v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var FrameworkNotFound = errors.New("framework not found")

const (
	errorMissingDependencies    = "runai-public config, is missing \"Dependencies\" field"
	errorMissingOptional        = "runai-public config, is missing \"Optional\" field"
	errorRunAIPublicEmpty       = "failed to parse runai-public, got an empty config"
	errorParsingRunAIPublic     = "failed to parse runai-public, %v"
	errorFailedToGetClusterData = "failed to get cluster %s, data"
)

func readRunaiPublic(ctx context.Context, k8sClient client.Reader) (*runv1.RunaiPublic, error) {
	runaiPublicConfigMap := corev1.ConfigMap{}
	err := k8sClient.Get(ctx, client.ObjectKey{
		Namespace: constants.NamespaceRunAi,
		Name:      constants.RunaiPublicConfigMapName,
	}, &runaiPublicConfigMap)
	if err != nil {
		return nil, err
	}

	runaiPublicJson, ok := runaiPublicConfigMap.Data[constants.RunaiPublicConfigMapName]
	if !ok {
		return nil, fmt.Errorf(errorFailedToGetClusterData, constants.RunaiPublicConfigMapName)
	}
	if len(strings.TrimSpace(runaiPublicJson)) == 0 {
		return nil, errors.New(errorRunAIPublicEmpty)
	}

	var runaiPublic *runv1.RunaiPublic
	if err := yaml.Unmarshal([]byte(runaiPublicJson), &runaiPublic); err != nil {
		return nil, fmt.Errorf(errorParsingRunAIPublic, err)
	}
	return runaiPublic, nil
}

func distributedJobAvailable(runaiPublic *runv1.RunaiPublic, jobType string) (bool, string, bool, error) {
	if runaiPublic.Dependencies == nil {
		return false, "", false, errors.New(errorMissingDependencies)
	}
	if runaiPublic.Dependencies.Optional == nil {
		return false, "", false, errors.New(errorMissingOptional)
	}
	jobAvailableStatus, ok := runaiPublic.Dependencies.Optional[jobType]
	if !ok {
		return false, "", false, fmt.Errorf("job type %s is not supported, %w", jobType, FrameworkNotFound)
	}

	jobAvailable := ptr.Deref(jobAvailableStatus.Available, false)

	jobSuspendable := false
	if suspendComponent, ok := jobAvailableStatus.Components["suspend"]; ok {
		jobSuspendable = ptr.Deref(suspendComponent.Available, false)
	}

	return jobAvailable, jobAvailableStatus.Reason, jobSuspendable, nil
}
