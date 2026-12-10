/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"fmt"
	"reflect"
	"slices"
)

const tagKey = "config"

type Walker[C defaultsSetter] struct {
	handler Handler
}

func (w *Walker[C]) Walk(c C) error {
	confValue := reflect.ValueOf(c)
	if !isPointerToStruct(confValue) {
		return fmt.Errorf("ftags: need a pointer to a struct, got %T", c)
	}
	if err := w.handleTaggedFields(c, confValue.Elem(), nil); err != nil {
		return fmt.Errorf("ftags: %w", err)
	}
	return nil
}

func (w *Walker[C]) handleTaggedFields(c C, structValue reflect.Value, structPath []int) error {
	for i := range structValue.NumField() {
		field := structValue.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		fieldValue := structValue.Field(i)
		fieldPath := append(slices.Clone(structPath), i)

		if field.Tag.Get(tagKey) == w.handler.Tag() {
			if err := w.handler.HandleField(c, fieldPath); err != nil {
				return err
			}
			continue
		}

		if isPointerToStruct(fieldValue) {
			fieldValue = fieldValue.Elem()
		}
		if fieldValue.Kind() == reflect.Struct {
			if err := w.handleTaggedFields(c, fieldValue, fieldPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func isPointerToStruct(value reflect.Value) bool {
	return value.Kind() == reflect.Pointer && !value.IsNil() && value.Elem().Kind() == reflect.Struct
}
