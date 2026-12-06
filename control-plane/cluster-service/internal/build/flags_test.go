/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package build

import "testing"

func TestMocksAreOffWithoutBuildFlags(t *testing.T) {
	if UseMocks() {
		t.Fatal("a binary built without the use_mocks build flag must not use mocks")
	}
}
