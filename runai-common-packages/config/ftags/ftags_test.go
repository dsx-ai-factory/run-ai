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

type leaf struct {
	Marked   string `config:"marked"`
	Other    string `config:"other"`
	Untagged string
}

type tree struct {
	Marked   string `config:"marked"`
	Inner    leaf
	Ptr      *leaf
	NilPtr   *leaf
	Port     *int
	internal leaf
}

// markingHandler writes the default value followed by "!" into every field it is given.
type markingHandler struct {
	handled []string
	err     error
}

func (h *markingHandler) Tag() string {
	return "marked"
}

func (h *markingHandler) HandleField(field reflect.StructField, confField, defaultField reflect.Value) error {
	h.handled = append(h.handled, field.Name)
	confField.SetString(defaultField.String() + "!")
	return h.err
}

func TestApplyToTaggedFields(t *testing.T) {
	port := 8080
	conf := tree{
		Marked:   "env",
		Inner:    leaf{Marked: "env", Other: "env", Untagged: "env"},
		Ptr:      &leaf{Marked: "env", Other: "env"},
		Port:     &port,
		internal: leaf{Marked: "env"},
	}
	defaults := tree{Marked: "top", Inner: leaf{Marked: "inner"}}
	handler := &markingHandler{}

	if err := NewApplier(handler).ApplyToTaggedFields(&conf, &defaults); err != nil {
		t.Fatalf("ApplyToTaggedFields: %v", err)
	}

	if want := []string{"Marked", "Marked", "Marked"}; !slices.Equal(handler.handled, want) {
		t.Fatalf("handled fields: got %v, want %v", handler.handled, want)
	}
	if conf.Marked != "top!" {
		t.Fatalf("top level field: got %q, want %q", conf.Marked, "top!")
	}
	if want := (leaf{Marked: "inner!", Other: "env", Untagged: "env"}); conf.Inner != want {
		t.Fatalf("nested struct: got %+v, want %+v", conf.Inner, want)
	}
	if want := (leaf{Marked: "!", Other: "env"}); *conf.Ptr != want {
		t.Fatalf("pointer without a default: got %+v, want %+v", *conf.Ptr, want)
	}
	if conf.NilPtr != nil {
		t.Fatalf("nil pointer: got %+v, want nil", conf.NilPtr)
	}
	if conf.internal.Marked != "env" {
		t.Fatal("an unexported field must be left alone")
	}

	conf.Ptr = &leaf{Marked: "env"}
	defaults.Ptr = &leaf{Marked: "ptr"}
	if err := NewApplier(handler).ApplyToTaggedFields(&conf, &defaults); err != nil {
		t.Fatalf("ApplyToTaggedFields: %v", err)
	}
	if conf.Ptr.Marked != "ptr!" {
		t.Fatalf("pointer with a default: got %q, want %q", conf.Ptr.Marked, "ptr!")
	}
}

func TestApplyToTaggedFieldsReturnsHandlerError(t *testing.T) {
	tests := []struct {
		name string
		conf any
	}{
		{"top level field", &tree{}},
		{"nested field", &struct{ Inner leaf }{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantErr := errors.New("handler failed")
			handler := &markingHandler{err: wantErr}
			defaults := reflect.New(reflect.TypeOf(tt.conf).Elem()).Interface()

			err := NewApplier(handler).ApplyToTaggedFields(tt.conf, defaults)
			if !errors.Is(err, wantErr) {
				t.Fatalf("got %v, want %v", err, wantErr)
			}
			if len(handler.handled) != 1 {
				t.Fatalf("handled %d fields after the error, want it to stop at 1", len(handler.handled))
			}
		})
	}
}

func TestApplyToTaggedFieldsInputErrors(t *testing.T) {
	tests := []struct {
		name     string
		conf     any
		defaults any
	}{
		{"not a pointer", tree{}, &tree{}},
		{"nil pointer", (*tree)(nil), &tree{}},
		{"nil defaults", &tree{}, (*tree)(nil)},
		{"pointer to a non struct", new(bool), new(bool)},
		{"different types", &tree{}, &leaf{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewApplier(&markingHandler{}).ApplyToTaggedFields(tt.conf, tt.defaults)
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			if want := "ftags: need two pointers to the same struct type"; !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("error = %q, want it to start with %q", err, want)
			}
		})
	}
}
