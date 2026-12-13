/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

// testNodepoolData holds the test data for creating nodepools
type testNodepoolData struct {
	Name       string
	LabelKey   string
	LabelValue string
	ClusterID  *string // pointer to allow dynamic assignment
}

var _ = Describe("GetNodepoolsWithFields tests", func() {
	const minimalTenantId = int32(1)

	var (
		ctx                    context.Context
		nodepoolDao            *dao_mocks.NodepoolDao
		nodeDao                *dao_mocks.NodeDao
		nodepoolService        api.NodePoolsAPIServicer
		metadataTestClusterId  string
		metadataTestCluster2Id string
		testNodepools          map[string]testNodepoolData
		cluster1Nodepools      []models.Nodepool
		allNodepools           []models.Nodepool
		createdNodepools       []models.Nodepool
	)

	minimalNodepool := func(id int32, name, clusterId string, isDefault bool) models.Nodepool {
		return models.Nodepool{
			ID:          id,
			Name:        name,
			TenantId:    minimalTenantId,
			ClusterId:   uuid.MustParse(clusterId),
			Phase:       api.NODEPOOLPHASE_CREATING,
			IsDefault:   isDefault,
			AllowQuota:  models.DefaultAllowQuota,
			AllowRanks:  models.DefaultAllowRanks,
			AllowLimits: models.DefaultAllowLimits,
		}
	}

	BeforeEach(func() {
		ctx = createContext()
		nodepoolDao = dao_mocks.NewNodepoolDao(GinkgoT())
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		tenantSettingsClient := &bc_mocks.TenantSettingsClient{}
		orgUnitClient := org_unit_service_client_mock.NewIOrgUnitClient(GinkgoT())
		clusterDao := dao_mocks.NewClusterDao(GinkgoT())
		networkTopologyDao := dao_mocks.NewNetworkTopologyDao(GinkgoT())
		nodepoolService = services.NewNodePoolsApiService(tenantSettingsClient, orgUnitClient, nil, clusterDao, nodepoolDao, nodeDao, networkTopologyDao)

		metadataTestClusterId = uuid.NewString()
		metadataTestCluster2Id = uuid.NewString()
		testNodepools = map[string]testNodepoolData{
			"metadata-np-1": {
				Name:       "metadata-np-1",
				LabelKey:   "test-key-1",
				LabelValue: "test-value-1",
				ClusterID:  &metadataTestClusterId,
			},
			"metadata-np-2": {
				Name:       "metadata-np-2",
				LabelKey:   "test-key-2",
				LabelValue: "test-value-2",
				ClusterID:  &metadataTestClusterId,
			},
			"metadata-np-3": {
				Name:       "metadata-np-3",
				LabelKey:   "test-key-3",
				LabelValue: "test-value-3",
				ClusterID:  &metadataTestCluster2Id,
			},
		}

		createdNodepools = []models.Nodepool{
			minimalNodepool(3, "metadata-np-1", metadataTestClusterId, false),
			minimalNodepool(4, "metadata-np-2", metadataTestClusterId, false),
			minimalNodepool(5, "metadata-np-3", metadataTestCluster2Id, false),
		}
		cluster1Nodepools = []models.Nodepool{
			minimalNodepool(1, services.NodepoolDefaultName, metadataTestClusterId, true),
			createdNodepools[0],
			createdNodepools[1],
		}
		allNodepools = append(append([]models.Nodepool{}, cluster1Nodepools...),
			minimalNodepool(2, services.NodepoolDefaultName, metadataTestCluster2Id, true),
			createdNodepools[2],
		)
	})

	nodepoolId := func(nodepool models.Nodepool) string {
		return strconv.Itoa(int(nodepool.ID))
	}
	noFilters := mock.MatchedBy(func(filters []queryapi.Filter) bool {
		return len(filters) == 0
	})
	clusterFilter := func(clusterId string) any {
		return mock.MatchedBy(func(filters []queryapi.Filter) bool {
			return len(filters) == 1 && filters[0].Field == models.ClusterIdColumn &&
				len(filters[0].Values) == 1 && filters[0].Values[0] == clusterId
		})
	}
	expectGpuTypes := func() {
		nodeDao.On("GetNodepoolsGpuTypes", mock.Anything, minimalTenantId, mock.Anything, mock.Anything).Return(nil, nil).Once()
	}
	expectList := func(offset, limit int32, sortOrder, sortColumn string, filters any, result []models.Nodepool) {
		nodepoolDao.On("GetNodepoolsWithFields", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), offset, limit, sortOrder, sortColumn, filters, mock.Anything).
			Return(result, nil).Once()
		expectGpuTypes()
	}
	expectGet := func(nodepool models.Nodepool) {
		nodepoolDao.On("GetNodepoolMinimalById", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), nodepoolId(nodepool), mock.Anything).Return(nodepool, nil).Once()
		expectGpuTypes()
	}
	expectDefaultCapabilities := func(np api.NodepoolMinimal) {
		GinkgoHelper()
		Expect(np.SchedulingCapabilities.Quota).To(BeTrue())
		Expect(np.SchedulingCapabilities.Ranks).To(BeTrue())
		Expect(np.SchedulingCapabilities.AdjustableWeights).To(BeFalse())
		Expect(np.SchedulingCapabilities.CpuQuota).To(BeFalse())
	}
	listMinimal := func(filterBy []string, sortBy api.NodepoolMinimalSortFields, sortOrder string, offset, limit int32) []api.NodepoolMinimal {
		GinkgoHelper()
		response, err := nodepoolService.GetNodepoolsMinimal(ctx, filterBy, sortBy, sortOrder, offset, limit)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
		return response.Body.(api.GetNodepoolsMinimal200Response).Nodepools
	}
	getMinimal := func(id string) api.NodepoolMinimal {
		GinkgoHelper()
		response, err := nodepoolService.GetNodepoolMinimal(ctx, id)
		Expect(err).To(BeNil())
		Expect(response.Code).To(Equal(http.StatusOK))
		return response.Body.(api.NodepoolMinimal)
	}

	Context("Basic functionality", func() {
		It("should return all nodepools metadata", func() {
			expectList(0, 0, "asc", "", noFilters, allNodepools)
			metadata := listMinimal([]string{}, "", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(5))

			for _, np := range metadata {
				Expect(np.Id).NotTo(BeEmpty(), "ID should not be empty")
				Expect(np.Name).NotTo(BeEmpty(), "Name should not be empty")
				Expect(np.ClusterId).NotTo(BeEmpty(), "ClusterId should not be empty")
				expectDefaultCapabilities(np)
				Expect(np.GpuNetworkAccelerationDetected).To(BeFalse())

				if expectedData, exists := testNodepools[np.Name]; exists {
					Expect(np.Name).To(Equal(expectedData.Name), "Name should match test data")
					Expect(np.ClusterId).To(Equal(*expectedData.ClusterID), "ClusterId should match test data")
					Expect(np.Phase).To(Equal(api.NODEPOOLPHASE_CREATING),
						"Phase should be Ready for successfully created nodepools")
				}
			}
		})

		It("should return metadata with correct structure", func() {
			expectList(0, 0, "asc", "", noFilters, allNodepools)
			metadata := listMinimal([]string{}, "", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(5))

			np := metadata[0]
			Expect(np.Id).NotTo(BeEmpty())
			Expect(np.Name).NotTo(BeEmpty())
			Expect(np.ClusterId).NotTo(BeEmpty())
			Expect(np.Phase).NotTo(BeEmpty())
			expectDefaultCapabilities(np)
		})
	})

	Context("Filtering by clusterId", func() {
		It("should filter nodepools by clusterId", func() {
			expectList(0, 0, "asc", "", clusterFilter(metadataTestClusterId), cluster1Nodepools)
			metadata := listMinimal([]string{fmt.Sprintf("clusterId==%s", metadataTestClusterId)}, "", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(3))

			for _, np := range metadata {
				Expect(np.ClusterId).To(Equal(metadataTestClusterId))
				expectDefaultCapabilities(np)
			}
		})
	})

	Context("Sorting", func() {
		It("should sort by clusterId ascending", func() {
			expectList(0, 0, "asc", models.ClusterIdColumn, noFilters, allNodepools)
			metadata := listMinimal([]string{}, "clusterId", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(5))
			for _, np := range metadata {
				expectDefaultCapabilities(np)
			}
		})

		It("should sort by clusterId descending", func() {
			expectList(0, 0, "desc", models.ClusterIdColumn, noFilters, allNodepools)
			metadata := listMinimal([]string{}, "clusterId", "desc", 0, 0)
			Expect(len(metadata)).To(Equal(5))
			for _, np := range metadata {
				expectDefaultCapabilities(np)
			}
		})
	})

	Context("Pagination", func() {
		It("should respect limit parameter", func() {
			expectList(0, 2, "asc", "", noFilters, allNodepools[:2])
			metadata := listMinimal([]string{}, "", "asc", 0, 2)
			Expect(len(metadata)).To(Equal(2))
			for _, np := range metadata {
				expectDefaultCapabilities(np)
			}
		})

		It("should respect offset parameter", func() {
			expectList(0, 1, "asc", "", noFilters, allNodepools[:1])
			expectList(1, 1, "asc", "", noFilters, allNodepools[1:2])

			firstPage := listMinimal([]string{}, "", "asc", 0, 1)
			Expect(len(firstPage)).To(Equal(1))
			secondPage := listMinimal([]string{}, "", "asc", 1, 1)
			Expect(len(secondPage)).To(Equal(1))

			Expect(firstPage[0].Id).NotTo(Equal(secondPage[0].Id))
			expectDefaultCapabilities(firstPage[0])
			expectDefaultCapabilities(secondPage[0])
		})

		It("should combine offset and limit correctly", func() {
			expectList(1, 2, "asc", "", noFilters, allNodepools[1:3])
			metadata := listMinimal([]string{}, "", "asc", 1, 2)
			Expect(len(metadata)).To(BeNumerically("<=", 2))
			for _, np := range metadata {
				expectDefaultCapabilities(np)
			}
		})
	})

	Context("Field validation", func() {
		It("should reject filtering by unsupported field", func() {
			filterBy := []string{"phase==Ready"} // phase is not available in metadata
			response, err := nodepoolService.GetNodepoolsMinimal(ctx, filterBy, "", "asc", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})

		It("should reject sorting by unsupported field", func() {
			response, err := nodepoolService.GetNodepoolsMinimal(ctx, []string{}, "phase", "asc", 0, 0) // phase not supported
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})

		It("should reject invalid UUID format for clusterId", func() {
			filterBy := []string{"clusterId==invalid-uuid"}
			response, err := nodepoolService.GetNodepoolsMinimal(ctx, filterBy, "", "asc", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("Combined filters and sorting", func() {
		It("should apply both filter and sort", func() {
			expectList(0, 0, "asc", models.ClusterIdColumn, clusterFilter(metadataTestClusterId), cluster1Nodepools)
			metadata := listMinimal([]string{fmt.Sprintf("clusterId==%s", metadataTestClusterId)}, "clusterId", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(3))

			for _, np := range metadata {
				Expect(np.ClusterId).To(Equal(metadataTestClusterId))
				expectDefaultCapabilities(np)
			}
		})
	})

	Context("GetNodepoolMinimal by ID - Basic functionality", func() {
		It("should return nodepool metadata by ID", func() {
			expectGet(createdNodepools[0])
			metadata := getMinimal(nodepoolId(createdNodepools[0]))
			Expect(metadata.Id).To(Equal(nodepoolId(createdNodepools[0])))
			Expect(metadata.Name).To(Equal(createdNodepools[0].Name))
			Expect(metadata.ClusterId).To(Equal(createdNodepools[0].ClusterId.String()))
			Expect(metadata.Phase).To(Equal(createdNodepools[0].Phase))
			expectDefaultCapabilities(metadata)
			Expect(metadata.GpuNetworkAccelerationDetected).To(BeFalse())
		})

		It("should return metadata with only metadata fields", func() {
			expectGet(createdNodepools[0])
			metadata := getMinimal(nodepoolId(createdNodepools[0]))
			Expect(metadata.Id).To(Equal(nodepoolId(createdNodepools[0])))
			Expect(metadata.Name).To(Equal(createdNodepools[0].Name))
			Expect(metadata.ClusterId).To(Equal(createdNodepools[0].ClusterId.String()))
			Expect(metadata.Phase).To(Equal(createdNodepools[0].Phase))
			expectDefaultCapabilities(metadata)
		})
	})

	Context("GetNodepoolMinimal by ID - Error handling", func() {
		It("should return 404 for non-existent nodepool ID", func() {
			nodepoolDao.On("GetNodepoolMinimalById", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), "99999", mock.Anything).
				Return(models.Nodepool{}, gorm.ErrRecordNotFound).Once()
			response, err := nodepoolService.GetNodepoolMinimal(ctx, "99999")
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNotFound))
		})
	})

	Context("GetNodepoolMinimal by ID - No authorization required", func() {
		It("should return metadata without authorization", func() {
			expectGet(createdNodepools[0])
			metadata := getMinimal(nodepoolId(createdNodepools[0]))
			Expect(metadata.Id).To(Equal(nodepoolId(createdNodepools[0])))
			expectDefaultCapabilities(metadata)
		})
	})

	Context("GetNodepoolsMinimal - Basic functionality", func() {
		It("should return all nodepools full metadata with scheduling capabilities", func() {
			expectList(0, 0, "asc", "", noFilters, allNodepools)
			metadata := listMinimal([]string{}, "", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(5))

			for _, np := range metadata {
				Expect(np.Id).NotTo(BeEmpty(), "ID should not be empty")
				Expect(np.Name).NotTo(BeEmpty(), "Name should not be empty")
				Expect(np.ClusterId).NotTo(BeEmpty(), "ClusterId should not be empty")
				expectDefaultCapabilities(np)

				if expectedData, exists := testNodepools[np.Name]; exists {
					Expect(np.Name).To(Equal(expectedData.Name), "Name should match test data")
					Expect(np.ClusterId).To(Equal(*expectedData.ClusterID), "ClusterId should match test data")
					Expect(np.Phase).To(Equal(api.NODEPOOLPHASE_CREATING), "Phase should be CREATING for created nodepools")
				}
			}
		})

		It("should return full metadata with correct scheduling capabilities defaults", func() {
			expectList(0, 0, "asc", "", noFilters, allNodepools)
			metadata := listMinimal([]string{}, "", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(5))

			np := metadata[0]
			Expect(np.SchedulingCapabilities.Quota).To(BeTrue())
			Expect(np.SchedulingCapabilities.Ranks).To(BeTrue())
		})
	})

	Context("GetNodepoolsMinimal - Filtering and sorting", func() {
		It("should filter full metadata by clusterId", func() {
			expectList(0, 0, "asc", "", clusterFilter(metadataTestClusterId), cluster1Nodepools)
			metadata := listMinimal([]string{fmt.Sprintf("clusterId==%s", metadataTestClusterId)}, "", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(3))

			for _, np := range metadata {
				Expect(np.ClusterId).To(Equal(metadataTestClusterId))
				Expect(np.SchedulingCapabilities.Quota).To(BeTrue())
			}
		})

		It("should sort full metadata by clusterId ascending", func() {
			expectList(0, 0, "asc", models.ClusterIdColumn, noFilters, allNodepools)
			metadata := listMinimal([]string{}, "clusterId", "asc", 0, 0)
			Expect(len(metadata)).To(Equal(5))
			for _, np := range metadata {
				Expect(np.SchedulingCapabilities.Quota).To(BeTrue())
			}
		})
	})

	Context("GetNodepoolsMinimal - Pagination", func() {
		It("should respect limit parameter", func() {
			expectList(0, 2, "asc", "", noFilters, allNodepools[:2])
			metadata := listMinimal([]string{}, "", "asc", 0, 2)
			Expect(len(metadata)).To(Equal(2))
			for _, np := range metadata {
				expectDefaultCapabilities(np)
			}
		})

		It("should respect offset and limit parameters", func() {
			expectList(0, 1, "asc", "", noFilters, allNodepools[:1])
			expectList(1, 1, "asc", "", noFilters, allNodepools[1:2])

			firstPage := listMinimal([]string{}, "", "asc", 0, 1)
			Expect(len(firstPage)).To(Equal(1))
			secondPage := listMinimal([]string{}, "", "asc", 1, 1)
			Expect(len(secondPage)).To(Equal(1))

			Expect(firstPage[0].Id).NotTo(Equal(secondPage[0].Id))
			expectDefaultCapabilities(firstPage[0])
			expectDefaultCapabilities(secondPage[0])
		})
	})

	Context("GetNodepoolsMinimal - Error handling", func() {
		It("should reject filtering by unsupported field", func() {
			filterBy := []string{"phase==Ready"}
			response, err := nodepoolService.GetNodepoolsMinimal(ctx, filterBy, "", "asc", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})

		It("should reject sorting by unsupported field", func() {
			response, err := nodepoolService.GetNodepoolsMinimal(ctx, []string{}, "phase", "asc", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("GetNodepoolMinimal by ID - Basic functionality", func() {
		It("should return nodepool full metadata by ID with scheduling capabilities", func() {
			expectGet(createdNodepools[0])
			metadata := getMinimal(nodepoolId(createdNodepools[0]))
			Expect(metadata.Id).To(Equal(nodepoolId(createdNodepools[0])))
			Expect(metadata.Name).To(Equal(createdNodepools[0].Name))
			Expect(metadata.ClusterId).To(Equal(createdNodepools[0].ClusterId.String()))
			Expect(metadata.Phase).To(Equal(createdNodepools[0].Phase))
			expectDefaultCapabilities(metadata)
		})

		It("should return full metadata with default scheduling capabilities values", func() {
			expectGet(createdNodepools[0])
			metadata := getMinimal(nodepoolId(createdNodepools[0]))
			expectDefaultCapabilities(metadata)
		})

		It("should return different nodepools with correct full metadata", func() {
			expectGet(createdNodepools[0])
			expectGet(createdNodepools[1])
			firstMetadata := getMinimal(nodepoolId(createdNodepools[0]))
			secondMetadata := getMinimal(nodepoolId(createdNodepools[1]))

			Expect(firstMetadata.Id).NotTo(Equal(secondMetadata.Id))
			Expect(firstMetadata.Name).NotTo(Equal(secondMetadata.Name))
			expectDefaultCapabilities(firstMetadata)
			expectDefaultCapabilities(secondMetadata)
		})
	})

	Context("GetNodepoolMinimal by ID - Error handling", func() {
		It("should return 404 for non-existent nodepool ID", func() {
			nodepoolDao.On("GetNodepoolMinimalById", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), "99999", mock.Anything).
				Return(models.Nodepool{}, gorm.ErrRecordNotFound).Once()
			response, err := nodepoolService.GetNodepoolMinimal(ctx, "99999")
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusNotFound))
		})
	})

	Context("GetNodepoolMinimal by ID - No authorization required", func() {
		It("should return full metadata without authorization", func() {
			expectGet(createdNodepools[0])
			metadata := getMinimal(nodepoolId(createdNodepools[0]))
			Expect(metadata.Id).To(Equal(nodepoolId(createdNodepools[0])))
			expectDefaultCapabilities(metadata)
		})
	})

	Context("Comparison between basic and full metadata", func() {
		It("should return same basic fields in both metadata and full metadata endpoints", func() {
			expectGet(createdNodepools[0])
			expectGet(createdNodepools[0])
			basicMetadata := getMinimal(nodepoolId(createdNodepools[0]))
			metadata := getMinimal(nodepoolId(createdNodepools[0]))

			Expect(metadata.Id).To(Equal(basicMetadata.Id))
			Expect(metadata.Name).To(Equal(basicMetadata.Name))
			Expect(metadata.ClusterId).To(Equal(basicMetadata.ClusterId))
			Expect(metadata.Phase).To(Equal(basicMetadata.Phase))
			expectDefaultCapabilities(basicMetadata)
			expectDefaultCapabilities(metadata)
			Expect(metadata.SchedulingCapabilities).To(Equal(basicMetadata.SchedulingCapabilities))
		})
	})

	Context("Scope validation for nodepools-minimal functions", func() {
		It("GetNodepoolsMinimal should return no nodepools when no permitted cluster scopes exist", func() {
			emptyCtx := createContextForTenant(fmt.Sprintf("%d", minimalTenantId), "user-1")
			emptyCtx = context.WithValue(emptyCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{})
			nodepoolDao.On("GetNodepoolsWithFields", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), int32(0), int32(0), "asc", "", noFilters, authorization_api.PermittedScopes{}).
				Return([]models.Nodepool{}, nil).Once()
			expectGpuTypes()

			response, err := nodepoolService.GetNodepoolsMinimal(emptyCtx, []string{}, "", "asc", 0, 0)
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))
			metadata := response.Body.(api.GetNodepoolsMinimal200Response).Nodepools
			Expect(len(metadata)).To(Equal(0))
		})

		It("GetNodepoolsMinimal should succeed with valid tenant scope", func() {
			nodepoolDao.On("GetNodepoolsWithFields", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), int32(0), int32(0), "asc", "", noFilters,
				authorization_api.PermittedScopes{Tenants: []string{tenantIdStr}}).Return(allNodepools, nil).Once()
			expectGpuTypes()

			metadata := listMinimal([]string{}, "", "asc", 0, 0)
			Expect(len(metadata)).To(BeNumerically(">", 0))
		})

		It("GetNodepoolMinimal should return forbidden when no permitted cluster scopes exist", func() {
			emptyCtx := createContextForTenant(fmt.Sprintf("%d", minimalTenantId), "user-1")
			emptyCtx = context.WithValue(emptyCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{})

			response, err := nodepoolService.GetNodepoolMinimal(emptyCtx, nodepoolId(createdNodepools[0]))
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusForbidden))
		})

		It("GetNodepoolMinimal should succeed with valid cluster scope", func() {
			nodepool := createdNodepools[0]
			clusterId := nodepool.ClusterId.String()
			clusterScopeCtx := createContextForTenant(fmt.Sprintf("%d", minimalTenantId), "user-1")
			clusterScopeCtx = context.WithValue(clusterScopeCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
				Clusters: []string{clusterId},
			})
			nodepoolDao.On("GetNodepoolMinimalById", mock.Anything, minimalTenantId, dao.GetNodepoolMinimalFields(), nodepoolId(nodepool),
				authorization_api.PermittedScopes{Clusters: []string{clusterId}}).Return(nodepool, nil).Once()
			expectGpuTypes()

			response, err := nodepoolService.GetNodepoolMinimal(clusterScopeCtx, nodepoolId(nodepool))
			Expect(err).To(BeNil())
			Expect(response.Code).To(Equal(http.StatusOK))

			metadata := response.Body.(api.NodepoolMinimal)
			Expect(metadata.Id).To(Equal(nodepoolId(nodepool)))
		})
	})
})
