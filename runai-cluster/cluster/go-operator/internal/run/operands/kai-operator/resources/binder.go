/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	kaibinder "github.com/kai-scheduler/api/kai/v1/binder"
	kaicommon "github.com/kai-scheduler/api/kai/v1/common"
	"k8s.io/utils/ptr"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/binder"
)

const (
	ResourceReservationAppLabelValue = "runai-reservation"
	// Resource reservation pod attributes used by the binder's resource-reservation config.
	ResourceReservationServiceAccountName = "runai-reservation"
)

func convertBinderConfig(runaiConfig *runaiv1.RunaiConfig) *kaibinder.Binder {
	binderConfig := runaiConfig.Spec.Binder
	return &kaibinder.Binder{
		Service: &kaicommon.Service{
			Enabled:         binderConfig.Enabled,
			Image:           convertImage(binderConfig.Image),
			Resources:       (*kaicommon.Resources)(binderConfig.Resources),
			K8sClientConfig: convertBinderK8sClientConfig(binderConfig),
			Affinity:        binderConfig.Affinity,
		},
		ResourceReservation: &kaibinder.ResourceReservation{
			Image:              convertBinderResourceReservationImage(binderConfig),
			Namespace:          ptr.To(runaiv1.ReservationNamespace),
			ServiceAccountName: ptr.To(ResourceReservationServiceAccountName),
			AppLabel:           ptr.To(ResourceReservationAppLabelValue),
			RuntimeClassName:   ptr.To(""),
		},
		MaxConcurrentReconciles:     binderArgsMaxConcurrentReconciles(binderConfig),
		VolumeBindingTimeoutSeconds: binderArgsVolumeBindingTimeoutSeconds(binderConfig),
		ProbePort:                   binderWebhookProbePort(binderConfig),
		VPA:                         convertVPA(binderConfig.VPA),
	}
}

// Not a typo: the hyphenated spelling is KAI's own default and no such repository exists.
const resourceReservationImageName = "resourcereservation"

func convertBinderResourceReservationImage(binderConfig *binder.Binder) *kaicommon.Image {
	var image *kaicommon.Image
	if binderConfig.ResourceReservation != nil {
		image = convertImage(binderConfig.ResourceReservation.Image)
	}
	if image == nil {
		image = &kaicommon.Image{}
	}
	if image.Name == nil {
		image.Name = ptr.To(resourceReservationImageName)
	}
	return image
}

func convertBinderK8sClientConfig(binderConfig *binder.Binder) *kaicommon.K8sClientConfig {
	if binderConfig.Args == nil {
		return nil
	}
	if binderConfig.Args.QPS == nil && binderConfig.Args.Burst == nil {
		return nil
	}
	return &kaicommon.K8sClientConfig{
		QPS:   binderConfig.Args.QPS,
		Burst: binderConfig.Args.Burst,
	}
}

func binderArgsMaxConcurrentReconciles(binderConfig *binder.Binder) *int {
	if binderConfig.Args == nil {
		return nil
	}
	return binderConfig.Args.MaxConcurrentReconciles
}

func binderArgsVolumeBindingTimeoutSeconds(binderConfig *binder.Binder) *int {
	if binderConfig.Args == nil {
		return nil
	}
	return binderConfig.Args.VolumeBindingTimeoutSeconds
}

func binderWebhookProbePort(binderConfig *binder.Binder) *int {
	if binderConfig.Service == nil || binderConfig.Service.Webhook == nil {
		return nil
	}
	return binderConfig.Service.Webhook.ProbePort
}
