/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"context"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/database/dbmodel"
	clusterService "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/datastructs"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type callerKey struct{}

// ctxRecordingClusterClient records the context the capability check passes to cluster-service, and fails the
// call when that context is already done, as a real HTTP client would.
type ctxRecordingClusterClient struct {
	version string
	got     context.Context
}

func (c *ctxRecordingClusterClient) Client() cluster.ClientInterface { return c }

func (c *ctxRecordingClusterClient) GetClusterInternal(ctx context.Context, clusterId string) (*clusterService.DisplayedCluster, *clusterService.Error) {
	c.got = ctx
	if err := ctx.Err(); err != nil {
		return nil, &clusterService.Error{Code: http.StatusServiceUnavailable, Message: err.Error()}
	}
	result := &clusterService.DisplayedCluster{Uuid: clusterId}
	result.Version.Set(&c.version)
	return result, nil
}

func (c *ctxRecordingClusterClient) GetClusterByUuid(ctx context.Context, clusterId string) (*clusterService.DisplayedCluster, *clusterService.Error) {
	return c.GetClusterInternal(ctx, clusterId)
}

func (c *ctxRecordingClusterClient) GetClusterMinimalDataById(context.Context, string) (*clusterService.ClustersMinimalData, *clusterService.Error) {
	return nil, &clusterService.Error{Code: http.StatusNotImplemented}
}

var _ = Describe("inference workload volume capability check", func() {
	DescribeTable("uses the caller's context for the cluster lookup",
		func(clusterId string, newCtx func() (context.Context, context.CancelFunc), wantCode int, wantMsg string, wantErr error) {
			previous := cluster.Get()
			DeferCleanup(func() { cluster.SetMock(previous) })
			client := &ctxRecordingClusterClient{version: "2.19.0"}
			cluster.SetMock(client)

			ctx, cancel := newCtx()
			defer cancel()
			assetMetaById := dbmodel.AssetIdToMetaMap{}
			apiErr := validateContainedAssetsForInferenceWorkload(ctx, &clusterId, nil, datastructs.NewSet("wv-1"), &assetMetaById)

			Expect(client.got).NotTo(BeNil())
			Expect(client.got.Value(callerKey{})).To(Equal("caller"), "the capability check must receive the caller's context")
			if wantErr == nil {
				Expect(client.got.Err()).NotTo(HaveOccurred())
			} else {
				Expect(client.got.Err()).To(MatchError(wantErr))
			}
			Expect(apiErr).NotTo(BeNil())
			Expect(int(apiErr.Code)).To(Equal(wantCode))
			Expect(apiErr.Message).To(ContainSubstring(wantMsg))
		},
		// Each entry uses its own cluster id because the checker caches cluster versions by id.
		Entry("rejects clusters below the minimum version for a live request",
			"inference-ctx-cluster-1",
			func() (context.Context, context.CancelFunc) { return callerCtx(), func() {} },
			http.StatusBadRequest, "cannot use workload volumes in this cluster version", nil),
		Entry("stops the lookup when the request is cancelled",
			"inference-ctx-cluster-2",
			func() (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(callerCtx())
				cancel()
				return ctx, cancel
			},
			http.StatusInternalServerError, "", context.Canceled),
		Entry("stops the lookup when the request deadline has passed",
			"inference-ctx-cluster-3",
			func() (context.Context, context.CancelFunc) {
				return context.WithDeadline(callerCtx(), time.Now().Add(-time.Second))
			},
			http.StatusInternalServerError, "", context.DeadlineExceeded),
	)
})

func callerCtx() context.Context {
	return context.WithValue(context.Background(), callerKey{}, "caller")
}
