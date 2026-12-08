/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"fmt"
	"reflect"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config/bflags"
)

const tagKey = "config"

// defaultsSetter lets the config package use its own Configer as the walker's
// argument type, without this package importing the package that imports it.
type defaultsSetter interface {
	SetDefaults()
}

type Handler interface {
	Tag() string
	HandleField(field reflect.StructField, confField, defaultField reflect.Value) error
}

func NewSecretTagsWalker[C defaultsSetter]() *Walker[C] {
	return &Walker[C]{handler: &secretFieldHandler{}}
}

func NewBuildFlagTagsWalker[C defaultsSetter]() *Walker[C] {
	return &Walker[C]{handler: &buildFlagHandler{parser: bflags.NewParser()}}
}

type Walker[C defaultsSetter] struct {
	handler Handler
}

func (w *Walker[C]) Walk(c C) error {
	confValue := reflect.ValueOf(c)
	if !isPointerToStruct(confValue) {
		return fmt.Errorf("ftags: need a pointer to a struct, got %T", c)
	}
	defaults := reflect.New(confValue.Type().Elem()).Interface().(defaultsSetter)
	defaults.SetDefaults()
	if err := w.walkStruct(confValue.Elem(), reflect.ValueOf(defaults).Elem()); err != nil {
		return fmt.Errorf("ftags: %w", err)
	}
	return nil
}

func (w *Walker[C]) walkStruct(confStruct, defaultsStruct reflect.Value) error {
	for i := range confStruct.NumField() {
		field := confStruct.Type().Field(i)
		confField, defaultField := confStruct.Field(i), defaultsStruct.Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Tag.Get(tagKey) == w.handler.Tag() {
			if err := w.handler.HandleField(field, confField, defaultField); err != nil {
				return err
			}
			continue
		}
		if err := w.walkNestedStruct(confField, defaultField); err != nil {
			return err
		}
	}
	return nil
}

func (w *Walker[C]) walkNestedStruct(confField, defaultField reflect.Value) error {
	if confField.Kind() == reflect.Pointer {
		if !isPointerToStruct(confField) {
			return nil
		}
		confField = confField.Elem()
		if defaultField.IsNil() {
			defaultField = reflect.Zero(confField.Type())
		} else {
			defaultField = defaultField.Elem()
		}
	}
	if confField.Kind() != reflect.Struct {
		return nil
	}
	return w.walkStruct(confField, defaultField)
}

func isPointerToStruct(value reflect.Value) bool {
	return value.Kind() == reflect.Pointer && !value.IsNil() && value.Elem().Kind() == reflect.Struct
}
