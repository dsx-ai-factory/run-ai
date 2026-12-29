/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package describe_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/describe"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/describe/displayer"
)

var _ = Describe("Revisions in describe output", func() {
	newDisplayer := func(revisions []displayer.Revision) *describe.WorkloadDisplayer {
		workload := &describe.Workload{Revisions: revisions}
		return describe.NewWorkloadDisplayer(workload, displayer.DisplayOptions{})
	}

	revisions := []displayer.Revision{
		{
			Name:        "rev-2",
			Phase:       "Running",
			Images:      []string{"img:2"},
			CreatedAt:   time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
			MinReplicas: ptr.To(int32(1)),
			RunningPods: ptr.To(int32(2)),
			LatestReady: true,
		},
		{Name: "rev-1", Phase: "Failed", CreatedAt: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)},
	}

	It("prints a Revisions table with the latest ready revision marked", func() {
		output := captureOutputWithError(newDisplayer(revisions).AsTable)

		Expect(output).To(ContainSubstring("Revisions"))
		Expect(output).To(ContainSubstring("rev-2" + displayer.LatestReadyMarker))
		Expect(output).To(ContainSubstring("rev-1"))
		Expect(output).NotTo(ContainSubstring("rev-1" + displayer.LatestReadyMarker))
	})

	It("prints no Revisions section when there are no revisions", func() {
		output := captureOutputWithError(newDisplayer(nil).AsTable)

		Expect(output).NotTo(ContainSubstring("Revisions"))
	})

	It("includes the revisions array in json output", func() {
		output := captureOutputWithError(newDisplayer(revisions).AsJSON)

		Expect(output).To(ContainSubstring(`"revisions": [`))
		Expect(output).To(ContainSubstring(`"name": "rev-2"`))
		Expect(output).To(ContainSubstring(`"latestReady": true`))
		Expect(output).To(ContainSubstring(`"name": "rev-1"`))
	})

	It("omits the revisions key from json output when there are none", func() {
		Expect(captureOutputWithError(newDisplayer(nil).AsJSON)).NotTo(ContainSubstring(`"revisions"`))
	})

	It("includes the revisions array in yaml output", func() {
		output := captureOutputWithError(newDisplayer(revisions).AsYAML)

		Expect(output).To(ContainSubstring("revisions:"))
		Expect(output).To(ContainSubstring("name: rev-2"))
		Expect(output).To(ContainSubstring("latestready: true"))
		Expect(output).To(ContainSubstring("name: rev-1"))
	})

	It("omits the revisions key from yaml output when there are none", func() {
		Expect(captureOutputWithError(newDisplayer(nil).AsYAML)).NotTo(ContainSubstring("revisions:"))
	})
})
