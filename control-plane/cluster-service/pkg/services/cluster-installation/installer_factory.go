/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cluster_installation

import (
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
)

// Installer renders the install instructions of one installation type.
type Installer interface {
	Render(data *InstallationData) string
}

// NewInstallerFactory returns the Installer of the given type. An empty type means helm, the API default.
func NewInstallerFactory(installationType api.ClusterInstallationTypeEnum) (Installer, error) {
	switch installationType {
	case "", api.CLUSTERINSTALLATIONTYPEENUM_HELM:
		return HelmInstaller{}, nil
	case api.CLUSTERINSTALLATIONTYPEENUM_INSTALLER:
		return GuidedInstaller{}, nil
	default:
		return nil, fmt.Errorf("unsupported installation type %q", installationType)
	}
}
