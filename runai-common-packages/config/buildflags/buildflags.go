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

var setters = map[reflect.Kind]func(target reflect.Value, value string) error{
	reflect.String: func(target reflect.Value, value string) error {
		target.SetString(value)
		return nil
	},
	reflect.Bool: func(target reflect.Value, value string) error {
		b, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("%q is not a boolean", value)
		}
		target.SetBool(b)
		return nil
	},
}

// Apply makes every field of conf tagged config:"buildflag" depend on the build
// only: it takes the value of the same field in defaults, then the value the
// build set for the field's mapstructure key. Whatever conf held before is dropped.
func Apply(conf, defaults any) error {
	return apply(conf, defaults, raw)
}

func apply(conf, defaults any, raw string) error {
	dst, def := reflect.ValueOf(conf), reflect.ValueOf(defaults)
	if !isStructPointer(dst) || !isStructPointer(def) || dst.Type() != def.Type() {
		return fmt.Errorf("buildflags: need two pointers to the same struct type, got %T and %T", conf, defaults)
	}
	values, err := parse(raw)
	if err != nil {
		return fmt.Errorf("buildflags: %w", err)
	}
	if err := fill(dst.Elem(), def.Elem(), values); err != nil {
		return fmt.Errorf("buildflags: %w", err)
	}
	return nil
}

func fill(dst, def reflect.Value, values map[string]string) error {
	for i := range dst.NumField() {
		field, target, fallback := dst.Type().Field(i), dst.Field(i), def.Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Tag.Get("config") == "buildflag" {
			if err := setFlag(field, target, fallback, values); err != nil {
				return err
			}
			continue
		}

		if target.Kind() == reflect.Pointer {
			if !isStructPointer(target) {
				continue
			}
			target = target.Elem()
			if fallback.IsNil() {
				fallback = reflect.Zero(target.Type())
			} else {
				fallback = fallback.Elem()
			}
		}
		if target.Kind() == reflect.Struct {
			if err := fill(target, fallback, values); err != nil {
				return err
			}
		}
	}
	return nil
}

func setFlag(field reflect.StructField, target, fallback reflect.Value, values map[string]string) error {
	key, _, _ := strings.Cut(field.Tag.Get("mapstructure"), ",")
	if key == "" {
		return fmt.Errorf("field %s needs a mapstructure tag to name its build flag", field.Name)
	}
	set, supported := setters[target.Kind()]
	if !supported {
		return fmt.Errorf("field %s has unsupported type %s, use bool or string", field.Name, target.Type())
	}

	target.Set(fallback)
	if value, ok := values[key]; ok {
		if err := set(target, value); err != nil {
			return fmt.Errorf("value of %q: %w", key, err)
		}
	}
	return nil
}

func parse(raw string) (map[string]string, error) {
	values := map[string]string{}
	if raw == "" {
		return values, nil
	}
	for entry := range strings.SplitSeq(raw, ",") {
		key, value, ok := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("malformed entry %q, want key=value", entry)
		}
		if _, dup := values[key]; dup {
			return nil, fmt.Errorf("flag %q is set twice", key)
		}
		values[key] = strings.TrimSpace(value)
	}
	return values, nil
}

func isStructPointer(v reflect.Value) bool {
	return v.Kind() == reflect.Pointer && !v.IsNil() && v.Elem().Kind() == reflect.Struct
}
