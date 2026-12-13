/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"reflect"
)

type Handler interface {
	Tag() string
	HandleField(field reflect.StructField, value reflect.Value) error
}

func NewSecretTagsWalker[C any]() *Walker[C] {
	return &Walker[C]{handler: &secretFieldHandler{}}
}

func NewBuildFlagTagsWalker[C any](rawBuildFlags string) *Walker[C] {
	return &Walker[C]{handler: &buildFlagHandler{rawBuildFlags: rawBuildFlags}}
}
