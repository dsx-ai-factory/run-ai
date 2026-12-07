/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package bflags

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config/ftags"
)

// raw is set at link time: -ldflags "-X <this package>.raw=key=value,key=value".
var raw string

func NewHandler() ftags.Handler {
	return &buildFlagHandler{rawBuildFlags: raw}
}

type buildFlagHandler struct {
	rawBuildFlags string
}

func (h *buildFlagHandler) Tag() string {
	return "bflag"
}

func (h *buildFlagHandler) HandleField(field reflect.StructField, confField, defaultField reflect.Value) error {
	flagValues, err := h.parseBuildFlags()
	if err != nil {
		return fmt.Errorf("bflags: %w", err)
	}
	if err := h.applyBuildFlagToField(field, confField, defaultField, flagValues); err != nil {
		return fmt.Errorf("bflags: %w", err)
	}
	return nil
}

func (h *buildFlagHandler) parseBuildFlags() (map[string]string, error) {
	flagValues := map[string]string{}
	if h.rawBuildFlags == "" {
		return flagValues, nil
	}
	for entry := range strings.SplitSeq(h.rawBuildFlags, ",") {
		key, value, ok := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("malformed entry %q, want key=value", entry)
		}
		if _, duplicate := flagValues[key]; duplicate {
			return nil, fmt.Errorf("flag %q is set twice", key)
		}
		flagValues[key] = strings.TrimSpace(value)
	}
	return flagValues, nil
}

func (h *buildFlagHandler) applyBuildFlagToField(field reflect.StructField, confField, defaultField reflect.Value, flagValues map[string]string) error {
	flagKey, _, _ := strings.Cut(field.Tag.Get("mapstructure"), ",")
	if flagKey == "" {
		return fmt.Errorf("field %s needs a mapstructure tag to name its build flag", field.Name)
	}
	if kind := confField.Kind(); kind != reflect.Bool && kind != reflect.String {
		return fmt.Errorf("field %s has unsupported type %s, use bool or string", field.Name, confField.Type())
	}

	confField.Set(defaultField)
	flagValue, isSet := flagValues[flagKey]
	if !isSet {
		return nil
	}
	if confField.Kind() == reflect.String {
		confField.SetString(flagValue)
		return nil
	}
	parsed, err := strconv.ParseBool(flagValue)
	if err != nil {
		return fmt.Errorf("value of %q: %q is not a boolean", flagKey, flagValue)
	}
	confField.SetBool(parsed)
	return nil
}
