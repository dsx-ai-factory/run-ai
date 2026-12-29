/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package structs

import "errors"

// ErrPermissionDenied is returned when the authorization service rejects the caller.
var ErrPermissionDenied = errors.New("unauthorized: insufficient permissions")
