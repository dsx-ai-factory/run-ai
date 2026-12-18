/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package list_test

import (
	"bytes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/cobra"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/list"
)

var _ = Describe("SetPageFlags", func() {
	var (
		cmd     *cobra.Command
		options *list.PageOptions
		output  *bytes.Buffer
	)

	BeforeEach(func() {
		options = &list.PageOptions{}
		output = &bytes.Buffer{}
		cmd = &cobra.Command{
			Use:  "list",
			RunE: func(*cobra.Command, []string) error { return nil },
		}
		cmd.SetOut(output)
		cmd.SetErr(output)
		list.SetPageFlags(cmd, options)
	})

	DescribeTable("deprecated flags point at a replacement flag that exists",
		func(deprecated, replacement string) {
			cmd.SetArgs([]string{"--" + deprecated, "5"})

			Expect(cmd.Execute()).To(Succeed())
			Expect(output.String()).To(ContainSubstring("`--" + deprecated + "` flag is deprecated"))
			Expect(output.String()).To(ContainSubstring("Please use `--" + replacement + "` instead."))
			Expect(cmd.Flags().Lookup(replacement)).NotTo(BeNil())
		},
		Entry("offset", "offset", "next-token"),
		Entry("limit", "limit", "max-items"),
	)

	It("does not name the non-existent --continue-token flag", func() {
		cmd.SetArgs([]string{"--offset", "5"})

		Expect(cmd.Execute()).To(Succeed())
		Expect(output.String()).NotTo(ContainSubstring("continue-token"))
		Expect(options.Offset).To(Equal(int32(5)))
	})
})
