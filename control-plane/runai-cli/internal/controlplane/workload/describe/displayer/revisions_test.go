/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package displayer_test

import (
	"encoding/json"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/describe/displayer"
	uitable "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/ui/table"
)

var _ = Describe("RevisionsDisplayer", func() {
	createdAt := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)

	It("renders one row per revision and marks the latest ready revision", func() {
		section := displayer.NewRevisionsSection([]displayer.Revision{
			{
				Name:        "rev-2",
				Phase:       "Running",
				Images:      []string{"img:2", "sidecar:1"},
				CreatedAt:   createdAt,
				MinReplicas: ptr.To(int32(1)),
				MaxReplicas: ptr.To(int32(3)),
				RunningPods: ptr.To(int32(2)),
				LatestReady: true,
			},
			{Name: "rev-1", Phase: "Failed", CreatedAt: createdAt.Add(-time.Hour)},
		})

		Expect(section.Displayer.Subject()).To(Equal("Revisions"))
		Expect(section.Displayer.Columns()).To(HaveLen(7))

		data := section.Displayer.Data()
		Expect(data).To(HaveLen(2))
		Expect(data[0][0]).To(Equal("rev-2" + displayer.LatestReadyMarker))
		Expect(data[0][1]).To(Equal("Running"))
		Expect(data[0][2]).To(Equal("img:2, sidecar:1"))
		Expect(data[0][4:]).To(Equal([]string{"1", "3", "2"}))
		Expect(data[1][0]).To(Equal("rev-1"))
		Expect(data[1][4:]).To(Equal([]string{"", "", ""}))
	})

	It("has no rows without revisions so the section is skipped", func() {
		Expect(displayer.NewRevisionsSection(nil).Displayer.Data()).To(BeEmpty())
	})
	It("formats the created date like the rest of describe", func() {
		section := displayer.NewRevisionsSection([]displayer.Revision{{Name: "rev-1", Phase: "Running", CreatedAt: createdAt}})

		Expect(section.Displayer.Data()[0][3]).To(Equal("2026-12-01T10:30:00Z"))
	})

	It("shows zero replicas as 0 and unknown replicas as empty", func() {
		section := displayer.NewRevisionsSection([]displayer.Revision{{
			Name:        "rev-1",
			Phase:       "Running",
			CreatedAt:   createdAt,
			MinReplicas: ptr.To(int32(0)),
			MaxReplicas: nil,
			RunningPods: ptr.To(int32(0)),
		}})

		Expect(section.Displayer.Data()[0][4:]).To(Equal([]string{"0", "", "0"}))
	})

	It("has the expected column headings and minimum widths", func() {
		columns := displayer.NewRevisionsSection(nil).Displayer.Columns()

		titles := make([]string, 0, len(columns))
		for _, column := range columns {
			titles = append(titles, column.Title)
			Expect(column.Width).To(BeNumerically(">", 0), column.Title)
		}
		Expect(titles).To(Equal([]string{"Name", "Phase", "Image", "Created", "Min Replicas", "Max Replicas", "Running Pods"}))
		Expect(columns[0].Width).To(Equal(displayer.RevisionNameColumnWidth))
		Expect(columns[2].Width).To(Equal(displayer.RevisionImageColumnWidth))
	})

	It("does not clip long names and images when the table is rendered", func() {
		longName := "my-very-long-inference-workload-name-with-a-generated-suffix-00042"
		longImage := "registry.example.com/team/some/deeply/nested/repository/model-server:2026.12.01-build-12345"
		section := displayer.NewRevisionsSection([]displayer.Revision{{
			Name:        longName,
			Phase:       "Running",
			Images:      []string{longImage},
			CreatedAt:   createdAt,
			LatestReady: true,
		}})

		output, err := uitable.NewTableDisplay(section.Displayer).Generate()

		Expect(err).NotTo(HaveOccurred())
		Expect(output).To(ContainSubstring(longName + displayer.LatestReadyMarker))
		Expect(output).To(ContainSubstring(longImage))
		Expect(strings.Count(output, "Name")).To(Equal(1))
	})

	It("marshals to json with unknown numbers omitted and latestReady always present", func() {
		raw, err := json.Marshal([]displayer.Revision{
			{Name: "rev-2", Phase: "Running", CreatedAt: createdAt, MinReplicas: ptr.To(int32(0)), LatestReady: true},
			{Name: "rev-1", Phase: "Failed", CreatedAt: createdAt},
		})
		Expect(err).NotTo(HaveOccurred())

		var decoded []map[string]any
		Expect(json.Unmarshal(raw, &decoded)).To(Succeed())
		Expect(decoded).To(HaveLen(2))
		Expect(decoded[0]).To(HaveKeyWithValue("name", "rev-2"))
		Expect(decoded[0]).To(HaveKeyWithValue("latestReady", true))
		Expect(decoded[0]).To(HaveKeyWithValue("minReplicas", BeNumerically("==", 0)))
		Expect(decoded[0]).NotTo(HaveKey("maxReplicas"))
		Expect(decoded[0]).NotTo(HaveKey("runningPods"))
		Expect(decoded[1]).To(HaveKeyWithValue("latestReady", false))
		Expect(decoded[1]).NotTo(HaveKey("minReplicas"))
		Expect(decoded[1]).NotTo(HaveKey("images"))
	})
})
