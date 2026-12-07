/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"fmt"
	"reflect"
)

const tagKey = "config"

type Handler interface {
	Tag() string
	HandleField(field reflect.StructField, confField, defaultField reflect.Value) error
}

type Applier interface {
	ApplyToTaggedFields(conf, defaults any) error
}

func NewApplier(handler Handler) Applier {
	return &taggedFieldsApplier{handler: handler}
}

type taggedFieldsApplier struct {
	handler Handler
}

func (a *taggedFieldsApplier) ApplyToTaggedFields(conf, defaults any) error {
	confValue, defaultsValue := reflect.ValueOf(conf), reflect.ValueOf(defaults)
	if !isPointerToStruct(confValue) || !isPointerToStruct(defaultsValue) || confValue.Type() != defaultsValue.Type() {
		return fmt.Errorf("ftags: need two pointers to the same struct type, got %T and %T", conf, defaults)
	}
	return a.applyToStruct(confValue.Elem(), defaultsValue.Elem())
}

func (a *taggedFieldsApplier) applyToStruct(confStruct, defaultsStruct reflect.Value) error {
	for i := range confStruct.NumField() {
		field := confStruct.Type().Field(i)
		confField, defaultField := confStruct.Field(i), defaultsStruct.Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Tag.Get(tagKey) == a.handler.Tag() {
			if err := a.handler.HandleField(field, confField, defaultField); err != nil {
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
			if err := a.applyToStruct(confField, defaultField); err != nil {
				return err
			}
		}
	}
	return nil
}

func isPointerToStruct(value reflect.Value) bool {
	return value.Kind() == reflect.Pointer && !value.IsNil() && value.Elem().Kind() == reflect.Struct
}
