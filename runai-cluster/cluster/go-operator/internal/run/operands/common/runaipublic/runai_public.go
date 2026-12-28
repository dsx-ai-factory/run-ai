/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaipublic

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

const (
	ErrorMissingDependencies    = "runai-public config, is missing \"Dependencies\" field"
	ErrorMissingOptional        = "runai-public config, is missing \"Optional\" field"
	ErrorMissingConfiguration   = "runai-public config, is missing \"Configuration\" field"
	ErrorRunAIPublicEmpty       = "failed to parse runai-public, got an empty config"
	ErrorParsingRunAIPublic     = "failed to parse runai-public, %v"
	ErrorFailedToGetClusterData = "failed to get cluster %s, data"
	KnativeKey                  = "knative"
	SnapshotKey                 = "snapshot"
)

type Handler struct {
	ctx         context.Context
	k8sClient   client.Reader
	runaiPublic *runv1.RunaiPublic
}

func NewRunaiPublicHandler(ctx context.Context, k8sClient client.Reader) *Handler {
	return &Handler{
		ctx:       ctx,
		k8sClient: k8sClient,
	}
}

func (h *Handler) getRunaiPublicConfigMap() error {
	runaiPublicConfigMap := corev1.ConfigMap{}
	err := h.k8sClient.Get(h.ctx, client.ObjectKey{
		Namespace: constants.NamespaceRunAi,
		Name:      constants.RunaiPublicConfigMapName,
	}, &runaiPublicConfigMap)
	if err != nil {
		return err
	}
	return h.generateRunAIPublic(&runaiPublicConfigMap)
}

func (h *Handler) generateRunAIPublic(runaiPublicConfigMap *corev1.ConfigMap) error {
	if runaiPublicJson, ok := runaiPublicConfigMap.Data[constants.RunaiPublicConfigMapName]; ok {
		if len(strings.TrimSpace(runaiPublicJson)) == 0 {
			return errors.New(ErrorRunAIPublicEmpty)
		}
		err := yaml.Unmarshal([]byte(runaiPublicJson), &h.runaiPublic)
		if err != nil {
			return fmt.Errorf(ErrorParsingRunAIPublic, err)
		}
		return nil
	}
	return fmt.Errorf(ErrorFailedToGetClusterData, constants.RunaiPublicConfigMapName)
}

func (h *Handler) IsKnativeAvailable() (bool, string, error) {
	if h.runaiPublic == nil {
		err := h.getRunaiPublicConfigMap()
		if err != nil {
			return false, "", fmt.Errorf("invalid workload: %w", err)
		}
	}

	if h.runaiPublic.Dependencies == nil {
		return false, "", errors.New(ErrorMissingDependencies)
	}
	if h.runaiPublic.Dependencies.Optional == nil {
		return false, "", errors.New(ErrorMissingOptional)
	}

	knativeAvailableStatus := h.runaiPublic.Dependencies.Optional[KnativeKey]
	jobAvailable := ptr.Deref(knativeAvailableStatus.Available, false)

	return jobAvailable, knativeAvailableStatus.Reason, nil
}

func (h *Handler) IsSnapshotCRDInstalled() (bool, string, error) {
	if h.runaiPublic == nil {
		err := h.getRunaiPublicConfigMap()
		if err != nil {
			return false, "", fmt.Errorf("read runai-public: %w", err)
		}
	}

	if h.runaiPublic.Dependencies == nil {
		return false, "", errors.New(ErrorMissingDependencies)
	}
	if h.runaiPublic.Dependencies.Optional == nil {
		return false, "", errors.New(ErrorMissingOptional)
	}

	crdStatus := h.runaiPublic.Dependencies.Optional[SnapshotKey].Components[runv1.SnapshotComponentCRD]

	return ptr.Deref(crdStatus.Available, false), crdStatus.Reason, nil
}

func (h *Handler) SnapshotAgentNodeSelector() (string, error) {
	if h.runaiPublic == nil {
		err := h.getRunaiPublicConfigMap()
		if err != nil {
			return "", fmt.Errorf("read runai-public: %w", err)
		}
	}

	if h.runaiPublic.Configuration == nil {
		return "", errors.New(ErrorMissingConfiguration)
	}

	return ptr.Deref(h.runaiPublic.Configuration.SnapshotAgentNodeSelector, ""), nil
}
