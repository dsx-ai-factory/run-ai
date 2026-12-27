/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The API has no map whose keys a user sets, so no workflow spec reaches a tag in a map key. The other strings are
// covered by the input VS expected tests.
var _ = Describe("findArgoTag", func() {
	It("finds a tag in a map key", func() {
		path, found := findArgoTag("", map[string]any{"nodeSelector": map[string]any{"{{workflow.name}}": "gpu"}})
		Expect(found).To(BeTrue())
		Expect(path).To(Equal("nodeSelector.{{workflow.name}}"))
	})
})
