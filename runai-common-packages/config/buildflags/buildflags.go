/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import "strconv"

var useMocks = "false"

func UseMocks() bool {
	v, err := strconv.ParseBool(useMocks)
	return err == nil && v
}
