/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

const (
	submitShortMsg    = "Submit a workflow from a YAML file"
	submitExample     = "runai workflow submit train-v1 -f ./workflow.yaml -p my-project"
	followingWorkflow = "To track the workflow's status, run 'runai workflow describe %s -p %s'"
	flagFile          = "file"
	flagFileUsage     = "Path to the workload manifest YAML file (required)"
)

const (
	listShortMsg = "List workflows"
	listExample  = `runai workflow list -p my-project
runai workflow list -A --status Completed --json
runai workflow list --max-items 10
runai workflow list --columns name,submittedby,createdat,duration,priority`
	listAllFlagUsage          = "Show workflows across accessible projects in the configured cluster. Mutually exclusive with --project."
	listNextTokenFlag         = "next-token"
	listStatusFlag            = "status"
	listStatusFlagUsage       = "Filter by workflow status"
	failedToListWorkflows     = "failed to list workflows"
	defaultWorkflowColumnsSet = "Default workflow columns set to: %s\n"
)

const (
	describeShortMsg = "Describe a Run:ai workflow"
	describeExample  = `runai workflow describe train-v1 -p my-project
runai workflow describe train-v1 -p my-project -o json`
	describeOutputFlag       = "output"
	describeColumnsUsage     = "Select table columns (comma-separated): name, dependsOn, status, duration, message, startedAt, finishedAt."
	failedToDescribeWorkflow = "Failed to describe workflow"
)

const (
	deleteShortMsg = "Delete a workflow"
	deleteExample  = `runai workflow delete train-v1
runai workflow delete train-v1 -p my-project`
	deleteSuccessMsg       = "Deleting workflow '%s'...\n"
	failedToDeleteWorkflow = "Failed to delete workflow"
)

const (
	taskShortMsg = "workflow task management"

	taskExecShortMsg   = "Run a command in the latest running attempt of a workflow task"
	taskExecExample    = "runai workflow task exec train-v1 --task train -p my-project -- hostname"
	taskFlag           = "task"
	taskFlagUsage      = "Name of the task in the workflow (required)"
	groupFlag          = "group"
	groupFlagUsage     = "Name of the group. Required when the task name appears in more than one group"
	taskExecStdinUsage = "Pass standard input to the container"
	taskExecTTYUsage   = "Allocate a terminal"
)
