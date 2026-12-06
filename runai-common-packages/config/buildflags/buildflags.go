/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package buildflags

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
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

func Load[T any]() (T, error) {
	return load[T](raw)
}

func MustLoad[T any]() T {
	flags, err := Load[T]()
	if err != nil {
		panic(err)
	}
	return flags
}

func load[T any](raw string) (T, error) {
	var flags, zero T
	if err := fill(reflect.ValueOf(&flags).Elem(), raw); err != nil {
		return zero, fmt.Errorf("buildflags: %w", err)
	}
	return flags, nil
}

func fill(dst reflect.Value, raw string) error {
	if dst.Kind() != reflect.Struct {
		return fmt.Errorf("%s is not a struct", dst.Type())
	}
	values, err := parse(raw)
	if err != nil {
		return err
	}

	for i := range dst.NumField() {
		field, target := dst.Type().Field(i), dst.Field(i)
		key, tagged := field.Tag.Lookup("buildflag")
		if !tagged {
			continue
		}
		if !field.IsExported() {
			return fmt.Errorf("field %s must be exported", field.Name)
		}
		set, supported := setters[target.Kind()]
		if !supported {
			return fmt.Errorf("field %s has unsupported type %s, use bool or string", field.Name, target.Type())
		}

		if def, ok := field.Tag.Lookup("default"); ok {
			if err := set(target, def); err != nil {
				return fmt.Errorf("default of %s: %w", field.Name, err)
			}
		}
		if value, ok := values[key]; ok {
			if err := set(target, value); err != nil {
				return fmt.Errorf("value of %q: %w", key, err)
			}
			delete(values, key)
		}
	}

	if len(values) > 0 {
		return fmt.Errorf("unknown flags: %s", strings.Join(slices.Sorted(maps.Keys(values)), ", "))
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
