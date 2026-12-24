/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

// calling the import here to ensure that the helper init takes place before anything else
// see inside the helper package for more info
import (
	_ "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/tests/helper"

	"context"
	"errors"
	"fmt"

	assetsApi "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client/generated"
	"github.com/hashicorp/go-multierror"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The batch is large enough that each worker spends a noticeable time writing
// its entries of the sync report, so a worker that signals the WaitGroup
// before writing them is caught by expectWholeBatchReported (and by
// `go test -race`). Several rounds make the check robust to scheduling.
const (
	concurrentSyncBatchSize = 4000
	concurrentSyncRounds    = 20
)

var errProjectListUnavailable = errors.New("project list unavailable")

// failingListReader is a client.Reader whose List always fails. It makes
// ProjectToNamespaceList fail, so every sync worker returns an error.
type failingListReader struct {
	client.Reader
}

func (failingListReader) List(context.Context, client.ObjectList, ...client.ListOption) error {
	return errProjectListUnavailable
}

// newSyncReport returns an empty sync report sized for numUpdates, the way
// Handle prepares it before processing a batch.
func newSyncReport(numUpdates int) *AssetsSyncReportInfo {
	report := &AssetsSyncReportInfo{numAssets: numUpdates}
	report.theReport.Updates = make([]assetsApi.ClusterSyncReportUpdate, numUpdates)
	return report
}

// expectWholeBatchReported checks what a concurrent sync call must have done
// by the time it returns: every worker error is in err, and every update of
// the batch (built with UpdateCount = index + 1) has its sync report entry.
func expectWholeBatchReported(err error, report *AssetsSyncReportInfo, numWorkers int) {
	GinkgoHelper()

	var workerErrors *multierror.Error
	Expect(errors.As(err, &workerErrors)).To(BeTrue(), "the worker errors were not returned")
	Expect(workerErrors.Errors).To(HaveLen(numWorkers))
	for _, workerErr := range workerErrors.Errors {
		Expect(workerErr).To(MatchError(errProjectListUnavailable))
	}

	missing := 0
	for idx, update := range report.theReport.Updates {
		if update.Id == nil || update.UpdateCount == nil || *update.UpdateCount != int64(idx+1) {
			missing++
		}
	}
	Expect(missing).To(BeZero(), "sync report entries not written when the call returned")
}

var _ = Describe("AssetsHandler", func() {
	Describe("processAssetsConcurrently", func() {
		var handler *AssetsHandler

		BeforeEach(func() {
			handler = &AssetsHandler{
				CommonHandler: &CommonHandler{cachedClient: failingListReader{}},
				assetGroup:    AssetGroupDatasources,
				metricLabel:   "datasource",
			}
			DeferCleanup(func() {
				syncReportPerAssetType.Delete(AssetGroupDatasources)
			})
		})

		It("returns every worker error and has written the whole sync report when it returns", func() {
			updates := &AssetsUpdateFromBackend{Assets: make([]AssetsFromBackend, concurrentSyncBatchSize)}
			for idx := range updates.Assets {
				updates.Assets[idx] = AssetsFromBackend{
					Meta: assetsApi.AssetMetaForSync{
						Id:    fmt.Sprintf("asset-%d", idx),
						Name:  fmt.Sprintf("pvc-%d", idx),
						Kind:  assetsApi.ASSETKIND_PVC,
						Scope: assetsApi.SCOPE_TENANT,
					},
					UpdateCount: int64(idx + 1),
				}
			}

			for round := 0; round < concurrentSyncRounds; round++ {
				report := newSyncReport(concurrentSyncBatchSize)
				syncReportPerAssetType.Store(AssetGroupDatasources, report)

				err := handler.processAssetsConcurrently(concurrentSyncBatchSize, maxNumAssetWorkers, updates)

				expectWholeBatchReported(err, report, maxNumAssetWorkers)
			}
		})
	})
})
