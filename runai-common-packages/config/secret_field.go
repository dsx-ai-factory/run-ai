/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package config

import (
	"reflect"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config/ftags"
)

func newSecretFieldHandler() ftags.Handler {
	return &secretFieldHandler{}
}

type secretFieldHandler struct{}

func (h *secretFieldHandler) Tag() string {
	return "secret"
}

// HandleField drops what the environment or a config file put in a secret field,
// so the only value it can end up with is the one from the secrets source.
func (h *secretFieldHandler) HandleField(_ reflect.StructField, confField, _ reflect.Value) error {
	confField.SetZero()
	return nil
}
