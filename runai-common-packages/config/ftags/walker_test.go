/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

type nestedConf struct {
	Marked string `config:"mark"`
	Plain  string
}

type walkConf struct {
	Top    string `config:"mark"`
	Other  string `config:"other"`
	Plain  string
	Nested nestedConf
	Ptr    *nestedConf
	NilPtr *nestedConf
	Count  *int
	hidden string `config:"mark"`
}

type recordingHandler struct {
	fieldsSeen []string
	err        error
}

func (h *recordingHandler) Tag() string {
	return "mark"
}

func (h *recordingHandler) HandleField(field reflect.StructField, value reflect.Value) error {
	if h.err != nil {
		return h.err
	}
	h.fieldsSeen = append(h.fieldsSeen, field.Name)
	value.SetString("handled")
	return nil
}

func TestWalkHandlesEveryTaggedField(t *testing.T) {
	count := 3
	conf := &walkConf{
		Top:    "from-env",
		Other:  "other",
		Plain:  "plain",
		Nested: nestedConf{Marked: "from-env", Plain: "plain"},
		Ptr:    &nestedConf{Marked: "from-env"},
		Count:  &count,
		hidden: "hidden",
	}
	handler := &recordingHandler{}
	walker := &Walker[any]{handler: handler}

	if err := walker.Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	handled := map[string]string{
		"Top":           conf.Top,
		"Nested.Marked": conf.Nested.Marked,
		"Ptr.Marked":    conf.Ptr.Marked,
	}
	for name, got := range handled {
		if got != "handled" {
			t.Errorf("%s = %q, want it handled", name, got)
		}
	}
	if conf.Other != "other" || conf.Plain != "plain" || conf.Nested.Plain != "plain" || conf.hidden != "hidden" {
		t.Errorf("fields without the handler's tag, or unexported, must stay as they were: %+v", conf)
	}
	if conf.NilPtr != nil || *conf.Count != 3 {
		t.Errorf("a nil pointer and a pointer to a non-struct must stay as they were: %+v", conf)
	}
	wantFields := []string{"Top", "Marked", "Marked"}
	if !slices.Equal(handler.fieldsSeen, wantFields) {
		t.Errorf("fields given to the handler = %q, want %q", handler.fieldsSeen, wantFields)
	}
}

func TestWalkReturnsHandlerError(t *testing.T) {
	handlerErr := errors.New("handler failed")
	tests := []struct {
		name    string
		handler Handler
		conf    *walkConf
	}{
		{"top-level field", &recordingHandler{err: handlerErr}, &walkConf{}},
		{"field of a nested struct", &nestedOnlyFailingHandler{err: handlerErr}, &walkConf{}},
		{"field under a pointer", &nestedOnlyFailingHandler{err: handlerErr}, &walkConf{Nested: nestedConf{Marked: "skip"}, Ptr: &nestedConf{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			walker := &Walker[any]{handler: tt.handler}
			if err := walker.Walk(tt.conf); !errors.Is(err, handlerErr) {
				t.Fatalf("Walk error = %v, want %v", err, handlerErr)
			}
		})
	}
}

type nestedOnlyFailingHandler struct {
	err error
}

func (h *nestedOnlyFailingHandler) Tag() string {
	return "mark"
}

func (h *nestedOnlyFailingHandler) HandleField(field reflect.StructField, value reflect.Value) error {
	if field.Name != "Marked" || value.String() == "skip" {
		return nil
	}
	return h.err
}

func TestWalkIgnoresWhatIsNotAPointerToStruct(t *testing.T) {
	number := 1
	tests := []struct {
		name string
		conf any
	}{
		{"nil", nil},
		{"nil pointer", (*walkConf)(nil)},
		{"struct value", walkConf{Top: "from-env"}},
		{"pointer to a non-struct", &number},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := &recordingHandler{}
			walker := &Walker[any]{handler: handler}
			if err := walker.Walk(tt.conf); err != nil {
				t.Fatalf("Walk: %v", err)
			}
			if len(handler.fieldsSeen) != 0 {
				t.Fatalf("the handler must not be called, got %q", handler.fieldsSeen)
			}
		})
	}
}
