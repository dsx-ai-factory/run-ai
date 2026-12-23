/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package workflow

const (
	submitShortMsg = "Submit a workflow from a YAML file"
	submitExample  = "runai workflow submit train-v1 -f ./workflow.yaml -p my-project"
	flagFile       = "file"
	flagFileUsage  = "Path to the workload manifest YAML file (required)"
)
