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

type secretFieldHandler struct{}

func (h *secretFieldHandler) Tag() string {
	return "secret"
}

// HandleField drops what the environment or a config file put in a secret field,
// so the only value it can end up with is the one from the secrets source.
func (h *secretFieldHandler) HandleField(conf defaultsSetter, fieldPath []int) error {
	reflect.ValueOf(conf).Elem().FieldByIndex(fieldPath).SetZero()
	return nil
}

type buildFlagsParser interface {
	Parse() (map[string]string, error)
}

type buildFlagHandler struct {
	parser buildFlagsParser
}

func (h *buildFlagHandler) Tag() string {
	return "bflag"
}

func (h *buildFlagHandler) HandleField(conf defaultsSetter, fieldPath []int) error {
	flagValues, err := h.parser.Parse()
	if err != nil {
		return fmt.Errorf("build flags: %w", err)
	}
	confStruct := reflect.ValueOf(conf).Elem()
	field := confStruct.Type().FieldByIndex(fieldPath)
	confField := confStruct.FieldByIndex(fieldPath)
	if err := h.applyBuildFlagToField(field, confField, h.defaultOf(conf, fieldPath), flagValues); err != nil {
		return fmt.Errorf("build flags: %w", err)
	}
	return nil
}

func (h *buildFlagHandler) defaultOf(conf defaultsSetter, fieldPath []int) reflect.Value {
	confType := reflect.TypeOf(conf).Elem()
	defaults := reflect.New(confType)
	defaults.Interface().(defaultsSetter).SetDefaults()
	defaultField, err := defaults.Elem().FieldByIndexErr(fieldPath)
	if err != nil {
		// The field sits under a pointer that SetDefaults leaves nil.
		return reflect.Zero(confType.FieldByIndex(fieldPath).Type)
	}
	return defaultField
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
