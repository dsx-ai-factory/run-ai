/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	kaiadmission "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1/admission"
	kaicommon "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1/common"
	"k8s.io/utils/ptr"
)

// GPUSharing is left unset on purpose: KAI derives it from the global GpuSharingMode, so
// admission rejects fractional pods exactly where the mode is Disabled.
func convertAdmissionConfig() *kaiadmission.Admission {
	return &kaiadmission.Admission{
		Service:                            &kaicommon.Service{},
		ServiceName:                        ptr.To("engine-admission"),
		QueueLabelSelector:                 ptr.To(true),
		ValidatingWebhookConfigurationName: ptr.To("validating-engine-admission"),
		MutatingWebhookConfigurationName:   ptr.To("mutating-engine-admission"),
	}
}
