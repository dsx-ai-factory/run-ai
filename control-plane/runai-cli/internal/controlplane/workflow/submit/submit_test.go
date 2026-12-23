/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package submit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/onsi/gomega"
)

func TestDecodeSpecPreservesYAMLValues(t *testing.T) {
	g := gomega.NewWithT(t)
	spec, err := decodeSpec([]byte(`priorityClass: null
groups:
  - name: prepare
    tasks:
      - image: busybox:1.37
        command: yes
        args: on
        computeRef: cpu
        retry: {limit: 2, onExitCodes: null}
      - {image: busybox:1.37, command: echo, args: "2026-12-22", retry: null}
compute:
  - {name: cpu, cpuCoreRequest: 1}
`))
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(spec).To(gomega.MatchJSON(`{
		"priorityClass": null,
		"groups": [{"name": "prepare", "tasks": [
			{"image": "busybox:1.37", "command": "yes", "args": "on", "computeRef": "cpu",
			 "retry": {"limit": 2, "onExitCodes": null}},
			{"image": "busybox:1.37", "command": "echo", "args": "2026-12-22", "retry": null}
		]}],
		"compute": [{"name": "cpu", "cpuCoreRequest": 1}]
	}`))
}

func TestDecodeSpecPassesThroughJSON(t *testing.T) {
	g := gomega.NewWithT(t)
	input := json.RawMessage(`{"args":"path\/to\/file \uD83D\uDE00","limit":2.0}`)
	spec, err := decodeSpec(input)
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(spec).To(gomega.Equal(input))
}

func TestDecodeSpecPreservesNumericTypes(t *testing.T) {
	for _, tc := range []struct {
		name      string
		yaml      string
		isInteger bool
	}{
		{name: "integer", yaml: "limit: 2", isInteger: true},
		{name: "decimal", yaml: "limit: 2.0"},
		{name: "exponent", yaml: "limit: 2e0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			spec, err := decodeSpec([]byte(tc.yaml))
			g.Expect(err).NotTo(gomega.HaveOccurred())

			var floatField struct{ Limit float64 }
			g.Expect(json.Unmarshal(spec, &floatField)).To(gomega.Succeed())
			g.Expect(floatField.Limit).To(gomega.Equal(2.0))

			var integerField struct{ Limit int32 }
			err = json.Unmarshal(spec, &integerField)
			if tc.isInteger {
				g.Expect(err).NotTo(gomega.HaveOccurred())
				g.Expect(integerField.Limit).To(gomega.Equal(int32(2)))
			} else {
				g.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("int32")))
			}
		})
	}
}

func TestDecodeSpecLeavesSchemaValidationToAPI(t *testing.T) {
	for _, tc := range []struct{ name, yaml, json string }{
		{"null group", "groups: [null]", `{"groups":[null]}`},
		{"wrong field type", "groups: wrong-type", `{"groups":"wrong-type"}`},
		{"request wrapper", "spec: {groups: []}", `{"spec":{"groups":[]}}`},
		{"sequence", "- prepare", `["prepare"]`},
		{"null", "null", `null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			spec, err := decodeSpec([]byte(tc.yaml))
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(spec).To(gomega.MatchJSON(tc.json))
		})
	}
}

func TestDecodeSpecRejectsYAMLThatCannotBeSentAsJSON(t *testing.T) {
	for _, tc := range []struct{ name, yaml, want string }{
		{"empty", "", "workflow spec contains no YAML document"},
		{"malformed", "groups: [", "yaml"},
		{"duplicate key", "groups: []\ngroups: []", "already defined"},
		{"multiple documents", "groups: []\n---\ngroups: []", "workflow spec contains multiple YAML documents. Provide exactly one"},
		{"unquoted date", "groups: [{tasks: [{args: 2026-12-23}]}]", "YAML timestamp. Use a quoted string"},
		{"non-UTF-8 binary argument", "groups: [{tasks: [{args: !!binary /w==}]}]", "invalid UTF-8 in field \"spec.groups[0].tasks[0].args\""},
		{"non-UTF-8 merged key", "task: {image: busybox, <<: {!!binary /w==: x}}", "invalid UTF-8 in a field name"},
		{"non-finite number", "compute: [{cpuCoreRequest: .nan}]", "unsupported value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeSpec([]byte(tc.yaml))
			gomega.NewWithT(t).Expect(err).To(gomega.MatchError(gomega.ContainSubstring(tc.want)))
		})
	}
}

func TestReadSpecMissingFile(t *testing.T) {
	_, err := readSpec(filepath.Join(t.TempDir(), "missing.yaml"))
	gomega.NewWithT(t).Expect(err).To(gomega.MatchError(os.ErrNotExist))
}
