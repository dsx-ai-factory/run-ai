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
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"k8s.io/utils/ptr"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	pubsub "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	pubsubmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub/mocks"

	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	cluster_installation "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation"
	cluster_installation_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation/mocks"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	daomocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"

	"github.com/onsi/ginkgo/v2"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	cluster_config "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"

	cdmock "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete/mocks"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/utils"

	"github.com/pkg/errors"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	bc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/clients/backend"
	smocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/services"
	csc_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/mocks/pkg/services/cluster-state-calculator"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/tenantsmanager"
	idm_client_api "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	idm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/mocks"
	org_unit_client "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	org_unit_service_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/mocks"
	orgunitstructs "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/structs"
	tm_client_api "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client/generated"
	tm_client_mock "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client/mocks"

	ext_api "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/api"

	"github.com/stretchr/testify/mock"
)

type Mocks struct {
	clusterStateCalculator      *csc_mocks.ClusterStateCalculator
	tenantSettingsClient        *bc_mocks.TenantSettingsClient
	idmClient                   *idm_client.IIdm
	orgUnitClient               *org_unit_client.IOrgUnitClient
	tmInternalApi               *tm_client_mock.InternalAPI
	tmTenantsApi                *tm_client_mock.TenantsAPI
	clusterDeleter              *cdmock.ClusterDeleter
	pubsub                      *pubsubmocks.PubSuber
	orgClient                   *org_unit_service_client_mock.IOrgUnitClient
	cacheMock                   *cacheTesting.MockCacher
	clusterAccessControlCreator *smocks.ClusterAccessControlManager
	clusterDao                  *daomocks.ClusterDao
	nodepoolDao                 *daomocks.NodepoolDao
}

const (
	tenantId        = 1
	anotherTenantId = "619"
	fullUrl         = "tenant.mock-q7z3k.example.com"
	testSuite       = "cluster-service"
)

var (
	mocks              *Mocks
	clustersApiService api.ClustersAPIServicer
	ctx                context.Context
)

func GetApiClient() []idm_client_api.Client {
	attributeMap := make(map[string]interface{})

	attributeMap["runai.client_type"] = "workloads_auth"
	attributeMap["runai.cluster_id"] = "Any"
	clientArray := []idm_client_api.Client{
		{
			Id:         "Any",
			Attributes: attributeMap,
		},
	}
	return clientArray
}

func GetInstallerServiceAccount() *idm_client_api.ServiceAccountPostResponse {
	return &idm_client_api.ServiceAccountPostResponse{
		Id:           "Any",
		Name:         "ApplicationInstaller",
		ClientSecret: "Any_Secret",
	}
}

func GetInstallerServiceAccountForTenantId() *idm_client_api.ServiceAccountPostResponse {
	return &idm_client_api.ServiceAccountPostResponse{
		Id:           "Any",
		Name:         "ApplicationInstaller",
		ClientSecret: "Tenant_Secret",
	}
}

func prepareMocks() {
	runai_config.Set(&config.Service{PubsubInitialized: true})
	mocks = &Mocks{
		clusterStateCalculator:      &csc_mocks.ClusterStateCalculator{},
		tenantSettingsClient:        &bc_mocks.TenantSettingsClient{},
		idmClient:                   &idm_client.IIdm{},
		orgUnitClient:               &org_unit_client.IOrgUnitClient{},
		tmInternalApi:               &tm_client_mock.InternalAPI{},
		tmTenantsApi:                &tm_client_mock.TenantsAPI{},
		clusterDeleter:              cdmock.NewClusterDeleter(ginkgo.GinkgoT()),
		pubsub:                      &pubsubmocks.PubSuber{},
		orgClient:                   &org_unit_service_client_mock.IOrgUnitClient{},
		clusterAccessControlCreator: &smocks.ClusterAccessControlManager{},
		clusterDao:                  daomocks.NewClusterDao(ginkgo.GinkgoT()),
		nodepoolDao:                 daomocks.NewNodepoolDao(ginkgo.GinkgoT()),
	}
	pubsub.SetMock(mocks.pubsub)
	mocks.clusterStateCalculator.On("CalculateState", mock.Anything).Return(string(api.CLUSTERSTATE_CONNECTED))
	mocks.pubsub.On("Publish", mock.Anything, mock.Anything).Return(nil)
	mocks.orgUnitClient.On("CountDepartments", mock.Anything, mock.Anything).Return(2, nil)
	mocks.orgUnitClient.On("DefaultNodePoolCreated", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	mocks.clusterAccessControlCreator.On("CreateAccessControl", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
	tenantIdStr := strconv.Itoa(tenantId)
	ctx = context.WithValue(context.Background(), runaictx.CfTenantId, tenantIdStr)
	ctx = context.WithValue(ctx, runaictx.CfSubjectID, "user-1")
	ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
		Tenants: []string{tenantIdStr},
	})
	ctx = addAuditToCtx(ctx)

	helmActions := &cluster_installation_mocks.HelmActions{}
	clusterInstaller := cluster_installation.NewClusterInstallService(helmActions)
	nodeDao := daomocks.NewNodeDao(ginkgo.GinkgoT())
	networkTopologyDao := daomocks.NewNetworkTopologyDao(ginkgo.GinkgoT())
	nodepoolService := services.NewNodePoolsApiService(mocks.tenantSettingsClient, mocks.orgUnitClient, nil, mocks.clusterDao, mocks.nodepoolDao, nodeDao, networkTopologyDao)
	clustersApiService = services.NewClustersApiService(mocks.clusterStateCalculator, mocks.idmClient,
		mocks.clusterDeleter,
		clusterInstaller,
		tenantsmanager.NewWithAPIClient(&tm_client_api.APIClient{
			InternalAPI: mocks.tmInternalApi,
			TenantsAPI:  mocks.tmTenantsApi,
		}), nodepoolService,
		mocks.orgUnitClient,
		mocks.clusterAccessControlCreator, mocks.clusterDao)

	mocks.orgUnitClient.On("ClusterDeleted", mock.Anything, mock.Anything).Return(nil)
}

func clustersSvcCluster(name string, domain string, version string, clusterTenantId int32) *models.Cluster {
	return &models.Cluster{
		Common:   models.Common{CreatedAt: time.Now()},
		ID:       uuid.New(),
		Name:     name,
		Domain:   domain,
		Version:  version,
		TenantId: clusterTenantId,
	}
}

func clustersSvcExpectCreate(name string, domain string, version string, clusterTenantId int32) uuid.UUID {
	clusterId := uuid.New()
	mocks.clusterDao.On("CreateCluster", mock.Anything, mock.MatchedBy(func(c *models.Cluster) bool {
		return c.Name == name && c.Domain == domain && c.Version == version && c.TenantId == clusterTenantId
	})).Return(func(_ context.Context, c *models.Cluster) (*models.Cluster, *api.Error) {
		c.ID = clusterId
		return c, nil
	}).Once()
	return clusterId
}

func clustersSvcExpectDefaultNodepool(clusterId uuid.UUID, nodepoolTenantId int32) *models.Nodepool {
	created := &models.Nodepool{}
	mocks.nodepoolDao.On("CreateNodepool", mock.Anything, mock.MatchedBy(func(np models.Nodepool) bool {
		return np.ClusterId == clusterId && np.TenantId == nodepoolTenantId && np.IsDefault
	})).Return(func(_ context.Context, np models.Nodepool) (models.Nodepool, error) {
		np.ID = 1
		*created = np
		return np, nil
	}).Once()
	return created
}

func clustersSvcExpectLookup(cluster *models.Cluster, lookupTenantId int32, verbosity ext_api.Verbosity) *mock.Call {
	return mocks.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, cluster.ID.String(), lookupTenantId, verbosity).Return(cluster, nil)
}

func clustersSvcExpectList(includeRequestedForDelete bool, result []models.Cluster) {
	mocks.clusterDao.On("GetClusters", mock.Anything, int32(tenantId), ext_api.VerbosityFull, authorization_api.PermittedScopes{Tenants: []string{strconv.Itoa(tenantId)}},
		[]string{}, includeRequestedForDelete, false, int32(0), int32(0), []queryapi.Filter{}).Return(&result, nil).Once()
}

func clustersSvcExpectMinimalList(filterBy []string, offset int32, limit int32, result []models.Cluster) {
	filters, err := models.ClusterMinimalQueryParser.Filters(filterBy)
	Expect(err).ShouldNot(HaveOccurred())
	mocks.clusterDao.On("GetClusters", mock.Anything, int32(tenantId), ext_api.VerbosityFull, authorization_api.PermittedScopes{Tenants: []string{strconv.Itoa(tenantId)}},
		[]string{}, false, false, offset, limit, filters).Return(&result, nil).Once()
}

var _ = Describe("ApiClustersService", Ordered, func() {
	Describe("Service tests", func() {
		BeforeEach(func() {
			err := cache.ClearCache()
			Expect(err).To(BeNil())
			prepareMocks()
		})

		Describe("GetClustersCount", Ordered, func() {
			var otherCtx context.Context
			BeforeEach(func() {
				otherCtx = context.WithValue(context.Background(), runaictx.CfTenantId, anotherTenantId)
				otherCtx = context.WithValue(otherCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Tenants: []string{anotherTenantId},
				})
				otherCtx = addAuditToCtx(otherCtx)
			})

			expectCount := func(count models.ClustersCountSubdomainStatus) {
				otherTenantId, err := strconv.Atoi(anotherTenantId)
				Expect(err).ShouldNot(HaveOccurred())
				mocks.clusterDao.On("GetClusterCountGroupBySubdomain", mock.Anything, int32(otherTenantId), authorization_api.PermittedScopes{Tenants: []string{anotherTenantId}}).
					Return(&count, nil).Once()
			}

			It("Should return zero counters when there are no clusters", func() {
				expectCount(models.ClustersCountSubdomainStatus{})
				expectedCount := []api.ClustersCount{
					{Key: "true", Count: 0},
					{Key: "false", Count: 0},
					{Key: "unknown", Count: 0},
				}
				resp, err := clustersApiService.GetClustersCount(otherCtx, ext_api.GroupBySubdomain)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(http.StatusOK))
				clusterCount, ok := resp.Body.([]api.ClustersCount)
				Expect(ok).To(BeTrue())
				Expect(clusterCount).To(Equal(expectedCount))
			})

			It("Should fail when using invalid group by", func() {
				resp, err := clustersApiService.GetClustersCount(otherCtx, "invalid")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(http.StatusBadRequest))
			})

			It("Successful counting", func() {
				expectCount(models.ClustersCountSubdomainStatus{EnabledCount: 2, DisabledCount: 3, MissingCount: 1})
				expectedCount := []api.ClustersCount{
					{Key: "true", Count: 2},
					{Key: "false", Count: 3},
					{Key: "unknown", Count: 1},
				}

				countResp, err := clustersApiService.GetClustersCount(otherCtx, ext_api.GroupBySubdomain)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(countResp.Code).To(Equal(http.StatusOK))
				clusterCount, ok := countResp.Body.([]api.ClustersCount)
				Expect(ok).To(BeTrue())
				Expect(clusterCount).To(Equal(expectedCount))
			})
		})
		Describe("CreateCluster", func() {
			It("Should create the cluster correctly", func() {
				cluster1Name := clusterNameGenerator.Generate(testSuite)
				clusterId := clustersSvcExpectCreate(cluster1Name, "cluster-1", "", tenantId)
				clustersSvcExpectDefaultNodepool(clusterId, tenantId)

				cluster := createCluster(ctx, clustersApiService, cluster1Name, "cluster-1", "")

				Expect(cluster.Uuid).To(Equal(clusterId.String()))
				Expect(cluster.Name).To(Equal(cluster1Name))
				Expect(*cluster.Domain).To(Equal("cluster-1"))
				Expect(cluster.TenantId).To(Equal(int32(tenantId)))
				mocks.clusterAccessControlCreator.AssertCalled(GinkgoT(), "CreateAccessControl", mock.Anything, int32(tenantId), clusterId.String(), cluster1Name)
				mocks.orgUnitClient.AssertCalled(GinkgoT(), "DefaultNodePoolCreated", mock.Anything, clusterId.String(), "1", mock.Anything)
			})

			It("Should create the cluster correctly ignoring tenant ID", func() {
				cluster1Name := clusterNameGenerator.Generate(testSuite)
				clusterId := clustersSvcExpectCreate(cluster1Name, "cluster-1", "", tenantId)
				clustersSvcExpectDefaultNodepool(clusterId, tenantId)

				cluster := createClusterWithTenantId(ctx, clustersApiService, cluster1Name, "cluster-1", "", 1009)

				Expect(cluster.Name).To(Equal(cluster1Name))
				Expect(*cluster.Domain).To(Equal("cluster-1"))
				tenantId, apiErr := services.ParseTenantId(ctx)
				Expect(apiErr).To(BeNil())
				Expect(cluster.TenantId).To(Equal(int32(tenantId)))
			})

			It("Should fail when CSP Cloud Operator is trying to create a cluster for with an invalid tenant ID", func() {
				mocks.tmTenantsApi.On("GetTenantByIdInternal", mock.Anything, mock.Anything).Return(tm_client_api.ApiGetTenantByIdInternalRequest{})
				mocks.tmTenantsApi.On("GetTenantByIdInternalExecute", mock.Anything).Return(nil, &http.Response{StatusCode: http.StatusNotFound}, errors.New("not found"))
				cluster1Name := clusterNameGenerator.Generate(testSuite)
				newCtx := context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
				newCtx = addAuditToCtx(newCtx)
				resp, _ := clustersApiService.CreateCluster(newCtx, api.ClusterCreationRequest{
					Name:     cluster1Name,
					Domain:   "cluster-1",
					Version:  "",
					TenantId: 1009,
				})
				Expect(resp.Code).To(Equal(http.StatusBadRequest))
			})

			It("Should succeed when CSP Cloud Operator is creating tenant using a valid tenant ID", func() {
				var createdTenantId int32 = 1009
				myTrue := true
				mocks.tmTenantsApi.On("GetTenantByIdInternal", mock.Anything, mock.Anything).Return(tm_client_api.ApiGetTenantByIdInternalRequest{})
				mocks.tmTenantsApi.On("GetTenantByIdInternalExecute", mock.Anything).
					Return(&tm_client_api.Tenant{
						Id: int32(createdTenantId),
					}, nil, nil).Maybe()
				newCtx := context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
				newCtx = context.WithValue(newCtx, runaictx.CfTenantId, "1")
				newCtx = context.WithValue(newCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Tenants: []string{"1"},
					System:  &myTrue,
				})
				newCtx = addAuditToCtx(newCtx)
				newCtx = context.WithValue(newCtx, runaictx.CfSubjectID, "operator")
				cluster1Name := clusterNameGenerator.Generate(testSuite)
				clusterID := clustersSvcExpectCreate(cluster1Name, "cluster-1", "", createdTenantId)
				clustersSvcExpectDefaultNodepool(clusterID, createdTenantId)

				cluster := createClusterWithTenantId(newCtx, clustersApiService, cluster1Name, "cluster-1", "", createdTenantId)
				Expect(cluster.Name).To(Equal(cluster1Name))
				Expect(cluster.TenantId).To(Equal(createdTenantId))
			})

			It("Should fail when creating cluster with same name for tenant", func() {
				cluster1Name := clusterNameGenerator.Generate(testSuite)
				mocks.clusterDao.On("CreateCluster", mock.Anything, mock.Anything).Return(nil, api.NewError(http.StatusConflict, "cluster already exists", nil)).Once()

				cluster, _ := clustersApiService.CreateCluster(ctx, api.ClusterCreationRequest{
					Name:   cluster1Name,
					Domain: "myDomain",
				})
				Expect(cluster.Code).To(Equal(http.StatusConflict))
				mocks.clusterAccessControlCreator.AssertNotCalled(GinkgoT(), "CreateAccessControl", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			})

			It("rejects invalid default pool capabilities before creating the cluster", func() {
				req := api.ClusterCreationRequest{Name: clusterNameGenerator.Generate(testSuite), Domain: "cluster-1", TenantId: tenantId}
				req.DefaultNodepoolConfig.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{
					Quota: ptr.To(false), CpuQuota: ptr.To(true),
				}

				resp, err := clustersApiService.CreateCluster(ctx, req)
				Expect(err).NotTo(HaveOccurred())
				Expect(resp.Code).To(Equal(http.StatusBadRequest))
				mocks.clusterDao.AssertNotCalled(GinkgoT(), "CreateCluster", mock.Anything, mock.Anything)
			})

			It("returns the committed cluster ID even when default pool initialization fails", func() {
				name := clusterNameGenerator.Generate(testSuite)
				id := clustersSvcExpectCreate(name, "cluster-1", "", tenantId)
				mocks.nodepoolDao.On("CreateNodepool", mock.Anything, mock.Anything).
					Return(models.Nodepool{}, errors.New("pool unavailable")).Once()

				cluster := createCluster(ctx, clustersApiService, name, "cluster-1", "")
				Expect(cluster.Uuid).To(Equal(id.String()))
				mocks.orgUnitClient.AssertNotCalled(GinkgoT(), "DefaultNodePoolCreated", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			})

			It("applies explicit scheduling settings to the default pool", func() {
				name := clusterNameGenerator.Generate("proportional-default")
				id := clustersSvcExpectCreate(name, "cluster-1", "", tenantId)
				pool := clustersSvcExpectDefaultNodepool(id, tenantId)
				req := api.ClusterCreationRequest{Name: name, Domain: "cluster-1", TenantId: tenantId}
				req.DefaultNodepoolConfig.SchedulingCapabilities = api.SchedulingCapabilitiesNullable{
					Quota: ptr.To(false), Ranks: ptr.To(false), AdjustableWeights: ptr.To(true), Limits: ptr.To(true),
				}
				response, err := clustersApiService.CreateCluster(ctx, req)
				Expect(err).NotTo(HaveOccurred())
				Expect(response.Code).To(Equal(http.StatusCreated))
				mocks.orgUnitClient.AssertCalled(GinkgoT(), "DefaultNodePoolCreated", mock.Anything, id.String(), mock.Anything, orgunitstructs.NodePoolCapabilities{AdjustableWeights: true})
				Expect(pool.GetSchedulingCapabilities()).To(Equal(api.SchedulingCapabilities{AdjustableWeights: true, Limits: true}))
			})

			It("CreateCluster - validate default nodepool is created as expected with default values", func() {
				cluster1Name := clusterNameGenerator.Generate("default-nodepool")
				clusterId := clustersSvcExpectCreate(cluster1Name, "cluster-1", "", tenantId)
				defaultNodepool := clustersSvcExpectDefaultNodepool(clusterId, tenantId)

				clusterResp, err := clustersApiService.CreateCluster(ctx, api.ClusterCreationRequest{
					Name:     cluster1Name,
					Domain:   "cluster-1",
					TenantId: tenantId,
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(clusterResp.Code).To(Equal(http.StatusCreated))

				Expect(defaultNodepool.Name).To(Equal(services.NodepoolDefaultName))
				Expect(defaultNodepool.ClusterName).To(Equal(cluster1Name))
				Expect(defaultNodepool.AllowAdjustableWeights).To((BeFalse()))
				Expect(defaultNodepool.AllowQuota).To((BeTrue()))
				Expect(defaultNodepool.AllowRanks).To((BeTrue()))
				Expect(defaultNodepool.AllowCpuQuota).To((BeFalse()))
			})
		})

		Describe("UpdateCluster", func() {
			createdTenantId := int32(1010)
			It("Should update the cluster correctly", func() {
				clusterId := uuid.New()
				clusterUpdateName := clusterNameGenerator.Generate(testSuite)
				mocks.clusterDao.On("UpdateClusterName", mock.Anything, &models.Cluster{Name: clusterUpdateName, ID: clusterId, TenantId: tenantId}).Return(nil).Once()

				resp, err := clustersApiService.UpdateCluster(ctx, clusterId.String(), api.ClusterUpdateRequest{
					Name: clusterUpdateName,
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(204))
			})
			It("Should fail when updating cluster with name that exists name for tenant", func() {
				cluster2Name := clusterNameGenerator.Generate(testSuite)
				mocks.clusterDao.On("UpdateClusterName", mock.Anything, mock.Anything).Return(api.NewError(http.StatusConflict, "cluster already exists", nil)).Once()

				resp, _ := clustersApiService.UpdateCluster(ctx, uuid.New().String(), api.ClusterUpdateRequest{
					Name: cluster2Name,
				})

				Expect(resp.Code).To(Equal(http.StatusConflict))
			})
			It("CSP Should update the cluster correctly", func() {
				myTrue := true
				newCtx := context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
				newCtx = context.WithValue(newCtx, runaictx.CfTenantId, "1")
				newCtx = context.WithValue(newCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Tenants: []string{"1"},
					System:  &myTrue,
				})
				newCtx = addAuditToCtx(newCtx)
				cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "", createdTenantId)
				clusterUpdateName := clusterNameGenerator.Generate(testSuite)
				clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()
				mocks.clusterDao.On("UpdateClusterName", mock.Anything, &models.Cluster{Name: clusterUpdateName, ID: cluster.ID, TenantId: createdTenantId}).Return(nil).Once()

				resp, err := clustersApiService.UpdateCluster(newCtx, cluster.ID.String(), api.ClusterUpdateRequest{
					Name: clusterUpdateName,
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(204))
			})
		})

		Describe("UpdateClusterLiveness", func() {
			Context("Happy flow", func() {
				It("Should update the cluster liveness correctly", func() {
					clusterId := uuid.New().String()
					now := time.Now()
					mocks.clusterDao.On("UpdateClusterLiveness", mock.Anything, clusterId, int32(tenantId), time.UnixMilli(now.UnixMilli())).Return(nil).Once()

					resp, err := clustersApiService.UpdateClusterLiveness(ctx, clusterId, api.ClusterLivenessSyncRequest{
						TimeTag: now.UnixMilli(),
					})
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(204))
				})
			})
		})

		Describe("UpdateClusterInfo", func() {
			var infoClusters []*models.Cluster
			BeforeEach(func() {
				infoClusters = []*models.Cluster{
					clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "", tenantId),
					clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-2", "", tenantId),
				}
			})
			It("Should fail update the cluster info when updating internal workload clients fails", func() {
				clustersSvcExpectLookup(infoClusters[0], tenantId, ext_api.VerbosityFull).Once()
				now := time.Now()
				err := errors.Errorf("Error getting clients")
				mocks.idmClient.On("GetInternalClientByFilter", mock.Anything, mock.Anything).Return(GetApiClient(), nil)
				mocks.idmClient.On("AppendRedirectUriToInternalClient", mock.Anything, mock.Anything, mock.Anything).Return(err)

				resp, err := clustersApiService.UpdateClusterInfo(ctx, infoClusters[0].ID.String(), api.ClusterInfoSyncRequest{
					Status: &api.ClusterReportedStatus{
						Operands: map[string]api.ClusterReportedStatusOperandsValue{
							"operand-a": {
								Ready:                   true,
								UnreadyThresholdCrossed: false,
								LastTransitionTime:      now,
								Reasons:                 []string{},
							},
						},
						Dependencies: api.ClusterDependenciesStatus{
							Required: map[string]api.ClusterDependencyStatus{
								"required-dependency": {
									Available: true,
									Reason:    "",
									Components: map[string]api.ClusterDependencyStatus{
										"required-component": {
											Available: true,
										},
									},
								},
							},
							Optional: map[string]api.ClusterDependencyStatus{
								"optional-dependency": {
									Available: true,
									Reason:    "",
									Components: map[string]api.ClusterDependencyStatus{
										"optional-component": {
											Available: true,
										},
									},
								},
							},
						},
					},
					Domain:  "cluster-1",
					Version: "2.20",
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(500))
				mocks.idmClient.AssertCalled(GinkgoT(), "GetInternalClientByFilter", mock.Anything, mock.Anything)
				mocks.idmClient.AssertCalled(GinkgoT(), "AppendRedirectUriToInternalClient", mock.Anything, mock.Anything, mock.Anything)
			})
			It("Should update the cluster info without updating internal workload clients", func() {
				clustersSvcExpectLookup(infoClusters[0], tenantId, ext_api.VerbosityFull).Once()
				now := time.Now()
				status := &api.ClusterReportedStatus{
					Operands: map[string]api.ClusterReportedStatusOperandsValue{
						"operand-a": {
							Ready:                   true,
							UnreadyThresholdCrossed: false,
							LastTransitionTime:      now,
							Reasons:                 []string{},
						},
					},
					Dependencies: api.ClusterDependenciesStatus{
						Required: map[string]api.ClusterDependencyStatus{
							"required-dependency": {
								Available: true,
								Reason:    "",
								Components: map[string]api.ClusterDependencyStatus{
									"required-component": {
										Available: true,
									},
								},
							},
						},
						Optional: map[string]api.ClusterDependencyStatus{
							"optional-dependency": {
								Available: true,
								Reason:    "",
								Components: map[string]api.ClusterDependencyStatus{
									"optional-component": {
										Available: true,
									},
								},
							},
						},
					},
				}
				mocks.clusterDao.On("UpdateClusterInfo", mock.Anything, &models.Cluster{
					ID:       infoClusters[0].ID,
					TenantId: tenantId,
					Domain:   "cluster-1",
					Version:  "",
					Status:   *status,
				}).Return(nil).Once()

				resp, err := clustersApiService.UpdateClusterInfo(ctx, infoClusters[0].ID.String(), api.ClusterInfoSyncRequest{
					Status:  status,
					Domain:  "cluster-1",
					Version: "",
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(204))
				mocks.idmClient.AssertNotCalled(GinkgoT(), "GetInternalClientByFilter", mock.Anything, mock.Anything)
				mocks.idmClient.AssertNotCalled(GinkgoT(), "AppendRedirectUriToInternalClient", mock.Anything, mock.Anything, mock.Anything)
			})
			It("Should update the cluster info correctly", func() {
				mocks.idmClient.On("GetInternalClientByFilter", mock.Anything, mock.Anything).Return(GetApiClient(), nil)
				mocks.idmClient.On("AppendRedirectUriToInternalClient", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				clustersSvcExpectLookup(infoClusters[0], tenantId, ext_api.VerbosityFull).Once()
				clustersSvcExpectLookup(infoClusters[1], tenantId, ext_api.VerbosityFull).Once()
				now := time.Now()
				firstStatus := &api.ClusterReportedStatus{
					Operands: map[string]api.ClusterReportedStatusOperandsValue{
						"operand-a": {
							Ready:                   true,
							UnreadyThresholdCrossed: false,
							LastTransitionTime:      now,
							Reasons:                 []string{},
						},
					},
					Dependencies: api.ClusterDependenciesStatus{
						Required: map[string]api.ClusterDependencyStatus{
							"required-dependency": {
								Available: true,
								Reason:    "",
								Components: map[string]api.ClusterDependencyStatus{
									"required-component": {
										Available: true,
									},
								},
							},
						},
						Optional: map[string]api.ClusterDependencyStatus{
							"optional-dependency": {
								Available: true,
								Reason:    "",
								Components: map[string]api.ClusterDependencyStatus{
									"optional-component": {
										Available: true,
									},
								},
							},
						},
					},
				}
				secondStatus := &api.ClusterReportedStatus{
					Operands: map[string]api.ClusterReportedStatusOperandsValue{
						"operand-a": {
							Ready: false,
						},
					},
				}
				firstUpdate := models.Cluster{ID: infoClusters[0].ID, TenantId: tenantId, Domain: "cluster-1", Version: "1.0.0", Status: *firstStatus}
				secondUpdate := models.Cluster{ID: infoClusters[1].ID, TenantId: tenantId, Domain: "cluster-2", Version: "1.0.0", Status: *secondStatus}
				mocks.clusterDao.On("UpdateClusterInfo", mock.Anything, &firstUpdate).Return(nil).Once()
				mocks.clusterDao.On("UpdateClusterInfo", mock.Anything, &secondUpdate).Return(nil).Once()

				resp, err := clustersApiService.UpdateClusterInfo(ctx, infoClusters[0].ID.String(), api.ClusterInfoSyncRequest{
					Status:  firstStatus,
					Domain:  "cluster-1",
					Version: "1.0.0",
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(204))

				resp, err = clustersApiService.UpdateClusterInfo(ctx, infoClusters[1].ID.String(), api.ClusterInfoSyncRequest{
					Status:  secondStatus,
					Domain:  "cluster-2",
					Version: "1.0.0",
				})
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(204))

				firstUpdate.Name = infoClusters[0].Name
				secondUpdate.Name = infoClusters[1].Name
				clustersSvcExpectList(false, []models.Cluster{firstUpdate, secondUpdate})
				resp, err = clustersApiService.GetClusters(ctx, "full", []string{}, false)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				displayedClusters, ok := resp.Body.([]api.DisplayedCluster)
				Expect(ok).To(BeTrue())
				Expect(displayedClusters).To(HaveLen(2))

				clusterMap := make(map[string]api.DisplayedCluster)
				for _, cluster := range displayedClusters {
					clusterMap[cluster.Name] = cluster
				}

				Expect(clusterMap).To(HaveKey(infoClusters[0].Name))
				Expect(clusterMap[infoClusters[0].Name].Status.Operands).To(HaveLen(1))
				Expect(clusterMap[infoClusters[0].Name].Status.Operands["operand-a"].Ready).To(BeTrue())
				Expect(clusterMap[infoClusters[0].Name].Status.Operands["operand-a"].UnreadyThresholdCrossed).To(BeFalse())
				Expect(clusterMap[infoClusters[0].Name].Status.Operands["operand-a"].LastTransitionTime.Unix()).To(Equal(now.Unix()))
				Expect(clusterMap[infoClusters[0].Name].Status.Operands["operand-a"].Reasons).To(BeEmpty())

				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Required).To(HaveLen(1))
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Required["required-dependency"].Available).To(BeTrue())
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Required["required-dependency"].Reason).To(BeEmpty())
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Required["required-dependency"].Components).To(HaveLen(1))
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Required["required-dependency"].Components["required-component"].Available).To(BeTrue())

				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Optional).To(HaveLen(1))
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Optional["optional-dependency"].Available).To(BeTrue())
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Optional["optional-dependency"].Reason).To(BeEmpty())
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Optional["optional-dependency"].Components).To(HaveLen(1))
				Expect(clusterMap[infoClusters[0].Name].Status.Dependencies.Optional["optional-dependency"].Components["optional-component"].Available).To(BeTrue())

				Expect(clusterMap).To(HaveKey(infoClusters[1].Name))
				Expect(clusterMap[infoClusters[1].Name].Status.Operands).To(HaveLen(1))
				Expect(clusterMap[infoClusters[1].Name].Status.Operands["operand-a"].Ready).To(BeFalse())
				Expect(clusterMap[infoClusters[1].Name].Status.Operands["operand-a"].UnreadyThresholdCrossed).To(BeFalse())
				Expect(clusterMap[infoClusters[1].Name].Status.Operands["operand-a"].LastTransitionTime.IsZero()).To(BeTrue())
				Expect(clusterMap[infoClusters[1].Name].Status.Operands["operand-a"].Reasons).To(BeEmpty())

				Expect(clusterMap[infoClusters[1].Name].Status.Dependencies.Required).To(BeEmpty())
				Expect(clusterMap[infoClusters[1].Name].Status.Dependencies.Optional).To(BeEmpty())
				mocks.idmClient.AssertCalled(GinkgoT(), "GetInternalClientByFilter", mock.Anything, mock.Anything)
				mocks.idmClient.AssertCalled(GinkgoT(), "AppendRedirectUriToInternalClient", mock.Anything, mock.Anything, mock.Anything)
			})

			Context("Backward compatibility", func() {
				When("The cluster dependencies status is not provided under the status field", func() {
					It("Should update the cluster info using the deprecated dependencies field", func() {
						mocks.idmClient.On("GetInternalClientByFilter", mock.Anything, mock.Anything).Return(GetApiClient(), nil)
						mocks.idmClient.On("AppendRedirectUriToInternalClient", mock.Anything, mock.Anything, mock.Anything).Return(nil)
						cluster := infoClusters[0]
						required := map[string]api.ClusterDependencyStatus{
							"required-dependency": {
								Available: true,
								Reason:    "",
								Components: map[string]api.ClusterDependencyStatus{
									"required-component": {
										Available: true,
									},
								},
							},
						}
						updated := models.Cluster{
							ID:       cluster.ID,
							TenantId: tenantId,
							Status:   api.ClusterReportedStatus{Dependencies: api.ClusterDependenciesStatus{Required: required}},
						}
						clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()
						mocks.clusterDao.On("UpdateClusterInfo", mock.Anything, &updated).Return(nil).Once()

						resp, err := clustersApiService.UpdateClusterInfo(ctx, cluster.ID.String(), api.ClusterInfoSyncRequest{
							Dependencies: &api.ClusterDependenciesStatus{
								Required: required,
							},
						})
						Expect(err).ShouldNot(HaveOccurred())
						Expect(resp.Code).To(Equal(204))

						updated.Name = cluster.Name
						clustersSvcExpectLookup(&updated, tenantId, ext_api.VerbosityFull).Once()
						resp, err = clustersApiService.GetClusterByUuid(ctx, cluster.ID.String(), "full")
						Expect(err).ShouldNot(HaveOccurred())
						Expect(resp.Code).To(Equal(200))

						displayedCluster, ok := resp.Body.(api.DisplayedCluster)
						Expect(ok).To(BeTrue())

						Expect(displayedCluster.Status.Dependencies.Required).To(HaveLen(1))
						Expect(displayedCluster.Status.Dependencies.Required["required-dependency"].Available).To(BeTrue())
						Expect(displayedCluster.Status.Dependencies.Required["required-dependency"].Reason).To(BeEmpty())
						Expect(displayedCluster.Status.Dependencies.Required["required-dependency"].Components).To(HaveLen(1))
						Expect(displayedCluster.Status.Dependencies.Required["required-dependency"].Components["required-component"].Available).To(BeTrue())

						Expect(displayedCluster.Status.Dependencies.Optional).To(BeEmpty())
					})
				})
			})
		})

		Describe("GetClusterInstallInfoByUuid with an invalid installationType", func() {
			It("should be rejected before any cluster lookup", func() {
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(ctx, "00000000-0000-0000-0000-000000000000", "3.1.0", "", "docker")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(400))
			})

			It("should reject installationType installer below version 3.0", func() {
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(ctx, "00000000-0000-0000-0000-000000000000", "2.26.0", "", "installer")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(400))
			})
		})

		Describe("GetClusterInstallInfoByUuid for a cluster that cannot be loaded", func() {
			It("should return 500", func() {
				missingId := uuid.New().String()
				mocks.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, missingId, int32(tenantId), ext_api.VerbosityFull).
					Return(nil, api.NewError(http.StatusNotFound, "cluster not found", nil)).Once()

				resp, err := clustersApiService.GetClusterInstallInfoByUuid(ctx, missingId, "3.1.0", "", "")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(500))
			})

			It("should return 500 when the tenant cannot be extracted from the context", func() {
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(context.Background(), uuid.New().String(), "3.1.0", "", "")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(500))
			})
		})

		Describe("GetClusterInstallInfoByUuid", Ordered, func() {
			var installCluster *models.Cluster
			BeforeEach(func() {
				installCluster = clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "", tenantId)
				clustersSvcExpectLookup(installCluster, tenantId, ext_api.VerbosityFull)
			})

			It("should return correct installation information with cluster url", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, mock.Anything, mock.Anything).Return("Any_Secret", nil)

				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), "2.16.3", "https://test-url.runai", "")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				expectedInstallationStr := `helm repo add runai  --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=` + fullUrl + ` \
--set controlPlane.bootstrapToken=Any_Secret \
--set cluster.uid=` + installCluster.ID.String() + ` \
--set cluster.url=https://test-url.runai --version="2.16.3" --create-namespace`
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).To(Equal(expectedInstallationStr))
				Expect(installationInfo.RepositoryName).To(Equal("runai"))
				Expect(installationInfo.BootstrapToken).To(Equal("Any_Secret"))
			})

			It("should return correct installation information with null cluster url and no hostFullName in context", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, mock.Anything, mock.Anything).Return("Any_Secret", nil)

				resp, err := clustersApiService.GetClusterInstallInfoByUuid(ctx, installCluster.ID.String(), "2.17.2", "", "")

				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))
				appConfig := runai_config.Get[*config.App]()
				expectedInstallationStr := `helm repo add runai  --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=` + appConfig.Host + ` \
--set controlPlane.bootstrapToken=Any_Secret \
--set cluster.uid=` + installCluster.ID.String() + ` \
--set cluster.url=` + appConfig.Host + ` --version="2.17.2" --create-namespace`
				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).To(Equal(expectedInstallationStr))
				Expect(installationInfo.RepositoryName).To(Equal("runai"))
				Expect(installationInfo.BootstrapToken).To(Equal("Any_Secret"))
			})

			It("should return correct installation information for latest env", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, mock.Anything, mock.Anything).Return("Any_Secret", nil)
				fullUrl := "tenant.mock-q7z3k.example.com"
				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), ">0.0.0-0", "", "")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))
				expectedInstallationStr := `helm repo add runai  --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=` + fullUrl + ` \
--set controlPlane.bootstrapToken=Any_Secret \
--set cluster.uid=` + installCluster.ID.String() + ` \
--set cluster.url=` + fullUrl + ` --version=">0.0.0-0" --create-namespace`
				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).To(Equal(expectedInstallationStr))
				Expect(installationInfo.RepositoryName).To(Equal("runai"))
				Expect(installationInfo.BootstrapToken).To(Equal("Any_Secret"))
			})

			It("failure when no client returned with error", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, mock.Anything, mock.Anything).Return("", errors.New("error"))

				// Act
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(ctx, installCluster.ID.String(), "test-version", "", "")

				// Assert
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(500))
			})

			It("CSP should return correct installation information with cluster url", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, "1", installCluster.ID.String()).Return("Tenant_Secret", nil)
				mocks.tmInternalApi.On("GetTenantDomain", mock.Anything, mock.Anything).Return(tm_client_api.ApiGetTenantDomainRequest{})
				mocks.tmInternalApi.On("GetTenantDomainExecute", mock.Anything).Return("tenant.domain", nil, nil)

				myTrue := true
				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				curCtx = context.WithValue(curCtx, runaictx.CfIsManagementTenant, "true")
				curCtx = context.WithValue(curCtx, runaictx.CfTenantId, "1")
				curCtx = context.WithValue(curCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Tenants: []string{"1"},
					System:  &myTrue,
				})

				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), "2.16.3", "https://test-url.runai", "")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				expectedInstallationStr := `helm repo add runai  --force-update
helm repo update
helm upgrade -i runai-cluster runai/runai-cluster -n runai \
--set controlPlane.url=tenant.domain \
--set controlPlane.bootstrapToken=Tenant_Secret \
--set cluster.uid=` + installCluster.ID.String() + ` \
--set cluster.url=https://test-url.runai --version="2.16.3" --create-namespace`
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).To(Equal(expectedInstallationStr))
				Expect(installationInfo.RepositoryName).To(Equal("runai"))
				Expect(installationInfo.BootstrapToken).To(Equal("Tenant_Secret"))
			})

			It("should return the Helm commands when installationType is helm", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, "", installCluster.ID.String()).Return("Any_Secret", nil)

				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), "3.1.0", "", "helm")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).To(ContainSubstring("helm upgrade -i runai-cluster"))
			})

			It("should return the installer command in installationStr when installationType is installer", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, "", installCluster.ID.String()).Return("Any_Secret", nil)

				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), "3.1.0", "", "installer")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).NotTo(ContainSubstring("helm upgrade"))
				Expect(installationInfo.InstallationStr).To(ContainSubstring("  bootstrapToken: Any_Secret\n"))
				Expect(installationInfo.InstallationStr).NotTo(ContainSubstring("bootstrapTokenPath"))
				Expect(installationInfo.InstallationStr).To(ContainSubstring("cat > cluster.yaml <<'EOF'"))
				Expect(installationInfo.InstallationStr).To(ContainSubstring("  name: " + installCluster.Name + "\n"))
				Expect(installationInfo.InstallationStr).To(ContainSubstring("  version: 3.1.0\n"))
				Expect(installationInfo.InstallationStr).To(ContainSubstring("  uid: " + installCluster.ID.String() + "\n"))
				Expect(installationInfo.InstallationStr).To(ContainSubstring("./runai-installer install --config cluster.yaml"))
			})

			It("should use the ingress class reported by the cluster in the guided installation", func() {
				mocks.idmClient.On("MintInstallerBootstrapToken", mock.Anything, mock.Anything, mock.Anything).Return("Any_Secret", nil)
				installCluster.Status.Config = &api.ClusterReportedConfig{IngressClass: ptr.To("nginx")}
				installCluster.LastLiveness = ptr.To(time.Now())

				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), "3.1.0", "", "installer")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				installationInfo, ok := resp.Body.(api.ClusterInstallationInfoResponse)
				Expect(ok).To(BeTrue())
				Expect(installationInfo.InstallationStr).To(ContainSubstring("className: nginx"))
			})

			It("should fail when the tenant domain cannot be resolved", func() {
				mocks.tmInternalApi.On("GetTenantDomain", mock.Anything, mock.Anything).Return(tm_client_api.ApiGetTenantDomainRequest{})
				mocks.tmInternalApi.On("GetTenantDomainExecute", mock.Anything).Return("", nil, errors.New("tenant manager is down"))

				myTrue := true
				curCtx := context.WithValue(ctx, utils.FullHostKey, fullUrl)
				curCtx = context.WithValue(curCtx, runaictx.CfIsManagementTenant, "true")
				curCtx = context.WithValue(curCtx, runaictx.CfTenantId, "1")
				curCtx = context.WithValue(curCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Tenants: []string{"1"},
					System:  &myTrue,
				})

				resp, err := clustersApiService.GetClusterInstallInfoByUuid(curCtx, installCluster.ID.String(), "3.1.0", "", "")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(500))
			})
		})

		Describe("GetClusters", func() {
			Context("When there are no clusters", func() {
				It("Should return empty list", func() {
					clustersSvcExpectList(false, []models.Cluster{})

					resp, err := clustersApiService.GetClusters(ctx, "full", []string{}, false)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(200))
					Expect(resp.Body).To(BeEmpty())
				})
			})

			Context("When there are clusters", func() {
				It("Should return the clusters correctly", func() {
					cluster1Name := clusterNameGenerator.Generate(testSuite)
					cluster2Name := clusterNameGenerator.Generate(testSuite)
					clustersSvcExpectList(false, []models.Cluster{
						*clustersSvcCluster(cluster1Name, "cluster-1", "", tenantId),
						*clustersSvcCluster(cluster2Name, "cluster-2", "", tenantId),
					})

					resp, err := clustersApiService.GetClusters(ctx, "full", []string{}, false)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(200))
					Expect(resp.Body).To(HaveLen(2))

					displayedClusters, ok := resp.Body.([]api.DisplayedCluster)
					Expect(ok).To(BeTrue())
					Expect(displayedClusters).To(HaveLen(2))

					clusterNames := make(map[string]bool)
					clusterDomains := make(map[string]bool)

					for _, cluster := range displayedClusters {
						clusterNames[cluster.Name] = true
						clusterDomains[*cluster.Domain] = true
					}

					Expect(clusterNames).To(HaveKey(cluster1Name))
					Expect(clusterNames).To(HaveKey(cluster2Name))
					Expect(clusterDomains).To(HaveKey("cluster-1"))
					Expect(clusterDomains).To(HaveKey("cluster-2"))
				})

				Context("When includeRequestedForDelete is true", func() {
					It("Should return all clusters including those marked for deletion", func() {
						cluster1Name := clusterNameGenerator.Generate(testSuite)
						cluster2Name := clusterNameGenerator.Generate(testSuite)
						deleteRequestedAt := time.Now()
						requestedForDelete := clustersSvcCluster(cluster1Name, "cluster-1", "", tenantId)
						requestedForDelete.DeleteRequestedAt = &deleteRequestedAt
						clustersSvcExpectList(true, []models.Cluster{
							*requestedForDelete,
							*clustersSvcCluster(cluster2Name, "cluster-2", "", tenantId),
						})

						resp, err := clustersApiService.GetClusters(ctx, "full", []string{}, true)
						Expect(err).ShouldNot(HaveOccurred())
						Expect(resp.Code).To(Equal(200))
						Expect(resp.Body).To(HaveLen(2))

						displayedClusters, ok := resp.Body.([]api.DisplayedCluster)
						Expect(ok).To(BeTrue())
						Expect(displayedClusters).To(HaveLen(2))

						clusterNames := make(map[string]bool)
						clusterDomains := make(map[string]bool)

						for _, cluster := range displayedClusters {
							clusterNames[cluster.Name] = true
							clusterDomains[*cluster.Domain] = true
						}

						Expect(clusterNames).To(HaveKey(cluster1Name))
						Expect(clusterNames).To(HaveKey(cluster2Name))
						Expect(clusterDomains).To(HaveKey("cluster-1"))
						Expect(clusterDomains).To(HaveKey("cluster-2"))
						Expect(displayedClusters[0].DeleteRequestedAt).To(Equal(&deleteRequestedAt))
					})

					It("Should return clusters that are not marked for deletion", func() {
						cluster2Name := clusterNameGenerator.Generate(testSuite)
						clustersSvcExpectList(false, []models.Cluster{
							*clustersSvcCluster(cluster2Name, "cluster-2", "", tenantId),
						})

						resp, err := clustersApiService.GetClusters(ctx, "full", []string{}, false)
						Expect(err).ShouldNot(HaveOccurred())
						Expect(resp.Code).To(Equal(200))
						Expect(resp.Body).To(HaveLen(1))

						displayedClusters, ok := resp.Body.([]api.DisplayedCluster)
						Expect(ok).To(BeTrue())
						Expect(displayedClusters).To(HaveLen(1))
						Expect(displayedClusters[0].Name).To(Equal(cluster2Name))
						Expect(*displayedClusters[0].Domain).To(Equal("cluster-2"))
					})
				})
			})
		})

		Describe("GetClustersMetadata", func() {
			Context("When there are no clusters", func() {
				It("Should return empty list", func() {
					clustersSvcExpectMinimalList([]string{}, 0, 0, []models.Cluster{})

					resp, err := clustersApiService.GetClustersMinimalData(ctx, []string{}, 0, 0)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(200))

					payload := resp.Body.(api.GetClustersMinimalData200Response)
					Expect(payload.Clusters).To(HaveLen(0))
				})
			})

			Context("When there are clusters", func() {
				It("Should return the clusters correctly - pagination", func() {
					cluster1 := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "1.1", tenantId)
					cluster2 := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-2", "2.2", tenantId)
					clustersSvcExpectMinimalList([]string{}, 0, 0, []models.Cluster{*cluster1, *cluster2})
					clustersSvcExpectMinimalList([]string{}, 0, 1, []models.Cluster{*cluster1})
					clustersSvcExpectMinimalList([]string{}, 1, 100, []models.Cluster{*cluster2})

					resp, err := clustersApiService.GetClustersMinimalData(ctx, []string{}, 0, 0)
					Expect(err).To(BeNil())

					payload := resp.Body.(api.GetClustersMinimalData200Response)
					Expect(payload.Clusters).To(HaveLen(2))

					clusterVersions := make(map[string]string)

					for _, cluster := range payload.Clusters {
						clusterVersions[cluster.Name] = convutils.Deref(cluster.Version, "")
					}

					Expect(clusterVersions).To(HaveKey(cluster1.Name))
					Expect(clusterVersions).To(HaveKey(cluster2.Name))
					Expect(clusterVersions[cluster1.Name]).To(Equal("1.1"))
					Expect(clusterVersions[cluster2.Name]).To(Equal("2.2"))

					//
					// get them page by page
					//
					versionsPaged := make(map[string]string)

					resp, err = clustersApiService.GetClustersMinimalData(ctx, []string{}, 0, 1)
					Expect(err).To(BeNil())

					payload = resp.Body.(api.GetClustersMinimalData200Response)
					Expect(payload.Clusters).To(HaveLen(1))
					versionsPaged[payload.Clusters[0].Name] = convutils.Deref(payload.Clusters[0].Version, "")

					resp, err = clustersApiService.GetClustersMinimalData(ctx, []string{}, 1, 100)
					Expect(err).To(BeNil())
					payload = resp.Body.(api.GetClustersMinimalData200Response)

					Expect(payload.Clusters).To(HaveLen(1))
					versionsPaged[payload.Clusters[0].Name] = convutils.Deref(payload.Clusters[0].Version, "")

					Expect(versionsPaged).To(Equal(clusterVersions))
				})
			})

			Context("When filtering by name", func() {
				It("Should successfully filter cluster by name when there are multiple clusters", func() {
					cluster2 := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-2", "2.2", tenantId)
					cluster2.Status.Config = &api.ClusterReportedConfig{IngressClass: ptr.To("nginx")}

					filterBy := []string{fmt.Sprintf("name==%s", cluster2.Name)}
					clustersSvcExpectMinimalList(filterBy, 0, 0, []models.Cluster{*cluster2})

					resp, err := clustersApiService.GetClustersMinimalData(ctx, filterBy, 0, 0)
					Expect(err).To(BeNil())
					Expect(resp.Code).To(Equal(http.StatusOK))

					payload := resp.Body.(api.GetClustersMinimalData200Response)
					Expect(payload.Clusters).To(HaveLen(1))
					Expect(payload.Clusters[0].Name).To(Equal(cluster2.Name))
					Expect(convutils.Deref(payload.Clusters[0].Version, "")).To(Equal("2.2"))
					Expect(convutils.Deref(payload.Clusters[0].Domain, "")).To(Equal("cluster-2"))
					Expect(payload.Clusters[0].IngressClass).ToNot(BeNil())
					Expect(*payload.Clusters[0].IngressClass).To(Equal("nginx"))
				})

				It("Should filter clusters using contains operator", func() {
					cluster1 := clustersSvcCluster(clusterNameGenerator.Generate(testSuite)+"-prod", "cluster-1", "1.1", tenantId)
					cluster3 := clustersSvcCluster(clusterNameGenerator.Generate(testSuite)+"-prod", "cluster-3", "3.3", tenantId)

					filterBy := []string{"name=@prod"}
					clustersSvcExpectMinimalList(filterBy, 0, 0, []models.Cluster{*cluster1, *cluster3})

					resp, err := clustersApiService.GetClustersMinimalData(ctx, filterBy, 0, 0)
					Expect(err).To(BeNil())
					Expect(resp.Code).To(Equal(http.StatusOK))

					payload := resp.Body.(api.GetClustersMinimalData200Response)
					Expect(payload.Clusters).To(HaveLen(2))

					for _, cluster := range payload.Clusters {
						Expect(cluster.Name).To(ContainSubstring("prod"))
					}
				})

				It("Should return bad request for invalid filter format", func() {
					filterBy := []string{"name-invalid"}
					resp, err := clustersApiService.GetClustersMinimalData(ctx, filterBy, 0, 0)
					Expect(err).To(BeNil())
					Expect(resp.Code).To(Equal(http.StatusBadRequest))
				})
			})
		})

		Describe("GetClusterMinimalDataById", func() {
			Context("When cluster does not exist", func() {
				It("Should return 500 error", func() {
					nonExistentId := uuid.New().String()
					mocks.clusterDao.On("GetClusterByIdAndTenantId", mock.Anything, nonExistentId, int32(tenantId), ext_api.VerbosityFull).
						Return(nil, api.NewError(http.StatusNotFound, "cluster not found", nil)).Once()

					resp, err := clustersApiService.GetClusterMinimalDataById(ctx, nonExistentId)
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(http.StatusNotFound))
				})
			})

			Context("When cluster exists", func() {
				It("Should return the cluster minimal data correctly", func() {
					cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-domain", "1.5.0", tenantId)
					cluster.Status.Config = &api.ClusterReportedConfig{IngressClass: ptr.To("nginx")}
					clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()

					resp, err := clustersApiService.GetClusterMinimalDataById(ctx, cluster.ID.String())
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(http.StatusOK))

					minimalData, ok := resp.Body.(api.ClustersMinimalData)
					Expect(ok).To(BeTrue())
					Expect(minimalData.Uuid).To(Equal(cluster.ID.String()))
					Expect(minimalData.Name).To(Equal(cluster.Name))
					Expect(minimalData.TenantId).To(Equal(int32(tenantId)))
					Expect(convutils.Deref(minimalData.Domain, "")).To(Equal("cluster-domain"))
					Expect(convutils.Deref(minimalData.Version, "")).To(Equal("1.5.0"))
					Expect(minimalData.IngressClass).ToNot(BeNil())
					Expect(*minimalData.IngressClass).To(Equal("nginx"))
				})

				It("Should return cluster minimal data without version when version is empty", func() {
					cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-domain", "", tenantId)
					clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()

					resp, err := clustersApiService.GetClusterMinimalDataById(ctx, cluster.ID.String())
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(http.StatusOK))

					minimalData, ok := resp.Body.(api.ClustersMinimalData)
					Expect(ok).To(BeTrue())
					Expect(minimalData.Uuid).To(Equal(cluster.ID.String()))
					Expect(minimalData.Name).To(Equal(cluster.Name))
					Expect(minimalData.Version).To(BeNil())
				})

				It("Should include correct state from cluster state calculator", func() {
					cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-domain", "1.0.0", tenantId)
					clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()

					resp, err := clustersApiService.GetClusterMinimalDataById(ctx, cluster.ID.String())
					Expect(err).ShouldNot(HaveOccurred())
					Expect(resp.Code).To(Equal(http.StatusOK))

					minimalData, ok := resp.Body.(api.ClustersMinimalData)
					Expect(ok).To(BeTrue())
					Expect(minimalData.State).To(Equal(api.CLUSTERSTATE_CONNECTED))
				})
			})
		})

		Describe("Scope validation for clusters-minimal functions", func() {
			It("GetClustersMinimalData should return forbidden when no permitted scopes exist", func() {
				emptyCtx := context.WithValue(context.Background(), runaictx.CfTenantId, strconv.Itoa(tenantId))
				emptyCtx = context.WithValue(emptyCtx, runaictx.CfSubjectID, "user-1")
				emptyCtx = context.WithValue(emptyCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{})
				emptyCtx = addAuditToCtx(emptyCtx)

				resp, err := clustersApiService.GetClustersMinimalData(emptyCtx, []string{}, 0, 0)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(http.StatusForbidden))
			})

			It("GetClustersMinimalData should succeed with valid tenant scope", func() {
				clustersSvcExpectMinimalList([]string{}, 0, 0, []models.Cluster{*clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "1.0.0", tenantId)})

				resp, err := clustersApiService.GetClustersMinimalData(ctx, []string{}, 0, 0)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(http.StatusOK))

				payload := resp.Body.(api.GetClustersMinimalData200Response)
				Expect(payload.Clusters).To(HaveLen(1))
			})

			It("GetClusterMinimalDataById should succeed with valid cluster scope", func() {
				cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "1.0.0", tenantId)
				clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()

				clusterScopeCtx := context.WithValue(context.Background(), runaictx.CfTenantId, strconv.Itoa(tenantId))
				clusterScopeCtx = context.WithValue(clusterScopeCtx, runaictx.CfSubjectID, "user-1")
				clusterScopeCtx = context.WithValue(clusterScopeCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Clusters: []string{cluster.ID.String()},
				})
				clusterScopeCtx = addAuditToCtx(clusterScopeCtx)

				resp, err := clustersApiService.GetClusterMinimalDataById(clusterScopeCtx, cluster.ID.String())
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(http.StatusOK))

				minimalData, ok := resp.Body.(api.ClustersMinimalData)
				Expect(ok).To(BeTrue())
				Expect(minimalData.Uuid).To(Equal(cluster.ID.String()))
			})
		})

		Describe("GetClusterName", func() {
			It("Should return the cluster name correctly", func() {
				cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "", tenantId)
				clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityMetadata).Once()

				resp, err := clustersApiService.GetClusterName(ctx, cluster.ID.String())
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				getClusterName200Resp, ok := resp.Body.(api.GetClusterName200Response)
				Expect(ok).To(BeTrue())
				Expect(getClusterName200Resp.Name).To(Equal(cluster.Name))
			})
		})

		Describe("GetClusterUrl", func() {
			It("Should return the cluster url correctly", func() {
				clusterId := uuid.New().String()
				mocks.clusterDao.On("GetClusterDomainById", mock.Anything, clusterId).Return("cluster-1", nil).Once()

				resp, err := clustersApiService.GetClusterUrl(ctx, clusterId)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				getClusterUrl200Resp, ok := resp.Body.(api.GetClusterUrl200Response)
				Expect(ok).To(BeTrue())
				Expect(getClusterUrl200Resp.Url).To(Equal("cluster-1"))
			})

			It("Should return the empty cluster url correctly", func() {
				clusterId := uuid.New().String()
				mocks.clusterDao.On("GetClusterDomainById", mock.Anything, clusterId).Return("", nil).Once()

				resp, err := clustersApiService.GetClusterUrl(ctx, clusterId)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				getClusterUrl200Resp, ok := resp.Body.(api.GetClusterUrl200Response)
				Expect(ok).To(BeTrue())
				Expect(getClusterUrl200Resp.Url).To(Equal(""))
			})
		})

		Describe("GetClusterByUuid", func() {
			It("Should return the cluster correctly", func() {
				cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "", tenantId)
				clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Twice()

				resp, err := clustersApiService.GetClusterByUuid(ctx, cluster.ID.String(), "full")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				displayedCluster, ok := resp.Body.(api.DisplayedCluster)
				Expect(ok).To(BeTrue())
				Expect(displayedCluster.Name).To(Equal(cluster.Name))
				Expect(*displayedCluster.Domain).To(Equal("cluster-1"))

				resp, err = clustersApiService.GetClusterInternal(ctx, cluster.ID.String())
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				displayedCluster, ok = resp.Body.(api.DisplayedCluster)
				Expect(ok).To(BeTrue())
				Expect(displayedCluster.Name).To(Equal(cluster.Name))
				Expect(*displayedCluster.Domain).To(Equal("cluster-1"))
			})
			It("CSP Should return the cluster correctly", func() {
				var createdTenantId int32 = 1011
				myTrue := true
				newCtx := context.WithValue(context.Background(), runaictx.CfIsManagementTenant, "true")
				newCtx = context.WithValue(newCtx, runaictx.CfTenantId, "1")
				newCtx = context.WithValue(newCtx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{
					Tenants: []string{"1"},
					System:  &myTrue,
				})
				newCtx = addAuditToCtx(newCtx)
				cluster := clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "", createdTenantId)
				clustersSvcExpectLookup(cluster, tenantId, ext_api.VerbosityFull).Once()
				clustersSvcExpectLookup(cluster, createdTenantId, ext_api.VerbosityFull).Once()

				resp, err := clustersApiService.GetClusterByUuid(newCtx, cluster.ID.String(), "full")
				Expect(err).ShouldNot(HaveOccurred())
				Expect(resp.Code).To(Equal(200))

				displayedCluster, ok := resp.Body.(api.DisplayedCluster)
				Expect(ok).To(BeTrue())
				Expect(displayedCluster.Name).To(Equal(cluster.Name))
				Expect(displayedCluster.TenantId).To(Equal(int32(createdTenantId)))
				Expect(*displayedCluster.Domain).To(Equal("cluster-1"))
			})
		})
	})
	Describe("Delete cluster tests", func() {
		var deleteCluster *models.Cluster

		prepareDelete := func(asyncDeleteEnabled bool) {
			runai_config.Set(&cluster_config.AsyncClusterDelete{Enabled: asyncDeleteEnabled})
			prepareMocks()
			deleteCluster = clustersSvcCluster(clusterNameGenerator.Generate(testSuite), "cluster-1", "2.21.33", tenantId)
			clustersSvcExpectLookup(deleteCluster, tenantId, ext_api.VerbosityFull)
		}

		It("Should delete cluster when asyncClusterDeletion.enabled: true and force=false", func() {
			prepareDelete(true)
			mocks.clusterDeleter.On("AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("NonAsyncDelete", mock.Anything, mock.Anything).Return(nil).Maybe()
			resp, err := clustersApiService.DeleteCluster(ctx, deleteCluster.ID.String(), false)
			Expect(err).Should(BeNil())
			Expect(resp.Code).To(Equal(202))
			mocks.clusterDeleter.AssertCalled(GinkgoT(), "AttemptToGracefullyDeleteCluster", mock.Anything, deleteCluster)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, mock.Anything)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "NonAsyncDelete", mock.Anything, mock.Anything)
		})
		It("Should delete cluster when asyncClusterDeletion.enabled: true and force=true", func() {
			prepareDelete(true)
			mocks.clusterDeleter.On("AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("NonAsyncDelete", mock.Anything, mock.Anything).Return(nil).Maybe()
			resp, err := clustersApiService.DeleteCluster(ctx, deleteCluster.ID.String(), true)
			Expect(err).Should(BeNil())
			Expect(resp.Code).To(Equal(202))
			mocks.clusterDeleter.AssertCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, deleteCluster)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "NonAsyncDelete", mock.Anything, mock.Anything)
		})
		It("Should delete cluster when asyncClusterDeletion.enabled: false and force=(true or false)", func() {
			prepareDelete(false)
			mocks.clusterDeleter.On("AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("NonAsyncDelete", mock.Anything, mock.Anything).Return(nil).Maybe()
			resp, err := clustersApiService.DeleteCluster(ctx, deleteCluster.ID.String(), true)
			Expect(err).Should(BeNil())
			Expect(resp.Code).To(Equal(204))
			mocks.clusterDeleter.AssertCalled(GinkgoT(), "NonAsyncDelete", mock.Anything, deleteCluster)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, mock.Anything)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything)

			resp, err = clustersApiService.DeleteCluster(ctx, deleteCluster.ID.String(), false)
			Expect(err).Should(BeNil())
			Expect(resp.Code).To(Equal(204))
			mocks.clusterDeleter.AssertCalled(GinkgoT(), "NonAsyncDelete", mock.Anything, deleteCluster)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "ForceDeleteCluster", mock.Anything, mock.Anything)
			mocks.clusterDeleter.AssertNotCalled(GinkgoT(), "AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything)
		})
		It("Should delete cluster when error occurred", func() {
			prepareDelete(true)
			mocks.clusterDeleter.On("AttemptToGracefullyDeleteCluster", mock.Anything, mock.Anything).Return(api.NewError(http.StatusInternalServerError, "err", errors.New("err"))).Maybe()
			mocks.clusterDeleter.On("ForceDeleteCluster", mock.Anything, mock.Anything).Return(nil).Maybe()
			mocks.clusterDeleter.On("NonAsyncDelete", mock.Anything, mock.Anything).Return(nil).Maybe()
			resp, err := clustersApiService.DeleteCluster(ctx, deleteCluster.ID.String(), false)
			Expect(err).Should(BeNil())
			Expect(resp.Code).To(Equal(500))
			mocks.clusterDeleter.AssertCalled(GinkgoT(), "AttemptToGracefullyDeleteCluster", mock.Anything, deleteCluster)
		})
	})
})

func createClusterWithTenantId(ctx context.Context, clustersApiService api.ClustersAPIServicer, name string, domain string, version string, tenantId int32) api.DisplayedCluster {
	GinkgoHelper()

	resp, err := clustersApiService.CreateCluster(ctx, api.ClusterCreationRequest{
		Name:     name,
		Domain:   domain,
		Version:  version,
		TenantId: tenantId,
	})
	Expect(err).ShouldNot(HaveOccurred())
	Expect(resp.Code).To(Equal(201))

	displayedCluster, ok := resp.Body.(api.DisplayedCluster)
	Expect(ok).To(BeTrue())
	return displayedCluster
}

func createCluster(ctx context.Context, clustersApiService api.ClustersAPIServicer, name string, domain string, version string) api.DisplayedCluster {
	GinkgoHelper()

	resp, err := clustersApiService.CreateCluster(ctx, api.ClusterCreationRequest{
		Name:    name,
		Domain:  domain,
		Version: version,
	})
	Expect(err).ShouldNot(HaveOccurred())
	Expect(resp.Code).To(Equal(201))

	displayedCluster, ok := resp.Body.(api.DisplayedCluster)
	Expect(ok).To(BeTrue())
	return displayedCluster
}
