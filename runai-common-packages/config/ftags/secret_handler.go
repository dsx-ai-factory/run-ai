/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"reflect"
)

type secretFieldHandler struct{}

func (h *secretFieldHandler) Tag() string {
	return "secret"
}

func (h *secretFieldHandler) HandleField(_ reflect.StructField, value reflect.Value) error {
	value.SetZero()
	return nil
}
