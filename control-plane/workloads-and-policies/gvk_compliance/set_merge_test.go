/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package gvk_compliance

import (
	"context"
	"reflect"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/conjungo"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("arrayMergeByKey", func() {
	It("returns the target unchanged when src is empty", func() {
		opts := newSetMergeOptions(true, &RuntimeArrayKey{SpecField: "name"}, false)
		want := map[string]any{"name": "a", "v": 1}
		target := reflect.ValueOf([]any{want})
		src := reflect.ValueOf([]any{})
		out, err := arrayMergeByKey(target, src, opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(out.Pointer()).To(Equal(target.Pointer()))
		Expect(out.Len()).To(Equal(1))
		Expect(out.Index(0).Interface()).To(Equal(want))
	})

	It("returns src when target is empty", func() {
		opts := newSetMergeOptions(true, &RuntimeArrayKey{SpecField: "name"}, false)
		want := map[string]any{"name": "a", "v": 1}
		target := reflect.ValueOf([]any{})
		src := reflect.ValueOf([]any{want})
		out, err := arrayMergeByKey(target, src, opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(out.Len()).To(Equal(1))
		Expect(out.Index(0).Interface()).To(Equal(want))
	})

	It("does not overwrite a matched element when Overwrite is false", func() {
		opts := newSetMergeOptions(false, &RuntimeArrayKey{SpecField: "name"}, false)
		want := map[string]any{"name": "x", "n": 1}
		target := reflect.ValueOf([]any{want})
		src := reflect.ValueOf([]any{map[string]any{"name": "x", "n": 2}})
		out, err := arrayMergeByKey(target, src, opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(out.Index(0).Interface()).To(Equal(want))
	})

	It("overwrites a matched element when Overwrite is true", func() {
		opts := newSetMergeOptions(true, &RuntimeArrayKey{SpecField: "name"}, false)
		want := map[string]any{"name": "x", "n": 2}
		target := reflect.ValueOf([]any{map[string]any{"name": "x", "n": 1}})
		src := reflect.ValueOf([]any{want})
		out, err := arrayMergeByKey(target, src, opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(out.Index(0).Interface()).To(Equal(want))
	})

	It("replaces target with src when the merge key path is empty", func() {
		opts := newSetMergeOptions(false, &RuntimeArrayKey{}, false)
		want := map[string]any{"k": 2}
		target := reflect.ValueOf([]any{map[string]any{"k": 1}})
		src := reflect.ValueOf([]any{want})
		out, err := arrayMergeByKey(target, src, opts)
		Expect(err).NotTo(HaveOccurred())
		Expect(out.Len()).To(Equal(1))
		Expect(out.Index(0).Interface()).To(Equal(want))
	})

	It("returns an error when arrayKey context is missing from options", func() {
		opts := conjungo.NewOptions()
		opts.Overwrite = true
		opts.Context = context.Background()
		target := reflect.ValueOf([]any{map[string]any{"name": "a"}})
		src := reflect.ValueOf([]any{map[string]any{"name": "b"}})
		_, err := arrayMergeByKey(target, src, opts)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("missing arrayKeyCtx"))
	})
})

var _ = Describe("set merge with replaceValue", func() {
	DescribeTable("merges a set value into the target",
		func(overwrite bool, target, src, want map[string]any) {
			opts := newSetMergeOptions(overwrite, nil, true)
			var v any = target
			Expect(conjungo.Merge(&v, src, opts)).To(Succeed())
			Expect(v).To(Equal(want))
		},
		Entry("default keeps a present map", false,
			map[string]any{"m": map[string]any{"a": "1"}},
			map[string]any{"m": map[string]any{}},
			map[string]any{"m": map[string]any{"a": "1"}}),
		Entry("set merges a non-empty map key by key", true,
			map[string]any{"m": map[string]any{"a": "1", "b": "2"}},
			map[string]any{"m": map[string]any{"b": "3"}},
			map[string]any{"m": map[string]any{"a": "1", "b": "3"}}),
	)
})

var _ = Describe("dropNils", func() {
	DescribeTable("removes nils and what they leave empty, and keeps explicit empty values",
		func(in, want map[string]any) {
			dropNils(in)
			Expect(in).To(Equal(want))
		},
		Entry("nil value", map[string]any{"a": nil, "b": "x"}, map[string]any{"b": "x"}),
		Entry("map emptied by nils", map[string]any{"a": map[string]any{"b": nil}}, map[string]any{}),
		Entry("list emptied by nils", map[string]any{"a": []any{nil, map[string]any{"b": nil}}}, map[string]any{}),
		Entry("nil list elements", map[string]any{"a": []any{nil, "x"}}, map[string]any{"a": []any{"x"}}),
		Entry("explicit empty list", map[string]any{"a": []any{}}, map[string]any{"a": []any{}}),
		Entry("explicit empty map", map[string]any{"a": map[string]any{}}, map[string]any{"a": map[string]any{}}),
		Entry("explicit empty string", map[string]any{"a": ""}, map[string]any{"a": ""}),
		Entry("explicit empty map in a list", map[string]any{"a": []any{map[string]any{}}},
			map[string]any{"a": []any{map[string]any{}}}),
	)
})
