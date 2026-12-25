/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"reflect"
)

const tagKey = "config"

type Walker[C any] struct {
	handler Handler
}

func (w *Walker[C]) Walk(c C) error {
	return w.handleTaggedFields(c)
}

func (w *Walker[C]) handleTaggedFields(conf any) error {
	rv := reflect.ValueOf(conf)
	if !isPointerToStruct(rv) {
		return nil
	}

	rv = rv.Elem()
	rt := rv.Type()

	for i := 0; i < rt.NumField(); i++ {
		field := rt.Field(i)
		if !field.IsExported() {
			continue
		}

		if val, ok := field.Tag.Lookup(tagKey); ok && val == w.handler.Tag() {
			if err := w.handler.HandleField(field, rv.Field(i)); err != nil {
				return err
			}
		}

		if rv.Field(i).Kind() == reflect.Pointer && !rv.Field(i).IsNil() {
			if err := w.handleTaggedFields(rv.Field(i).Interface()); err != nil {
				return err
			}
		}

		if rv.Field(i).Kind() == reflect.Struct {
			if err := w.handleTaggedFields(rv.Field(i).Addr().Interface()); err != nil {
				return err
			}
		}
	}
	return nil
}

func isPointerToStruct(value reflect.Value) bool {
	return value.Kind() == reflect.Pointer && !value.IsNil() && value.Elem().Kind() == reflect.Struct
}
