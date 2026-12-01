/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflows

import (
	"net/http"

	clusterApi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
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
	assetsMapping := []workloadsApi.AssetsMapping{
		{
			Name: convutils.Ref("my-registry"),
			Id:   convutils.Ref("4f1c2a7e-9b3d-4c8a-a6e2-1d5f0b9c3e74"),
			Kind: convutils.Ref(workloadsApi.ASSETKIND_DOCKER_REGISTRY),
		},
		{
			Name: convutils.Ref("my-token"),
			Id:   convutils.Ref("8a2e6d1b-3f7c-4e9a-b5d0-6c4a2f8e1b93"),
			Kind: convutils.Ref(workloadsApi.ASSETKIND_PASSWORD),
		},
	}

	options := composer.FieldsComposerOptions{
		UserCredentialsSupported:             true,
		GpuMemoryLimitAnnotationsSupported:   true,
		GpuMemoryRequestAnnotationsSupported: true,
		GpuComputeModeSupported:              true,
		NodeAffinitySupported:                true,
	}

	actualNodePools := []clusterApi.Nodepool{
		{Name: "cpu", LabelKey: "node-pool", LabelValue: "cpu"},
		{Name: "robotics", LabelKey: "node-pool", LabelValue: "robotics"},
		{Name: "robotics-spare", LabelKey: "node-pool", LabelValue: "robotics-spare"},
	}

	compose := func(specFname string) (*WorkflowComposer, *WorkflowTarget, *workloadsApi.Error) {
		specYaml, err := testutils.LoadInputFile(specFname, ".")
		Expect(err).To(BeNil())

		var spec workloadsApi.WorkflowSpecSpec
		Expect(yaml.Unmarshal(specYaml, &spec)).To(Succeed())

		workflowComposer := NewWorkflowComposer("Workflow", specFname, "test", "runai-test", "tester", assetsMapping, options, actualNodePools)
		target := &WorkflowTarget{}
		return workflowComposer, target, workflowComposer.Compose(&spec, target)()
	}

	DescribeTable("input VS expected tests", func(testDetails composerTest) {
		_, target, composeErr := compose(testDetails.specFname)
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
		Entry("user credentials", composerTest{
			specFname:     "user-credentials",
			expectedFname: "user-credentials",
		}),
		Entry("a dependency listed more than once", composerTest{
			specFname:     "repeated-dependency",
			expectedFname: "repeated-dependency",
		}),
		Entry("compute profiles", composerTest{
			specFname:     "compute",
			expectedFname: "compute",
		}),
		Entry("a profile named default, which only the tasks that reference it use", composerTest{
			specFname:     "default-compute",
			expectedFname: "default-compute",
		}),
		Entry("GPU fractions", composerTest{
			specFname:     "gpu-fractions",
			expectedFname: "gpu-fractions",
		}),
		Entry("placement profiles in the groups' node pools", composerTest{
			specFname:     "placement",
			expectedFname: "placement",
		}),
	)

	DescribeTable("requires the GPU optimization setting", func(specFname string, required bool) {
		workflowComposer, _, composeErr := compose(specFname)
		Expect(composeErr).To(BeNil())
		Expect(workflowComposer.WorkloadRequirements.GpuOptimization).To(Equal(required))
	},
		Entry("for a GPU limit", "gpu-fractions", true),
		Entry("not without a GPU limit", "compute", false),
	)

	DescribeTable("rejects an invalid workflow", func(specFname string, expectedError string) {
		_, _, composeErr := compose(specFname)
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
		Entry("an Argo template tag in an environment variable's name",
			"argo-tag-in-environment-variable-name",
			"group 'prepare', task 'prepare': environmentVariables[0].name can't contain '{{'",
		),
		Entry("an Argo template tag in a label",
			"argo-tag-in-label",
			"group 'prepare', task 'prepare': labels[0].value can't contain '{{'",
		),
		Entry("an Argo template tag in a task's storage",
			"argo-tag-in-storage",
			"group 'prepare', task 'prepare': storage.hostPath[0].mountPath can't contain '{{'",
		),
		Entry("an Argo template tag in a group's field",
			"argo-tag-in-group",
			"group 'prepare': nodePools[0] can't contain '{{'",
		),
		Entry("an Argo template tag in a workflow's field",
			"argo-tag-in-workflow",
			"category can't contain '{{'",
		),
		Entry("an invalid field of a task",
			"environment-variable-without-name",
			"group 'prepare', task 'prepare': environmentVariables: name is required",
		),
		Entry("a reference to a compute profile that doesn't exist",
			"unknown-compute-ref",
			"group 'train', task 'train': computeRef: compute 'h100' doesn't exist",
		),
		Entry("a compute profile without a name",
			"compute-without-name",
			"compute[1]: value for 'name' must be provided",
		),
		Entry("a duplicate compute profile",
			"duplicate-compute",
			"compute 'cpu' is defined more than once",
		),
		Entry("an invalid compute profile",
			"invalid-compute",
			"group 'train', task 'train': compute 'cpu': cpuCoreLimit (1.0) should be no less than cpuCoreRequest (2.0)",
		),
		Entry("an invalid ephemeral storage request",
			"invalid-ephemeral-storage",
			"group 'train', task 'train': compute 'cpu': ephemeralStorageRequest does not comply with k8s resource units rules. "+
				"for further details: https://kubernetes.io/docs/concepts/configuration/manage-resources-containers",
		),
		Entry("a reference to a placement profile that doesn't exist",
			"unknown-placement-ref",
			"group 'train', task 'train': placementRef: placement 'h100' doesn't exist",
		),
		Entry("a placement profile without a name",
			"placement-without-name",
			"placement[1]: value for 'name' must be provided",
		),
		Entry("a duplicate placement profile",
			"duplicate-placement",
			"placement 'h100' is defined more than once",
		),
		Entry("an invalid placement profile",
			"invalid-placement",
			"group 'train', task 'train': placement 'h100': nodeAffinityRequired: Values must be non-empty when Operator is In",
		),
	)
})
