/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("findArgoTag", func() {
	DescribeTable("finds the first string that contains an Argo template tag", func(value any, expectedPath string, expectedFound bool) {
		path, found := findArgoTag("", value)
		Expect(found).To(Equal(expectedFound))
		Expect(path).To(Equal(expectedPath))
	},
		Entry("no tag",
			map[string]any{
				"image":     "busybox:1.37",
				"nodePools": []any{"default", map[string]any{"name": "gpu"}},
				"replicas":  2.0,
				"stdin":     true,
			},
			"", false,
		),
		Entry("a tag in a map key",
			map[string]any{"nodeSelector": map[string]any{"{{workflow.name}}": "gpu"}},
			"nodeSelector.{{workflow.name}}", true,
		),
		Entry("a tag in a nested list of maps",
			map[string]any{"volumes": []any{
				map[string]any{"mountPath": "/data"},
				map[string]any{"mountPath": "/mnt/{{workflow.name}}"},
			}},
			"volumes[1].mountPath", true,
		),
		Entry("tags in two keys",
			map[string]any{"workingDir": "{{workflow.name}}", "args": "{{workflow.uid}}"},
			"args", true,
		),
	)
})
