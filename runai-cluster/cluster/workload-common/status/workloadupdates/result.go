/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package workloadupdates defines the additionalInfo payload of the Run:ai workloadupdates plugin.
package workloadupdates

import (
	"encoding/json"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
)

const PluginName = "workloadupdates"

type State string

const (
	StatePending  State = "Pending"
	StateAccepted State = "Accepted"
	StateFailed   State = "Failed"
)

type Stage string

const (
	StageBeforeResourceWrite Stage = "BeforeResourceWrite"
	StageResourceWrite       Stage = "ResourceWrite"
)

// Result identifies the attempted configuration and the highest count whose main
// workload resource write kube-apiserver confirmed, including after a later failure.
type Result struct {
	UpdateCount                        int64  `json:"updateCount"`
	State                              State  `json:"state"`
	Stage                              Stage  `json:"stage,omitempty"`
	Reason                             string `json:"reason,omitempty"`
	Message                            string `json:"message,omitempty"`
	SuccessfulResourceWriteUpdateCount *int64 `json:"successfulResourceWriteUpdateCount,omitempty"`
}

func (r *Result) ToAdditionalInfo() (*runtime.RawExtension, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("marshal workload update result: %w", err)
	}
	return &runtime.RawExtension{Raw: raw}, nil
}

// FromAdditionalInfo returns nil when the plugin has not recorded an attempt.
func FromAdditionalInfo(info *runtime.RawExtension) (*Result, error) {
	if info == nil {
		return nil, nil
	}
	var result Result
	if err := json.Unmarshal(info.Raw, &result); err != nil {
		return nil, fmt.Errorf("unmarshal workload update result: %w", err)
	}
	if result.UpdateCount <= 0 {
		return nil, fmt.Errorf("invalid workload update count %d", result.UpdateCount)
	}
	switch result.State {
	case StatePending, StateAccepted, StateFailed:
		return &result, nil
	default:
		return nil, fmt.Errorf("unknown workload update state %q", result.State)
	}
}
