/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config/buildflags"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

type BuildFlags struct {
	UseMocks bool `buildflag:"use_mocks" default:"false"`
}

var buildFlags BuildFlags

func loadBuildFlags() {
	var err error
	if buildFlags, err = buildflags.Load[BuildFlags](); err != nil {
		logging.Fatalf("Invalid build flags: %v", err)
	}
}
