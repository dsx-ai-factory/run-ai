/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"net/http"

	wfv1 "github.com/argoproj/argo-workflows/v4/pkg/apis/workflow/v1alpha1"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/testutils"
	"github.com/ghodss/yaml"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type composerTest struct {
	specFname     string
	expectedFname string
}

var _ = Describe("workflow composer", func() {
	compose := func(specFname string) (*wfv1.Workflow, *workloadsApi.Error) {
		specYaml, err := testutils.LoadInputFile(specFname, ".")
		Expect(err).To(BeNil())

		var spec workloadsApi.WorkflowSpecSpec
		Expect(yaml.Unmarshal(specYaml, &spec)).To(Succeed())

		target := &wfv1.Workflow{}
		return target, NewWorkflowComposer("Workflow", specFname, "test", "runai-test", "tester").Compose(&spec, target)()
	}

	DescribeTable("input VS expected tests", func(testDetails composerTest) {
		target, composeErr := compose(testDetails.specFname)
		Expect(composeErr).To(BeNil())

		actualYaml, marshalErr := yaml.Marshal(target)
		Expect(marshalErr).To(BeNil())

		expectedYaml := testutils.LoadExpectedFile(testDetails.expectedFname, actualYaml, ".")
		Expect(string(actualYaml)).To(Equal(string(expectedYaml)))
	},
		Entry("basic workflow", composerTest{
			specFname:     "basic",
			expectedFname: "basic",
		}),
		Entry("multiple groups", composerTest{
			specFname:     "multiple-groups",
			expectedFname: "multiple-groups",
		}),
		Entry("names that would give the same template name", composerTest{
			specFname:     "similar-names",
			expectedFname: "similar-names",
		}),
	)

	DescribeTable("rejects an invalid workflow", func(specFname string, expectedError string) {
		_, composeErr := compose(specFname)
		Expect(composeErr).NotTo(BeNil())
		Expect(composeErr.Code).To(Equal(int32(http.StatusBadRequest)))
		Expect(composeErr.Message).To(Equal(expectedError))
	},
		Entry("no groups",
			"no-groups",
			"groups: at least one group must be provided",
		),
		Entry("a group without a name",
			"group-without-name",
			"groups[0]: value for 'name' must be provided",
		),
		Entry("an invalid group name",
			"invalid-group-name",
			"group '1st': the name must begin with a lowercase letter, contain only lowercase letters, digits and '-', and be at most 63 characters long",
		),
		Entry("a duplicate group",
			"duplicate-group",
			"group 'prepare' is defined more than once",
		),
		Entry("a group without tasks",
			"group-without-tasks",
			"group 'prepare': at least one task must be provided",
		),
		Entry("a task without a name in a group of several tasks",
			"task-without-name",
			"group 'hil', tasks[1]: value for 'name' must be provided when the group has more than one task",
		),
		Entry("an invalid task name",
			"invalid-task-name",
			"group 'hil', task 'Train': the name must begin with a lowercase letter, contain only lowercase letters, digits and '-', and be at most 63 characters long",
		),
		Entry("a duplicate task",
			"duplicate-task",
			"group 'hil': task 'train' is defined more than once",
		),
		Entry("a task without an image",
			"missing-image",
			"group 'prepare', task 'prepare': value for 'image' must be provided",
		),
		Entry("a task without a command",
			"missing-command",
			"group 'prepare', task 'prepare': value for 'command' must be provided",
		),
		Entry("a task with a blank command",
			"blank-command",
			"group 'prepare', task 'prepare': value for 'command' must be provided",
		),
		Entry("a dependency on a group that doesn't exist",
			"unknown-dependency",
			"group 'evaluate': dependsOn: group 'hil' doesn't exist",
		),
		Entry("groups that depend on each other in a cycle",
			"dependency-cycle",
			"dependsOn: the groups depend on each other in a cycle: a -> b -> c -> a",
		),
		Entry("a group that depends on itself",
			"self-dependency",
			"dependsOn: the groups depend on each other in a cycle: a -> a",
		),
		Entry("a leader that isn't a task of the group",
			"unknown-leader",
			"group 'hil': leader 'boss' is not a task of the group",
		),
		Entry("an Argo template tag in a user's string",
			"argo-tag",
			"group 'prepare', task 'prepare': args can't contain '{{'",
		),
		Entry("an invalid field of a task",
			"environment-variable-without-name",
			"group 'prepare', task 'prepare': environmentVariables: name is required",
		),
	)
})
