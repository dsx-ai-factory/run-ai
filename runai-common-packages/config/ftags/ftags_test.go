/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type nestedConf struct {
	Marked string `config:"mark"`
	Plain  string
}

type walkConf struct {
	Top          string `config:"mark"`
	Other        string `config:"other"`
	Plain        string
	Nested       nestedConf
	Ptr          *nestedConf
	NilPtr       *nestedConf
	PtrNoDefault *nestedConf
	Count        *int
	hidden       string `config:"mark"`
}

func (c *walkConf) SetDefaults() {
	c.Top = "top-default"
	c.Nested.Marked = "nested-default"
	c.Ptr = &nestedConf{Marked: "ptr-default"}
}

type valueConf struct{}

func (valueConf) SetDefaults() {}

type notAStruct int

func (*notAStruct) SetDefaults() {}

type recordingHandler struct {
	defaultsSeen []string
	err          error
}

func (h *recordingHandler) Tag() string {
	return "mark"
}

func (h *recordingHandler) HandleField(_ reflect.StructField, confField, defaultField reflect.Value) error {
	if h.err != nil {
		return h.err
	}
	h.defaultsSeen = append(h.defaultsSeen, defaultField.String())
	confField.SetString("handled")
	return nil
}

func TestWalkHandlesEveryTaggedField(t *testing.T) {
	count := 3
	conf := &walkConf{
		Top:          "from-env",
		Other:        "other",
		Plain:        "plain",
		Nested:       nestedConf{Marked: "from-env", Plain: "plain"},
		Ptr:          &nestedConf{Marked: "from-env"},
		PtrNoDefault: &nestedConf{Marked: "from-env"},
		Count:        &count,
		hidden:       "hidden",
	}
	handler := &recordingHandler{}
	walker := &Walker[defaultsSetter]{handler: handler}

	if err := walker.Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	handled := map[string]string{
		"Top":                 conf.Top,
		"Nested.Marked":       conf.Nested.Marked,
		"Ptr.Marked":          conf.Ptr.Marked,
		"PtrNoDefault.Marked": conf.PtrNoDefault.Marked,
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
	wantDefaults := []string{"top-default", "nested-default", "ptr-default", ""}
	if !slices.Equal(handler.defaultsSeen, wantDefaults) {
		t.Errorf("defaults given to the handler = %q, want %q", handler.defaultsSeen, wantDefaults)
	}
}

func TestWalkReturnsHandlerError(t *testing.T) {
	handlerErr := errors.New("handler failed")
	walker := &Walker[defaultsSetter]{handler: &recordingHandler{err: handlerErr}}

	err := walker.Walk(&walkConf{})
	if !errors.Is(err, handlerErr) {
		t.Fatalf("Walk error = %v, want it to wrap %v", err, handlerErr)
	}
	if !strings.HasPrefix(err.Error(), "ftags: ") {
		t.Fatalf("Walk error = %q, want the ftags prefix", err)
	}
}

func TestWalkReturnsNestedHandlerError(t *testing.T) {
	handlerErr := errors.New("handler failed")
	walker := &Walker[defaultsSetter]{handler: &nestedOnlyFailingHandler{err: handlerErr}}

	err := walker.Walk(&walkConf{Ptr: &nestedConf{}})
	if !errors.Is(err, handlerErr) {
		t.Fatalf("Walk error = %v, want it to wrap %v", err, handlerErr)
	}
}

type nestedOnlyFailingHandler struct {
	err error
}

func (h *nestedOnlyFailingHandler) Tag() string {
	return "mark"
}

func (h *nestedOnlyFailingHandler) HandleField(field reflect.StructField, _, _ reflect.Value) error {
	if field.Name == "Marked" {
		return h.err
	}
	return nil
}

func TestWalkRejectsWhatIsNotAPointerToStruct(t *testing.T) {
	number := notAStruct(1)
	tests := []struct {
		name string
		conf defaultsSetter
	}{
		{"nil", nil},
		{"nil pointer", (*walkConf)(nil)},
		{"struct value", valueConf{}},
		{"pointer to a non-struct", &number},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			walker := &Walker[defaultsSetter]{handler: &recordingHandler{}}
			err := walker.Walk(tt.conf)
			if err == nil || !strings.Contains(err.Error(), "ftags: need a pointer to a struct") {
				t.Fatalf("Walk error = %v, want a pointer-to-struct error", err)
			}
		})
	}
}
