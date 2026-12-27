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
		EmptyDirAsVolumeSupported:            true,
		PreemptibilitySupported:              true,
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

		workflowComposer := NewWorkflowComposer("Workflow", specFname, "test", "runai-test", "tester", assetsMapping, options, actualNodePools).WithClusterStorageConfig(workflowWrapperTestConfig())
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
		Entry("S3 storage that passes outputs to the tasks of later groups", composerTest{
			specFname:     "storage",
			expectedFname: "storage",
		}),
		Entry("outputs in storages of the same bucket, on endpoints that differ by their port", composerTest{
			specFname:     "outputs-to-different-endpoints",
			expectedFname: "outputs-to-different-endpoints",
		}),
		Entry("a task's own storage, also under the wrapper's folder, where it hides none of the wrapper's paths", composerTest{
			specFname:     "task-storage",
			expectedFname: "task-storage",
		}),
		Entry("a category, priority and preemptibility, and fields of a task's container and pod", composerTest{
			specFname:     "task-fields",
			expectedFname: "task-fields",
		}),
		Entry("a task's security", composerTest{
			specFname:     "security",
			expectedFname: "security",
		}),
		Entry("exit codes that the wrapper maps, and a retry only with a limit", composerTest{
			specFname:     "exit-codes",
			expectedFname: "exit-codes",
		}),
		Entry("a leader, whose group's other tasks are daemons that the wrapper retries", composerTest{
			specFname:     "leader",
			expectedFname: "leader",
		}),
		Entry("a synchronized start of a group that restarts by its leader's retry, on the group's port, and of a single "+
			"task, which has no other task to wait for", composerTest{
			specFname:     "synchronized-start",
			expectedFname: "synchronized-start",
		}),
		Entry("a group without a leader that restarts up to the sum of its tasks' retries, whose tasks stop each other, "+
			"with the default port and timeout", composerTest{
			specFname:     "group-stop",
			expectedFname: "group-stop",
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
			"group '1st': the name must begin with a lowercase letter, end with a lowercase letter or a digit, contain only lowercase letters, digits and '-', and be at most 63 characters long",
		),
		Entry("a group name that ends with '-', which a label value can't",
			"group-name-ending-with-dash",
			"group 'prep-': the name must begin with a lowercase letter, end with a lowercase letter or a digit, contain only lowercase letters, digits and '-', and be at most 63 characters long",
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
			"group 'hil', task 'Train': the name must begin with a lowercase letter, end with a lowercase letter or a digit, contain only lowercase letters, digits and '-', and be at most 63 characters long",
		),
		Entry("a task name that ends with '-', which a label value can't",
			"task-name-ending-with-dash",
			"group 'hil', task 'train-': the name must begin with a lowercase letter, end with a lowercase letter or a digit, contain only lowercase letters, digits and '-', and be at most 63 characters long",
		),
		Entry("a duplicate task",
			"duplicate-task",
			"group 'hil': task 'train' is defined more than once",
		),
		Entry("a group name with the prefix of the tasks that Run:ai adds",
			"reserved-group-name",
			"group 'runai-prepare': the name can't begin with 'runai-', which is reserved for the tasks that Run:ai adds to the workflow",
		),
		Entry("a task name with the prefix of the tasks that Run:ai adds",
			"reserved-task-name",
			"group 'hil', task 'runai-train': the name can't begin with 'runai-', which is reserved for the tasks that Run:ai adds to the workflow",
		),
		Entry("a group of several tasks whose name, with the workflow's, is too long for its PodGroup and Service",
			"long-group-name",
			"group 'hardware-in-the-loop-simulation-with-the-robot-arm': the workflow's name and the group's name, joined by '-', "+
				"must be at most 63 characters long, since they name the PodGroup and the Service of a group of several tasks",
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
		Entry("a leader of a group of a single task",
			"leader-of-single-task",
			"group 'prepare': a group of a single task can't have a leader",
		),
		Entry("the host network in a group whose tasks stop each other on the group's port, which would be the node's",
			"host-network-in-group-stop",
			"group 'hil', task 'sim': hostNetwork is not supported yet in a group of several tasks without a leader whose tasks have a retry",
		),
		Entry("Argo template tags in two of a user's strings, of which the first in sorted order is reported",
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
		Entry("a label that identifies the workflow's pods",
			"reserved-label",
			"group 'prepare', task 'prepare': labels: 'run.ai/workflow' is reserved",
		),
		Entry("a label that identifies the pod's task",
			"reserved-task-label",
			"group 'prepare', task 'prepare': labels: 'run.ai/workflow-task' is reserved",
		),
		Entry("a label that gives the task's row the workflow's category",
			"reserved-category-label",
			"group 'prepare', task 'prepare': labels: 'run.ai/category' is reserved",
		),
		Entry("a label with the key of the workflow's submitter",
			"reserved-submitter-label",
			"group 'prepare', task 'prepare': labels: 'run.ai/submitted-by' is reserved",
		),
		Entry("an annotation that identifies the pod's node in the workflow",
			"reserved-annotation",
			"group 'prepare', task 'prepare': annotations: 'workflows.argoproj.io/node-name' is reserved",
		),
		Entry("an annotation that gives the task's row the workflow's submitter",
			"reserved-submitter-annotation",
			"group 'prepare', task 'prepare': annotations: 'run.ai/submitted-by' is reserved",
		),
		Entry("an Argo template tag in a task's storage",
			"argo-tag-in-storage",
			"group 'prepare', task 'prepare': storage.hostPath[0].mountPath can't contain '{{'",
		),
		Entry("a mount on the wrapper's folder",
			"wrapper-mount-shared-dir",
			"group 'prepare', task 'prepare': mount path '/runai' conflicts with the workflow wrapper",
		),
		Entry("a mount on the wrapper's binary folder",
			"wrapper-mount-binary-dir",
			"group 'prepare', task 'prepare': mount path '/runai/bin' conflicts with the workflow wrapper",
		),
		Entry("a mount on the wrapper's binary",
			"wrapper-mount-binary",
			"group 'prepare', task 'prepare': mount path '/runai/bin/runai-wrapper' conflicts with the workflow wrapper",
		),
		Entry("a mount on the wrapper's binary folder, through '..'",
			"wrapper-mount-normalized",
			"group 'prepare', task 'prepare': mount path '/runai/data/../bin' conflicts with the workflow wrapper",
		),
		Entry("a mount on the exit code marker",
			"wrapper-mount-exit-code",
			"group 'prepare', task 'prepare': mount path '/runai/exit-code' conflicts with the workflow wrapper",
		),
		Entry("a mount on the dont-reschedule marker, with a trailing '/'",
			"wrapper-mount-dont-reschedule",
			"group 'prepare', task 'prepare': mount path '/runai/dont-reschedule/' conflicts with the workflow wrapper",
		),
		Entry("a mount under the wrapper's binary folder",
			"wrapper-mount-under-binary-dir",
			"group 'prepare', task 'prepare': mount path '/runai/bin/tools' conflicts with the workflow wrapper",
		),
		Entry("a mount under the exit code marker",
			"wrapper-mount-under-exit-code",
			"group 'prepare', task 'prepare': mount path '/runai/exit-code/sub' conflicts with the workflow wrapper",
		),
		Entry("a mount under the dont-reschedule marker",
			"wrapper-mount-under-dont-reschedule",
			"group 'prepare', task 'prepare': mount path '/runai/dont-reschedule/sub' conflicts with the workflow wrapper",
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
		Entry("a readiness probe of a task other than the leader of its group, which Argo stops only once it's ready",
			"readiness-probe-of-non-leader",
			"group 'hil', task 'sim': probes.readiness is not supported yet for a task other than the leader of the group",
		),
		Entry("a readiness probe without a port",
			"readiness-probe-without-port",
			"group 'serve', task 'serve': probes.readiness.handler.httpGet: port must be provided",
		),
		Entry("a privileged task that must run as non-root",
			"privileged-non-root",
			"group 'sim', task 'sim': runAsNonRoot can't be true when privileged is true",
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
		Entry("a group and a single task of another group with the same name",
			"duplicate-main-dag-task",
			"main DAG task 'b' is defined more than once by groups or single-task task names",
		),
		Entry("a storage without a name",
			"storage-without-name",
			"storage.s3[1]: value for 'name' must be provided",
		),
		Entry("a duplicate storage",
			"duplicate-storage",
			"storage.s3 'data' is defined more than once",
		),
		Entry("a reference to a storage that doesn't exist",
			"unknown-storage-ref",
			"group 'prepare', task 'prepare': storageRef: s3 storage 'data' doesn't exist",
		),
		Entry("a reference to an excluded storage",
			"excluded-storage-ref",
			"group 'prepare', task 'prepare': storageRef: s3 storage 'data' doesn't exist",
		),
		Entry("a reference to a storage without a type",
			"storage-ref-without-type",
			"group 'prepare', task 'prepare': storageRef 'data': value for 'type' must be provided",
		),
		Entry("two references to the same storage",
			"duplicate-storage-ref",
			"group 'prepare', task 'prepare': storageRef: storage 'data' is referenced more than once",
		),
		Entry("a task with outputs in two storages of the same bucket",
			"outputs-to-same-bucket",
			"group 'prepare', task 'prepare': storageRef: the task can't have an output in both storage 'data' and storage 'team-data', "+
				"because they are the same bucket",
		),
		Entry("a task with outputs in two storages of the same bucket, whose urls spell the host in another case and with the "+
			"default https port",
			"outputs-to-same-bucket-spelled-differently",
			"group 'prepare', task 'prepare': storageRef: the task can't have an output in both storage 'data' and storage 'team-data', "+
				"because they are the same bucket",
		),
		Entry("a task with outputs in two storages of the same bucket, one of whose urls has the default http port",
			"outputs-to-same-bucket-default-http-port",
			"group 'prepare', task 'prepare': storageRef: the task can't have an output in both storage 'data' and storage 'team-data', "+
				"because they are the same bucket",
		),
		Entry("a task with outputs in two storages of the same bucket, one of whose urls has an empty port",
			"outputs-to-same-bucket-empty-port",
			"group 'prepare', task 'prepare': storageRef: the task can't have an output in both storage 'data' and storage 'team-data', "+
				"because they are the same bucket",
		),
		Entry("a task with outputs in two storages of the same bucket on an IPv6 host, one of whose urls has the default https port",
			"outputs-to-same-bucket-ipv6",
			"group 'prepare', task 'prepare': storageRef: the task can't have an output in both storage 'data' and storage 'team-data', "+
				"because they are the same bucket",
		),
		Entry("a storage without a bucket",
			"storage-without-bucket",
			"group 'prepare', task 'prepare': storage 'data': value for 'bucket' must be provided",
		),
		Entry("a storage url with a path",
			"invalid-storage-url",
			"group 'prepare', task 'prepare': storage 'data': url: 'https://s3.example.com/robotics-data' must be an http or https url of a host, "+
				"without a path, such as 'https://s3.amazonaws.com'",
		),
		Entry("a storage with a session token",
			"storage-session-token",
			"group 'prepare', task 'prepare': storage 'data': awsSessionToken isn't supported in workflows",
		),
		Entry("an output without a folder",
			"output-without-mount-path",
			"group 'prepare', task 'prepare': storageRef 'data': output: value for 'mountPath' must be provided",
		),
		Entry("an input in a relative folder",
			"relative-mount-path",
			"group 'train', task 'train': storageRef 'data': inputs[0]: mountPath 'mnt/in/prepare' must be an absolute path",
		),
		Entry("an output folder that the task's own storage mounts",
			"output-on-task-storage",
			"group 'prepare', task 'prepare': storageRef 'data': output: mountPath '/mnt/out' is already the mount path of another "+
				"volume of the task",
		),
		Entry("an input in a folder that the task's own storage mounts",
			"input-on-task-storage",
			"group 'train', task 'train': storageRef 'data': inputs[0]: mountPath '/mnt/in/prepare' can't be in folder '/mnt/in', "+
				"because the folder gets a volume, and the task already mounts another volume on it",
		),
		Entry("an output folder that is the task's home directory",
			"output-on-home-dir",
			"group 'prepare', task 'prepare': storageRef 'data': output: mountPath '/home/runai-home' is already the mount path of "+
				"another volume of the task",
		),
		Entry("an input directly under the root folder",
			"input-under-root",
			"group 'train', task 'train': storageRef 'data': inputs[0]: mountPath '/prepare' can't be directly under '/', "+
				"because its folder gets a volume, such as '/mnt/in' for '/mnt/in/prepare'",
		),
		Entry("an output folder that contains the folder of the inputs",
			"output-over-inputs",
			"group 'train', task 'train': storageRef: the output folder '/mnt' and the folder of input '/mnt/in/prepare' overlap",
		),
		Entry("an input inside another input",
			"nested-inputs",
			"group 'train', task 'train': storageRef: the input folders '/mnt/in/prepare' and '/mnt/in/prepare/logs' overlap",
		),
		Entry("an input without a group",
			"input-without-group",
			"group 'train', task 'train': storageRef 'data': inputs[0]: value for 'group' must be provided",
		),
		Entry("an input from a group that doesn't exist",
			"input-from-unknown-group",
			"group 'train', task 'train': storageRef 'data': inputs[0]: group 'prep' doesn't exist",
		),
		Entry("an input from a group that runs later",
			"input-from-downstream-group",
			"group 'prepare', task 'prepare': storageRef 'data': inputs[0]: group 'train' must be a group that group 'prepare' depends on, "+
				"directly or through other groups",
		),
		Entry("an input without a task from a group of several tasks",
			"input-without-task",
			"group 'evaluate', task 'evaluate': storageRef 'data': inputs[0]: value for 'task' must be provided when group 'hil' has more than one task",
		),
		Entry("an input from a task that doesn't exist",
			"input-from-unknown-task",
			"group 'evaluate', task 'evaluate': storageRef 'data': inputs[0]: task 'robot' is not a task of group 'hil'",
		),
		Entry("an input from a task without an output in the storage",
			"input-from-task-without-outputs",
			"group 'evaluate', task 'evaluate': storageRef 'data': inputs[0]: task 'monitor' of group 'hil' has no output in storage 'data'",
		),
		Entry("an input from a task other than the leader of a group, whose output is uploaded only after the group ends, "+
			"while the input of the leader's output is valid",
			"input-from-non-leader",
			"group 'evaluate', task 'evaluate': storageRef 'data': inputs[1]: reading the output of task 'monitor' is not supported yet, "+
				"since it isn't the leader of group 'hil'",
		),
		Entry("a range of exit codes without its last code",
			"exit-code-range-without-to",
			"group 'prepare', task 'prepare': successExitCodes[0]: values for 'from' and 'to' must be provided",
		),
		Entry("a range of exit codes whose first code is greater than its last",
			"reversed-exit-code-range",
			"group 'prepare', task 'prepare': retry.onExitCodes[0]: 'from' 7 can't be greater than 'to' 5",
		),
		Entry("a retry on exit code 0",
			"retry-on-zero-exit-code",
			"group 'prepare', task 'prepare': retry.onExitCodes can't include 0, which always ends the task as succeeded",
		),
		Entry("an exit code that both succeeds and retries",
			"overlapping-exit-codes",
			"group 'prepare', task 'prepare': the exit codes 5-7 of retry.onExitCodes and 1-5 of successExitCodes overlap",
		),
	)
})
