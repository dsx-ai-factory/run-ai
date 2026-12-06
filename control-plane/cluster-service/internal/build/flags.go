/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package build

import "github.com/dsx-ai-factory/run-ai/runai-common-packages/config/buildflags"

type flags struct {
	UseMocks bool `buildflag:"use_mocks" default:"false"`
}

var loaded = buildflags.MustLoad[flags]()

func UseMocks() bool {
	return loaded.UseMocks
}
