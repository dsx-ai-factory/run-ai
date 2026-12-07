/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// raw is set at link time: -ldflags "-X <this package>.raw=key=value,key=value".
var raw string

type Applier interface {
	Apply(conf, defaults any) error
}

func NewApplier() Applier {
	return &buildFlagsApplier{rawBuildFlags: raw}
}

type buildFlagsApplier struct {
	rawBuildFlags string
}

func (a *buildFlagsApplier) Apply(conf, defaults any) error {
	confValue, defaultsValue := reflect.ValueOf(conf), reflect.ValueOf(defaults)
	if !isPointerToStruct(confValue) || !isPointerToStruct(defaultsValue) || confValue.Type() != defaultsValue.Type() {
		return fmt.Errorf("buildflags: need two pointers to the same struct type, got %T and %T", conf, defaults)
	}
	flagValues, err := a.parseBuildFlags()
	if err != nil {
		return fmt.Errorf("buildflags: %w", err)
	}
	if err := a.applyBuildFlagsToStruct(confValue.Elem(), defaultsValue.Elem(), flagValues); err != nil {
		return fmt.Errorf("buildflags: %w", err)
	}
	return nil
}

func (a *buildFlagsApplier) parseBuildFlags() (map[string]string, error) {
	flagValues := map[string]string{}
	if a.rawBuildFlags == "" {
		return flagValues, nil
	}
	for entry := range strings.SplitSeq(a.rawBuildFlags, ",") {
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

func (a *buildFlagsApplier) applyBuildFlagsToStruct(confStruct, defaultsStruct reflect.Value, flagValues map[string]string) error {
	for i := range confStruct.NumField() {
		field := confStruct.Type().Field(i)
		confField, defaultField := confStruct.Field(i), defaultsStruct.Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Tag.Get("config") == "buildflag" {
			if err := a.applyBuildFlagToField(field, confField, defaultField, flagValues); err != nil {
				return err
			}
			continue
		}

		if confField.Kind() == reflect.Pointer {
			if !isPointerToStruct(confField) {
				continue
			}
			confField = confField.Elem()
			if defaultField.IsNil() {
				defaultField = reflect.Zero(confField.Type())
			} else {
				defaultField = defaultField.Elem()
			}
		}
		if confField.Kind() == reflect.Struct {
			if err := a.applyBuildFlagsToStruct(confField, defaultField, flagValues); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *buildFlagsApplier) applyBuildFlagToField(field reflect.StructField, confField, defaultField reflect.Value, flagValues map[string]string) error {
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

func isPointerToStruct(value reflect.Value) bool {
	return value.Kind() == reflect.Pointer && !value.IsNil() && value.Elem().Kind() == reflect.Struct
}
