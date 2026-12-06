/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

var raw = ""

func Load(dst any) error {
	rv := reflect.ValueOf(dst)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("buildflags: Load needs a non-nil pointer to a struct")
	}
	values, err := parse(raw)
	if err != nil {
		return err
	}

	var errs []error
	known := map[string]bool{}
	structValue := rv.Elem()
	for i := range structValue.NumField() {
		field, target := structValue.Type().Field(i), structValue.Field(i)
		key, tagged := field.Tag.Lookup("buildflag")
		if !tagged {
			continue
		}
		known[key] = true

		if !target.CanSet() {
			errs = append(errs, fmt.Errorf("buildflags: field %s must be exported", field.Name))
			continue
		}
		if kind := target.Kind(); kind != reflect.Bool && kind != reflect.String {
			errs = append(errs, fmt.Errorf("buildflags: field %s has unsupported type %s, use bool or string", field.Name, target.Type()))
			continue
		}

		target.SetZero()
		if def, ok := field.Tag.Lookup("default"); ok {
			if err := set(target, def); err != nil {
				errs = append(errs, fmt.Errorf("buildflags: default of %s: %w", field.Name, err))
			}
		}
		if value, ok := values[key]; ok {
			if err := set(target, value); err != nil {
				errs = append(errs, fmt.Errorf("buildflags: value of %q: %w", key, err))
			}
		}
	}

	for key := range values {
		if !known[key] {
			errs = append(errs, fmt.Errorf("buildflags: unknown flag %q", key))
		}
	}
	return errors.Join(errs...)
}

func parse(raw string) (map[string]string, error) {
	values := map[string]string{}
	if strings.TrimSpace(raw) == "" {
		return values, nil
	}
	for entry := range strings.SplitSeq(raw, ",") {
		key, value, ok := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("buildflags: malformed entry %q, want key=value", entry)
		}
		if _, dup := values[key]; dup {
			return nil, fmt.Errorf("buildflags: flag %q is set twice", key)
		}
		values[key] = strings.TrimSpace(value)
	}
	return values, nil
}

func set(target reflect.Value, value string) error {
	if target.Kind() == reflect.String {
		target.SetString(value)
		return nil
	}
	b, err := strconv.ParseBool(value)
	if err != nil {
		return fmt.Errorf("%q is not a boolean", value)
	}
	target.SetBool(b)
	return nil
}
