/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

import (
	"testing"

	. "github.com/onsi/gomega"
)

func TestWorkflowStopArguments(t *testing.T) {
	g := NewWithT(t)
	command := NewCommand()
	stop, args, err := command.Find([]string{"stop", "workflow-id"})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(stop.Name()).To(Equal("stop"))
	g.Expect(stop.Args(stop, args)).To(Succeed())
	g.Expect(stop.Args(stop, nil)).To(HaveOccurred())
	g.Expect(stop.Args(stop, []string{"one", "two"})).To(HaveOccurred())
	g.Expect(command.Commands()).To(HaveLen(1), "workflows support stop without resume")
}
