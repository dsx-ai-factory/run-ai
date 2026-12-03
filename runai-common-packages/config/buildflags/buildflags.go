/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package buildflags holds values fixed at compile time with -ldflags -X.
// Unlike config, they cannot be changed by environment variables or files
// once the binary is built.
package buildflags

import "strconv"

// useMocks is set at build time: -ldflags "-X <this package>.useMocks=true".
// It must stay a string, since -X only sets string variables.
// Release builds leave it at "false".
var useMocks = "false"

// UseMocks reports whether this binary was built to replace the authorization
// client (and the other service clients) with permissive mocks.
// Integration-test builds only. Any value that is not a valid true boolean counts as false.
func UseMocks() bool {
	v, err := strconv.ParseBool(useMocks)
	return err == nil && v
}
