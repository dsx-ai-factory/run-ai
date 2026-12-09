/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config/bflags"
)

type defaultsSetter interface {
	SetDefaults()
}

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
