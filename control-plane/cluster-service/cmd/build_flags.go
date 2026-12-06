/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import "github.com/dsx-ai-factory/run-ai/runai-common-packages/config/buildflags"

type buildFlags struct {
	UseMocks bool `buildflag:"use_mocks" default:"false"`
}

var useMocks = buildflags.MustLoad[buildFlags]().UseMocks
