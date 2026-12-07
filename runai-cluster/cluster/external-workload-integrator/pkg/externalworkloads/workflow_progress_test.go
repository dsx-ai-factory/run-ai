/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package externalworkloads

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/workflowprogress"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// progressParser parses a workflow's progress, as the handler of Argo Workflows does.
type progressParser struct {
	stubHandler
	updater *workflowprogress.ProgressUpdater
	entries []v1alpha1.WorkflowProgressEntry
}

func (p progressParser) Parse(_ context.Context, object client.Object,
	externalWorkload *v1alpha1.ExternalWorkload) error {
	p.updater.Update(externalWorkload, object.GetUID(), p.entries)
	return nil
}

var _ = Describe("creating the ExternalWorkload of a workflow", func() {
	It("writes the progress that was parsed before the creation, once the ExternalWorkload is created", func() {
		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)
		handler, c := kindHandler(append(projectObjects(captureNamespace), pytorchRunner(captureNamespace))...)
		handler.progressUpdater = workflowprogress.NewProgressUpdater(c)
		handler.progressUpdater.SetWriteDelay(0)
		go handler.progressUpdater.ExecuteTasks(ctx)
		entries := []v1alpha1.WorkflowProgressEntry{
			{Path: "a", Type: v1alpha1.WorkflowProgressEntryGroup, Name: "a", Status: "Running"},
		}
		handler.supportedGVKsHandlers[snapshotJobGVK] = progressParser{
			updater: handler.progressUpdater,
			entries: entries,
		}

		Expect(handler.handleTopOwnedObject(ctx, capture(captureNamespace), true)).To(Succeed())

		Eventually(func() *v1alpha1.WorkflowProgress {
			return onlyExternalWorkloadIn(ctx, c).Status.WorkflowProgress
		}).Should(Equal(&v1alpha1.WorkflowProgress{Entries: entries}))
	})
})
