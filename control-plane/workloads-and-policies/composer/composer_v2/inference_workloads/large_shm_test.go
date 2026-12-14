/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inference_workloads

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

var _ = Describe("Inference large shared memory", func() {
	DescribeTable("projects the flag without losing existing storage",
		func(computeJSON string, withPvc bool, wantShm bool) {
			var src workloadsApi.InferenceSpecSpec
			Expect(json.Unmarshal([]byte(fmt.Sprintf(`{
    "image":"vllm/vllm-openai:test",
    "servingPort":{"container":8000,"authorizationType":"public"},
    "compute":%s
   }`, computeJSON)), &src)).To(Succeed())
			var volumes []corev1.Volume
			var mounts []corev1.VolumeMount
			if withPvc {
				Expect(json.Unmarshal([]byte(`{"pvc":[{"name":"models","path":"/models","existingPvc":true,"claimName":"models-pvc"}]}`), &src.Storage)).To(Succeed())
				volumes = append(volumes, corev1.Volume{
					Name:         "pvc-models",
					VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "models-pvc"}},
				})
				mounts = append(mounts, corev1.VolumeMount{Name: "pvc-models", MountPath: "/models"})
			}
			if wantShm {
				volumes = append(volumes, corev1.Volume{
					Name:         "dshm",
					VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory}},
				})
				mounts = append(mounts, corev1.VolumeMount{Name: "dshm", MountPath: "/dev/shm"})
			}
			c := NewInferenceToKnativeComposer("my-llm", "team-a", "runai-team-a", "tester", nil, composer.FieldsComposerOptions{})
			target := NewMinimalKnativeServiceTarget()

			Expect(c.Compose(context.Background(), &src, target)()).To(BeNil())

			podSpec := &target.Service.Spec.Template.Spec.PodSpec
			Expect(podSpec.Volumes).To(ConsistOf(volumes))
			Expect(podSpec.Containers[0].VolumeMounts).To(ConsistOf(mounts))
		},
		Entry("enabled without a storage section", `{"largeShmRequest":true}`, false, true),
		Entry("enabled with two GPUs and an existing models PVC", `{"gpuDevicesRequest":2,"largeShmRequest":true}`, true, true),
		Entry("explicitly disabled with existing storage", `{"largeShmRequest":false}`, true, false),
		Entry("unset with existing storage", `{}`, true, false),
	)
})
