/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package config

import (
	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
)

type AdmissionControllerConfig struct {
	// UseDebugLogLevel enables debug logging, which includes
	// the full body of every admission request and response
	UseDebugLogLevel bool `mapstructure:"USE_DEBUG_LOG_LEVEL"`
}

func (a *AdmissionControllerConfig) SetDefaults() {
	a.UseDebugLogLevel = false
}

func Config() AdmissionControllerConfig {
	return *rcpconfig.Get[*AdmissionControllerConfig]()
}
