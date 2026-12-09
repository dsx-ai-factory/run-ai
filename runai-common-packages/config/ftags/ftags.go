/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config/bflags"
)

// defaultsSetter lets the config package use its own Configer as the walker's
// argument type, without this package importing the package that imports it.
type defaultsSetter interface {
	SetDefaults()
}

// Handler acts on one tagged field of conf. fieldPath is the index of the field
// at each level of nesting, as reflect.Value.FieldByIndex takes it.
type Handler interface {
	Tag() string
	HandleField(conf defaultsSetter, fieldPath []int) error
}

func NewSecretTagsWalker[C defaultsSetter]() *Walker[C] {
	return &Walker[C]{handler: &secretFieldHandler{}}
}

func NewBuildFlagTagsWalker[C defaultsSetter]() *Walker[C] {
	return &Walker[C]{handler: &buildFlagHandler{parser: bflags.NewParser()}}
}
