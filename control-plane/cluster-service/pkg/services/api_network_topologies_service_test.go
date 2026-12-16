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

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/queryapi"
	"github.com/stretchr/testify/mock"

	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	networktopologymocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	testTenantId            = 1
	testSubjectId           = "test-subject-id"
	testNetworkTopologyId   = "7daba6ee-2aa9-4ab3-b735-a3d4bcdff72f"
	testNetworkTopologyName = "test-network-topology"
)

var (
	testNetworkTopologyLevels    = []string{"topology-block", "topology-rack", "hostname"}
	testNetworkTopologyClusterId = "2f0c8f6e-5a43-4d1b-9a55-6c1f8b1e2d3a"
)

var _ = Describe("NetworkTopologiesApiService", func() {
	var (
		networkTopologyDao          *networktopologymocks.NetworkTopologyDao
		networkTopologiesApiService api.NetworkTopologiesAPIServicer
		testCtx                     context.Context
	)

	BeforeEach(func() {
		networkTopologyDao = networktopologymocks.NewNetworkTopologyDao(GinkgoT())
		networkTopologiesApiService = services.NewNetworkTopologiesApiService(networkTopologyDao)
		testCtx = context.Background()
	})

	Describe("GetNetworkTopologies", func() {
		Context("when valid request is made", func() {
			It("should return network topologies successfully", func() {
				ctx := addTenantAndScopesToCtx(context.Background(), testTenantId, []string{testNetworkTopologyClusterId})
				ctx = addSubjectToCtx(ctx, testSubjectId)
				name := fmt.Sprintf("%s-2", testNetworkTopologyName)
				testNow := time.Now()
				view := networkTopologyTestView(name, dao.NetworkTopologiesRunAiSource, models.NetworkTopologyPhaseCreating, testNow)

				networkTopologyDao.On("GetNetworkTopologiesView", mock.Anything, int32(testTenantId), networkTopologyScopesMatcher(testNetworkTopologyClusterId), []queryapi.Filter{}).
					Return([]models.NetworkTopologyView{view}, nil).Once()

				response, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{})

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusOK))

				responseBody, ok := response.Body.(api.GetNetworkTopologies200Response)
				Expect(ok).To(BeTrue())
				Expect(len(responseBody.NetworkTopologies)).To(Equal(1))

				nt := responseBody.NetworkTopologies[0]
				Expect(nt.Id).To(Equal(testNetworkTopologyId))
				Expect(nt.Name).To(Equal(name))
				Expect(nt.Levels).To(Equal(testNetworkTopologyLevels))
				Expect(nt.ClusterId).To(Equal(testNetworkTopologyClusterId))
				Expect(nt.TenantId).To(Equal(int32(testTenantId)))
				Expect(nt.CreatedBy).To(Equal(testSubjectId))
				Expect(nt.CreatedAt).To(Equal(testNow))
				Expect(nt.Source).To(Equal(dao.NetworkTopologiesRunAiSource))
				Expect(nt.Phase).To(Equal(models.NetworkTopologyPhaseCreating))
				Expect(nt.NodePools).To(BeNil())
				Expect(nt.GroveTopology).To(BeNil())
			})

			Context("nodePools aggregation via API", func() {
				It("should include nodePools list for each topology", func() {
					ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
					ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})
					view := networkTopologyTestView(testNetworkTopologyName, dao.NetworkTopologiesRunAiSource, models.NetworkTopologyPhaseCreating, time.Now())
					view.NodePools = []byte(`["np-a","np-b"]`)

					networkTopologyDao.On("GetNetworkTopologiesView", mock.Anything, int32(testTenantId), mock.Anything, []queryapi.Filter{}).
						Return([]models.NetworkTopologyView{view}, nil).Once()
					networkTopologyDao.On("GetNetworkTopologyViewById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
						Return(&view, nil).Once()

					resp, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{})
					Expect(err).To(BeNil())
					Expect(resp.Code).To(Equal(http.StatusOK))
					body := resp.Body.(api.GetNetworkTopologies200Response)
					Expect(body.NetworkTopologies).To(HaveLen(1))
					Expect(body.NetworkTopologies[0].NodePools).ToNot(BeNil())
					Expect(*body.NetworkTopologies[0].NodePools).To(Equal([]string{"np-a", "np-b"}))

					resp, err = networkTopologiesApiService.GetNetworkTopologyById(ctx, testNetworkTopologyId)
					Expect(err).To(BeNil())
					Expect(resp.Code).To(Equal(http.StatusOK))
					nt := resp.Body.(api.NetworkTopology)
					Expect(*nt.NodePools).To(Equal([]string{"np-a", "np-b"}))
				})
			})
		})

		Context("when filtering by clusterId", func() {
			It("should filter network topologies by clusterId using filterby parameter", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})
				view := networkTopologyTestView(testNetworkTopologyName, dao.NetworkTopologiesRunAiSource, models.NetworkTopologyPhaseCreating, time.Now())

				networkTopologyDao.On("GetNetworkTopologiesView", mock.Anything, int32(testTenantId), mock.Anything, mock.MatchedBy(func(filters []queryapi.Filter) bool {
					return len(filters) == 1 &&
						filters[0].Field == "cluster_id" &&
						filters[0].Operator == "=" &&
						len(filters[0].Values) == 1 &&
						filters[0].Values[0] == testNetworkTopologyClusterId
				})).
					Return([]models.NetworkTopologyView{view}, nil).Once()

				response, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{fmt.Sprintf("clusterId==%s", testNetworkTopologyClusterId)})
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusOK))

				responseBody, ok := response.Body.(api.GetNetworkTopologies200Response)
				Expect(ok).To(BeTrue())
				Expect(responseBody.NetworkTopologies).To(HaveLen(1))
				Expect(responseBody.NetworkTopologies[0].ClusterId).To(Equal(testNetworkTopologyClusterId))
			})
		})

		Context("when invalid filter is provided", func() {
			It("should return bad request error", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})

				response, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{"invalid:filter"})

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			})
		})

		Context("when no permitted scopes are available", func() {
			It("should return internal server error", func() {
				ctx := addTenantToCtx(testCtx, testTenantId)

				response, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{})

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusInternalServerError))
				Expect(response.Body.(string)).To(Equal("no permitted scopes defined"))
			})
		})
	})

	Describe("CreateNetworkTopology", func() {
		Context("when valid request is made", func() {
			It("should create network topology successfully", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})
				name := fmt.Sprintf("%s-1", testNetworkTopologyName)
				testNow := time.Now()

				createRequest := api.NetworkTopologyCreateRequest{
					Name:      name,
					Levels:    testNetworkTopologyLevels,
					ClusterId: testNetworkTopologyClusterId,
				}

				networkTopologyDao.On("CreateNetworkTopology", mock.Anything, mock.MatchedBy(func(nt models.NetworkTopology) bool {
					return nt.Name == name &&
						fmt.Sprint(nt.Levels) == fmt.Sprint(testNetworkTopologyLevels) &&
						nt.Source == dao.NetworkTopologiesRunAiSource &&
						nt.ClusterID.String() == testNetworkTopologyClusterId &&
						nt.TenantID == testTenantId &&
						nt.CreatedBy != nil && *nt.CreatedBy == testSubjectId &&
						nt.Phase == models.NetworkTopologyPhaseCreating &&
						!nt.CreatedAt.Before(testNow)
				})).
					Return(func(_ context.Context, nt models.NetworkTopology) (*models.NetworkTopology, *api.Error) {
						nt.ID = uuid.MustParse(testNetworkTopologyId)
						return &nt, nil
					}).Once()

				response, err := networkTopologiesApiService.CreateNetworkTopology(ctx, createRequest)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusCreated))

				responseBody, ok := response.Body.(api.NetworkTopology)
				Expect(ok).To(BeTrue())
				Expect(responseBody.Id).To(Equal(testNetworkTopologyId))
				Expect(responseBody.Name).To(Equal(name))
				Expect(responseBody.Source).To(Equal(dao.NetworkTopologiesRunAiSource))
				Expect(responseBody.ClusterId).To(Equal(testNetworkTopologyClusterId))
				Expect(responseBody.TenantId).To(Equal(int32(testTenantId)))
				Expect(responseBody.CreatedBy).To(Equal(testSubjectId))
				Expect(responseBody.Levels).To(Equal(testNetworkTopologyLevels))
				Expect(responseBody.Phase).To(Equal(models.NetworkTopologyPhaseCreating))
			})
		})

		Context("when empty levels are provided", func() {
			It("should return bad request error with status 400", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				createRequest := api.NetworkTopologyCreateRequest{
					Name:      testNetworkTopologyName,
					Levels:    []string{}, // Empty levels array
					ClusterId: testNetworkTopologyClusterId,
				}

				response, err := networkTopologiesApiService.CreateNetworkTopology(ctx, createRequest)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))

				errorResponse, ok := response.Body.(api.Error)
				Expect(ok).To(BeTrue())
				Expect(errorResponse.Message).To(Equal("Levels can not be empty"))
			})
		})

		Context("when invalid cluster ID is provided", func() {
			It("should return bad request error", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				createRequest := api.NetworkTopologyCreateRequest{
					Name:      testNetworkTopologyName,
					Levels:    testNetworkTopologyLevels,
					ClusterId: "invalid-uuid",
				}

				response, err := networkTopologiesApiService.CreateNetworkTopology(ctx, createRequest)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			})
		})

		Context("when topology with the same name already exists", func() {
			It("should return StatusConflict request error", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				createRequest := api.NetworkTopologyCreateRequest{
					Name:      testNetworkTopologyName,
					Levels:    testNetworkTopologyLevels[0:2],
					ClusterId: testNetworkTopologyClusterId,
				}

				networkTopologyDao.On("CreateNetworkTopology", mock.Anything, mock.Anything).
					Return(nil, api.NewError(http.StatusConflict, "network topology already exists", nil)).Once()

				response, err := networkTopologiesApiService.CreateNetworkTopology(ctx, createRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusConflict))
			})
		})
	})

	Describe("GetNetworkTopologiesCount", func() {
		Context("when valid request is made", func() {
			It("should return count successfully", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})

				networkTopologyDao.On("CountNetworkTopologies", mock.Anything, int32(testTenantId), authorization_api.PermittedScopes{Clusters: []string{testNetworkTopologyClusterId}}, []queryapi.Filter{}).
					Return(int64(3), nil).Once()

				response, err := networkTopologiesApiService.GetNetworkTopologiesCount(ctx, []string{})

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusOK))

				responseBody, ok := response.Body.(api.CountResponse)
				Expect(ok).To(BeTrue())
				Expect(responseBody.Count).To(Equal(int64(3)))
			})
		})

		Context("when invalid filter is provided", func() {
			It("should return bad request error", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})

				response, err := networkTopologiesApiService.GetNetworkTopologiesCount(ctx, []string{"invalid:filter"})

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			})
		})
	})

	Describe("GetNetworkTopologyById", func() {
		Context("when valid network topology ID is provided", func() {
			It("should return network topology successfully", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})
				name := fmt.Sprintf("%s-3", testNetworkTopologyName)
				testNow := time.Now()
				view := networkTopologyTestView(name, dao.NetworkTopologiesRunAiSource, models.NetworkTopologyPhaseCreating, testNow)

				networkTopologyDao.On("GetNetworkTopologyViewById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
					Return(&view, nil).Once()

				response, err := networkTopologiesApiService.GetNetworkTopologyById(ctx, testNetworkTopologyId)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusOK))
				responseBody, ok := response.Body.(api.NetworkTopology)

				Expect(ok).To(BeTrue())
				Expect(responseBody.Id).To(Equal(testNetworkTopologyId))
				Expect(responseBody.Name).To(Equal(name))
				Expect(responseBody.Source).To(Equal(dao.NetworkTopologiesRunAiSource))
				Expect(responseBody.ClusterId).To(Equal(testNetworkTopologyClusterId))
				Expect(responseBody.TenantId).To(Equal(int32(testTenantId)))
				Expect(responseBody.CreatedBy).To(Equal(testSubjectId))
				Expect(responseBody.Levels).To(Equal(testNetworkTopologyLevels))
				Expect(responseBody.Phase).To(Equal(models.NetworkTopologyPhaseCreating))
				Expect(responseBody.CreatedAt).To(Equal(testNow))
			})
		})

		Context("when network topology does not exist", func() {
			It("should return not found status", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})

				networkTopologyDao.On("GetNetworkTopologyViewById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
					Return(nil, api.NewError(http.StatusNotFound, "network topology not found", nil)).Once()

				response, err := networkTopologiesApiService.GetNetworkTopologyById(ctx, testNetworkTopologyId)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNotFound))
			})
		})
	})

	Describe("DeleteNetworkTopology", func() {
		Context("when valid delete request is made", func() {
			It("should delete network topology successfully", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})
				view := networkTopologyTestView(fmt.Sprintf("%s-5", testNetworkTopologyName), dao.NetworkTopologiesRunAiSource, models.NetworkTopologyPhaseCreating, time.Now())

				networkTopologyDao.On("GetNetworkTopologyById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
					Return(&view.NetworkTopology, nil).Once()
				networkTopologyDao.On("DeleteNetworkTopology", mock.Anything, int32(testTenantId), uuid.MustParse(testNetworkTopologyClusterId), testNetworkTopologyId).
					Return(nil).Once()

				response, err := networkTopologiesApiService.DeleteNetworkTopology(ctx, testNetworkTopologyId)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			})
		})

		Context("when network topology does not exist", func() {
			It("should return not found status", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				networkTopologyDao.On("GetNetworkTopologyById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
					Return(nil, api.NewError(http.StatusNotFound, "network topology not found", nil)).Once()

				response, err := networkTopologiesApiService.DeleteNetworkTopology(ctx, testNetworkTopologyId)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNotFound))
			})
		})

		Context("when network topology with invalid Id", func() {
			It("should return not found status", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				invalidNetworkTopologyId := "invalid:invalid"
				response, err := networkTopologiesApiService.DeleteNetworkTopology(ctx, invalidNetworkTopologyId)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			})
		})
	})

	Describe("SyncNetworkTopologies", func() {
		Context("when valid sync request is made", func() {
			It("should sync network topologies successfully", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{
					FullSync: true,
					NetworkTopologies: []api.NetworkTopologySyncFields{
						{
							Name:   "sync-topology-1",
							Levels: []string{"level1", "level2"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_ADD,
						},
						{
							Name:   "sync-topology-2",
							Levels: []string{"level3", "level4", "level5"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_DELETE,
						},
					},
				}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)

				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			})

			It("should sync network topology with grove fields", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				topologyName := "sync-topology-with-grove"
				groveTopologyName := "grove-topo-1"
				observedGen := int64(3)
				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{
						{
							Name:   topologyName,
							Levels: []string{"level1", "level2"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_ADD,
							Grove: &api.NetworkTopologySyncGrove{
								Name:    groveTopologyName,
								Domains: []string{"domain1", "domain2"},
								Conditions: []api.NetworkTopologySyncGroveCondition{
									{
										Type:               "Ready",
										Status:             "True",
										Reason:             "TopologyReady",
										Message:            "Topology is ready",
										ObservedGeneration: observedGen,
									},
								},
							},
						},
					},
				}
				view := networkTopologyTestView(topologyName, dao.NetworkTopologiesClusterSource, models.NetworkTopologyPhaseReady, time.Now())
				view.Grove = &models.Grove{
					Name:    groveTopologyName,
					Domains: []string{"domain1", "domain2"},
					Conditions: models.GroveTopologyConditions{
						{
							Type:               "Ready",
							Status:             "True",
							Reason:             "TopologyReady",
							Message:            "Topology is ready",
							ObservedGeneration: observedGen,
						},
					},
				}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()
				networkTopologyDao.On("GetNetworkTopologiesView", mock.Anything, int32(testTenantId), mock.Anything, mock.MatchedBy(func(filters []queryapi.Filter) bool {
					return len(filters) == 1 && filters[0].Field == "name" && len(filters[0].Values) == 1 && filters[0].Values[0] == topologyName
				})).
					Return([]models.NetworkTopologyView{view}, nil).Once()
				networkTopologyDao.On("GetNetworkTopologyViewById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
					Return(&view, nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))

				listResponse, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{fmt.Sprintf("name==%s", topologyName)})
				Expect(err).To(BeNil())
				Expect(listResponse.Code).To(Equal(http.StatusOK))
				listBody, ok := listResponse.Body.(api.GetNetworkTopologies200Response)
				Expect(ok).To(BeTrue())
				Expect(listBody.NetworkTopologies).To(HaveLen(1))
				Expect(listBody.NetworkTopologies[0].GroveTopology).To(Not(BeNil()))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Name).To(Equal(groveTopologyName))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Domains).To(BeEquivalentTo([]string{"domain1", "domain2"}))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Conditions).To(HaveLen(1))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Conditions[0].Type).To(Equal("Ready"))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Conditions[0].Status).To(Equal("True"))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Conditions[0].Reason).To(Equal("TopologyReady"))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Conditions[0].Message).To(Equal("Topology is ready"))
				Expect(listBody.NetworkTopologies[0].GroveTopology.Conditions[0].ObservedGeneration).To(Equal(int64(3)))

				getByIdResponse, err := networkTopologiesApiService.GetNetworkTopologyById(ctx, listBody.NetworkTopologies[0].Id)
				Expect(err).To(BeNil())
				Expect(getByIdResponse.Code).To(Equal(http.StatusOK))
				getByIdBody, ok := getByIdResponse.Body.(api.NetworkTopology)
				Expect(ok).To(BeTrue())
				Expect(getByIdBody.GroveTopology).To(Not(BeNil()))
				Expect(getByIdBody.GroveTopology.Name).To(Equal(groveTopologyName))
				Expect(getByIdBody.GroveTopology.Domains).To(BeEquivalentTo([]string{"domain1", "domain2"}))
				Expect(getByIdBody.GroveTopology.Conditions).To(HaveLen(1))
				Expect(getByIdBody.GroveTopology.Conditions[0].Type).To(Equal("Ready"))
				Expect(getByIdBody.GroveTopology.Conditions[0].Status).To(Equal("True"))
				Expect(getByIdBody.GroveTopology.Conditions[0].Reason).To(Equal("TopologyReady"))
				Expect(getByIdBody.GroveTopology.Conditions[0].Message).To(Equal("Topology is ready"))
				Expect(getByIdBody.GroveTopology.Conditions[0].ObservedGeneration).To(Equal(int64(3)))
			})

			It("should sync network topology with nil grove", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				topologyName := "sync-topology-without-grove"
				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{
						{
							Name:   topologyName,
							Levels: []string{"level1", "level2"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_ADD,
						},
					},
				}
				view := networkTopologyTestView(topologyName, dao.NetworkTopologiesClusterSource, models.NetworkTopologyPhaseReady, time.Now())

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()
				networkTopologyDao.On("GetNetworkTopologiesView", mock.Anything, int32(testTenantId), mock.Anything, mock.Anything).
					Return([]models.NetworkTopologyView{view}, nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))

				listResponse, err := networkTopologiesApiService.GetNetworkTopologies(ctx, []string{fmt.Sprintf("name==%s", topologyName)})
				Expect(err).To(BeNil())
				Expect(listResponse.Code).To(Equal(http.StatusOK))
				listBody, ok := listResponse.Body.(api.GetNetworkTopologies200Response)
				Expect(ok).To(BeTrue())
				Expect(listBody.NetworkTopologies).To(HaveLen(1))
				Expect(listBody.NetworkTopologies[0].GroveTopology).To(BeNil())
			})

			It("should handle empty network topologies array", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{},
				}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			})

			It("should use the Cluster subject when no subject is in the context", func() {
				ctx := addTenantAndScopesToCtx(testCtx, testTenantId, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{},
				}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), "Cluster", uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			})
		})

		Context("when invalid sync request is made", func() {
			It("should return bad request for invalid cluster ID", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{
						{
							Name:   "invalid-cluster-topology",
							Levels: []string{"level1"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_ADD,
						},
					},
				}
				invalidClusterId := "invalid-uuid"
				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, invalidClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			})
		})

		Context("when database transaction fails", func() {
			It("should return internal server error", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{
						{
							Name:   "transaction-test-topology",
							Levels: []string{"level1"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_ADD,
						},
					},
				}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(api.NewError(http.StatusInternalServerError, "transaction failed", nil)).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusInternalServerError))
			})
		})

		Context("when tenant ID is missing from context", func() {
			It("should return internal server error", func() {
				ctx := context.Background()
				ctx = addSubjectToCtx(ctx, testSubjectId)

				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: []api.NetworkTopologySyncFields{
						{
							Name:   "missing-tenant-topology",
							Levels: []string{"level1"},
							Source: dao.NetworkTopologiesClusterSource,
							Action: api.NETWORKTOPOLOGYSYNCACTION_ADD,
						},
					},
				}

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			})
		})

		Context("when syncing with empty request", func() {
			It("should handle empty request gracefully", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			})
		})

		Context("when syncing with nil request", func() {
			It("should handle nil request gracefully", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})

				syncRequest := api.NetworkTopologySyncRequest{
					NetworkTopologies: nil,
				}

				networkTopologyDao.On("SyncNetworkTopologies", mock.Anything, int32(testTenantId), testSubjectId, uuid.MustParse(testNetworkTopologyClusterId), syncRequest).
					Return(nil).Once()

				response, err := networkTopologiesApiService.SyncNetworkTopologies(ctx, testNetworkTopologyClusterId, syncRequest)
				Expect(err).To(BeNil())
				Expect(response.Code).To(Equal(http.StatusNoContent))
			})
		})
	})

	Describe("Validate deletion CLuster Network Topologies", func() {
		Context("when creating network topology with source Cluster and attempting to delete via API", func() {
			It("should fail to delete network topology created with source Cluster using API DELETE request", func() {
				ctx := addTenantAndSubjectToCtx(testCtx, testTenantId, testSubjectId)
				ctx = addScopesToCtx(ctx, []string{testNetworkTopologyClusterId})
				view := networkTopologyTestView("cluster-created-topology", dao.NetworkTopologiesClusterSource, models.NetworkTopologyPhaseReady, time.Now())

				networkTopologyDao.On("GetNetworkTopologyById", mock.Anything, int32(testTenantId), testNetworkTopologyId).
					Return(&view.NetworkTopology, nil).Once()

				deleteResponse, deleteErr := networkTopologiesApiService.DeleteNetworkTopology(ctx, testNetworkTopologyId)
				Expect(deleteErr).To(BeNil())
				Expect(deleteResponse.Code).To(Equal(http.StatusBadRequest))
			})
		})
	})
})

func networkTopologyTestView(name, source, phase string, createdAt time.Time) models.NetworkTopologyView {
	createdBy := testSubjectId
	return models.NetworkTopologyView{
		NetworkTopology: models.NetworkTopology{
			ID:        uuid.MustParse(testNetworkTopologyId),
			Name:      name,
			Levels:    testNetworkTopologyLevels,
			Source:    source,
			ClusterID: uuid.MustParse(testNetworkTopologyClusterId),
			TenantID:  testTenantId,
			CreatedBy: &createdBy,
			CreatedAt: createdAt,
			Phase:     phase,
		},
	}
}

func networkTopologyScopesMatcher(clusterIds ...string) any {
	return mock.MatchedBy(func(scopes *authorization_api.PermittedScopes) bool {
		return scopes != nil && fmt.Sprint(scopes.Clusters) == fmt.Sprint(clusterIds)
	})
}

func addTenantToCtx(ctx context.Context, tenantId int32) context.Context {
	return context.WithValue(ctx, runaictx.CfTenantId, strconv.Itoa(int(tenantId)))
}

func addSubjectToCtx(ctx context.Context, subjectId string) context.Context {
	return context.WithValue(ctx, runaictx.CfSubjectID, subjectId)
}

func addTenantAndSubjectToCtx(ctx context.Context, tenantId int32, subjectId string) context.Context {
	updatedCtx := addTenantToCtx(ctx, tenantId)
	return addSubjectToCtx(updatedCtx, subjectId)
}

func addScopesToCtx(ctx context.Context, clusterIds []string) context.Context {
	permittedScopes := authorization_api.PermittedScopes{
		Clusters: clusterIds,
	}
	return context.WithValue(ctx, authorization_utils.PermittedScopesKey, &permittedScopes)
}

func addTenantAndScopesToCtx(ctx context.Context, tenantId int32, clusterIds []string) context.Context {
	ctx = addTenantToCtx(ctx, tenantId)
	return addScopesToCtx(ctx, clusterIds)
}
