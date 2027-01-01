/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package parsers

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	kaiv2 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/scheduling/v2"
	kubeaischedv2alpha2 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/scheduling/v2alpha2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

var _ = Describe("Queue details exceeding resources", func() {
	const queueName = "project-a"

	// The explanation KAI 0.18 writes for a queue with a 4 CPU limit and an unlimited GPU limit:
	// the unlimited GPU limit arrives as 0.
	overLimitExplanation := func() *kubeaischedv2alpha2.UnschedulableExplanation {
		return &kubeaischedv2alpha2.UnschedulableExplanation{
			Reason: kubeaischedv2alpha2.OverLimit,
			Details: &kubeaischedv2alpha2.UnschedulableExplanationDetails{
				QueueDetails: &kubeaischedv2alpha2.QuotaDetails{
					Name: queueName,
					QueueResourceLimits: corev1.ResourceList{
						constants.NvidiaGpuResourceName: resource.MustParse("0"),
						corev1.ResourceCPU:              resource.MustParse("4"),
						corev1.ResourceMemory:           resource.MustParse("-1"),
					},
					QueueAllocatedResources: corev1.ResourceList{
						constants.NvidiaGpuResourceName: resource.MustParse("2"),
						corev1.ResourceCPU:              resource.MustParse("1"),
					},
					PodGroupRequestedResources: corev1.ResourceList{
						constants.NvidiaGpuResourceName: resource.MustParse("1"),
						corev1.ResourceCPU:              resource.MustParse("6"),
					},
				},
			},
		}
	}

	parserWithQueues := func(queues ...*kaiv2.Queue) *WorkloadParser {
		scheme := test.GetTestScheme()
		Expect(kaiv2.AddToScheme(scheme)).To(Succeed())
		builder := fakerunaiclient.NewClientBuilder().WithScheme(scheme)
		for _, queue := range queues {
			builder = builder.WithObjects(queue)
		}
		return &WorkloadParser{cachedReader: fakecachedclient.NewFakeCachedClient(builder)}
	}

	queueWithGpuLimit := func(gpuLimit float64) *kaiv2.Queue {
		return &kaiv2.Queue{
			ObjectMeta: metav1.ObjectMeta{Name: queueName},
			Spec: kaiv2.QueueSpec{Resources: &kaiv2.QueueResources{
				GPU: kaiv2.QueueResource{Quota: -1, Limit: gpuLimit},
				CPU: kaiv2.QueueResource{Quota: -1, Limit: 4000},
			}},
		}
	}

	It("reports only CPU when the queue's GPU limit is unlimited", func() {
		details := parserWithQueues(queueWithGpuLimit(-1)).parseQueueDetails(queueName, overLimitExplanation())
		Expect(details.Get().ExceedingResources.Gpu).To(BeZero())
		Expect(details.Get().ExceedingResources.Cpu).To(Equal(float64(3)))
	})

	It("still reports GPU when the queue's GPU limit is really 0", func() {
		details := parserWithQueues(queueWithGpuLimit(0)).parseQueueDetails(queueName, overLimitExplanation())
		Expect(details.Get().ExceedingResources.Gpu).To(Equal(float64(3)))
		Expect(details.Get().ExceedingResources.Cpu).To(Equal(float64(3)))
	})

	It("falls back to the explanation when the queue is not found", func() {
		details := parserWithQueues().parseQueueDetails(queueName, overLimitExplanation())
		Expect(details.Get().ExceedingResources.Gpu).To(Equal(float64(3)))
		Expect(details.Get().ExceedingResources.Cpu).To(Equal(float64(3)))
	})
})
