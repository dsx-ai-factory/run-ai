/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package cachedclient

import (
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("rate limiters configuration", func() {
	BeforeEach(func() {
		Expect(rcpconfig.SetWithDefaults(&config.ClusterSyncConfig{})).To(Succeed())
		DeferCleanup(rcpconfig.FlushAll)
	})

	DescribeTable("the workers and the delay of a resource with the default configuration",
		func(resourceName RateLimiterName, wantWorkers int, wantDelay time.Duration) {
			workers, delay := getRateLimiterConf(resourceName)
			Expect(workers).To(Equal(wantWorkers))
			Expect(delay).To(Equal(wantDelay))
		},
		Entry("a workload -> the workers and the delay of workloads", ExternalWorkloadRL, 3, 10*time.Second),
		Entry("the progress of workflows -> the workers of workloads and the regular delay", WorkflowProgressRL, 3, 5*time.Second),
		Entry("a project -> the regular workers and delay", ProjectRL, 1, 5*time.Second),
	)
})
