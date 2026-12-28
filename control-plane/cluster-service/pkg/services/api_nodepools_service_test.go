/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/xhit/go-str2duration/v2"

	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	nodepools_svc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/utils/ptr"
)

const (
	tenantIdStr    = "1"
	testName       = "np-a"
	testLabelKey   = "a"
	testLabelValue = "b"
	testUser       = "user"

	missingPrerequisitesPhaseMessage = "The following prerequisites are not met on one or more nodes in the node pool: " +
		"{NodeResourceTopology custom resource missing}. As a result, NUMA-aware scheduling may be impacted."
	missingNrtHealthyPrerequisiteCondition = "MissingNrtHealthyPrerequisite"
	missingNrtHealthyPrerequisiteReason    = "MissingNrtHealthyPrerequisiteReason"

	nodepoolsSvcNodepoolId    int32 = 7
	nodepoolsSvcNodepoolIdStr       = "7"
)

type nodepoolsSvcFixture struct {
	clusterDao         *nodepools_svc_mocks.ClusterDao
	nodepoolDao        *nodepools_svc_mocks.NodepoolDao
	networkTopologyDao *nodepools_svc_mocks.NetworkTopologyDao
	service            api.NodePoolsAPIServicer
	clusterUuid        uuid.UUID
	clusterId          string
	stored             models.Nodepool
}

func newNodepoolsSvcFixture(clusterVersion string) *nodepoolsSvcFixture {
	clusterDao := nodepools_svc_mocks.NewClusterDao(GinkgoT())
	nodepoolDao := nodepools_svc_mocks.NewNodepoolDao(GinkgoT())
	nodeDao := nodepools_svc_mocks.NewNodeDao(GinkgoT())
	networkTopologyDao := nodepools_svc_mocks.NewNetworkTopologyDao(GinkgoT())
	tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
	orgClient := &org_unit_service_client_mock.IOrgUnitClient{}
	clusterUuid := uuid.New()
	cluster := &models.Cluster{ID: clusterUuid, Name: testName, TenantId: int32(tenantId)}

	orgClient.On("NodePoolCreated", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	orgClient.On("NodePoolDeleted", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	orgClient.On("DefaultNodePoolCreated", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	clusterDao.On("GetClusterVersion", mock.Anything, int32(tenantId), clusterUuid).Return(clusterVersion, nil).Maybe()
	clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, clusterUuid.String(), int32(tenantId), mock.Anything).Return(cluster, nil).Maybe()
	nodeDao.On("GetNodepoolsGpuTypes", mock.Anything, int32(tenantId), mock.Anything, mock.Anything).Return(nil, nil).Maybe()

	return &nodepoolsSvcFixture{
		clusterDao:         clusterDao,
		nodepoolDao:        nodepoolDao,
		networkTopologyDao: networkTopologyDao,
		service:            services.NewNodePoolsApiService(tenantSettingsClient, orgClient, nil, clusterDao, nodepoolDao, nodeDao, networkTopologyDao),
		clusterUuid:        clusterUuid,
		clusterId:          clusterUuid.String(),
	}
}

func (f *nodepoolsSvcFixture) model(phase api.NodepoolPhase) models.Nodepool {
	return models.Nodepool{
		Common:                          models.Common{CreatedAt: time.Now(), UpdatedAt: time.Now()},
		ID:                              nodepoolsSvcNodepoolId,
		Name:                            testName,
		TenantId:                        int32(tenantId),
		LabelKey:                        ptr.To(testLabelKey),
		LabelValue:                      ptr.To(testLabelValue),
		Phase:                           phase,
		ClusterId:                       f.clusterUuid,
		ClusterName:                     testName,
		CreatedBy:                       testUser,
		UpdatedBy:                       testUser,
		GPUNetworkAccelerationDetection: ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_AUTO),
		GPUNetworkAccelerationLabelKey:  services.DefaultGpuNetworkAccelerationLabelKey,
		GpuPlacementStrategy:            api.PLACEMENTSTRATEGY_BINPACK,
		GpuDevicePlacementStrategy:      api.PLACEMENTSTRATEGY_BINPACK,
		CpuPlacementStrategy:            api.PLACEMENTSTRATEGY_BINPACK,
		AllowQuota:                      models.DefaultAllowQuota,
		AllowRanks:                      models.DefaultAllowRanks,
		AllowLimits:                     models.DefaultAllowLimits,
	}
}

func (f *nodepoolsSvcFixture) seed(nodepool models.Nodepool) {
	f.stored = nodepool
}

func (f *nodepoolsSvcFixture) setPhase(phase api.NodepoolPhase, message string) {
	f.stored.Phase = phase
	f.stored.PhaseMessage = ptr.To(message)
}

func (f *nodepoolsSvcFixture) expectCreate() {
	f.nodepoolDao.On("CreateNodepool", mock.Anything, mock.Anything).Return(func(_ context.Context, nodepool models.Nodepool) (models.Nodepool, error) {
		nodepool.ID = nodepoolsSvcNodepoolId
		f.stored = nodepool
		return nodepool, nil
	})
}

func (f *nodepoolsSvcFixture) expectGetById() {
	f.nodepoolDao.On("GetNodepoolById", mock.Anything, int32(tenantId), nodepoolsSvcNodepoolIdStr).Return(func(context.Context, int32, string) (models.Nodepool, error) {
		return f.stored, nil
	})
}

func (f *nodepoolsSvcFixture) expectUpdate() {
	f.nodepoolDao.On("UpdateNodepool", mock.Anything, mock.Anything).Return(func(_ context.Context, nodepool models.Nodepool) (models.Nodepool, error) {
		f.stored = nodepool
		return nodepool, nil
	})
}

func (f *nodepoolsSvcFixture) expectList() {
	f.nodepoolDao.On("GetNodepools", mock.Anything, int32(tenantId), mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(
		func(context.Context, int32, authorization_api.PermittedScopes, int32, int32, string, string, []queryapi.Filter) ([]models.Nodepool, error) {
			return []models.Nodepool{f.stored}, nil
		})
}

func (f *nodepoolsSvcFixture) expectSync(deleteMissing bool) *[]models.Nodepool {
	synced := &[]models.Nodepool{}
	f.nodepoolDao.On("SyncNodepools", mock.Anything, mock.Anything, int32(tenantId), f.clusterId, deleteMissing).Return(
		func(_ context.Context, nodepools []models.Nodepool, _ int32, _ string, _ bool) ([]string, []string, error) {
			*synced = nodepools
			names := make([]string, len(nodepools))
			for i, nodepool := range nodepools {
				names[i] = nodepool.Name
			}
			return names, []string{}, nil
		}).Once()
	return synced
}

var _ = Describe("Nodepools tests", func() {
	ctx := createContext()
	var fx *nodepoolsSvcFixture

	BeforeEach(func() {
		fx = newNodepoolsSvcFixture("v2.24")
	})

	Context("Cluster notification", func() {
		It("Cluster notification create creates the default nodepool", func() {
			fx.nodepoolDao.On("CreateNodepool", mock.Anything, mock.MatchedBy(func(nodepool models.Nodepool) bool {
				return nodepool.IsDefault && nodepool.Name == services.NodepoolDefaultName &&
					nodepool.LabelKey == nil && nodepool.LabelValue == nil &&
					nodepool.ClusterId == fx.clusterUuid && nodepool.ClusterName == testName &&
					nodepool.Phase == api.NODEPOOLPHASE_CREATING && nodepool.CreatedBy == testUser
			})).Return(models.Nodepool{ID: nodepoolsSvcNodepoolId}, nil)

			res, err := fx.service.ClusterNotification(ctx, api.ClusterNotification{
				Operation: api.NOTIFICATIONOPERATION_CREATE,
				Id:        fx.clusterId,
				Name:      testName,
			})
			Expect(err).To(BeNil())
			Expect(res.Code).To(Equal(http.StatusNoContent))
		})

		It("Cluster notification delete deletes the cluster nodepools", func() {
			fx.nodepoolDao.On("DeleteClusterNodepools", mock.Anything, int32(tenantId), testUser, fx.clusterId).Return(nil)

			res, err := fx.service.ClusterNotification(ctx, api.ClusterNotification{
				Operation: api.NOTIFICATIONOPERATION_DELETE,
				Id:        fx.clusterId,
				Name:      testName,
			})
			Expect(err).To(BeNil())
			Expect(res.Code).To(Equal(http.StatusNoContent))
		})
	})

	Context("GPU Network Acceleration Detection - not Supported", func() {
		testSuffix := "-with-gpu-acc-detection-not-supported"
		BeforeEach(func() {
			fx = newNodepoolsSvcFixture("v2.20")
		})
		It("Create nodepool with gpu acc detection", func() {
			request := nodepoolCreateFields(fx.clusterId, testSuffix, ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))

			response, err := fx.service.CreateNodepool(ctx, *request)

			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})
		It("Update nodepool with gpu acc detection", func() {
			fx.expectCreate()
			fx.expectGetById()
			createRequest := nodepoolCreateFields(fx.clusterId, testSuffix, nil)

			response, err := fx.service.CreateNodepool(ctx, *createRequest)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			updateRequest := nodepoolUpdateFields(testSuffix, ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))
			updateResponse, err := fx.service.UpdateNodepool(ctx, nodepool.Id, *updateRequest)
			Expect(err).To(BeNil())
			Expect(updateResponse.Code).To(Equal(http.StatusBadRequest))
		})
		It("Patch nodepool with gpu acc detection", func() {
			fx.expectCreate()
			fx.expectGetById()
			createRequest := nodepoolCreateFields(fx.clusterId, testSuffix, nil)

			response, err := fx.service.CreateNodepool(ctx, *createRequest)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			updateRequest := nodepoolUpdateFields(testSuffix, ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))

			updateResponse, err := fx.service.PatchNodepool(ctx, nodepool.Id, *updateRequest)
			Expect(err).To(BeNil())
			Expect(updateResponse.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("GPU acc detection", func() {
		testSuffix := "-with-gpu-acc-detection"
		BeforeEach(func() {
			fx = newNodepoolsSvcFixture("v2.21")
		})
		It("Create nodepool with gpu acc detection", func() {
			fx.expectCreate()
			fx.expectGetById()
			gpuDetectionLabelKey := "nvidia/gpu-acc"
			request := nodepoolCreateFields(fx.clusterId, testSuffix, ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))
			request.GpuNetworkAccelerationLabelKey = ptr.To(gpuDetectionLabelKey)
			response, err := fx.service.CreateNodepool(ctx, *request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.GpuNetworkAccelerationLabelKey).To(Equal(gpuDetectionLabelKey))
			Expect(nodepool.Id).To(Not(BeNil()))

			response, err = fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(*nodepool.GpuNetworkAccelerationDetection).To(Equal(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))
			Expect(nodepool.GpuNetworkAccelerationLabelKey).To(Equal(gpuDetectionLabelKey))
		})
		It("Patch nodepool with gpu acc detection and GpuNetworkAccelerationLabelKey", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			gpuDetectionLabelKey := "nvidia/gpu-acc"
			request := nodepoolCreateFields(fx.clusterId, testSuffix, ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))
			request.GpuNetworkAccelerationLabelKey = ptr.To(gpuDetectionLabelKey)
			response, err := fx.service.CreateNodepool(ctx, *request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.GpuNetworkAccelerationLabelKey).To(Equal(gpuDetectionLabelKey))
			Expect(*nodepool.GpuNetworkAccelerationDetection).To(Equal(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))

			response, err = fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.GpuNetworkAccelerationLabelKey).To(Equal(gpuDetectionLabelKey))

			patchFields := nodepoolUpdateFields("-swap-patch-disabled", nil)

			response, err = fx.service.PatchNodepool(ctx, nodepool.Id, *patchFields)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.GpuNetworkAccelerationLabelKey).To(Equal(gpuDetectionLabelKey))

			response, err = fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.GpuNetworkAccelerationLabelKey).To(Equal(gpuDetectionLabelKey))
		})
		It("Create nodepool with gpu acc detection - old cluster version", func() {
			oldFx := newNodepoolsSvcFixture("v2.19")
			request := nodepoolCreateFields(oldFx.clusterId, testSuffix, ptr.To(api.NODEPOOLGPUNETWORKACCELERATIONDETECTION_USE))

			response, err := oldFx.service.CreateNodepool(ctx, *request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))

			_, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeFalse())
		})
	})

	Context("Happy flow", func() {
		readyNodepool := func() models.Nodepool {
			nodepool := fx.model(api.NODEPOOLPHASE_READY)
			nodepool.PhaseMessage = ptr.To("Nodepool is ready")
			nodepool.NodepoolStatus = models.NodepoolStatus{
				LabelKey:                       ptr.To(testLabelKey),
				LabelValue:                     ptr.To(testLabelValue),
				GpuPlacementStrategy:           api.PLACEMENTSTRATEGY_BINPACK,
				CpuPlacementStrategy:           api.PLACEMENTSTRATEGY_BINPACK,
				Nodes:                          []string{"worker-a", "worker-b"},
				GPUNetworkAccelerationDetected: true,
			}
			return nodepool
		}

		It("Create nodepool", func() {
			fx.expectCreate()
			request := api.NodepoolCreateFields{
				Name:       testName,
				LabelKey:   testLabelKey,
				LabelValue: testLabelValue,
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}

			response, err := fx.service.CreateNodepool(ctx, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_CREATING))
			Expect(nodepool.PhaseMessage).To(Equal(""))
			Expect(nodepool.CreatedAt).To(Not(BeNil()))
			Expect(nodepool.CreatedAt.Unix()).To(BeNumerically(">", time.Now().Unix()-5000))
			Expect(nodepool.CreatedBy).To(Equal(testUser))
			Expect(nodepool.UpdatedAt).To(Not(BeNil()))
			Expect(nodepool.UpdatedAt.Unix()).To(BeNumerically(">", time.Now().Unix()-5000))
			Expect(nodepool.UpdatedBy).To(Equal(testUser))
			Expect(nodepool.Name).To(Equal(request.Name))
			Expect(nodepool.LabelKey).To(Equal(request.LabelKey))
			Expect(nodepool.LabelValue).To(Equal(request.LabelValue))
			Expect(nodepool.ClusterId).To(Equal(request.ClusterId))
			Expect(nodepool.ClusterName).To(Equal(testName))
			Expect(nodepool.IsDefault).To(BeFalse())
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Cpu))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Gpu))
		})
		It("Sync nodepool", func() {
			synced := fx.expectSync(false)

			response, err := fx.service.SyncNodepoolsStatus(ctx, fx.clusterId, api.SyncNodepoolsStatusRequest{
				Nodepools: []api.NodepoolSyncFields{
					{
						Name:         testName,
						Phase:        api.NODEPOOLPHASE_READY,
						PhaseMessage: "Nodepool is ready",
						Status: api.NodepoolSyncFieldsStatus{
							LabelKey:   ptr.To(testLabelKey),
							LabelValue: ptr.To(testLabelValue),
							SchedulingConfiguration: &api.SchedulingConfiguration{
								PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
									Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
									Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
								},
							},
							Nodes: []string{
								"worker-a",
								"worker-b",
							},
							GpuNetworkAccelerationDetected: true,
						},
					},
				},
				DeleteMissing: false,
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))

			Expect(*synced).To(HaveLen(1))
			nodepool := (*synced)[0]
			Expect(nodepool.Name).To(Equal(testName))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(*nodepool.PhaseMessage).To(Equal("Nodepool is ready"))
			Expect(*nodepool.NodepoolStatus.LabelKey).To(Equal(testLabelKey))
			Expect(*nodepool.NodepoolStatus.LabelValue).To(Equal(testLabelValue))
			Expect(nodepool.NodepoolStatus.CpuPlacementStrategy).To(Equal(api.PLACEMENTSTRATEGY_BINPACK))
			Expect(nodepool.NodepoolStatus.GpuPlacementStrategy).To(Equal(api.PLACEMENTSTRATEGY_SPREAD))
			Expect(nodepool.NodepoolStatus.GpuDevicePlacementStrategy).To(Equal(api.PLACEMENTSTRATEGY_SPREAD))
			Expect([]string(nodepool.Nodes)).To(ConsistOf("worker-a", "worker-b"))
			Expect(nodepool.GPUNetworkAccelerationDetected).To(BeTrue())
		})
		It("Get nodepool", func() {
			exists := readyNodepool()
			fx.seed(exists)
			fx.expectGetById()

			response, err := fx.service.GetNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(nodepool.PhaseMessage).To(Equal("Nodepool is ready"))
			Expect(nodepool.CreatedAt.Unix()).To(Equal(exists.CreatedAt.Unix()))
			Expect(nodepool.CreatedBy).To(Equal(exists.CreatedBy))
			Expect(nodepool.UpdatedAt.Unix()).To(Equal(exists.UpdatedAt.Unix()))
			Expect(nodepool.UpdatedBy).To(Equal(exists.UpdatedBy))
			Expect(nodepool.Name).To(Equal(exists.Name))
			Expect(nodepool.LabelKey).To(Equal(testLabelKey))
			Expect(nodepool.LabelValue).To(Equal(testLabelValue))
			Expect(nodepool.ClusterId).To(Equal(fx.clusterId))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(nodepool.Status).To(Not(BeNil()))
			Expect(nodepool.Status.GpuNetworkAccelerationDetected).To(Equal(true))

			Expect(len(nodepool.Status.Nodes)).To(Equal(2))
			Expect(nodepool.Status.Nodes).To(ContainElements("worker-a", "worker-b"))
		})

		// The deprecated top-level placementStrategy field is
		// re-emitted only by the plural GetNodepools when the request filters by exactly
		// `clusterId==<uuid>` (the shape used by older runai-cluster agents). The singular
		// GetNodepool, and multi-filter GetNodepools queries, should NOT populate them.
		It("Get nodepool (singular) does not populate deprecated fields", func() {
			fx.seed(readyNodepool())
			fx.expectGetById()

			response, err := fx.service.GetNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			// NodepoolDeprecatedPlacementStrategy is a value-typed struct, so check the inner pointer fields.
			Expect(nodepool.PlacementStrategy.Cpu).To(BeNil())
			Expect(nodepool.PlacementStrategy.Gpu).To(BeNil())
		})

		It("Get nodepools by clusterId only populates deprecated fields", func() {
			fx.seed(readyNodepool())
			fx.expectList()

			response, err := fx.service.GetNodepools(ctx,
				[]string{fmt.Sprintf("clusterId==%s", fx.clusterId)},
				"", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			list, ok := response.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(list.Nodepools).To(HaveLen(1))
			Expect(list.Nodepools[0].PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(list.Nodepools[0].PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
		})

		It("Get nodepools with multi-field filter does not populate deprecated fields", func() {
			fx.seed(readyNodepool())
			fx.expectList()

			response, err := fx.service.GetNodepools(ctx,
				[]string{
					fmt.Sprintf("clusterId==%s", fx.clusterId),
					fmt.Sprintf("name==%s", testName),
				},
				"", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			list, ok := response.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(list.Nodepools).ToNot(BeEmpty())

			for _, np := range list.Nodepools {
				Expect(np.PlacementStrategy.Cpu).To(BeNil())
				Expect(np.PlacementStrategy.Gpu).To(BeNil())
			}
		})

		It("Get nodepools with no filter does not populate deprecated fields", func() {
			fx.seed(readyNodepool())
			fx.expectList()

			response, err := fx.service.GetNodepools(ctx, []string{}, "", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			list, ok := response.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(list.Nodepools).ToNot(BeEmpty())

			for _, np := range list.Nodepools {
				Expect(np.PlacementStrategy.Cpu).To(BeNil())
				Expect(np.PlacementStrategy.Gpu).To(BeNil())
			}
		})

		It("Count create node pool and count filter by created node pool name", func() {
			nodepoolName := fmt.Sprintf("np-b-%s", rand.String(4))
			fx.nodepoolDao.On("CountNodepools", mock.Anything, int32(tenantId), mock.Anything, mock.MatchedBy(func(filters []queryapi.Filter) bool {
				return len(filters) == 2 &&
					filters[0].Field == models.ClusterIdColumn && filters[0].Operator == "=" &&
					len(filters[0].Values) == 1 && filters[0].Values[0] == fx.clusterId &&
					filters[1].Field == models.NameColumn && filters[1].Operator == "=" &&
					len(filters[1].Values) == 1 && filters[1].Values[0] == nodepoolName
			})).Return(int64(1), nil)

			countResponse, err := fx.service.CountNodepools(ctx, []string{fmt.Sprintf("clusterId==%s", fx.clusterId), fmt.Sprintf("name==%s", nodepoolName)})
			Expect(err).To(BeNil())
			Expect(countResponse.Code).To(Equal(http.StatusOK))
			count := countResponse.Body.(api.CountNodes200Response).Count
			Expect(count).To(Equal(int64(1)))
		})

		It("Update nodepool", func() {
			exists := readyNodepool()
			fx.seed(exists)
			fx.expectGetById()
			fx.expectUpdate()

			request := api.NodepoolUpdateFields{
				LabelKey:   ptr.To("test"),
				LabelValue: ptr.To("test-value"),
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}

			response, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_UPDATING))
			Expect(nodepool.PhaseMessage).To(Equal(""))
			Expect(nodepool.CreatedAt).To(Not(BeNil()))
			Expect(nodepool.CreatedAt.Unix()).To(BeNumerically(">", time.Now().Unix()-5000))
			Expect(nodepool.CreatedBy).To(Equal(testUser))
			Expect(nodepool.UpdatedAt).To(Not(BeNil()))
			Expect(nodepool.UpdatedAt.Unix()).To(BeNumerically(">", time.Now().Unix()-5000))
			Expect(nodepool.UpdatedBy).To(Equal(testUser))
			Expect(nodepool.Name).To(Equal(exists.Name))
			Expect(nodepool.LabelKey).To(Equal(*request.LabelKey))
			Expect(nodepool.LabelValue).To(Equal(*request.LabelValue))
			Expect(nodepool.ClusterId).To(Equal(fx.clusterId))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Cpu))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Gpu))

			response, err = fx.service.GetNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_UPDATING))
			Expect(nodepool.PhaseMessage).To(Equal(""))
			Expect(nodepool.LabelKey).To(Equal(*request.LabelKey))
			Expect(nodepool.LabelValue).To(Equal(*request.LabelValue))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Cpu))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Gpu))

			fx.setPhase(api.NODEPOOLPHASE_READY, "Nodepool is ready")

			response, err = fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(nodepool.PhaseMessage).To(Equal("Nodepool is ready"))
		})
		It("Patch nodepool", func() {
			exists := readyNodepool()
			exists.CpuPlacementStrategy = api.PLACEMENTSTRATEGY_SPREAD
			fx.seed(exists)
			fx.expectGetById()
			fx.expectUpdate()

			request := api.NodepoolUpdateFields{
				LabelKey:   ptr.To("test-2"),
				LabelValue: ptr.To("test-value-2"),
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
				},
			}

			response, err := fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))

			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_UPDATING))
			Expect(nodepool.PhaseMessage).To(BeEmpty())
			Expect(nodepool.CreatedAt).To(Not(BeNil()))
			Expect(nodepool.CreatedAt.Unix()).To(BeNumerically(">", time.Now().Unix()-5000))
			Expect(nodepool.CreatedBy).To(Equal(testUser))
			Expect(nodepool.UpdatedAt).To(Not(BeNil()))
			Expect(nodepool.UpdatedAt.Unix()).To(BeNumerically(">", time.Now().Unix()-5000))
			Expect(nodepool.UpdatedBy).To(Equal(testUser))
			Expect(nodepool.Name).To(Equal(exists.Name))
			Expect(nodepool.LabelKey).To(Equal(*request.LabelKey))
			Expect(nodepool.LabelValue).To(Equal(*request.LabelValue))
			Expect(nodepool.ClusterId).To(Equal(fx.clusterId))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(request.SchedulingConfiguration.PlacementStrategy.Gpu))

			fx.setPhase(api.NODEPOOLPHASE_READY, "Nodepool is ready")

			response, err = fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(nodepool.PhaseMessage).To(Equal("Nodepool is ready"))
		})
		It("Delete nodepool created", func() {
			fx.seed(readyNodepool())
			fx.expectGetById()
			fx.nodepoolDao.On("SetNodepoolPhase", mock.Anything, int32(tenantId), testUser, nodepoolsSvcNodepoolIdStr, api.NODEPOOLPHASE_DELETING).Return(nil)

			response, err := fx.service.DeleteNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusAccepted))
		})
		It("Delete nodepool in creating", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_CREATING))
			fx.expectGetById()
			fx.nodepoolDao.On("DeleteNodepool", mock.Anything, int32(tenantId), testUser, nodepoolsSvcNodepoolIdStr).Return(nil)

			response, err := fx.service.DeleteNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		})
	})

	Context("Sync deletions", func() {
		nodepoolsCount := 5

		syncFields := func(phase api.NodepoolPhase, phaseMessage string, count int) []api.NodepoolSyncFields {
			nodepoolSync := []api.NodepoolSyncFields{}
			for i := 0; i < count; i++ {
				nodepoolSync = append(nodepoolSync, api.NodepoolSyncFields{
					Name:         fmt.Sprintf("%s-%d", testName, i),
					Phase:        phase,
					PhaseMessage: phaseMessage,
					Status: api.NodepoolSyncFieldsStatus{
						LabelKey:   ptr.To(fmt.Sprintf("%s-%d", testLabelKey, i)),
						LabelValue: ptr.To(fmt.Sprintf("%s-%d", testLabelValue, i)),
						SchedulingConfiguration: &api.SchedulingConfiguration{
							PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
								Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
								Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
							},
						},
						Nodes: []string{
							"worker-a",
							"worker-b",
						},
					},
				})
			}
			return nodepoolSync
		}

		It("Sync 1 nodepool", func() {
			synced := fx.expectSync(false)

			response, err := fx.service.SyncNodepoolsStatus(ctx, fx.clusterId, api.SyncNodepoolsStatusRequest{
				Nodepools:     syncFields(api.NODEPOOLPHASE_READY, "Nodepool is ready", 1),
				DeleteMissing: false,
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))

			Expect(*synced).To(HaveLen(1))
			Expect((*synced)[0].Name).To(Equal(fmt.Sprintf("%s-0", testName)))
			Expect((*synced)[0].NodepoolStatus.CpuPlacementStrategy).To(Equal(api.PLACEMENTSTRATEGY_SPREAD))
		})
		It("Sync all nodepools - with deletion", func() {
			synced := fx.expectSync(true)

			response, err := fx.service.SyncNodepoolsStatus(ctx, fx.clusterId, api.SyncNodepoolsStatusRequest{
				Nodepools:     syncFields(api.NODEPOOLPHASE_READY, "Nodepool is ready", nodepoolsCount),
				DeleteMissing: true,
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))

			Expect(*synced).To(HaveLen(nodepoolsCount))
			for _, nodepool := range *synced {
				Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_READY))
				Expect(*nodepool.PhaseMessage).To(Equal("Nodepool is ready"))
			}
		})
		It("Sync all nodepools - delete all in ready state", func() {
			synced := fx.expectSync(false)

			response, err := fx.service.SyncNodepoolsStatus(ctx, fx.clusterId, api.SyncNodepoolsStatusRequest{
				Nodepools: syncFields(api.NODEPOOLPHASE_DELETED, "", nodepoolsCount),
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))

			Expect(*synced).To(HaveLen(nodepoolsCount))
			for _, nodepool := range *synced {
				Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_DELETED))
				Expect(nodepool.PhaseMessage).To(BeNil())
			}
		})
	})

	Context("Stuck on deleting", func() {
		It("Update and delete (no sync)", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_CREATING))
			fx.expectGetById()
			fx.expectUpdate()
			fx.nodepoolDao.On("DeleteNodepool", mock.Anything, int32(tenantId), testUser, nodepoolsSvcNodepoolIdStr).Return(nil)

			request := api.NodepoolUpdateFields{
				LabelKey:   ptr.To("test"),
				LabelValue: ptr.To("test-value"),
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}

			response, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_CREATING))

			response, err = fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok = response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())

			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))

			Expect(nodepool.TenantId).To(Equal(int32(tenantId)))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_CREATING))

			response, err = fx.service.DeleteNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNoContent))
		})
	})

	Context("Description", func() {
		const (
			initialDescription = "GPU nodes for training"
			updatedDescription = "GPU nodes for inference"
			patchedDescription = "GPU nodes for research"
		)

		getNodepool := func() api.Nodepool {
			response, err := fx.service.GetNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			fetched, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			return fetched
		}

		seedWithDescription := func(description string) {
			nodepool := fx.model(api.NODEPOOLPHASE_READY)
			nodepool.Description = ptr.To(description)
			fx.seed(nodepool)
		}

		It("Create nodepool with description", func() {
			fx.expectCreate()
			response, err := fx.service.CreateNodepool(ctx, api.NodepoolCreateFields{
				Name:        testName + "-description",
				Description: ptr.To(initialDescription),
				LabelKey:    testLabelKey + "-description",
				LabelValue:  testLabelValue + "-description",
				ClusterId:   fx.clusterId,
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.Description).To(Equal(initialDescription))
			Expect(*fx.stored.Description).To(Equal(initialDescription))
		})

		It("Get and list return the description", func() {
			seedWithDescription(initialDescription)
			fx.expectGetById()
			fx.expectList()

			Expect(getNodepool().Description).To(Equal(initialDescription))

			response, err := fx.service.GetNodepools(ctx, []string{fmt.Sprintf("name==%s", testName)}, "", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			list, ok := response.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(list.Nodepools).To(HaveLen(1))
			Expect(list.Nodepools[0].Description).To(Equal(initialDescription))
		})

		It("Update changes the description without moving the nodepool to Updating", func() {
			seedWithDescription(initialDescription)
			fx.expectGetById()
			fx.expectUpdate()

			response, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, api.NodepoolUpdateFields{
				Description: ptr.To(updatedDescription),
				LabelKey:    ptr.To(testLabelKey),
				LabelValue:  ptr.To(testLabelValue),
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			updated := response.Body.(api.Nodepool)
			Expect(updated.Description).To(Equal(updatedDescription))
			Expect(updated.Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(getNodepool().Description).To(Equal(updatedDescription))
		})

		It("Patch without description leaves it unchanged", func() {
			seedWithDescription(updatedDescription)
			fx.expectGetById()
			fx.expectUpdate()

			response, err := fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, api.NodepoolUpdateFields{
				GpuNetworkAccelerationLabelKey: ptr.To(services.DefaultGpuNetworkAccelerationLabelKey),
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(getNodepool().Description).To(Equal(updatedDescription))
		})

		It("Patch with description changes it", func() {
			seedWithDescription(updatedDescription)
			fx.expectGetById()
			fx.expectUpdate()

			response, err := fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, api.NodepoolUpdateFields{
				Description: ptr.To(patchedDescription),
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(response.Body.(api.Nodepool).Description).To(Equal(patchedDescription))
			Expect(getNodepool().Description).To(Equal(patchedDescription))
		})

		It("Patch with an empty description clears it", func() {
			seedWithDescription(patchedDescription)
			fx.expectGetById()
			fx.expectUpdate()

			response, err := fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, api.NodepoolUpdateFields{
				Description: ptr.To(""),
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(getNodepool().Description).To(BeEmpty())
		})

		It("Update without description clears it", func() {
			seedWithDescription(patchedDescription)
			fx.expectGetById()
			fx.expectUpdate()

			response, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, api.NodepoolUpdateFields{
				LabelKey:   ptr.To(testLabelKey),
				LabelValue: ptr.To(testLabelValue),
			})
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(fx.stored.Description).To(BeNil())
			Expect(getNodepool().Description).To(BeEmpty())
		})
	})

	Context("SchedulingConfiguration params", func() {
		var schedConfig *api.SchedulingConfiguration
		BeforeEach(func() {
			schedConfig = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
				MinGuaranteedRuntime: ptr.To("3600s"),
			}
		})

		It("Create nodepool with SchedulingConfiguration", func() {
			fx.expectCreate()
			request := api.NodepoolCreateFields{
				Name:                    testName + "-sched-config",
				LabelKey:                testLabelKey + "-sched-config",
				LabelValue:              testLabelValue + "-sched-config",
				ClusterId:               fx.clusterId,
				SchedulingConfiguration: schedConfig,
			}
			response, err := fx.service.CreateNodepool(ctx, request)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.SchedulingConfiguration).ToNot(BeNil())
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(schedConfig.PlacementStrategy.Cpu))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(schedConfig.PlacementStrategy.Gpu))
			Expect(nodepool.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(schedConfig.MinGuaranteedRuntime))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(schedConfig.PlacementStrategy.Cpu))
			Expect(nodepool.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(schedConfig.PlacementStrategy.Gpu))
		})

		It("Update nodepool SchedulingConfiguration", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			// Create first
			createReq := api.NodepoolCreateFields{
				Name:                    testName + "-sched-update",
				LabelKey:                testLabelKey + "-sched-update",
				LabelValue:              testLabelValue + "-sched-update",
				ClusterId:               fx.clusterId,
				SchedulingConfiguration: schedConfig,
			}
			response, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			nodepool := response.Body.(api.Nodepool)
			// Update
			updateConfig := &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
				MinGuaranteedRuntime: ptr.To("7200s"),
			}

			updateFields := nodepoolUpdateFields("-sched-update", nil)
			updateFields.SchedulingConfiguration = updateConfig
			updateResp, err := fx.service.UpdateNodepool(ctx, nodepool.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updated := updateResp.Body.(api.Nodepool)
			Expect(updated.SchedulingConfiguration).ToNot(BeNil())
			Expect(updated.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(updateConfig.PlacementStrategy.Cpu))
			Expect(updated.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(updateConfig.PlacementStrategy.Gpu))
			Expect(updated.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(updateConfig.MinGuaranteedRuntime))
			Expect(updated.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(updateConfig.PlacementStrategy.Cpu))
			Expect(updated.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(updateConfig.PlacementStrategy.Gpu))
		})

		It("Patch nodepool SchedulingConfiguration", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			// Create first
			createReq := api.NodepoolCreateFields{
				Name:                    testName + "-sched-patch",
				LabelKey:                testLabelKey + "-sched-patch",
				LabelValue:              testLabelValue + "-sched-patch",
				ClusterId:               fx.clusterId,
				SchedulingConfiguration: schedConfig,
			}
			response, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			nodepool := response.Body.(api.Nodepool)
			patchConfig := &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
				MinGuaranteedRuntime: ptr.To("5d8h40m"),
			}
			patchReq := api.NodepoolUpdateFields{
				SchedulingConfiguration: patchConfig,
			}
			patchResp, err := fx.service.PatchNodepool(ctx, nodepool.Id, patchReq)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration).ToNot(BeNil())
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(patchConfig.PlacementStrategy.Cpu))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(patchConfig.PlacementStrategy.Gpu))
			Expect(patched.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(patchConfig.MinGuaranteedRuntime))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(patchConfig.PlacementStrategy.Cpu))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(patchConfig.PlacementStrategy.Gpu))
		})

		It("Patch with partial fields - only cpu, only min runtime - validate rest is unchanged", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			// Create with all fields
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-sched-partial-patch",
				LabelKey:   testLabelKey + "-sched-partial-patch",
				LabelValue: testLabelValue + "-sched-partial-patch",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					MinGuaranteedRuntime: ptr.To("3600s"),
				},
			}
			response, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			nodepool := response.Body.(api.Nodepool)

			// Patch only CPU
			patchFields := api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
			patchResp, err := fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(ptr.To("3600s")))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))

			// Patch only MinGuaranteedRuntime
			patchFields = api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					MinGuaranteedRuntime: ptr.To("2d4h"),
				},
			}
			patchResp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched = patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(ptr.To("2d4h")))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))

			// patch using the deprecated field - should work
			patchFields = api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
				},
			}
			patchResp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched = patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(patched.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(ptr.To("2d4h")))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("MinGuaranteedRuntime - invalid field value", func() {
			fx.expectCreate()
			fx.expectGetById()
			invalidVal := "notaduration"
			// Create
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-sched-invalid",
				LabelKey:   testLabelKey + "-sched-invalid",
				LabelValue: testLabelValue + "-sched-invalid",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					MinGuaranteedRuntime: ptr.To(invalidVal),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("failed to parse MinGuaranteedRuntime"))
			// Update
			createReq.SchedulingConfiguration.MinGuaranteedRuntime = ptr.To("3600s")
			resp, err = fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			np := resp.Body.(api.Nodepool)
			updateFields := nodepoolUpdateFields("-sched-invalid", nil)
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				MinGuaranteedRuntime: ptr.To(invalidVal),
			}
			resp, err = fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("failed to parse MinGuaranteedRuntime"))
			// Patch
			patchFields := api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					MinGuaranteedRuntime: ptr.To(invalidVal),
				},
			}
			resp, err = fx.service.PatchNodepool(ctx, np.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("failed to parse MinGuaranteedRuntime"))

			// validate negative is not allowed
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				MinGuaranteedRuntime: ptr.To("-2d4h"),
			}
			resp, err = fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("cannot be negative"))
		})

		It("Create nodepool with TimeBasedFairShare disabled and extra fields should fail", func() {
			request := api.NodepoolCreateFields{
				Name:       testName + "-tbf-disabled-extra",
				LabelKey:   testLabelKey + "-tbf-disabled-extra",
				LabelValue: testLabelValue + "-tbf-disabled-extra",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled:               ptr.To(false),
						HistoricalUsageWeight: ptr.To(float32(1.5)),
					},
				},
			}

			resp, err := fx.service.CreateNodepool(ctx, request)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("timeBasedFairShare fields must not be set when enabled is false"))
		})

		It("Create nodepool with TimeBasedFairShare enabled and defaults applied", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectList()
			request := api.NodepoolCreateFields{
				Name:       testName + "-tbf-defaults",
				LabelKey:   testLabelKey + "-tbf-defaults",
				LabelValue: testLabelValue + "-tbf-defaults",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled: ptr.To(true),
					},
				},
			}

			resp, err := fx.service.CreateNodepool(ctx, request)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))

			nodepool := resp.Body.(api.Nodepool)

			expected := api.TimeBasedFairShare{
				Enabled:               ptr.To(true),
				HistoricalUsageWeight: ptr.To(services.DefaultTimeBasedFairShareHistoricalUsageWeight),
				DecayHalfLife:         ptr.To(services.DefaultTimeBasedFairShareDecayHalfLife),
				WindowDuration:        ptr.To(services.DefaultTimeBasedFairShareWindowDuration),
				WindowType:            ptr.To(services.DefaultTimeBasedFairShareWindowType),
				// TumblingWindowStartTime: nil
			}

			// Validate response from Create
			validateTimeBasedFairShareConfig(nodepool, expected)

			// Validate response from GetNodepool
			getResp, err := fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			fromGet := getResp.Body.(api.Nodepool)
			validateTimeBasedFairShareConfig(fromGet, expected)

			// Validate response from GetNodepools (filtering by clusterId and name)
			listResp, err := fx.service.GetNodepools(ctx,
				[]string{
					fmt.Sprintf("clusterId==%s", nodepool.ClusterId),
					fmt.Sprintf("name==%s", nodepool.Name),
				},
				"", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(listResp.Code).To(Equal(http.StatusOK))
			list := listResp.Body.(api.GetNodepools200Response)
			Expect(list.Nodepools).To(HaveLen(1))
			validateTimeBasedFairShareConfig(list.Nodepools[0], expected)
		})

		It("Create nodepool with TimeBasedFairShare full configuration", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectList()
			historicalUsageWeight := float32(2.5)
			decayHalfLife := "24h40m"
			windowDuration := "2d3h"
			windowType := api.TIMEBASEDFAIRSHAREWINDOWTYPE_TUMBLING
			tumblingStart := time.Date(2025, 5, 8, 16, 0, 0, 0, time.UTC)

			nodePoolTimeBasedFairShare := api.TimeBasedFairShare{
				Enabled:                 ptr.To(true),
				HistoricalUsageWeight:   &historicalUsageWeight,
				DecayHalfLife:           &decayHalfLife,
				WindowDuration:          &windowDuration,
				WindowType:              &windowType,
				TumblingWindowStartTime: &tumblingStart,
			}

			request := api.NodepoolCreateFields{
				Name:       testName + "-tbf-full",
				LabelKey:   testLabelKey + "-tbf-full",
				LabelValue: testLabelValue + "-tbf-full",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &nodePoolTimeBasedFairShare,
				},
			}

			resp, err := fx.service.CreateNodepool(ctx, request)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))

			nodepool := resp.Body.(api.Nodepool)

			// Validate response from Create
			validateTimeBasedFairShareConfig(nodepool, nodePoolTimeBasedFairShare)

			// Validate response from GetNodepool
			getResp, err := fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			fromGet := getResp.Body.(api.Nodepool)
			validateTimeBasedFairShareConfig(fromGet, nodePoolTimeBasedFairShare)

			// Validate response from GetNodepools (filtering by clusterId and name)
			listResp, err := fx.service.GetNodepools(ctx,
				[]string{
					fmt.Sprintf("clusterId==%s", nodepool.ClusterId),
					fmt.Sprintf("name==%s", nodepool.Name),
				},
				"", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(listResp.Code).To(Equal(http.StatusOK))
			list := listResp.Body.(api.GetNodepools200Response)
			Expect(list.Nodepools).To(HaveLen(1))
			validateTimeBasedFairShareConfig(list.Nodepools[0], nodePoolTimeBasedFairShare)
		})

		It("Update nodepool TimeBasedFairShare and apply defaults for missing fields", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			fx.expectList()
			// Create without TimeBasedFairShare
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-tbf-update",
				LabelKey:   testLabelKey + "-tbf-update",
				LabelValue: testLabelValue + "-tbf-update",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			nodepool := resp.Body.(api.Nodepool)

			// Update with Enabled + HistoricalUsageWeight only; others should be set to defaults.
			newHistoricalUsage := float32(4.2)
			updateConfig := &api.SchedulingConfiguration{
				TimeBasedFairShare: &api.TimeBasedFairShare{
					Enabled:               ptr.To(true),
					HistoricalUsageWeight: &newHistoricalUsage,
				},
			}

			updateFields := nodepoolUpdateFields("-tbf-update", nil)
			updateFields.SchedulingConfiguration = updateConfig

			updateResp, err := fx.service.UpdateNodepool(ctx, nodepool.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updated := updateResp.Body.(api.Nodepool)

			expected := api.TimeBasedFairShare{
				Enabled:               ptr.To(true),
				HistoricalUsageWeight: &newHistoricalUsage,
				DecayHalfLife:         ptr.To(services.DefaultTimeBasedFairShareDecayHalfLife),
				WindowDuration:        ptr.To(services.DefaultTimeBasedFairShareWindowDuration),
				WindowType:            ptr.To(services.DefaultTimeBasedFairShareWindowType),
			}

			// Update result
			validateTimeBasedFairShareConfig(updated, expected)

			// GetNodepool
			getResp, err := fx.service.GetNodepool(ctx, updated.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			fromGet := getResp.Body.(api.Nodepool)
			validateTimeBasedFairShareConfig(fromGet, expected)

			// GetNodepools (filter by clusterId + name)
			listResp, err := fx.service.GetNodepools(ctx,
				[]string{
					fmt.Sprintf("clusterId==%s", updated.ClusterId),
					fmt.Sprintf("name==%s", updated.Name),
				},
				"", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(listResp.Code).To(Equal(http.StatusOK))
			list := listResp.Body.(api.GetNodepools200Response)
			Expect(list.Nodepools).To(HaveLen(1))
			validateTimeBasedFairShareConfig(list.Nodepools[0], expected)
		})

		It("Patch nodepool TimeBasedFairShare and keep unspecified fields unchanged", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			fx.expectList()
			// Create with full non-default TBF config
			baseHistoricalUsage := float32(1.7)
			baseDecayHalfLife := "12h"
			baseWindowDuration := "3d"
			baseWindowType := api.TIMEBASEDFAIRSHAREWINDOWTYPE_TUMBLING
			baseTumblingStart := time.Date(2025, 1, 8, 8, 0, 0, 0, time.UTC)

			createReq := api.NodepoolCreateFields{
				Name:       testName + "-tbf-patch",
				LabelKey:   testLabelKey + "-tbf-patch",
				LabelValue: testLabelValue + "-tbf-patch",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled:                 ptr.To(true),
						HistoricalUsageWeight:   &baseHistoricalUsage,
						DecayHalfLife:           &baseDecayHalfLife,
						WindowDuration:          &baseWindowDuration,
						WindowType:              &baseWindowType,
						TumblingWindowStartTime: &baseTumblingStart,
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			nodepool := resp.Body.(api.Nodepool)

			// Patch only DecayHalfLife
			newDecayHalfLife := "36h"
			patchFields := api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					TimeBasedFairShare: &api.TimeBasedFairShare{
						DecayHalfLife: &newDecayHalfLife,
					},
				},
			}

			patchResp, err := fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)

			expected := api.TimeBasedFairShare{
				Enabled:                 ptr.To(true),
				HistoricalUsageWeight:   &baseHistoricalUsage,
				DecayHalfLife:           &newDecayHalfLife,
				WindowDuration:          &baseWindowDuration,
				WindowType:              &baseWindowType,
				TumblingWindowStartTime: &baseTumblingStart,
			}

			// Patch result
			validateTimeBasedFairShareConfig(patched, expected)

			// GetNodepool
			getResp, err := fx.service.GetNodepool(ctx, patched.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			fromGet := getResp.Body.(api.Nodepool)
			validateTimeBasedFairShareConfig(fromGet, expected)

			// GetNodepools (filter by clusterId + name)
			listResp, err := fx.service.GetNodepools(ctx,
				[]string{
					fmt.Sprintf("clusterId==%s", patched.ClusterId),
					fmt.Sprintf("name==%s", patched.Name),
				},
				"", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(listResp.Code).To(Equal(http.StatusOK))
			list := listResp.Body.(api.GetNodepools200Response)
			Expect(list.Nodepools).To(HaveLen(1))
			validateTimeBasedFairShareConfig(list.Nodepools[0], expected)
		})

		It("Create nodepool with tumbling TimeBasedFairShare and missing tumblingWindowStartTime should fail", func() {
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-tbf-create-tumbling-missing-start",
				LabelKey:   testLabelKey + "-tbf-create-tumbling-missing-start",
				LabelValue: testLabelValue + "-tbf-create-tumbling-missing-start",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled:    ptr.To(true),
						WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_TUMBLING),
						// tumblingWindowStartTime intentionally omitted
					},
				},
			}

			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("tumblingWindowStartTime must be set when windowType is tumbling"))
		})

		It("Update nodepool to tumbling TimeBasedFairShare without tumblingWindowStartTime should fail", func() {
			fx.expectCreate()
			fx.expectGetById()
			// Create with sliding TimeBasedFairShare (valid, no start required)
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-tbf-update-tumbling-missing-start",
				LabelKey:   testLabelKey + "-tbf-update-tumbling-missing-start",
				LabelValue: testLabelValue + "-tbf-update-tumbling-missing-start",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled:    ptr.To(true),
						WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_SLIDING),
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			nodepool := resp.Body.(api.Nodepool)

			// Update to tumbling without start
			updateFields := nodepoolUpdateFields("-tbf-update-tumbling-missing-start", nil)
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				TimeBasedFairShare: &api.TimeBasedFairShare{
					Enabled:    ptr.To(true),
					WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_TUMBLING),
					// no tumblingWindowStartTime
				},
			}

			updateResp, err := fx.service.UpdateNodepool(ctx, nodepool.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusBadRequest))
			Expect(updateResp.Body).To(ContainSubstring("tumblingWindowStartTime must be set when windowType is tumbling"))
		})

		It("Patch nodepool to tumbling TimeBasedFairShare without tumblingWindowStartTime should fail", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			// Create with sliding TimeBasedFairShare (valid, no start required)
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-tbf-patch-tumbling-missing-start",
				LabelKey:   testLabelKey + "-tbf-patch-tumbling-missing-start",
				LabelValue: testLabelValue + "-tbf-patch-tumbling-missing-start",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled:    ptr.To(true),
						WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_SLIDING),
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			nodepool := resp.Body.(api.Nodepool)

			// Patch to tumbling without start
			patchFields := api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					TimeBasedFairShare: &api.TimeBasedFairShare{
						WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_TUMBLING),
						// no tumblingWindowStartTime
					},
				},
			}

			patchResp, err := fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusBadRequest))
			Expect(patchResp.Body).To(ContainSubstring("tumblingWindowStartTime must be set when windowType is tumbling"))

			// patch successfully with tumblingWindowStartTime
			patchFields.SchedulingConfiguration.TimeBasedFairShare.TumblingWindowStartTime = ptr.To(time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC))
			patchResp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))

			// patch successfully to switch windowType
			patchFields.SchedulingConfiguration.TimeBasedFairShare = &api.TimeBasedFairShare{
				WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_SLIDING),
			}
			patchResp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))

			// now patch again with only switch to tumbling, should succeed! cause the time is already set
			patchFields.SchedulingConfiguration.TimeBasedFairShare = &api.TimeBasedFairShare{
				WindowType: ptr.To(api.TIMEBASEDFAIRSHAREWINDOWTYPE_TUMBLING),
			}
			patchResp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
		})

		It("Create nodepool with TimeBasedFairShare in old cluster version should fail", func() {
			oldFx := newNodepoolsSvcFixture("v2.23")

			request := api.NodepoolCreateFields{
				Name:       testName + "-tbf-old",
				LabelKey:   testLabelKey + "-tbf-old",
				LabelValue: testLabelValue + "-tbf-old",
				ClusterId:  oldFx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					TimeBasedFairShare: &api.TimeBasedFairShare{
						Enabled: ptr.To(true),
					},
				},
			}

			resp, apiErr := oldFx.service.CreateNodepool(ctx, request)
			Expect(apiErr).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("Time-Based Fair Share supported from cluster version 2.24"))
		})

		It("str2duration.ParseDuration - validate api regexp", func() {
			durationRegexp := "^(0|[+]?((\\d+(\\.\\d+)?)(ns|us|µs|μs|ms|s|m|h|d|w))+$)"

			validDurationsToTest := []string{"2w4d", "2d4.5h5m", "0", "2w2w", "+2d4.5h5m6s", "1h30m", "1h30m60s", "5m10m", "3600s", "2w", "5d", "3h500s", "-15m", "15m", "10s", "100s500ms", "-100us", "100us", "50ns"}
			for _, duration := range validDurationsToTest {
				parsedDuration, err := str2duration.ParseDuration(duration)
				Expect(err).To(BeNil(), "Valid duration %s should not return an error", duration)

				matched, err := regexp.MatchString(durationRegexp, duration)
				Expect(err).To(BeNil(), "Error matching duration %s against regexp", duration)
				if parsedDuration >= 0 {
					Expect(matched).To(BeTrue(), "Duration %s should match the regexp", duration)
				} else {
					// Negative durations should not match the regexp
					// They are valid in str2duration but not in the API regexp
					Expect(matched).To(BeFalse(), "Negative duration %s should not match the regexp", duration)
				}
			}

			invalidDurationsToTest := []string{"blabla", "2d-4.5h5m6s", "1h30me60s", "3600mss", "2w-4d", "1h 30m", "5d-3h", "3h500s-100ms", "-15m-10s", "10s-100ms500us", "-100us+50ns"}
			for _, duration := range invalidDurationsToTest {
				_, err := str2duration.ParseDuration(duration)
				Expect(err).ToNot(BeNil(), "Invalid duration %s should return an error", duration)

				matched, err := regexp.MatchString(durationRegexp, duration)
				Expect(err).To(BeNil(), "Error matching duration %s against regexp", duration)
				Expect(matched).To(BeFalse(), "Duration %s should not match the regexp", duration)
			}
		})

		It("Sync status with SchedulingConfiguration and validate", func() {
			fx.expectCreate()
			fx.expectGetById()
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-sched-sync",
				LabelKey:   testLabelKey + "-sched-sync",
				LabelValue: testLabelValue + "-sched-sync",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					MinGuaranteedRuntime: ptr.To("2w"),
				},
			}
			response, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))
			nodepool := response.Body.(api.Nodepool)

			newSchedConfig := &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
				MinGuaranteedRuntime: ptr.To("2w"),
			}
			syncStatus := api.NodepoolSyncFieldsStatus{
				LabelKey:                ptr.To(nodepool.LabelKey),
				LabelValue:              ptr.To(nodepool.LabelValue),
				SchedulingConfiguration: newSchedConfig,
			}
			syncReq := api.SyncNodepoolsStatusRequest{
				Nodepools: []api.NodepoolSyncFields{
					{
						Name:         nodepool.Name,
						Phase:        api.NODEPOOLPHASE_READY,
						PhaseMessage: "Nodepool is ready",
						Status:       syncStatus,
					},
				},
				DeleteMissing: false,
			}
			synced := fx.expectSync(false)
			syncResp, err := fx.service.SyncNodepoolsStatus(ctx, nodepool.ClusterId, syncReq)
			Expect(err).To(BeNil())
			Expect(syncResp.Code).To(Equal(http.StatusNoContent))
			Expect(*synced).To(HaveLen(1))
			Expect((*synced)[0].NodepoolStatus.CpuPlacementStrategy).To(Equal(api.PLACEMENTSTRATEGY_SPREAD))
			Expect((*synced)[0].NodepoolStatus.GpuPlacementStrategy).To(Equal(api.PLACEMENTSTRATEGY_BINPACK))
			Expect((*synced)[0].NodepoolStatus.MinGuaranteedRuntime).To(Equal(newSchedConfig.MinGuaranteedRuntime))
			fx.stored.NodepoolStatus = (*synced)[0].NodepoolStatus

			getResp, err := fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			fetched := getResp.Body.(api.Nodepool)
			Expect(fetched.Status.SchedulingConfiguration).ToNot(BeNil())
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(newSchedConfig.PlacementStrategy.Cpu))
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(newSchedConfig.PlacementStrategy.Gpu))
			Expect(fetched.Status.SchedulingConfiguration.MinGuaranteedRuntime).To(Equal(newSchedConfig.MinGuaranteedRuntime))
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(newSchedConfig.PlacementStrategy.Cpu))
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(newSchedConfig.PlacementStrategy.Gpu))

			// validate we still support the deprecated status fields for old clusters
			syncReq.Nodepools[0].Status.SchedulingConfiguration = nil
			syncReq.Nodepools[0].Status.PlacementStrategy = api.NodepoolSyncUpdateFieldsPlacementStrategy{
				Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
			}
			synced = fx.expectSync(false)
			syncResp, err = fx.service.SyncNodepoolsStatus(ctx, nodepool.ClusterId, syncReq)
			Expect(err).To(BeNil())
			Expect(syncResp.Code).To(Equal(http.StatusNoContent))
			Expect(*synced).To(HaveLen(1))
			Expect((*synced)[0].NodepoolStatus.MinGuaranteedRuntime).To(BeNil())
			fx.stored.NodepoolStatus = (*synced)[0].NodepoolStatus
			getResp, err = fx.service.GetNodepool(ctx, nodepool.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			fetched = getResp.Body.(api.Nodepool)
			Expect(fetched.Status.SchedulingConfiguration).ToNot(BeNil())
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(newSchedConfig.PlacementStrategy.Cpu))
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(newSchedConfig.PlacementStrategy.Gpu))
			Expect(fetched.Status.SchedulingConfiguration.MinGuaranteedRuntime).To(BeNil())
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(newSchedConfig.PlacementStrategy.Cpu))
			Expect(fetched.Status.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(newSchedConfig.PlacementStrategy.Gpu))
		})

		It("Create nodepool with MinGuaranteedRuntime in old cluster - should fail", func() {
			oldFx := newNodepoolsSvcFixture("v2.22")

			createReq := api.NodepoolCreateFields{
				Name:       testName + "-old-gmr",
				LabelKey:   testLabelKey + "-old-gmr",
				LabelValue: testLabelValue + "-old-gmr",
				ClusterId:  oldFx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
					MinGuaranteedRuntime: ptr.To("2h"),
				},
			}
			response, apiErr := oldFx.service.CreateNodepool(ctx, createReq)
			Expect(apiErr).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(response.Body).To(ContainSubstring("MinGuaranteedRuntime supported from cluster version 2.23"))
		})

		It("Create nodepool with numaAwareScheduling on cluster older than 2.26 should fail", func() {
			oldFx := newNodepoolsSvcFixture("v2.25")

			createReq := api.NodepoolCreateFields{
				Name:       testName + "-numa-old",
				LabelKey:   testLabelKey + "-numa-old",
				LabelValue: testLabelValue + "-numa-old",
				ClusterId:  oldFx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					NumaAwareScheduling: ptr.To(true),
				},
			}
			resp, apiErr := oldFx.service.CreateNodepool(ctx, createReq)
			Expect(apiErr).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("numaAwareScheduling supported from cluster version 2.26"))
		})

		Context("numaAwareScheduling on a >= 2.26 cluster", func() {
			BeforeEach(func() {
				fx = newNodepoolsSvcFixture("v2.26")
			})

			It("Create nodepool with numaAwareScheduling=true round-trips correctly", func() {
				fx.expectCreate()
				fx.expectGetById()
				fx.expectList()
				createReq := api.NodepoolCreateFields{
					Name:       testName + "-numa",
					LabelKey:   testLabelKey + "-numa",
					LabelValue: testLabelValue + "-numa",
					ClusterId:  fx.clusterId,
					SchedulingConfiguration: &api.SchedulingConfiguration{
						NumaAwareScheduling: ptr.To(true),
					},
				}
				resp, err := fx.service.CreateNodepool(ctx, createReq)
				Expect(err).To(BeNil())
				Expect(resp.Code).To(Equal(http.StatusCreated))
				created := resp.Body.(api.Nodepool)

				Expect(created.SchedulingConfiguration).ToNot(BeNil())
				Expect(created.SchedulingConfiguration.NumaAwareScheduling).ToNot(BeNil())
				Expect(*created.SchedulingConfiguration.NumaAwareScheduling).To(BeTrue())

				getResp, err := fx.service.GetNodepool(ctx, created.Id)
				Expect(err).To(BeNil())
				fetched := getResp.Body.(api.Nodepool)
				Expect(fetched.SchedulingConfiguration).ToNot(BeNil())
				Expect(fetched.SchedulingConfiguration.NumaAwareScheduling).ToNot(BeNil())
				Expect(*fetched.SchedulingConfiguration.NumaAwareScheduling).To(BeTrue())

				listResp, err := fx.service.GetNodepools(ctx, []string{fmt.Sprintf("clusterId==%s", fx.clusterId)}, "", "", 0, 0)
				Expect(err).To(BeNil())
				Expect(listResp.Code).To(Equal(http.StatusOK))
				list, ok := listResp.Body.(api.GetNodepools200Response)
				Expect(ok).To(BeTrue())
				var found *api.Nodepool
				for i := range list.Nodepools {
					if list.Nodepools[i].Id == created.Id {
						found = &list.Nodepools[i]
						break
					}
				}
				Expect(found).ToNot(BeNil())
				Expect(found.SchedulingConfiguration).ToNot(BeNil())
				Expect(found.SchedulingConfiguration.NumaAwareScheduling).ToNot(BeNil())
				Expect(*found.SchedulingConfiguration.NumaAwareScheduling).To(BeTrue())
			})

			It("Update nodepool with numaAwareScheduling changes value", func() {
				fx.expectCreate()
				fx.expectGetById()
				fx.expectUpdate()
				createReq := api.NodepoolCreateFields{
					Name:       testName + "-numa-update",
					LabelKey:   testLabelKey + "-numa-update",
					LabelValue: testLabelValue + "-numa-update",
					ClusterId:  fx.clusterId,
				}
				createResp, err := fx.service.CreateNodepool(ctx, createReq)
				Expect(err).To(BeNil())
				Expect(createResp.Code).To(Equal(http.StatusCreated))
				nodepool := createResp.Body.(api.Nodepool)

				updateFields := api.NodepoolUpdateFields{
					LabelKey:   ptr.To(testLabelKey + "-numa-update"),
					LabelValue: ptr.To(testLabelValue + "-numa-update"),
					SchedulingConfiguration: &api.SchedulingConfiguration{
						NumaAwareScheduling: ptr.To(true),
					},
				}
				updateResp, err := fx.service.UpdateNodepool(ctx, nodepool.Id, updateFields)
				Expect(err).To(BeNil())
				Expect(updateResp.Code).To(Equal(http.StatusOK))
				updated := updateResp.Body.(api.Nodepool)
				Expect(updated.SchedulingConfiguration).ToNot(BeNil())
				Expect(updated.SchedulingConfiguration.NumaAwareScheduling).ToNot(BeNil())
				Expect(*updated.SchedulingConfiguration.NumaAwareScheduling).To(BeTrue())
			})

			It("Patch nodepool with numaAwareScheduling non-nil changes value", func() {
				fx.expectCreate()
				fx.expectGetById()
				fx.expectUpdate()
				createReq := api.NodepoolCreateFields{
					Name:       testName + "-numa-patch-change",
					LabelKey:   testLabelKey + "-numa-patch-change",
					LabelValue: testLabelValue + "-numa-patch-change",
					ClusterId:  fx.clusterId,
					SchedulingConfiguration: &api.SchedulingConfiguration{
						NumaAwareScheduling: ptr.To(false),
					},
				}
				createResp, err := fx.service.CreateNodepool(ctx, createReq)
				Expect(err).To(BeNil())
				Expect(createResp.Code).To(Equal(http.StatusCreated))
				nodepool := createResp.Body.(api.Nodepool)

				patchFields := api.NodepoolUpdateFields{
					SchedulingConfiguration: &api.SchedulingConfiguration{
						NumaAwareScheduling: ptr.To(true),
					},
				}
				patchResp, err := fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
				Expect(err).To(BeNil())
				Expect(patchResp.Code).To(Equal(http.StatusOK))
				patched := patchResp.Body.(api.Nodepool)
				Expect(patched.SchedulingConfiguration).ToNot(BeNil())
				Expect(patched.SchedulingConfiguration.NumaAwareScheduling).ToNot(BeNil())
				Expect(*patched.SchedulingConfiguration.NumaAwareScheduling).To(BeTrue())
			})

			It("Patch nodepool: numaAwareScheduling nil leaves existing value unchanged", func() {
				fx.expectCreate()
				fx.expectGetById()
				fx.expectUpdate()
				createReq := api.NodepoolCreateFields{
					Name:       testName + "-numa-patch",
					LabelKey:   testLabelKey + "-numa-patch",
					LabelValue: testLabelValue + "-numa-patch",
					ClusterId:  fx.clusterId,
					SchedulingConfiguration: &api.SchedulingConfiguration{
						NumaAwareScheduling: ptr.To(true),
					},
				}
				createResp, err := fx.service.CreateNodepool(ctx, createReq)
				Expect(err).To(BeNil())
				Expect(createResp.Code).To(Equal(http.StatusCreated))
				nodepool := createResp.Body.(api.Nodepool)

				patchFields := api.NodepoolUpdateFields{
					SchedulingConfiguration: &api.SchedulingConfiguration{
						NumaAwareScheduling: nil,
					},
				}
				patchResp, err := fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
				Expect(err).To(BeNil())
				Expect(patchResp.Code).To(Equal(http.StatusOK))

				getResp, err := fx.service.GetNodepool(ctx, nodepool.Id)
				Expect(err).To(BeNil())
				fetched := getResp.Body.(api.Nodepool)
				Expect(fetched.SchedulingConfiguration).ToNot(BeNil())
				Expect(fetched.SchedulingConfiguration.NumaAwareScheduling).ToNot(BeNil())
				Expect(*fetched.SchedulingConfiguration.NumaAwareScheduling).To(BeTrue())
			})
		})

		It("Create nodepool with invalid PlacementStrategy should fail", func() {
			invalidStrategy := api.PlacementStrategy("invalid-strategy")
			createReq := api.NodepoolCreateFields{
				Name:       testName + "-invalid-deprecated",
				LabelKey:   testLabelKey + "-invalid-deprecated",
				LabelValue: testLabelValue + "-invalid-deprecated",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: &invalidStrategy,
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("invalid placementStrategy.cpu"))

			createReq.SchedulingConfiguration.PlacementStrategy.Cpu = nil
			createReq.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: &invalidStrategy,
				},
			}
			resp, err = fx.service.CreateNodepool(ctx, createReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("invalid placementStrategy.gpu"))
		})

		It("Update nodepool with invalid PlacementStrategy should fail", func() {
			fx.expectCreate()
			fx.expectGetById()
			invalidStrategy := api.PlacementStrategy("invalid-strategy")
			// Create a valid nodepool first
			validCreateReq := api.NodepoolCreateFields{
				Name:       testName + "-valid-for-update",
				LabelKey:   testLabelKey + "-valid-for-update",
				LabelValue: testLabelValue + "-valid-for-update",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, validCreateReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			nodepool := resp.Body.(api.Nodepool)

			updateFields := api.NodepoolUpdateFields{
				LabelKey:   ptr.To(testLabelKey + "-valid-for-update"),
				LabelValue: ptr.To(testLabelValue + "-valid-for-update"),
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Gpu: &invalidStrategy,
					},
				},
			}
			resp, err = fx.service.UpdateNodepool(ctx, nodepool.Id, updateFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("invalid placementStrategy.gpu"))

			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Cpu: &invalidStrategy,
				},
			}
			resp, err = fx.service.UpdateNodepool(ctx, nodepool.Id, updateFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("invalid placementStrategy.cpu"))
		})

		It("Patch nodepool with invalid PlacementStrategy should fail", func() {
			fx.expectCreate()
			fx.expectGetById()
			invalidStrategy := api.PlacementStrategy("invalid-strategy")
			// Create a valid nodepool first
			validCreateReq := api.NodepoolCreateFields{
				Name:       testName + "-valid-for-patch",
				LabelKey:   testLabelKey + "-valid-for-patch",
				LabelValue: testLabelValue + "-valid-for-patch",
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, validCreateReq)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			nodepool := resp.Body.(api.Nodepool)

			patchFields := api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Gpu: &invalidStrategy,
					},
				},
			}
			resp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("invalid placementStrategy.gpu"))

			patchFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Cpu: &invalidStrategy,
				},
			}
			resp, err = fx.service.PatchNodepool(ctx, nodepool.Id, patchFields)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("invalid placementStrategy.cpu"))
		})
	})

	Context("Device-level GPU placement strategy on old cluster", func() {
		baseCreateReq := func(suffix string) api.NodepoolCreateFields {
			return api.NodepoolCreateFields{
				Name:       testName + suffix,
				LabelKey:   testLabelKey + suffix,
				LabelValue: testLabelValue + suffix,
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
						Node: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
		}

		It("create with deprecated gpu populates new node; device omitted on < 2.26", func() {
			fx.expectCreate()
			req := baseCreateReq("-old-create-deprecated")
			req.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			np := resp.Body.(api.Nodepool)
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(BeNil())
			// Deprecated mirror echoes node-level.
			Expect(np.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("create rejects device set without node on < 2.26", func() {
			req := baseCreateReq("-old-create-device-only")
			req.SchedulingConfiguration = &api.SchedulingConfiguration{
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Device: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("gpuPodsPlacementStrategy.device cannot be set"))
		})

		It("create rejects device set diverging from node on < 2.26", func() {
			req := baseCreateReq("-old-create-unequal")
			req.SchedulingConfiguration = &api.SchedulingConfiguration{
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Node:   ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					Device: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("gpuPodsPlacementStrategy.device cannot be set"))
		})

		It("create rejects device set even when equal to node on < 2.26", func() {
			req := baseCreateReq("-old-create-equal")
			req.SchedulingConfiguration = &api.SchedulingConfiguration{
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Node:   ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					Device: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusBadRequest))
			Expect(resp.Body).To(ContainSubstring("gpuPodsPlacementStrategy.device cannot be set"))
		})

		It("patch with only new node succeeds on < 2.26; device omitted in response", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-old-patch-node")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			patchResp, err := fx.service.PatchNodepool(ctx, np.Id, api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
						Node: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
				},
			})
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(BeNil())
		})

		It("update with deprecated gpu populates new node; device omitted on < 2.26", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-old-update-mirror")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			updateFields := nodepoolUpdateFields("-old-update-mirror", nil)
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
			}
			updateResp, err := fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updated := updateResp.Body.(api.Nodepool)
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(BeNil())
		})

		It("GET on < 2.26 omits gpuPodsPlacementStrategy.device", func() {
			fx.expectCreate()
			fx.expectGetById()
			req := baseCreateReq("-old-get-strips-device")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			np := resp.Body.(api.Nodepool)

			getResp, err := fx.service.GetNodepool(ctx, np.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			got := getResp.Body.(api.Nodepool)
			Expect(got.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(got.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(BeNil())
			Expect(got.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
		})

		It("round-trip GET → PUT on < 2.26 passes validation", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			// Regression guard: a client that GETs a < 2.26 nodepool and PUTs the
			// returned schedulingConfiguration verbatim must not be rejected.
			req := baseCreateReq("-old-round-trip")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			getResp, err := fx.service.GetNodepool(ctx, np.Id)
			Expect(err).To(BeNil())
			got := getResp.Body.(api.Nodepool)

			updateFields := nodepoolUpdateFields("-old-round-trip", nil)
			updateFields.SchedulingConfiguration = got.SchedulingConfiguration
			updateResp, err := fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
		})
	})

	Context("Device-level GPU placement strategy on new cluster", func() {
		BeforeEach(func() {
			fx = newNodepoolsSvcFixture("v2.26")
		})

		baseCreateReq := func(suffix string) api.NodepoolCreateFields {
			return api.NodepoolCreateFields{
				Name:       testName + suffix,
				LabelKey:   testLabelKey + suffix,
				LabelValue: testLabelValue + suffix,
				ClusterId:  fx.clusterId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
						Node: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
		}

		It("create with divergent node and device stores both independently", func() {
			fx.expectCreate()
			req := baseCreateReq("-new-create-divergent")
			req.SchedulingConfiguration.GpuPodsPlacementStrategy.Device = ptr.To(api.PLACEMENTSTRATEGY_SPREAD)
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			np := resp.Body.(api.Nodepool)
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("GET on >= 2.26 preserves device", func() {
			fx.expectCreate()
			fx.expectGetById()
			// Negative control for the < 2.26 strip — make sure we don't accidentally
			// strip device on supported clusters.
			req := baseCreateReq("-new-get-keeps-device")
			req.SchedulingConfiguration.GpuPodsPlacementStrategy.Device = ptr.To(api.PLACEMENTSTRATEGY_SPREAD)
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			getResp, err := fx.service.GetNodepool(ctx, np.Id)
			Expect(err).To(BeNil())
			Expect(getResp.Code).To(Equal(http.StatusOK))
			got := getResp.Body.(api.Nodepool)
			Expect(got.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(got.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("patch only node leaves device unchanged", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-new-patch-only-node")
			req.SchedulingConfiguration.GpuPodsPlacementStrategy.Node = ptr.To(api.PLACEMENTSTRATEGY_BINPACK)
			req.SchedulingConfiguration.GpuPodsPlacementStrategy.Device = ptr.To(api.PLACEMENTSTRATEGY_BINPACK)
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			patchResp, err := fx.service.PatchNodepool(ctx, np.Id, api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
						Node: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
				},
			})
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
		})

		It("patch only device leaves node unchanged; deprecated.gpu echoes node", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-new-patch-only-device")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			patchResp, err := fx.service.PatchNodepool(ctx, np.Id, api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
						Device: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
				},
			})
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			// Deprecated legacy gpu echoes node-level only.
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
		})

		It("update with divergent node and device stores both independently", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-new-update-divergent")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			updateFields := nodepoolUpdateFields("-new-update-divergent", nil)
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Node:   ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					Device: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
			}
			updateResp, err := fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updated := updateResp.Body.(api.Nodepool)
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("new wins over deprecated when both are sent", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-new-precedence")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			updateFields := nodepoolUpdateFields("-new-precedence", nil)
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Node:   ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					Device: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
			}
			updateResp, err := fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updated := updateResp.Body.(api.Nodepool)
			// New fields win; deprecated gpu is ignored.
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
		})

		It("create with deprecated.gpu/cpu and full new axes — new wins for all", func() {
			fx.expectCreate()
			req := baseCreateReq("-new-create-all-fields")
			req.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Node:   ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					Device: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
				CpuPodsPlacementStrategy: &api.CpuPodsPlacementStrategy{
					Node: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			np := resp.Body.(api.Nodepool)
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(np.SchedulingConfiguration.CpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			// Deprecated mirror echoes node-level.
			Expect(np.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(np.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
		})

		It("create with deprecated.gpu/cpu and only new.device — deprecated mirrors into node, new.device wins device", func() {
			fx.expectCreate()
			req := baseCreateReq("-new-create-mixed-device-only")
			req.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Device: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
			}
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			Expect(resp.Code).To(Equal(http.StatusCreated))
			np := resp.Body.(api.Nodepool)
			// Per resolveRequestedPlacement: deprecated.gpu mirrors to both, then new.device overrides device.
			// Node keeps the deprecated value because new.node isn't provided.
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(np.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			// CPU only had the deprecated value; new.cpuPodsPlacementStrategy isn't sent.
			Expect(np.SchedulingConfiguration.CpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(np.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(np.SchedulingConfiguration.PlacementStrategy.Cpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("update with deprecated.gpu and only new.device — same divergent outcome as create", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-new-update-mixed-device-only")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			updateFields := nodepoolUpdateFields("-new-update-mixed-device-only", nil)
			updateFields.SchedulingConfiguration = &api.SchedulingConfiguration{
				PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
					Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				},
				GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
					Device: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				},
			}
			updateResp, err := fx.service.UpdateNodepool(ctx, np.Id, *updateFields)
			Expect(err).To(BeNil())
			Expect(updateResp.Code).To(Equal(http.StatusOK))
			updated := updateResp.Body.(api.Nodepool)
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(updated.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(updated.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})

		It("patch with deprecated.gpu and new.node — deprecated mirrors device, new.node confirms node", func() {
			fx.expectCreate()
			fx.expectGetById()
			fx.expectUpdate()
			req := baseCreateReq("-new-patch-deprecated-and-node")
			resp, err := fx.service.CreateNodepool(ctx, req)
			Expect(err).To(BeNil())
			np := resp.Body.(api.Nodepool)

			patchResp, err := fx.service.PatchNodepool(ctx, np.Id, api.NodepoolUpdateFields{
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
					GpuPodsPlacementStrategy: &api.GpuPodsPlacementStrategy{
						Node: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
					},
				},
			})
			Expect(err).To(BeNil())
			Expect(patchResp.Code).To(Equal(http.StatusOK))
			patched := patchResp.Body.(api.Nodepool)
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Node).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			// Per setSchedulingConfigurationFieldsOnPatch: deprecated.gpu writes both columns first;
			// new.node confirms node; new.device isn't provided so device stays at the deprecated mirror value.
			Expect(patched.SchedulingConfiguration.GpuPodsPlacementStrategy.Device).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(patched.SchedulingConfiguration.PlacementStrategy.Gpu).To(Equal(ptr.To(api.PLACEMENTSTRATEGY_SPREAD)))
		})
	})

	Context("NetworkTopology validation", func() {
		testNetworkTopologyName := "test-network-topology"
		var testNetworkTopologyUuid uuid.UUID
		var testNetworkTopologyId string

		BeforeEach(func() {
			fx = newNodepoolsSvcFixture("v2.23")
			testNetworkTopologyUuid = uuid.New()
			testNetworkTopologyId = testNetworkTopologyUuid.String()
		})

		expectNetworkTopology := func() {
			fx.networkTopologyDao.On("GetNetworkTopologyById", mock.Anything, int32(tenantId), testNetworkTopologyId).
				Return(&models.NetworkTopology{ID: testNetworkTopologyUuid, Name: testNetworkTopologyName}, nil)
		}

		createRequest := func(suffix string, networkTopologyId *string) api.NodepoolCreateFields {
			return api.NodepoolCreateFields{
				Name:              fmt.Sprintf("%s-network-topology-%s", testName, suffix),
				LabelKey:          fmt.Sprintf("%s-network-topology-%s", testLabelKey, suffix),
				LabelValue:        fmt.Sprintf("%s-network-topology-%s", testLabelValue, suffix),
				ClusterId:         fx.clusterId,
				NetworkTopologyId: networkTopologyId,
				SchedulingConfiguration: &api.SchedulingConfiguration{
					PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
						Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
						Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
					},
				},
			}
		}

		withNetworkTopology := func(nodepool models.Nodepool) models.Nodepool {
			nodepool.NetworkTopologyId = ptr.To(testNetworkTopologyUuid)
			nodepool.NetworkTopologyName = ptr.To(testNetworkTopologyName)
			return nodepool
		}

		It("Create nodepool with valid NetworkTopologyId", func() {
			expectNetworkTopology()
			fx.expectCreate()

			response, err := fx.service.CreateNodepool(ctx, createRequest("valid", &testNetworkTopologyId))
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(*nodepool.NetworkTopologyId).To(Equal(testNetworkTopologyId))
			Expect(*nodepool.NetworkTopologyName).To(Equal(testNetworkTopologyName))
			Expect(*fx.stored.NetworkTopologyId).To(Equal(testNetworkTopologyUuid))
		})

		It("Create nodepool with invalid NetworkTopologyId should fail", func() {
			invalidNetworkTopologyId := "invalid-uuid"

			response, err := fx.service.CreateNodepool(ctx, createRequest("invalid", &invalidNetworkTopologyId))
			Expect(err).To(BeNil())
			errorBody := response.Body.(*api.Error)
			Expect(response.Code).To(Equal(http.StatusBadRequest))
			Expect(errorBody.Message).To(ContainSubstring("invalid UUID"))
		})

		It("Create nodepool with non-existent NetworkTopologyId should fail", func() {
			nonExistentNetworkTopologyId := "7daba6ee-2aa9-4ab3-b735-a3d4bcdff72f"
			fx.networkTopologyDao.On("GetNetworkTopologyById", mock.Anything, int32(tenantId), nonExistentNetworkTopologyId).
				Return(nil, api.NewError(http.StatusNotFound, "network topology not found", nil))

			response, err := fx.service.CreateNodepool(ctx, createRequest("nonexistent", &nonExistentNetworkTopologyId))
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})

		It("Create nodepool without NetworkTopologyId should succeed", func() {
			fx.expectCreate()

			response, err := fx.service.CreateNodepool(ctx, createRequest("none", nil))
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.NetworkTopologyId).To(BeNil())
			Expect(nodepool.NetworkTopologyName).To(BeNil())
		})

		It("Update nodepool with valid NetworkTopologyId", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_READY))
			fx.expectGetById()
			fx.expectUpdate()
			expectNetworkTopology()

			updateRequest := api.NodepoolUpdateFields{
				NetworkTopologyId: &testNetworkTopologyId,
				LabelKey:          ptr.To(testLabelKey),
				LabelValue:        ptr.To(testLabelValue),
			}

			updateResponse, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, updateRequest)
			Expect(err).To(BeNil())
			Expect(updateResponse.Code).To(Equal(http.StatusOK))

			updatedNodepool, ok := updateResponse.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(updatedNodepool.NetworkTopologyId).To(Not(BeNil()))
			Expect(updatedNodepool.NetworkTopologyName).To(Not(BeNil()))
			Expect(*updatedNodepool.NetworkTopologyId).To(Equal(testNetworkTopologyId))
			Expect(*updatedNodepool.NetworkTopologyName).To(Equal(testNetworkTopologyName))
		})

		It("Update nodepool with invalid NetworkTopologyId should fail", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_READY))
			fx.expectGetById()

			invalidNetworkTopologyId := "invalid-uuid"
			updateRequest := api.NodepoolUpdateFields{
				NetworkTopologyId: &invalidNetworkTopologyId,
			}

			updateResponse, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, updateRequest)
			errorBody := updateResponse.Body.(api.Error)
			Expect(err).To(BeNil())
			Expect(updateResponse.Code).To(Equal(http.StatusBadRequest))
			Expect(errorBody.Message).To(ContainSubstring("invalid UUID"))
		})

		It("Update nodepool to remove NetworkTopologyId", func() {
			fx.seed(withNetworkTopology(fx.model(api.NODEPOOLPHASE_READY)))
			fx.expectGetById()
			fx.expectUpdate()

			updateRequest := api.NodepoolUpdateFields{
				NetworkTopologyId: nil,
				LabelValue:        ptr.To(testLabelValue),
				LabelKey:          ptr.To(testLabelKey),
			}

			updateResponse, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, updateRequest)
			Expect(err).To(BeNil())
			Expect(updateResponse.Code).To(Equal(http.StatusOK))

			updatedNodepool, ok := updateResponse.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(updatedNodepool.NetworkTopologyId).To(BeNil())
			Expect(updatedNodepool.NetworkTopologyName).To(BeNil())
			Expect(fx.stored.NetworkTopologyId).To(BeNil())
			Expect(fx.stored.NetworkTopologyName).To(BeNil())
		})

		It("Patch nodepool with valid NetworkTopologyId", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_READY))
			fx.expectGetById()
			fx.expectUpdate()
			expectNetworkTopology()

			patchRequest := api.NodepoolUpdateFields{
				NetworkTopologyId: &testNetworkTopologyId,
			}

			patchResponse, err := fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, patchRequest)
			Expect(err).To(BeNil())
			Expect(patchResponse.Code).To(Equal(http.StatusOK))

			patchedNodepool, ok := patchResponse.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(patchedNodepool.NetworkTopologyId).To(Not(BeNil()))
			Expect(patchedNodepool.NetworkTopologyName).To(Not(BeNil()))
			Expect(*patchedNodepool.NetworkTopologyId).To(Equal(testNetworkTopologyId))
			Expect(*patchedNodepool.NetworkTopologyName).To(Equal(testNetworkTopologyName))
		})

		It("Patch nodepool with invalid NetworkTopologyId should fail", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_READY))
			fx.expectGetById()

			invalidNetworkTopologyId := "invalid-uuid"
			patchRequest := api.NodepoolUpdateFields{
				NetworkTopologyId: &invalidNetworkTopologyId,
			}

			patchResponse, err := fx.service.PatchNodepool(ctx, nodepoolsSvcNodepoolIdStr, patchRequest)
			errorBody := patchResponse.Body.(api.Error)
			Expect(err).To(BeNil())
			Expect(patchResponse.Code).To(Equal(http.StatusBadRequest))
			Expect(errorBody.Message).To(ContainSubstring("invalid UUID"))
		})

		It("GetNodepool should return NetworkTopologyId and NetworkTopologyName", func() {
			fx.seed(withNetworkTopology(fx.model(api.NODEPOOLPHASE_READY)))
			fx.expectGetById()

			getResponse, err := fx.service.GetNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(getResponse.Code).To(Equal(http.StatusOK))

			retrievedNodepool, ok := getResponse.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(retrievedNodepool.NetworkTopologyId).To(Not(BeNil()))
			Expect(retrievedNodepool.NetworkTopologyName).To(Not(BeNil()))
			Expect(*retrievedNodepool.NetworkTopologyId).To(Equal(testNetworkTopologyId))
			Expect(*retrievedNodepool.NetworkTopologyName).To(Equal(testNetworkTopologyName))
		})

		It("GetNodepools should return NetworkTopologyId and NetworkTopologyName in list", func() {
			fx.seed(withNetworkTopology(fx.model(api.NODEPOOLPHASE_READY)))
			fx.expectList()

			listResponse, err := fx.service.GetNodepools(ctx, []string{fmt.Sprintf("clusterId==%s", fx.clusterId)}, "", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(listResponse.Code).To(Equal(http.StatusOK))

			nodepoolsList, ok := listResponse.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(nodepoolsList.Nodepools).To(HaveLen(1))
			Expect(*nodepoolsList.Nodepools[0].NetworkTopologyId).To(Equal(testNetworkTopologyId))
			Expect(*nodepoolsList.Nodepools[0].NetworkTopologyName).To(Equal(testNetworkTopologyName))
		})

		It("NetworkTopologyId should trigger phase change to UPDATING when updated", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_READY))
			fx.expectGetById()
			fx.expectUpdate()
			expectNetworkTopology()

			updateRequest := api.NodepoolUpdateFields{
				NetworkTopologyId: &testNetworkTopologyId,
				LabelValue:        ptr.To(testLabelValue),
				LabelKey:          ptr.To(testLabelKey),
			}

			updateResponse, err := fx.service.UpdateNodepool(ctx, nodepoolsSvcNodepoolIdStr, updateRequest)
			Expect(err).To(BeNil())
			Expect(updateResponse.Code).To(Equal(http.StatusOK))

			updatedNodepool, ok := updateResponse.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(updatedNodepool.Phase).To(Equal(api.NODEPOOLPHASE_UPDATING))
			Expect(*updatedNodepool.NetworkTopologyId).To(Equal(testNetworkTopologyId))
		})

		It("GetNodepools should filter and sort by networkTopologyName", func() {
			first := withNetworkTopology(fx.model(api.NODEPOOLPHASE_READY))
			first.Name = testName + "-network-topology-combined-1"
			second := withNetworkTopology(fx.model(api.NODEPOOLPHASE_READY))
			second.ID = nodepoolsSvcNodepoolId + 1
			second.Name = testName + "-network-topology-combined-2"
			fx.nodepoolDao.On("GetNodepools", mock.Anything, int32(tenantId), mock.Anything, int32(0), int32(0), "asc", models.NetworkTopologyNameColumn,
				mock.MatchedBy(func(filters []queryapi.Filter) bool {
					return len(filters) == 1 && filters[0].Field == models.NetworkTopologyNameColumn &&
						len(filters[0].Values) == 1 && filters[0].Values[0] == testNetworkTopologyName
				})).Return([]models.Nodepool{first, second}, nil)

			filterBy := []string{fmt.Sprintf("networkTopologyName==%s", testNetworkTopologyName)}
			sortBy := api.NODEPOOLSORTFILTERFIELDS_NETWORK_TOPOLOGY_NAME
			sortOrder := "asc"
			listResponse, err := fx.service.GetNodepools(ctx, filterBy, sortBy, sortOrder, 0, 0)
			Expect(err).To(BeNil())
			Expect(listResponse.Code).To(Equal(http.StatusOK))

			nodepoolsList, ok := listResponse.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(nodepoolsList.Nodepools).To(HaveLen(2))
			Expect(nodepoolsList.Nodepools[0].Name).To(Equal(first.Name))
			Expect(nodepoolsList.Nodepools[1].Name).To(Equal(second.Name))

			for _, np := range nodepoolsList.Nodepools {
				Expect(np.NetworkTopologyName).ToNot(BeNil())
				Expect(*np.NetworkTopologyName).To(Equal(testNetworkTopologyName))
			}
		})

		It("SyncNodepools should persist the missing prerequisites phase and NRT condition", func() {
			fx.seed(fx.model(api.NODEPOOLPHASE_READY))
			fx.expectGetById()
			fx.expectList()
			synced := fx.expectSync(false)

			singleCondition := []api.NodepoolConditionDetails{
				{
					Type:    missingNrtHealthyPrerequisiteCondition,
					Reason:  missingNrtHealthyPrerequisiteReason,
					Message: missingPrerequisitesPhaseMessage,
					Status:  "True",
				},
			}

			syncRequest := api.SyncNodepoolsStatusRequest{
				Nodepools: []api.NodepoolSyncFields{
					{
						Name:         testName,
						Phase:        api.NODEPOOLPHASE_MISSING_PREREQUISITES,
						PhaseMessage: missingPrerequisitesPhaseMessage,
						Status: api.NodepoolSyncFieldsStatus{
							LabelKey:   ptr.To(testLabelKey),
							LabelValue: ptr.To(testLabelValue),
							SchedulingConfiguration: &api.SchedulingConfiguration{
								PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
									Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
									Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
								},
							},
							Nodes:      []string{"worker-node-1", "worker-node-2"},
							Conditions: singleCondition,
						},
					},
				},
				DeleteMissing: false,
			}

			syncResponse, err := fx.service.SyncNodepoolsStatus(ctx, fx.clusterId, syncRequest)
			Expect(err).To(BeNil())
			Expect(syncResponse.Code).To(Equal(http.StatusNoContent))

			Expect(*synced).To(HaveLen(1))
			persisted := (*synced)[0]
			Expect(persisted.Phase).To(Equal(api.NODEPOOLPHASE_MISSING_PREREQUISITES))
			Expect(*persisted.PhaseMessage).To(Equal(missingPrerequisitesPhaseMessage))
			Expect(persisted.Conditions).To(HaveLen(1))
			fx.stored.Phase = persisted.Phase
			fx.stored.PhaseMessage = persisted.PhaseMessage
			fx.stored.NodepoolStatus = persisted.NodepoolStatus

			response, err := fx.service.GetNodepools(ctx, []string{}, "", "", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepools, ok := response.Body.(api.GetNodepools200Response)
			Expect(ok).To(BeTrue())
			Expect(nodepools.Nodepools).To(HaveLen(1))
			foundNodepool := nodepools.Nodepools[0]
			Expect(foundNodepool.Phase).To(Equal(api.NODEPOOLPHASE_MISSING_PREREQUISITES))
			Expect(foundNodepool.PhaseMessage).To(Equal(missingPrerequisitesPhaseMessage))

			Expect(foundNodepool.Status.Conditions).To(Not(BeNil()))
			Expect(len(foundNodepool.Status.Conditions)).To(Equal(1))

			condition := foundNodepool.Status.Conditions[0]
			Expect(condition.Type).To(Equal(missingNrtHealthyPrerequisiteCondition))
			Expect(condition.Reason).To(Equal(missingNrtHealthyPrerequisiteReason))
			Expect(condition.Status).To(Equal("True"))
			Expect(condition.Message).To(Equal(missingPrerequisitesPhaseMessage))

			getResponse, err := fx.service.GetNodepool(ctx, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(getResponse.Code).To(Equal(http.StatusOK))

			singleNodepool, ok := getResponse.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(singleNodepool.Phase).To(Equal(api.NODEPOOLPHASE_MISSING_PREREQUISITES))
			Expect(singleNodepool.PhaseMessage).To(Equal(missingPrerequisitesPhaseMessage))

			Expect(singleNodepool.Status.Conditions).To(Not(BeNil()))
			Expect(len(singleNodepool.Status.Conditions)).To(Equal(1))

			singleConditionItem := singleNodepool.Status.Conditions[0]
			Expect(singleConditionItem.Type).To(Equal(missingNrtHealthyPrerequisiteCondition))
			Expect(singleConditionItem.Reason).To(Equal(missingNrtHealthyPrerequisiteReason))
			Expect(singleConditionItem.Message).To(Equal(missingPrerequisitesPhaseMessage))
		})
	})
})

var _ = Describe("Legacy nodepool routes tests", func() {
	ctx := createContext()
	var fx *nodepoolsSvcFixture

	BeforeEach(func() {
		fx = newNodepoolsSvcFixture("v2.24")
	})

	legacyNodepool := func() models.Nodepool {
		nodepool := fx.model(api.NODEPOOLPHASE_READY)
		nodepool.Name = "legacy-np"
		nodepool.LabelKey = ptr.To("legacy-key")
		nodepool.LabelValue = ptr.To("legacy-value")
		return nodepool
	}

	defaultNodepool := func() models.Nodepool {
		nodepool := fx.model(api.NODEPOOLPHASE_READY)
		nodepool.Name = services.NodepoolDefaultName
		nodepool.IsDefault = true
		nodepool.LabelKey = nil
		nodepool.LabelValue = nil
		return nodepool
	}

	Context("LegacyUpdateNodepool", func() {
		It("should update nodepool via legacy route and return same result as UpdateNodepool", func() {
			fx.seed(legacyNodepool())
			fx.expectGetById()
			fx.expectUpdate()
			updateFields := api.LegacyUpdateNodePoolRequest{
				LabelKey:   "legacy-key-updated",
				LabelValue: "legacy-value-updated",
			}

			response, err := fx.service.LegacyUpdateNodepool(ctx, fx.clusterId, nodepoolsSvcNodepoolIdStr, updateFields)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.LabelKey).To(Equal("legacy-key-updated"))
			Expect(nodepool.LabelValue).To(Equal("legacy-value-updated"))
			Expect(nodepool.Phase).To(Equal(api.NODEPOOLPHASE_UPDATING))
		})

		It("should ignore clusterId and work with nodepoolId only", func() {
			fx.seed(legacyNodepool())
			fx.expectGetById()
			fx.expectUpdate()
			fakeClusterId := uuid.New().String()
			updateFields := api.LegacyUpdateNodePoolRequest{
				LabelKey:   "legacy-key-v2",
				LabelValue: "legacy-value-v2",
			}

			response, err := fx.service.LegacyUpdateNodepool(ctx, fakeClusterId, nodepoolsSvcNodepoolIdStr, updateFields)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.LabelKey).To(Equal("legacy-key-v2"))
			Expect(nodepool.ClusterId).To(Equal(fx.clusterId))
		})
	})

	Context("LegacyUpdateNodepoolLabels", func() {
		It("should patch nodepool labels via legacy route", func() {
			fx.seed(legacyNodepool())
			fx.expectGetById()
			fx.expectUpdate()
			patchFields := api.LegacyNodePoolLabelsRequest{
				LabelKey:   "legacy-key-patched",
				LabelValue: "legacy-value-patched",
			}

			response, err := fx.service.LegacyUpdateNodepoolLabels(ctx, fx.clusterId, nodepoolsSvcNodepoolIdStr, patchFields)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepool, ok := response.Body.(api.Nodepool)
			Expect(ok).To(BeTrue())
			Expect(nodepool.Id).To(Equal(nodepoolsSvcNodepoolIdStr))
			Expect(nodepool.LabelKey).To(Equal("legacy-key-patched"))
			Expect(nodepool.LabelValue).To(Equal("legacy-value-patched"))
		})

		It("should fail when updating labels of default nodepool", func() {
			fx.seed(defaultNodepool())
			fx.expectGetById()

			patchFields := api.LegacyNodePoolLabelsRequest{
				LabelKey:   "some-key",
				LabelValue: "some-value",
			}

			response, err := fx.service.LegacyUpdateNodepoolLabels(ctx, fx.clusterId, nodepoolsSvcNodepoolIdStr, patchFields)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("LegacyDeleteNodepool", func() {
		It("should delete nodepool via legacy route (soft delete)", func() {
			fx.seed(legacyNodepool())
			fx.expectGetById()
			fx.nodepoolDao.On("SetNodepoolPhase", mock.Anything, int32(tenantId), testUser, nodepoolsSvcNodepoolIdStr, api.NODEPOOLPHASE_DELETING).Return(nil)

			response, err := fx.service.LegacyDeleteNodepool(ctx, fx.clusterId, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusAccepted))
		})

		It("should fail when deleting default nodepool", func() {
			fx.seed(defaultNodepool())
			fx.expectGetById()

			response, err := fx.service.LegacyDeleteNodepool(ctx, fx.clusterId, nodepoolsSvcNodepoolIdStr)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("LegacyGetNodepools", func() {
		It("should return nodepools for cluster in legacy format", func() {
			npName := fmt.Sprintf("legacy-get-np-%s", rand.String(4))
			nodepool := fx.model(api.NODEPOOLPHASE_CREATING)
			nodepool.Name = npName
			nodepool.LabelKey = ptr.To("get-key")
			nodepool.LabelValue = ptr.To("get-value")
			nodepool.GpuPlacementStrategy = api.PLACEMENTSTRATEGY_SPREAD
			nodepool.Nodes = []string{"node-a"}
			fx.nodepoolDao.On("GetNodepoolsForCluster", mock.Anything, tenantIdStr, fx.clusterId, mock.Anything).
				Return([]models.Nodepool{fx.model(api.NODEPOOLPHASE_READY), nodepool}, nil)

			response, err := fx.service.LegacyGetNodepools(ctx, fx.clusterId)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			nodepools, ok := response.Body.([]api.LegacyNodePool)
			Expect(ok).To(BeTrue())
			Expect(nodepools).To(HaveLen(2))

			found := nodepools[1]
			Expect(found.Name).To(Equal(npName))
			Expect(found.Id).To(Equal(float32(nodepoolsSvcNodepoolId)))
			Expect(found.LabelKey).To(Equal("get-key"))
			Expect(found.LabelValue).To(Equal("get-value"))
			Expect(found.ClusterId).To(Equal(fx.clusterId))
			Expect(found.Status).To(Equal("Creating"))
			Expect(found.PlacementStrategy.Cpu).To(Equal(string(api.PLACEMENTSTRATEGY_BINPACK)))
			Expect(found.PlacementStrategy.Gpu).To(Equal(string(api.PLACEMENTSTRATEGY_SPREAD)))
			Expect(found.Nodes).To(Equal(`["node-a"]`))
			Expect(nodepools[0].Status).To(Equal("Ready"))
		})
	})

	Context("LegacyCreateNodepool", func() {
		It("should create nodepool via legacy route and return 201", func() {
			fx.expectCreate()
			npName := fmt.Sprintf("legacy-create-np-%s", rand.String(4))
			createReq := api.LegacyNodePoolCreateRequest{
				Name:       npName,
				LabelKey:   "create-key",
				LabelValue: "create-value",
			}

			response, err := fx.service.LegacyCreateNodepool(ctx, fx.clusterId, createReq)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			Expect(fx.stored.Name).To(Equal(npName))
			Expect(*fx.stored.LabelKey).To(Equal("create-key"))
			Expect(*fx.stored.LabelValue).To(Equal("create-value"))
			Expect(fx.stored.ClusterId).To(Equal(fx.clusterUuid))
		})
	})

	Context("LegacyUpdateNodepoolStatus", func() {
		It("should update nodepool status via legacy route", func() {
			npName := fmt.Sprintf("legacy-status-np-%s", rand.String(4))
			synced := fx.expectSync(false)

			statusReq := api.LegacyNodePoolStatusRequest{
				Status:        "Ready",
				StatusMessage: "all nodes healthy",
				Nodes:         `["node-a","node-b"]`,
			}

			response, err := fx.service.LegacyUpdateNodepoolStatus(ctx, fx.clusterId, npName, statusReq)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusCreated))

			Expect(*synced).To(HaveLen(1))
			Expect((*synced)[0].Name).To(Equal(npName))
			Expect((*synced)[0].Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(*(*synced)[0].PhaseMessage).To(Equal("all nodes healthy"))
			Expect([]string((*synced)[0].Nodes)).To(Equal([]string{"node-a", "node-b"}))
		})
	})

	Context("LegacySyncNodepools", func() {
		It("should sync nodepools via legacy route and return 200", func() {
			synced := fx.expectSync(true)
			syncReqs := []api.LegacyNodePoolStatusRequest{
				{
					Status:        "Ready",
					StatusMessage: "healthy",
				},
			}

			response, err := fx.service.LegacySyncNodepools(ctx, fx.clusterId, syncReqs)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			Expect(*synced).To(HaveLen(1))
			Expect((*synced)[0].Phase).To(Equal(api.NODEPOOLPHASE_READY))
			Expect(*(*synced)[0].PhaseMessage).To(Equal("healthy"))
		})
	})
})

func nodepoolCreateFields(clusterId, testSuffix string, gpuNetworkAccelerationDetection *api.NodepoolGpuNetworkAccelerationDetection) *api.NodepoolCreateFields {
	return &api.NodepoolCreateFields{
		Name:       fmt.Sprintf("%s%s-%s", testName, testSuffix, rand.String(4)),
		LabelKey:   fmt.Sprintf("%s%s", testLabelKey, testSuffix),
		LabelValue: fmt.Sprintf("%s%s", testLabelValue, testSuffix),
		ClusterId:  clusterId,
		SchedulingConfiguration: &api.SchedulingConfiguration{
			PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
				Cpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
				Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
			},
		},
		GpuNetworkAccelerationDetection: gpuNetworkAccelerationDetection,
		GpuNetworkAccelerationLabelKey:  nil,
	}
}

func nodepoolUpdateFields(testSuffix string, gpuNetworkAccelerationDetection *api.NodepoolGpuNetworkAccelerationDetection) *api.NodepoolUpdateFields {
	return &api.NodepoolUpdateFields{
		LabelKey:   ptr.To(fmt.Sprintf("%s%s", testLabelKey, testSuffix)),
		LabelValue: ptr.To(fmt.Sprintf("%s%s", testLabelValue, testSuffix)),
		SchedulingConfiguration: &api.SchedulingConfiguration{
			PlacementStrategy: api.SchedulingConfigurationPlacementStrategy{
				Cpu: ptr.To(api.PLACEMENTSTRATEGY_SPREAD),
				Gpu: ptr.To(api.PLACEMENTSTRATEGY_BINPACK),
			},
		},
		GpuNetworkAccelerationDetection: gpuNetworkAccelerationDetection,
	}
}

func createContext() context.Context {
	ctx := context.Background()
	ctx = context.WithValue(ctx, runaictx.CfTenantId, tenantIdStr)
	ctx = context.WithValue(ctx, runaictx.CfSubjectID, testUser)
	ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
		Tenants: []string{tenantIdStr},
	})
	ctx = addAuditToCtx(ctx)
	return ctx
}

func validateTimeBasedFairShareConfig(nodepool api.Nodepool, expected api.TimeBasedFairShare) {
	Expect(nodepool.SchedulingConfiguration).ToNot(BeNil())

	actual := nodepool.SchedulingConfiguration.TimeBasedFairShare
	Expect(actual).ToNot(BeNil())

	Expect(actual.Enabled).ToNot(BeNil())
	if expected.Enabled == nil {
		Expect(*actual.Enabled).To(BeFalse())
	} else {
		Expect(*actual.Enabled).To(Equal(*expected.Enabled))
	}

	if expected.HistoricalUsageWeight == nil {
		Expect(actual.HistoricalUsageWeight).To(BeNil())
	} else {
		Expect(actual.HistoricalUsageWeight).ToNot(BeNil())
		Expect(*actual.HistoricalUsageWeight).To(Equal(*expected.HistoricalUsageWeight))
	}

	if expected.DecayHalfLife == nil {
		Expect(actual.DecayHalfLife).To(BeNil())
	} else {
		Expect(actual.DecayHalfLife).ToNot(BeNil())
		Expect(*actual.DecayHalfLife).To(Equal(*expected.DecayHalfLife))
	}

	if expected.WindowDuration == nil {
		Expect(actual.WindowDuration).To(BeNil())
	} else {
		Expect(actual.WindowDuration).ToNot(BeNil())
		Expect(*actual.WindowDuration).To(Equal(*expected.WindowDuration))
	}

	if expected.WindowType == nil {
		Expect(actual.WindowType).To(BeNil())
	} else {
		Expect(actual.WindowType).ToNot(BeNil())
		Expect(*actual.WindowType).To(Equal(*expected.WindowType))
	}

	if expected.TumblingWindowStartTime == nil {
		Expect(actual.TumblingWindowStartTime).To(BeNil())
	} else {
		Expect(actual.TumblingWindowStartTime).ToNot(BeNil())
		Expect(*actual.TumblingWindowStartTime).To(Equal(*expected.TumblingWindowStartTime))
	}
}
