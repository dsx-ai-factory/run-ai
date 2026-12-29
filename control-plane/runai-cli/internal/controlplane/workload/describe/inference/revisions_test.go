/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package inference_test

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	internalApi "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api"
	cpworkloadmocks "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/autogenerate/mocks/controlplane/workload"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/workload/describe"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/golang/mock/gomock"
	"k8s.io/utils/ptr"
)

var _ = Describe("Describe revisions", func() {
	const (
		workloadID    = "test-workload-id"
		revisionLimit = int32(10)
	)
	var (
		mockCtrl            *gomock.Controller
		mockWorkloadClient  *cpworkloadmocks.MockWorkloadClient
		mockRevisionsClient *cpworkloadmocks.MockRevisionsClient
		service             *describe.Service
		ctx                 = context.Background()
		now                 = time.Now()
	)

	newWorkload := func(workloadType string) *openapi.WorkloadDetailed {
		return &openapi.WorkloadDetailed{
			Id:        workloadID,
			Name:      "test-workload",
			Type:      workloadType,
			Phase:     openapi.PHASE_RUNNING,
			CreatedAt: now,
			AdditionalFields: map[string]interface{}{
				"latestCreatedRevisionName": "rev-3",
				"latestReadyRevisionName":   "rev-2",
			},
		}
	}

	BeforeEach(func() {
		mockCtrl = gomock.NewController(GinkgoT())
		mockWorkloadClient = cpworkloadmocks.NewMockWorkloadClient(mockCtrl)
		mockRevisionsClient = cpworkloadmocks.NewMockRevisionsClient(mockCtrl)
		service = describe.NewService(mockWorkloadClient, nil, nil, nil, mockRevisionsClient)
	})

	AfterEach(func() {
		mockCtrl.Finish()
	})

	It("lists the revisions of an inference workload and marks the latest ready one", func() {
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(internalApi.Inference.String()), nil)
		mockWorkloadClient.EXPECT().GetInference(gomock.Any(), workloadID).Return(&openapi.Inference{
			Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewInferenceSpecSpec(),
		}, nil)
		mockRevisionsClient.EXPECT().ListByLimit(gomock.Any(), workloadID, revisionLimit).Return([]openapi.Revision{
			{
				Name:          "rev-3",
				Phase:         openapi.PHASE_FAILED,
				Images:        []string{"img:3"},
				CreatedAt:     now,
				RequestedPods: &openapi.RequestedPods{Min: *openapi.NewNullableInt32(ptr.To(int32(0))), Max: *openapi.NewNullableInt32(ptr.To(int32(4)))},
			},
			{
				Name:        "rev-2",
				Phase:       openapi.PHASE_RUNNING,
				Images:      []string{"img:2"},
				CreatedAt:   now.Add(-time.Hour),
				RunningPods: ptr.To(int32(2)),
			},
		}, nil)

		result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Revisions).To(HaveLen(2))
		Expect(result.Revisions[0].Name).To(Equal("rev-3"))
		Expect(result.Revisions[0].Phase).To(Equal("Failed"))
		Expect(result.Revisions[0].Images).To(Equal([]string{"img:3"}))
		Expect(result.Revisions[0].MinReplicas).To(Equal(ptr.To(int32(0))))
		Expect(result.Revisions[0].MaxReplicas).To(Equal(ptr.To(int32(4))))
		Expect(result.Revisions[0].LatestReady).To(BeFalse())
		Expect(result.Revisions[1].Name).To(Equal("rev-2"))
		Expect(result.Revisions[1].RunningPods).To(Equal(ptr.To(int32(2))))
		Expect(result.Revisions[1].LatestReady).To(BeTrue())
	})

	It("passes the revision limit to the revisions client", func() {
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(internalApi.Inference.String()), nil)
		mockWorkloadClient.EXPECT().GetInference(gomock.Any(), workloadID).Return(&openapi.Inference{
			Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewInferenceSpecSpec(),
		}, nil)
		mockRevisionsClient.EXPECT().ListByLimit(gomock.Any(), workloadID, int32(3)).Return(nil, nil)

		result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, 3)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Revisions).To(BeEmpty())
	})

	It("returns the workload without revisions when the cluster does not support them", func() {
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(internalApi.Inference.String()), nil)
		mockWorkloadClient.EXPECT().GetInference(gomock.Any(), workloadID).Return(&openapi.Inference{
			Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewInferenceSpecSpec(),
		}, nil)
		mockRevisionsClient.EXPECT().ListByLimit(gomock.Any(), workloadID, revisionLimit).Return(nil, nil)

		result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Revisions).To(BeNil())
		Expect(result.Inference).NotTo(BeNil())
	})

	It("fails when the revisions client fails", func() {
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(internalApi.Inference.String()), nil)
		mockRevisionsClient.EXPECT().ListByLimit(gomock.Any(), workloadID, revisionLimit).Return(nil, errors.New("boom"))

		result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

		Expect(err).To(MatchError(ContainSubstring("failed to get revisions")))
		Expect(result).To(BeNil())
	})

	It("does not query revisions for non-inference workloads", func() {
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(internalApi.Training.String()), nil)
		mockWorkloadClient.EXPECT().GetTraining(gomock.Any(), workloadID).Return(&openapi.Training{
			Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewTrainingSpecSpec(),
		}, nil)

		result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Revisions).To(BeNil())
	})
	It("does not mark a revision when the workload has no latest ready revision", func() {
		workload := newWorkload(internalApi.Inference.String())
		workload.AdditionalFields = map[string]interface{}{"latestCreatedRevisionName": "rev-3"}
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(workload, nil)
		mockWorkloadClient.EXPECT().GetInference(gomock.Any(), workloadID).Return(&openapi.Inference{
			Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewInferenceSpecSpec(),
		}, nil)
		mockRevisionsClient.EXPECT().ListByLimit(gomock.Any(), workloadID, revisionLimit).Return([]openapi.Revision{
			{Name: "rev-3", Phase: openapi.PHASE_CREATING, CreatedAt: now},
			{Name: "", Phase: openapi.PHASE_RUNNING, CreatedAt: now.Add(-time.Hour)},
		}, nil)

		result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Revisions).To(HaveLen(2))
		for _, revision := range result.Revisions {
			Expect(revision.LatestReady).To(BeFalse())
		}
	})

	It("describes an inference workload without revisions when there is no revisions client", func() {
		serviceWithoutRevisions := describe.NewService(mockWorkloadClient, nil, nil, nil, nil)
		mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(internalApi.Inference.String()), nil)
		mockWorkloadClient.EXPECT().GetInference(gomock.Any(), workloadID).Return(&openapi.Inference{
			Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewInferenceSpecSpec(),
		}, nil)

		result, err := serviceWithoutRevisions.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Revisions).To(BeNil())
		Expect(result.Inference).NotTo(BeNil())
	})

	DescribeTable("matches the inference workload type regardless of case",
		func(workloadType string) {
			mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(workloadType), nil)
			mockWorkloadClient.EXPECT().GetInference(gomock.Any(), workloadID).Return(&openapi.Inference{
				Name: "test-workload", WorkloadId: workloadID, Spec: openapi.NewInferenceSpecSpec(),
			}, nil)
			mockRevisionsClient.EXPECT().ListByLimit(gomock.Any(), workloadID, revisionLimit).Return([]openapi.Revision{
				{Name: "rev-2", Phase: openapi.PHASE_RUNNING, CreatedAt: now},
			}, nil)

			result, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

			Expect(err).NotTo(HaveOccurred())
			Expect(result.Revisions).To(HaveLen(1))
		},
		Entry("lower case", "inference"),
		Entry("capitalized", "Inference"),
		Entry("upper case", "INFERENCE"),
	)

	// The workload clients below fail on purpose: the revisions mock has no expectation, so the
	// spec fails if revisions were requested before the workload-specific lookup returns.
	DescribeTable("does not query revisions for other inference kinds",
		func(workloadType string, expectLookup func()) {
			mockWorkloadClient.EXPECT().GetWorkload(gomock.Any(), workloadID).Return(newWorkload(workloadType), nil)
			expectLookup()

			_, err := service.GetWorkload(ctx, &api.Workload{ID: workloadID}, 10, 10, revisionLimit)

			Expect(err).To(MatchError(ContainSubstring("lookup failed")))
		},
		Entry("distributed inference", internalApi.DistributedInference.StringCapitalize(), func() {
			mockWorkloadClient.EXPECT().GetDistributedInference(gomock.Any(), workloadID).Return(nil, errors.New("lookup failed"))
		}),
		Entry("NIM service", internalApi.NimService.String(), func() {
			mockWorkloadClient.EXPECT().GetNimService(gomock.Any(), workloadID).Return(nil, errors.New("lookup failed"))
		}),
	)
})
