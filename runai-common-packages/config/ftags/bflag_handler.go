/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

type buildFlagHandler struct {
	flagValues map[string]string
	parseErr   error
}

func newBuildFlagHandler(rawBuildFlags string) *buildFlagHandler {
	flagValues, err := parseBuildFlags(rawBuildFlags)
	return &buildFlagHandler{flagValues: flagValues, parseErr: err}
}

func (h *buildFlagHandler) Tag() string {
	return "bflag"
}

func (h *buildFlagHandler) HandleField(field reflect.StructField, value reflect.Value) error {
	if h.parseErr != nil {
		return h.parseErr
	}
	flagKey, err := buildFlagKey(field, value)
	if err != nil {
		return err
	}
	value.SetZero()
	if len(h.flagValues) == 0 {
		return nil
	}
	return h.setBuildFlagValue(flagKey, value)
}

func parseBuildFlags(rawBuildFlags string) (map[string]string, error) {
	flagValues := map[string]string{}
	if rawBuildFlags == "" {
		return flagValues, nil
	}
	for entry := range strings.SplitSeq(rawBuildFlags, ",") {
		key, value, ok := strings.Cut(entry, ":")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("build flags error: malformed entry %q, want key:value", entry)
		}
		if _, duplicate := flagValues[key]; duplicate {
			return nil, fmt.Errorf("build flags error: flag %q is set twice", key)
		}
		flagValues[key] = strings.TrimSpace(value)
	}
	return flagValues, nil
}

func buildFlagKey(field reflect.StructField, value reflect.Value) (string, error) {
	flagKey, _, _ := strings.Cut(field.Tag.Get("mapstructure"), ",")
	if flagKey == "" {
		return "", fmt.Errorf("build flags error: field %s needs a mapstructure tag to name its build flag", field.Name)
	}
	if kind := value.Kind(); kind != reflect.Bool && kind != reflect.String {
		return "", fmt.Errorf("build flags error: field %s has unsupported type %s, use bool or string", field.Name, value.Type())
	}
	return flagKey, nil
}

func (h *buildFlagHandler) setBuildFlagValue(flagKey string, value reflect.Value) error {
	flagValue, isSet := h.flagValues[flagKey]
	if !isSet {
		return nil
	}
	if value.Kind() == reflect.String {
		value.SetString(flagValue)
		return nil
	}
	parsed, err := strconv.ParseBool(flagValue)
	if err != nil {
		return fmt.Errorf("build flags error: value of %q: %q is not a boolean", flagKey, flagValue)
	}
	value.SetBool(parsed)
	return nil
}
