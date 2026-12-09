/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authorization_api "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	authorization_utils "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/helpers"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	dao_mocks "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/mocks"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
)

var _ = Describe("Node labels", func() {
	const tenantID = int32(19451)
	var ctx context.Context
	var clusterID string
	var nodeDao *dao_mocks.NodeDao
	var nodeService *services.NodeService

	BeforeEach(func() {
		ctx = context.WithValue(context.Background(), runaictx.CfTenantId, "19451")
		ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{Tenants: []string{"19451"}})
		clusterID = uuid.NewString()
		nodeDao = dao_mocks.NewNodeDao(GinkgoT())
		clusterDao := dao_mocks.NewClusterDao(GinkgoT())
		nodeNumaDao := dao_mocks.NewNodeNumaDao(GinkgoT())
		nodeService = services.NewNodeService(nil, nil, clusterDao, nodeDao, nodeNumaDao)
	})

	nodeInfoWithLabels := func(labels map[string]string) api.NodeInfo {
		return api.NodeInfo{Status: "Ready", NodePool: "default", Labels: labels}
	}
	labelsByNode := func(nodes []models.Node) map[string]map[string]string {
		result := make(map[string]map[string]string, len(nodes))
		for _, node := range nodes {
			result[node.Name] = node.Labels
		}
		return result
	}
	expectUpsertedLabels := func(labels map[string]string) {
		GinkgoHelper()
		nodeDao.On("UpsertNode", mock.Anything, mock.MatchedBy(func(node *models.Node) bool {
			return node.Name == "node-1" && node.ClusterUuid == clusterID && reflect.DeepEqual(node.Labels, labels)
		})).Return(&dao.UpsertNodeResult{Name: "node-1"}, nil).Once()
	}
	expectSyncedLabels := func(expectedLabelsByNode map[string]map[string]string) {
		GinkgoHelper()
		matchesLabels := mock.MatchedBy(func(nodes *[]models.Node) bool {
			return reflect.DeepEqual(labelsByNode(*nodes), expectedLabelsByNode)
		})
		nodeDao.On("UpsertNodes", mock.Anything, matchesLabels, clusterID).Return(nil, nil).Once()
		nodeDao.On("DeleteUnreferencedNodes", mock.Anything, matchesLabels, tenantID, clusterID, "", "").Return(nil).Once()
	}
	saveNodeLabels := func(labels map[string]string) {
		GinkgoHelper()
		expectUpsertedLabels(labels)
		response, err := nodeService.UpsertNode(ctx, clusterID, "node-1", nodeInfoWithLabels(labels))
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
	}
	syncNodes := func(nodes ...api.NodeForSync) {
		GinkgoHelper()
		response, err := nodeService.SyncNodes(ctx, clusterID, api.NodesSyncRequest{NodesForSync: nodes})
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Code).To(Equal(http.StatusNoContent))
	}

	It("stores every label received from node sync", func() {
		labels := map[string]string{
			"gpu-type":                       "a100",
			"example.com/gpu_model":          "A100-SXM4.80GB",
			"node-role.kubernetes.io/worker": "",
		}
		saveNodeLabels(labels)
	})

	DescribeTable("updating labels for one node",
		func(updatedLabels map[string]string) {
			By("Saving the node's original labels")
			saveNodeLabels(map[string]string{"gpu-type": "a100", "removed-label": "old"})

			By("Sending a node update containing its complete new label set")
			saveNodeLabels(updatedLabels)
		},
		Entry("replaces old labels with the new label set", map[string]string{"gpu-type": "h100", "new-label": "value"}),
		Entry("clears labels when the new label set is empty", map[string]string{}),
	)

	It("replaces labels for each node when multiple nodes are sent in one sync request", func() {
		node1Labels := map[string]string{"gpu-type": "a100", "removed-label": "old"}
		node2Labels := map[string]string{"gpu-type": "h100"}

		By("Sending two nodes with different labels in one sync request")
		expectSyncedLabels(map[string]map[string]string{"node-1": node1Labels, "node-2": node2Labels})
		syncNodes(
			api.NodeForSync{Name: "node-1", NodeInfo: nodeInfoWithLabels(node1Labels)},
			api.NodeForSync{Name: "node-2", NodeInfo: nodeInfoWithLabels(node2Labels)},
		)

		By("Sending another sync request that changes node-1's labels and clears node-2's labels")
		updatedNode1Labels := map[string]string{"gpu-type": "l40", "new-label": "value"}
		expectSyncedLabels(map[string]map[string]string{"node-1": updatedNode1Labels, "node-2": {}})
		syncNodes(
			api.NodeForSync{Name: "node-1", NodeInfo: nodeInfoWithLabels(updatedNode1Labels)},
			api.NodeForSync{Name: "node-2", NodeInfo: nodeInfoWithLabels(map[string]string{})},
		)
	})

	It("accepts a new node from an older sender that omits labels", func() {
		By("Creating a node without the optional labels field")
		saveNodeLabels(nil)
	})

	It("clears stored labels when a node update omits the labels field", func() {
		By("Saving labels before receiving an update without labels")
		saveNodeLabels(map[string]string{"gpu-type": "a100"})
		saveNodeLabels(nil)
	})

	It("clears stored labels when a full sync omits the labels field", func() {
		By("Saving labels before receiving a full sync without labels")
		saveNodeLabels(map[string]string{"gpu-type": "a100"})
		expectSyncedLabels(map[string]map[string]string{"node-1": nil})
		syncNodes(api.NodeForSync{
			Name:     "node-1",
			NodeInfo: api.NodeInfo{Status: "Ready", NodePool: "default"},
		})
	})

	Context("suggesting labels for node pool creation", func() {
		expectLabelKeys := func(tenant int32, cluster, search string, offset, limit int32, result []string) {
			nodeDao.On("GetNodeLabelKeys", mock.Anything, tenant, cluster, search, mock.Anything, offset, limit).Return(result, nil).Once()
		}
		expectLabelValues := func(tenant int32, cluster, key, search string, offset, limit int32, result []string) {
			nodeDao.On("GetNodeLabelValues", mock.Anything, tenant, cluster, key, search, mock.Anything, offset, limit).Return(result, nil).Once()
		}
		expectSuggestions := func(path string, result []string) {
			if strings.HasPrefix(path, "values") {
				expectLabelValues(tenantID, clusterID, "a", "", 0, 50, result)
				return
			}
			expectLabelKeys(tenantID, clusterID, "", 0, 50, result)
		}

		requestLabelSuggestions := func(path string) *httptest.ResponseRecorder {
			controller := api.NewNodesAPIController(nodeService)
			routes := controller.Routes()
			router := chi.NewRouter()
			router.Get(routes["GetNodeLabelKeys"].Pattern, controller.GetNodeLabelKeys)
			router.Get(routes["GetNodeLabelValues"].Pattern, controller.GetNodeLabelValues)
			request := httptest.NewRequest(http.MethodGet, "/api/v1/clusters/"+clusterID+"/nodes/labels/"+path, nil).WithContext(ctx)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			return response
		}

		DescribeTable("checks node read permissions through the generated route",
			func(path string, authorizationStatus int, grantsClusterAccess bool, expectedStatus int) {
				authorizationRequests := make(chan authorization_api.BackendEvaluationRequest, 1)
				authorizationServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					defer GinkgoRecover()
					Expect(r.Method).To(Equal(http.MethodPost))
					Expect(r.URL.Path).To(Equal("/api/v1/authorization/evaluate"))
					var evaluation authorization_api.BackendEvaluationRequest
					Expect(json.NewDecoder(r.Body).Decode(&evaluation)).To(Succeed())
					authorizationRequests <- evaluation
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(authorizationStatus)
					if authorizationStatus == http.StatusOK {
						grantedCluster := "another-cluster"
						if grantsClusterAccess {
							grantedCluster = clusterID
						}
						Expect(json.NewEncoder(w).Encode(authorization_api.PermittedScopes{
							Clusters: []string{grantedCluster},
						})).To(Succeed())
					}
				}))
				DeferCleanup(authorizationServer.Close)

				originalConfig := *runai_config.Get[*authorization_client.Config]()
				runai_config.Set(&authorization_client.Config{Url: authorizationServer.URL})
				DeferCleanup(func() { runai_config.Set(&originalConfig) })

				expectedOptions := []string{"a", "b", "worker"}
				if path == "values?key=a" {
					expectedOptions = []string{"b", "ba", "c"}
				}
				if expectedStatus == http.StatusOK {
					expectSuggestions(path, expectedOptions)
				}

				By("Calling the generated route including its authorization middleware")
				router := api.NewRouter(api.NewNodesAPIController(nodeService))
				request := httptest.NewRequest(http.MethodGet,
					"/api/v1/clusters/"+clusterID+"/nodes/labels/"+path, nil).WithContext(ctx)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)

				Expect(response.Code).To(Equal(expectedStatus))
				var evaluation authorization_api.BackendEvaluationRequest
				Eventually(authorizationRequests).Should(Receive(&evaluation))
				Expect(string(evaluation.GetResourceType())).To(Equal("nodes"))
				Expect(string(evaluation.GetRequestAction())).To(Equal("read"))
				if expectedStatus == http.StatusOK {
					var suggestions []string
					Expect(json.Unmarshal(response.Body.Bytes(), &suggestions)).To(Succeed())
					Expect(suggestions).To(Equal(expectedOptions))
				}
			},
			Entry("returns keys when authorization grants cluster access", "keys", http.StatusOK, true, http.StatusOK),
			Entry("returns values when authorization grants cluster access", "values?key=a", http.StatusOK, true, http.StatusOK),
			Entry("rejects keys when authorization denies access", "keys", http.StatusForbidden, false, http.StatusForbidden),
			Entry("rejects values when authorization denies access", "values?key=a", http.StatusForbidden, false, http.StatusForbidden),
			Entry("rejects keys when authorization grants a different cluster", "keys", http.StatusOK, false, http.StatusForbidden),
			Entry("rejects values when authorization grants a different cluster", "values?key=a", http.StatusOK, false, http.StatusForbidden),
			Entry("returns an error for keys when authorization is unavailable", "keys", http.StatusServiceUnavailable, false, http.StatusServiceUnavailable),
			Entry("returns an error for values when authorization is unavailable", "values?key=a", http.StatusServiceUnavailable, false, http.StatusServiceUnavailable),
		)

		It("rejects a malformed cluster UUID in both dropdown APIs", func() {
			clusterID = "not-a-uuid"

			for _, path := range []string{"keys", "values?key=a"} {
				By("Requesting " + path + " with a malformed cluster UUID")
				response := requestLabelSuggestions(path)
				Expect(response.Code).To(Equal(http.StatusBadRequest))
			}
		})

		It("accepts uppercase cluster UUIDs with cluster permissions", func() {
			originalClusterID := clusterID
			ctx = context.WithValue(ctx, authorization_utils.PermittedScopesKey,
				&authorization_api.PermittedScopes{Clusters: []string{originalClusterID}})
			expectLabelKeys(tenantID, originalClusterID, "", 0, 50, []string{"a", "b", "worker"})
			expectLabelValues(tenantID, originalClusterID, "a", "", 0, 50, []string{"b", "ba", "c"})
			clusterID = strings.ToUpper(originalClusterID)

			for path, expected := range map[string]string{
				"keys":         `["a", "b", "worker"]`,
				"values?key=a": `["b", "ba", "c"]`,
			} {
				By("Requesting " + path + " with an uppercase UUID and permission for the same cluster")
				response := requestLabelSuggestions(path)
				Expect(response.Code).To(Equal(http.StatusOK))
				Expect(response.Body.String()).To(MatchJSON(expected))
			}
		})

		DescribeTable("validates label suggestion requests and pagination",
			func(path string, expectedStatus int, stubDao func(), expected []string) {
				if stubDao != nil {
					stubDao()
				}
				By("Sending an HTTP request to the generated controller with the documented route")
				response := requestLabelSuggestions(path)
				Expect(response.Code).To(Equal(expectedStatus))
				if expectedStatus == http.StatusOK {
					var suggestions []string
					Expect(json.Unmarshal(response.Body.Bytes(), &suggestions)).To(Succeed())
					Expect(suggestions).To(Equal(expected))
				}
			},
			Entry("keys endpoint matches text inside a key", "keys?search=ork", http.StatusOK, func() {
				expectLabelKeys(tenantID, clusterID, "ork", 0, 50, []string{"worker"})
			}, []string{"worker"}),
			Entry("values endpoint filters values for the selected key", "values?key=a&search=a", http.StatusOK, func() {
				expectLabelValues(tenantID, clusterID, "a", "a", 0, 50, []string{"ba"})
			}, []string{"ba"}),
			Entry("keys endpoint skips already returned keys", "keys?offset=1&limit=1", http.StatusOK, func() {
				expectLabelKeys(tenantID, clusterID, "", 1, 1, []string{"b"})
			}, []string{"b"}),
			Entry("values endpoint paginates after substring filtering and duplicate removal", "values?key=a&search=b&offset=1&limit=1", http.StatusOK, func() {
				expectLabelValues(tenantID, clusterID, "a", "b", 1, 1, []string{"ba"})
			}, []string{"ba"}),
			Entry("returns an empty page past the final value", "values?key=a&offset=10&limit=1", http.StatusOK, func() {
				expectLabelValues(tenantID, clusterID, "a", "", 10, 1, []string{})
			}, []string{}),
			Entry("keys endpoint rejects more than 500 items", "keys?limit=501", http.StatusBadRequest, nil, []string(nil)),
			Entry("values endpoint rejects more than 500 items", "values?key=a&limit=501", http.StatusBadRequest, nil, []string(nil)),
			Entry("keys endpoint rejects a negative offset", "keys?offset=-1", http.StatusBadRequest, nil, []string(nil)),
			Entry("values endpoint rejects a negative offset", "values?key=a&offset=-1", http.StatusBadRequest, nil, []string(nil)),
			Entry("rejects a zero page size", "keys?limit=0", http.StatusBadRequest, nil, []string(nil)),
			Entry("rejects a negative page size", "values?key=a&limit=-1", http.StatusBadRequest, nil, []string(nil)),
			Entry("values endpoint requires a key", "values", http.StatusBadRequest, nil, []string(nil)),
			Entry("values endpoint rejects an empty key", "values?key=", http.StatusBadRequest, nil, []string(nil)),
		)

		DescribeTable("applies the shared default and maximum page sizes",
			func(path string, stubPage func(offset, limit int32, result []string)) {
				expected := make([]string, 501)
				for i := range expected {
					expected[i] = fmt.Sprintf("item-%03d", i)
				}

				for _, page := range []struct {
					name, query   string
					start, end    int
					offset, limit int32
				}{
					{"Returns the first 50 items when limit is omitted", "", 0, 50, 0, 50},
					{"Allows a page of 500 items", "&limit=500", 0, 500, 0, 500},
					{"Uses offset to return the remaining item", "&offset=500&limit=50", 500, 501, 500, 50},
				} {
					By(page.name)
					stubPage(page.offset, page.limit, expected[page.start:page.end])
					response := requestLabelSuggestions(path + page.query)
					Expect(response.Code).To(Equal(http.StatusOK))
					var suggestions []string
					Expect(json.Unmarshal(response.Body.Bytes(), &suggestions)).To(Succeed())
					Expect(suggestions).To(Equal(expected[page.start:page.end]))
				}
			},
			Entry("label keys", "keys?search=item-", func(offset, limit int32, result []string) {
				expectLabelKeys(tenantID, clusterID, "item-", offset, limit, result)
			}),
			Entry("label values", "values?key=chosen-key&search=item-", func(offset, limit int32, result []string) {
				expectLabelValues(tenantID, clusterID, "chosen-key", "item-", offset, limit, result)
			}),
		)

		It("does not expose another tenant's labels", func() {
			By("Requesting the original cluster as a different tenant")
			otherTenantContext := context.WithValue(ctx, runaictx.CfTenantId, "19452")
			otherTenantContext = context.WithValue(otherTenantContext, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{Tenants: []string{"19452"}})
			expectLabelKeys(19452, clusterID, "", 0, 50, []string{})
			expectLabelValues(19452, clusterID, "a", "", 0, 50, []string{})
			response, err := nodeService.GetNodeLabelKeys(otherTenantContext, clusterID, 0, 50, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusOK))
			Expect(response.Body.([]string)).To(Equal([]string{}))
			response, err = nodeService.GetNodeLabelValues(otherTenantContext, clusterID, "a", 0, 50, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Body.([]string)).To(Equal([]string{}))
		})

		DescribeTable("allows label suggestions with cluster or system permissions",
			func(grantedScopes func() *authorization_api.PermittedScopes) {
				By("Granting access at the selected cluster or system scope")
				scopedContext := context.WithValue(ctx, authorization_utils.PermittedScopesKey, grantedScopes())
				expectLabelKeys(tenantID, clusterID, "", 0, 50, []string{"a", "b", "worker"})
				expectLabelValues(tenantID, clusterID, "a", "", 0, 50, []string{"b", "ba", "c"})
				keys, err := nodeService.GetNodeLabelKeys(scopedContext, clusterID, 0, 50, "")
				Expect(err).NotTo(HaveOccurred())
				Expect(keys.Code).To(Equal(http.StatusOK))
				Expect(keys.Body.([]string)).To(Equal([]string{"a", "b", "worker"}))

				values, err := nodeService.GetNodeLabelValues(scopedContext, clusterID, "a", 0, 50, "")
				Expect(err).NotTo(HaveOccurred())
				Expect(values.Code).To(Equal(http.StatusOK))
				Expect(values.Body.([]string)).To(Equal([]string{"b", "ba", "c"}))
			},
			Entry("cluster permissions", func() *authorization_api.PermittedScopes {
				return &authorization_api.PermittedScopes{Clusters: []string{clusterID}}
			}),
			Entry("system permissions", func() *authorization_api.PermittedScopes {
				allowed := true
				return &authorization_api.PermittedScopes{System: &allowed}
			}),
		)

		It("rejects requests without granted permissions", func() {
			By("Making the request with a tenant identity but no authorization scopes")
			unauthorizedContext := context.WithValue(context.Background(), runaictx.CfTenantId, "19451")
			keys, err := nodeService.GetNodeLabelKeys(unauthorizedContext, clusterID, 0, 50, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(keys.Code).To(Equal(http.StatusForbidden))
			values, err := nodeService.GetNodeLabelValues(unauthorizedContext, clusterID, "a", 0, 50, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(values.Code).To(Equal(http.StatusForbidden))
		})

		It("rejects requests outside the permitted cluster", func() {
			By("Granting access only to a different cluster")
			restrictedContext := context.WithValue(ctx, authorization_utils.PermittedScopesKey, &authorization_api.PermittedScopes{Clusters: []string{"another-cluster"}})
			response, err := nodeService.GetNodeLabelKeys(restrictedContext, clusterID, 0, 50, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusForbidden))
			response, err = nodeService.GetNodeLabelValues(restrictedContext, clusterID, "a", 0, 50, "")
			Expect(err).NotTo(HaveOccurred())
			Expect(response.Code).To(Equal(http.StatusForbidden))
		})
	})

})
