/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	clustercommon "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	kaiv1alpha1 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1alpha1"
	sdkkaiv1alpha1 "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"

	"github.com/onsi/gomega/ghttp"

	swagger "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/controllers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers/parsers"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/require"

	corev1 "k8s.io/api/core/v1"
	resourcev1 "k8s.io/api/resource/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgocache "k8s.io/client-go/tools/cache"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllertest"
)

// nodePoolTwin mirrors a legacy node pool fixture onto the kai.resources CRD, so these specs
// resolve the same topology under both values of the compile-time UseKaiNodePools flag.
// On that CRD the topology name lives in spec.preferredNetworkTopologyName.
// TODO: delete along with the legacy fixtures once commonconstants.UseKaiNodePools=true
func nodePoolTwin(nodePool *v1alpha1.NodePool) *sdkkaiv1alpha1.NodePool {
	return &sdkkaiv1alpha1.NodePool{
		ObjectMeta: metav1.ObjectMeta{Name: nodePool.Name},
		Spec: sdkkaiv1alpha1.NodePoolSpec{
			PreferredNetworkTopologyName: nodePool.Spec.NetworkTopologyName,
		},
	}
}

type nodeEventsCachedClient struct {
	cachedclient.CachedClient
	nodeInformer *controllertest.FakeInformer
}

func (c *nodeEventsCachedClient) GetInformer(objectType cachedclient.SupportedType) cachedclient.CachedInformer {
	if objectType == cachedclient.NodeType {
		return c.nodeInformer
	}
	return c.CachedClient.GetInformer(objectType)
}

var _ = Describe("NodeHandler", func() {
	var nodesSyncPath = fmt.Sprintf("/api/v1/clusters/%s/nodes/sync", ClusterIdForTests)
	var nodeHandler *handlers.NodeHandler

	nodePath, err := regexp.Compile(fmt.Sprintf("/api/v1/clusters/%s/nodes/.+", ClusterIdForTests))
	Expect(err).To(BeNil())
	Expect(nodePath.MatchString(fmt.Sprintf("/api/v1/clusters/%s/nodes/runai-worker-node2", ClusterIdForTests))).To(BeTrue())

	var ctx context.Context
	var cancel context.CancelFunc
	var server *ghttp.Server
	var backendClient *backendclient.BackendClient

	var stopper chan struct{}
	var numberOfsyncedNodes chan int
	var updatedNodeName chan string
	var deletedNodeName chan string
	var fakeCachedClient cachedclient.CachedClient

	BeforeEach(func() {
		numberOfsyncedNodes = make(chan int, 1)
		DeferCleanup(func() { close(numberOfsyncedNodes) })
		updatedNodeName = make(chan string, 1)
		DeferCleanup(func() { close(updatedNodeName) })
		deletedNodeName = make(chan string, 1)
		DeferCleanup(func() { close(deletedNodeName) })
		GinkgoWriter.Println("Creating server for test...")
		server = CreateBasicRunaiBackend()
		DeferCleanup(func() {
			server.Close()
		})
		GinkgoWriter.Printf("Created server for test %s \n", server.URL())
		server.AllowUnhandledRequests = true
		stopper = make(chan struct{}, 1)
		DeferCleanup(func() { close(stopper) })
	})

	Context("runai backend is available", func() {
		var existingNodeName = "node-2"
		var existingNode *corev1.Node

		var nodeNameToAdd = "another-node"
		var nodeToAdd *corev1.Node
		var excludedNodeToAdd *corev1.Node

		BeforeEach(func() {
			existingNode = BuildNode(existingNodeName)
			nodeToAdd = BuildNode(nodeNameToAdd)
			excludedNodeToAdd = BuildExcludedNode("excluded-node")

			GinkgoWriter.Printf("Created mock server calls...")
			// Sync mock
			server.RouteToHandler("POST", nodesSyncPath, func(writer http.ResponseWriter, request *http.Request) {
				var nodesSyncRequest swagger.NodesSyncRequest
				ghttp.VerifyContentType("application/json")(writer, request)
				err := json.NewDecoder(request.Body).Decode(&nodesSyncRequest)
				Expect(err).To(BeNil())
				ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
				numberOfsyncedNodes <- len(nodesSyncRequest.NodesForSync)
			})
			// Update node info mock
			server.RouteToHandler("PUT", nodePath, func(writer http.ResponseWriter, request *http.Request) {
				ghttp.VerifyContentType("application/json")(writer, request)
				ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
				nodeNameStr := strings.TrimPrefix(request.URL.Path, fmt.Sprintf("/api/v1/clusters/%s/nodes/", ClusterIdForTests))
				updatedNodeName <- nodeNameStr
			})
			// Delete node info mock
			server.RouteToHandler("DELETE", nodePath, func(writer http.ResponseWriter, request *http.Request) {
				ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
				nodeNameStr := strings.TrimPrefix(request.URL.Path, fmt.Sprintf("/api/v1/clusters/%s/nodes/", ClusterIdForTests))
				deletedNodeName <- nodeNameStr
			})

			ctx, cancel = context.WithCancel(context.TODO())
		})

		JustBeforeEach(func() {
			GinkgoWriter.Println("Starting nodes event handling and sync")
			backendClient = backendclient.NewBackendClient(server.URL(), nil)
			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).WithObjects(existingNode)
			fakeCachedClient = fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)
			controllers.AddNodeHandlerToCache(backendClient, fakeCachedClient, nodeHandler)

			stopper = make(chan struct{})
			go backendClient.StartSendingLivenessPeriodically(stopper)
			fakeCachedClient.Start(ctx, stopper)
		})

		JustAfterEach(func() {
			cancel()
		})

		It("Test node add + sync", func() {
			Eventually(numberOfsyncedNodes).Should(Receive(Equal(1)))
			err := nodeHandler.HandleAdd(nodeToAdd)
			Expect(err).To(BeNil())
			Eventually(updatedNodeName).WithTimeout(3 * time.Second).Should(Receive(Equal(nodeNameToAdd)))
		})
		It("Test node update + sync", func() {
			Eventually(numberOfsyncedNodes).Should(Receive(Equal(1)))
			existingNode.Labels = map[string]string{v1alpha1.NodePoolNameLabel: "pool-a"}
			err := nodeHandler.HandleUpdate(existingNode)
			Expect(err).To(BeNil())
			Eventually(updatedNodeName).WithTimeout(3 * time.Second).Should(Receive(Equal(existingNodeName)))
		})
		It("Test node update without change", func() {
			existingNode.Status.Conditions = append(existingNode.Status.Conditions, corev1.NodeCondition{
				Type:    corev1.NodeMemoryPressure,
				Status:  corev1.ConditionTrue,
				Reason:  "",
				Message: "",
			})
			err := nodeHandler.HandleUpdate(existingNode)
			Expect(err).To(BeNil())
			Eventually(updatedNodeName).WithTimeout(3 * time.Second).ShouldNot(Receive(Equal(existingNodeName)))
		})
		It("Test node delete + sync", func() {
			Eventually(numberOfsyncedNodes).Should(Receive(Equal(1)))
			err := nodeHandler.HandleDelete(existingNode)
			Expect(err).To(BeNil())
			Eventually(deletedNodeName).WithTimeout(3 * time.Second).Should(Receive(Equal(existingNodeName)))
		})
		It("Test node add of a non run:ai node does not add node", func() {
			err := fakeCachedClient.Create(ctx, excludedNodeToAdd)
			Expect(err).To(BeNil())
			Eventually(updatedNodeName).WithTimeout(3 * time.Second).ShouldNot(Receive())
		})
	})

	Context("Node labels", func() {
		DescribeTable("removing nodes excluded by a label change",
			func(oldLabels map[string]string, expectedDeletes int) {
				By("Registering the real node controller with an informer that receives old and new nodes")
				informer := &controllertest.FakeInformer{Synced: true}
				cachedClient := &nodeEventsCachedClient{
					CachedClient: fakecachedclient.NewFakeCachedClient(fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme())),
					nodeInformer: informer,
				}
				backend := backendclient.NewBackendClient(server.URL(), nil)
				handler := handlers.NewNodeHandler(backend, cachedClient, nil)
				controllers.AddNodeHandlerToCache(backend, cachedClient, handler)
				server.RouteToHandler(http.MethodDelete, nodePath, ghttp.RespondWith(http.StatusNoContent, ""))

				oldNode := BuildNode("labels-node")
				oldNode.Labels = oldLabels
				newNode := oldNode.DeepCopy()
				newNode.Labels = map[string]string{v1alpha1.NodePoolNameLabel: clustercommon.ExcludedNodepoolName}

				By("Sending the label update and checking whether the backend node is deleted")
				informer.Update(oldNode, newNode)
				requests := server.ReceivedRequests()
				Expect(requests).To(HaveLen(expectedDeletes))
				if expectedDeletes != 0 {
					Expect(requests[0].Method).To(Equal(http.MethodDelete))
					Expect(requests[0].URL.Path).To(Equal(fmt.Sprintf("/api/v1/clusters/%s/nodes/labels-node", ClusterIdForTests)))
				}
			},
			Entry("the first label excludes the node", map[string]string(nil), 1),
			Entry("an empty label set becomes excluded", map[string]string{}, 1),
			Entry("a labeled node becomes excluded", map[string]string{"custom": "value"}, 1),
			Entry("an already excluded node stays excluded", map[string]string{v1alpha1.NodePoolNameLabel: clustercommon.ExcludedNodepoolName}, 0),
		)

		It("copies labels into node update and sync request data", func() {
			cachedClient := fakecachedclient.NewFakeCachedClient(fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()))
			nodeParser := parsers.NewNodeParser(cachedClient, nil)
			node := BuildNode("labels-node")
			node.Labels = map[string]string{"example.com/gpu_model": "A100-SXM4.80GB", "worker": "", "custom": "value"}
			By("Building single-node update data and multi-node sync data from the node's labels")
			nodeUpdate := nodeParser.ParseNodeToServerScheme(node)
			Expect(nodeUpdate.GetLabels()).To(Equal(node.Labels))
			_, syncedNodes := nodeParser.ParseNodesToServerScheme([]corev1.Node{*node})
			Expect(syncedNodes).To(HaveLen(1))
			Expect(syncedNodes[0].NodeInfo.GetLabels()).To(Equal(node.Labels))

			By("Changing the Kubernetes node's labels after building both payloads")
			node.Labels["custom"] = "changed"

			By("Checking that both payloads keep their original label values")
			Expect(nodeUpdate.GetLabels()["custom"]).To(Equal("value"))
			Expect(syncedNodes[0].NodeInfo.GetLabels()["custom"]).To(Equal("value"))
		})

		DescribeTable("deciding whether node labels need to be synced",
			func(oldLabels, newLabels map[string]string, expectedUpdateNeeded bool) {
				cachedClient := fakecachedclient.NewFakeCachedClient(fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()))
				handler := handlers.NewNodeHandler(nil, cachedClient, nil)
				By("Preparing two versions of the same node with the label sets being compared")
				oldNode := BuildNode("labels-node")
				oldNode.Labels = oldLabels
				newNode := oldNode.DeepCopy()
				newNode.Labels = newLabels

				By("Checking whether these label sets require sending a node update")
				Expect(handler.NodeChanged(oldNode, newNode)).To(Equal(expectedUpdateNeeded))
			},
			Entry("detects an added label", map[string]string{}, map[string]string{"custom": "value"}, true),
			Entry("detects a changed value", map[string]string{"custom": "old"}, map[string]string{"custom": "new"}, true),
			Entry("detects removing one label while retaining another", map[string]string{"custom": "value", "removed": "old"}, map[string]string{"custom": "value"}, true),
			Entry("detects clearing labels with an empty map", map[string]string{"custom": "value"}, map[string]string{}, true),
			Entry("detects clearing labels with a nil map", map[string]string{"custom": "value"}, map[string]string(nil), true),
			Entry("detects an added label with an empty value", map[string]string{}, map[string]string{"worker": ""}, true),
			Entry("ignores unchanged labels", map[string]string{"custom": "value"}, map[string]string{"custom": "value"}, false),
			Entry("treats nil and empty label maps as unchanged", map[string]string(nil), map[string]string{}, false),
		)
	})

	Context("NodeChanged detects network topology label changes", func() {
		var nodeHandler *handlers.NodeHandler

		var nodePoolName = "pool-with-topology"
		var topologyName = "test-topology"

		var nodePool *v1alpha1.NodePool
		var topology *kaiv1alpha1.Topology

		BeforeEach(func() {
			nodePool = &v1alpha1.NodePool{
				ObjectMeta: metav1.ObjectMeta{
					Name: nodePoolName,
				},
				Spec: v1alpha1.NodePoolSpec{
					NetworkTopologyName: topologyName,
				},
			}
			topology = &kaiv1alpha1.Topology{
				ObjectMeta: metav1.ObjectMeta{
					Name: topologyName,
				},
				Spec: kaiv1alpha1.TopologySpec{
					Levels: []kaiv1alpha1.TopologyLevel{
						{NodeLabel: "topology.kubernetes.io/zone"},
						{NodeLabel: "topology.kubernetes.io/rack"},
					},
				},
			}
		})

		JustBeforeEach(func() {
			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
				WithObjects(nodePool, nodePoolTwin(nodePool), topology)
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(nil, fakeCachedClient, nil)
		})

		It("should detect change when topology label value changes", func() {
			oldNode := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "node-1",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel:    nodePoolName,
						"topology.kubernetes.io/zone": "us-west-1",
						"topology.kubernetes.io/rack": "rack-1",
					},
				},
			}
			newNode := oldNode.DeepCopy()
			newNode.Labels["topology.kubernetes.io/rack"] = "rack-2"

			Expect(nodeHandler.NodeChanged(oldNode, newNode)).To(BeTrue())
		})

		It("should not detect change when topology labels are the same", func() {
			oldNode := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "node-1",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel:    nodePoolName,
						"topology.kubernetes.io/zone": "us-west-1",
						"topology.kubernetes.io/rack": "rack-1",
					},
				},
			}
			newNode := oldNode.DeepCopy()

			Expect(nodeHandler.NodeChanged(oldNode, newNode)).To(BeFalse())
		})

		It("should detect change when topology label is added to node", func() {
			oldNode := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "node-1",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel:    nodePoolName,
						"topology.kubernetes.io/zone": "us-west-1",
						"topology.kubernetes.io/rack": "rack-1",
					},
				},
			}
			newNode := oldNode.DeepCopy()
			newNode.Labels["topology.kubernetes.io/rack"] = "rack-2"

			Expect(nodeHandler.NodeChanged(oldNode, newNode)).To(BeTrue())
		})

		It("should detect change when the topology manager policy annotation changes", func() {
			oldNode := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "node-1",
					Labels:      map[string]string{v1alpha1.NodePoolNameLabel: nodePoolName},
					Annotations: map[string]string{sdkkaiv1alpha1.AnnotationTopologyManagerPolicy: "none"},
				},
			}
			newNode := oldNode.DeepCopy()
			newNode.Annotations[sdkkaiv1alpha1.AnnotationTopologyManagerPolicy] = "single-numa-node"

			Expect(nodeHandler.NodeChanged(oldNode, newNode)).To(BeTrue())
		})
	})

	Context("SyncNodesForNodepool on topology change", func() {
		var syncRequest chan swagger.NodesSyncRequest

		gpuPoolName := "gpu-pool"
		zoneLabelKey := "topology.kubernetes.io/zone"
		rackLabelKey := "topology.kubernetes.io/rack"
		regionLabelKey := "topology.kubernetes.io/region"

		BeforeEach(func() {
			syncRequest = make(chan swagger.NodesSyncRequest, 1)

			server = CreateBasicRunaiBackend()
			DeferCleanup(func() { server.Close() })
			server.AllowUnhandledRequests = true

			server.RouteToHandler("POST", nodesSyncPath, func(writer http.ResponseWriter, request *http.Request) {
				var req swagger.NodesSyncRequest
				err := json.NewDecoder(request.Body).Decode(&req)
				Expect(err).To(BeNil())
				ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
				syncRequest <- req
			})

			backendClient = backendclient.NewBackendClient(server.URL(), nil)
		})

		It("should sync only labeled nodes for a non-default nodepool with correct topology labels", func() {
			nodePool := &v1alpha1.NodePool{
				ObjectMeta: metav1.ObjectMeta{Name: gpuPoolName},
				Spec:       v1alpha1.NodePoolSpec{NetworkTopologyName: "topo-1"},
			}
			topology := &kaiv1alpha1.Topology{
				ObjectMeta: metav1.ObjectMeta{Name: "topo-1"},
				Spec: kaiv1alpha1.TopologySpec{
					Levels: []kaiv1alpha1.TopologyLevel{
						{NodeLabel: zoneLabelKey},
						{NodeLabel: rackLabelKey},
					},
				},
			}
			node1 := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "gpu-node-1",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel: gpuPoolName,
						zoneLabelKey:               "us-west-1",
						rackLabelKey:               "rack-a",
					},
				},
			}
			node2 := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "gpu-node-2",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel: gpuPoolName,
						zoneLabelKey:               "us-east-1",
						rackLabelKey:               "rack-b",
					},
				},
			}
			nodeOtherPool := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "other-pool-node",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel: "other-pool",
						zoneLabelKey:               "us-east-1",
					},
				},
			}
			nodeNoLabel := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "default-node",
				},
			}

			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
				WithObjects(nodePool, nodePoolTwin(nodePool), topology, node1, node2, nodeOtherPool, nodeNoLabel)
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)

			nodeHandler.SyncNodesForNodepool(gpuPoolName)

			var req swagger.NodesSyncRequest
			Eventually(syncRequest).WithTimeout(3 * time.Second).Should(Receive(&req))
			Expect(req.NodesForSync).To(HaveLen(4))

			syncedNames := map[string]bool{}
			for _, n := range req.NodesForSync {
				syncedNames[n.Name] = true
				if n.Name == "gpu-node-1" {
					Expect(n.NodeInfo.NetworkTopologyLabels).To(HaveLen(2))
					labelMap := map[string]string{}
					for _, l := range n.NodeInfo.NetworkTopologyLabels {
						labelMap[l.LabelKey] = l.LabelValue
					}
					Expect(labelMap[zoneLabelKey]).To(Equal("us-west-1"))
					Expect(labelMap[rackLabelKey]).To(Equal("rack-a"))
				} else if n.Name == "gpu-node-2" {
					Expect(n.NodeInfo.NetworkTopologyLabels).To(HaveLen(2))
					labelMap := map[string]string{}
					for _, l := range n.NodeInfo.NetworkTopologyLabels {
						labelMap[l.LabelKey] = l.LabelValue
					}
					Expect(labelMap[zoneLabelKey]).To(Equal("us-east-1"))
					Expect(labelMap[rackLabelKey]).To(Equal("rack-b"))
				}
			}
			Expect(syncedNames).To(HaveKey("gpu-node-1"))
			Expect(syncedNames).To(HaveKey("gpu-node-2"))
			Expect(syncedNames).To(HaveKey("other-pool-node"))
			Expect(syncedNames).To(HaveKey("default-node"))
		})

		It("should sync only unlabeled nodes for the default nodepool", func() {
			nodePool := &v1alpha1.NodePool{
				ObjectMeta: metav1.ObjectMeta{Name: "default"},
				Spec:       v1alpha1.NodePoolSpec{NetworkTopologyName: "default-topo"},
			}
			topology := &kaiv1alpha1.Topology{
				ObjectMeta: metav1.ObjectMeta{Name: "default-topo"},
				Spec: kaiv1alpha1.TopologySpec{
					Levels: []kaiv1alpha1.TopologyLevel{
						{NodeLabel: zoneLabelKey},
					},
				},
			}
			defaultNode1 := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "default-node-1",
					Labels: map[string]string{
						zoneLabelKey: "zone-a",
					},
				},
			}
			defaultNode2 := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "default-node-2",
					Labels: map[string]string{
						zoneLabelKey: "zone-b",
					},
				},
			}
			labeledNode := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "labeled-node",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel: "other-pool",
						zoneLabelKey:               "zone-c",
					},
				},
			}

			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
				WithObjects(nodePool, nodePoolTwin(nodePool), topology, defaultNode1, defaultNode2, labeledNode)
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)

			nodeHandler.SyncNodesForNodepool("default")

			var req swagger.NodesSyncRequest
			Eventually(syncRequest).WithTimeout(3 * time.Second).Should(Receive(&req))
			Expect(req.NodesForSync).To(HaveLen(3))

			syncedNames := map[string]bool{}
			for _, n := range req.NodesForSync {
				syncedNames[n.Name] = true
				if n.Name == "default-node-1" || n.Name == "default-node-2" {
					Expect(n.NodeInfo.NetworkTopologyLabels).To(HaveLen(1))
					Expect(n.NodeInfo.NetworkTopologyLabels[0].LabelKey).To(Equal(zoneLabelKey))
				}
			}
			Expect(syncedNames).To(HaveKey("default-node-1"))
			Expect(syncedNames).To(HaveKey("default-node-2"))
			Expect(syncedNames).To(HaveKey("labeled-node"))
		})

		It("should not send a sync request when no nodes match the nodepool", func() {
			nodePool := &v1alpha1.NodePool{
				ObjectMeta: metav1.ObjectMeta{Name: "empty-pool"},
				Spec:       v1alpha1.NodePoolSpec{NetworkTopologyName: "some-topo"},
			}
			topology := &kaiv1alpha1.Topology{
				ObjectMeta: metav1.ObjectMeta{Name: "some-topo"},
				Spec: kaiv1alpha1.TopologySpec{
					Levels: []kaiv1alpha1.TopologyLevel{
						{NodeLabel: zoneLabelKey},
					},
				},
			}

			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
				WithObjects(nodePool, nodePoolTwin(nodePool), topology)
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)

			nodeHandler.SyncNodesForNodepool("empty-pool")

			var req swagger.NodesSyncRequest
			Eventually(syncRequest).WithTimeout(3 * time.Second).Should(Receive(&req))
			Expect(req.NodesForSync).To(BeEmpty())
		})

		It("should sync nodes with no topology labels when topology is removed", func() {
			nodePool := &v1alpha1.NodePool{
				ObjectMeta: metav1.ObjectMeta{Name: gpuPoolName},
				Spec:       v1alpha1.NodePoolSpec{NetworkTopologyName: ""},
			}
			node := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "gpu-node-1",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel: gpuPoolName,
						zoneLabelKey:               "us-west-1",
					},
				},
			}

			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
				WithObjects(nodePool, nodePoolTwin(nodePool), node)
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)

			nodeHandler.SyncNodesForNodepool(gpuPoolName)

			var req swagger.NodesSyncRequest
			Eventually(syncRequest).WithTimeout(3 * time.Second).Should(Receive(&req))
			Expect(req.NodesForSync).To(HaveLen(1))
			Expect(req.NodesForSync[0].Name).To(Equal("gpu-node-1"))
			Expect(req.NodesForSync[0].NodeInfo.NetworkTopologyLabels).To(BeNil())
		})

		It("should use new topology labels when topology is changed", func() {
			nodePool := &v1alpha1.NodePool{
				ObjectMeta: metav1.ObjectMeta{Name: gpuPoolName},
				Spec:       v1alpha1.NodePoolSpec{NetworkTopologyName: "old-topo"},
			}
			oldTopology := &kaiv1alpha1.Topology{
				ObjectMeta: metav1.ObjectMeta{Name: "old-topo"},
				Spec: kaiv1alpha1.TopologySpec{
					Levels: []kaiv1alpha1.TopologyLevel{
						{NodeLabel: zoneLabelKey},
					},
				},
			}
			newTopology := &kaiv1alpha1.Topology{
				ObjectMeta: metav1.ObjectMeta{Name: "new-topo"},
				Spec: kaiv1alpha1.TopologySpec{
					Levels: []kaiv1alpha1.TopologyLevel{
						{NodeLabel: regionLabelKey},
						{NodeLabel: zoneLabelKey},
						{NodeLabel: rackLabelKey},
					},
				},
			}
			node := &corev1.Node{
				ObjectMeta: metav1.ObjectMeta{
					Name: "gpu-node-1",
					Labels: map[string]string{
						v1alpha1.NodePoolNameLabel: gpuPoolName,
						regionLabelKey:             "us-west",
						zoneLabelKey:               "us-west-1",
						rackLabelKey:               "rack-a",
					},
				},
			}

			fakeClientBuilder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
				WithObjects(nodePool, nodePoolTwin(nodePool), oldTopology, newTopology, node)
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(fakeClientBuilder)
			nodeHandler = handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)

			// Sync with old topology — expect 1 label (zone only)
			nodeHandler.SyncNodesForNodepool(gpuPoolName)

			var req swagger.NodesSyncRequest
			Eventually(syncRequest).WithTimeout(3 * time.Second).Should(Receive(&req))
			Expect(req.NodesForSync).To(HaveLen(1))
			Expect(req.NodesForSync[0].NodeInfo.NetworkTopologyLabels).To(HaveLen(1))
			Expect(req.NodesForSync[0].NodeInfo.NetworkTopologyLabels[0].LabelKey).To(Equal(zoneLabelKey))
			Expect(req.NodesForSync[0].NodeInfo.NetworkTopologyLabels[0].LabelValue).To(Equal("us-west-1"))

			// Update nodepool to point to new topology
			nodePool.Spec.NetworkTopologyName = "new-topo"
			err := fakeCachedClient.Update(context.Background(), nodePool)
			Expect(err).To(BeNil())

			// Mirror the change onto the kai twin, so this spec still exercises an actual
			// topology change under both values of UseKaiNodePools.
			// TODO: drop once commonconstants.UseKaiNodePools=true
			kaiNodePool := &sdkkaiv1alpha1.NodePool{}
			Expect(fakeCachedClient.Get(context.Background(),
				client.ObjectKeyFromObject(nodePool), kaiNodePool)).To(Succeed())
			kaiNodePool.Spec.PreferredNetworkTopologyName = "new-topo"
			Expect(fakeCachedClient.Update(context.Background(), kaiNodePool)).To(Succeed())

			// Sync again — expect 3 labels from new topology
			nodeHandler.SyncNodesForNodepool(gpuPoolName)

			Eventually(syncRequest).WithTimeout(3 * time.Second).Should(Receive(&req))
			Expect(req.NodesForSync).To(HaveLen(1))
			Expect(req.NodesForSync[0].NodeInfo.NetworkTopologyLabels).To(HaveLen(3))

			labelMap := map[string]string{}
			for _, l := range req.NodesForSync[0].NodeInfo.NetworkTopologyLabels {
				labelMap[l.LabelKey] = l.LabelValue
			}
			Expect(labelMap).To(Equal(map[string]string{
				regionLabelKey: "us-west",
				zoneLabelKey:   "us-west-1",
				rackLabelKey:   "rack-a",
			}))
		})
	})

})

const (
	nvidiaDraDriver = "gpu.nvidia.com"

	resourceSliceTestGpuNode      = "gpu-node-1"
	resourceSliceTestOtherGpuNode = "gpu-node-2"
	resourceSliceTestExcludedNode = "excluded-node"
)

var (
	resourceSliceServer *ghttp.Server
	resourceSlicePuts   sync.Map
)

func TestNodeControllerResyncsNodeWhenGpuSliceIsCreated(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	before := nodePuts(resourceSliceTestGpuNode)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("slice-1", nvidiaDraDriver, resourceSliceTestGpuNode)))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > before
	}, 5*time.Second, 50*time.Millisecond)
}

func TestNodeControllerResyncsNodeWhenGpuSliceIsUpdated(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	slice := buildResourceSlice("slice-1", nvidiaDraDriver, resourceSliceTestGpuNode)
	require.NoError(t, fakeCachedClient.Create(ctx, slice))
	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > 0
	}, 5*time.Second, 50*time.Millisecond)
	time.Sleep(time.Second)
	before := nodePuts(resourceSliceTestGpuNode)

	slice.Spec.Devices = append(slice.Spec.Devices, resourcev1.Device{Name: "gpu-1"})
	require.NoError(t, fakeCachedClient.Update(ctx, slice))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > before
	}, 5*time.Second, 50*time.Millisecond)
}

func TestNodeControllerResyncsNodeWhenGpuSliceIsDeleted(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	slice := buildResourceSlice("slice-1", nvidiaDraDriver, resourceSliceTestGpuNode)
	require.NoError(t, fakeCachedClient.Create(ctx, slice))
	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > 0
	}, 5*time.Second, 50*time.Millisecond)
	time.Sleep(time.Second)
	before := nodePuts(resourceSliceTestGpuNode)

	require.NoError(t, fakeCachedClient.Delete(ctx, slice))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > before
	}, 5*time.Second, 50*time.Millisecond)
}

func TestNodeControllerResyncsEveryNodeOfPerDeviceNodeSelectionSlice(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	slice := buildResourceSlice("shared", nvidiaDraDriver, resourceSliceTestGpuNode)
	slice.Spec.NodeName = nil
	slice.Spec.PerDeviceNodeSelection = ptr.To(true)
	slice.Spec.Devices = []resourcev1.Device{
		{Name: "gpu-0", NodeName: ptr.To(resourceSliceTestGpuNode)},
		{Name: "gpu-1", NodeName: ptr.To(resourceSliceTestOtherGpuNode)},
	}
	beforeFirst, beforeSecond := nodePuts(resourceSliceTestGpuNode), nodePuts(resourceSliceTestOtherGpuNode)

	require.NoError(t, fakeCachedClient.Create(ctx, slice))

	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) > beforeFirst
	}, 5*time.Second, 50*time.Millisecond)
	require.Eventually(t, func() bool {
		return nodePuts(resourceSliceTestOtherGpuNode) > beforeSecond
	}, 5*time.Second, 50*time.Millisecond)
}

func TestNodeControllerIgnoresSlicesOfOtherDraDrivers(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	before := nodePuts(resourceSliceTestGpuNode)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("other", "example.com", resourceSliceTestGpuNode)))

	require.Never(t, func() bool {
		return nodePuts(resourceSliceTestGpuNode) != before
	}, 2*time.Second, 50*time.Millisecond)
}

func TestNodeControllerIgnoresSlicesOfExcludedNodes(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)
	before := nodePuts(resourceSliceTestExcludedNode)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("excluded", nvidiaDraDriver, resourceSliceTestExcludedNode)))

	require.Never(t, func() bool {
		return nodePuts(resourceSliceTestExcludedNode) != before
	}, 2*time.Second, 50*time.Millisecond)
}

func TestNodeControllerIgnoresSlicesOfNodesThatNoLongerExist(t *testing.T) {
	ctx, fakeCachedClient := setupResourceSliceTestEnv(t)

	require.NoError(t, fakeCachedClient.Create(ctx, buildResourceSlice("gone", nvidiaDraDriver, "deleted-node")))

	time.Sleep(2 * time.Second)
	for _, request := range resourceSliceServer.ReceivedRequests() {
		require.False(t, strings.Contains(request.URL.Path, "deleted-node"))
	}
}

func TestNodeControllerStartsWithoutResourceSliceInformer(t *testing.T) {
	MockEnv(t)

	cachedClient := &noResourceSliceCachedClient{
		CachedClient: fakecachedclient.NewFakeCachedClient(fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme())),
	}
	backendClient := backendclient.NewBackendClient("", nil)
	nodeHandler := handlers.NewNodeHandler(backendClient, cachedClient, nil)

	require.NotPanics(t, func() {
		controllers.AddNodeHandlerToCache(backendClient, cachedClient, nodeHandler)
	})
}

func TestNodeControllerListsResourceSliceAsOptionalInformerType(t *testing.T) {
	require.Contains(t, cachedclient.AllSupportedTypes, cachedclient.ResourceSliceType)
}

func TestNodeControllerEventsResyncsBothOldAndNewNodeOnMove(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnUpdate(buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-1"), buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-2"))

	require.Eventually(t, func() bool {
		return recorder.resynced("gpu-node-1") && recorder.resynced("gpu-node-2")
	}, 5*time.Second, 50*time.Millisecond)
	require.False(t, recorder.resynced("gpu-node-3"))
}

func TestNodeControllerEventsResyncsNodeOnTombstoneDelete(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: buildResourceSlice("slice", nvidiaDraDriver, "gpu-node-3")})

	require.Eventually(t, func() bool {
		return recorder.resynced("gpu-node-3")
	}, 5*time.Second, 50*time.Millisecond)
}

func TestNodeControllerEventsIgnoresTombstoneOfOtherDraDriver(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: buildResourceSlice("slice", "example.com", "gpu-node-3")})

	require.Never(t, func() bool {
		return recorder.resynced("gpu-node-3")
	}, time.Second, 50*time.Millisecond)
}

func TestNodeControllerEventsIgnoresTombstoneWithNoSlice(t *testing.T) {
	informer, recorder := setupResourceSliceEventsTestEnv(t)

	informer.handler.OnDelete(clientgocache.DeletedFinalStateUnknown{Key: "slice", Obj: BuildNode("gpu-node-3")})

	require.Never(t, func() bool {
		return recorder.resynced("gpu-node-3")
	}, time.Second, 50*time.Millisecond)
}

func setupResourceSliceTestEnv(t *testing.T) (context.Context, cachedclient.CachedClient) {
	MockEnv(t)

	resourceSlicePuts = sync.Map{}
	resourceSliceServer = CreateBasicRunaiBackend()
	t.Cleanup(resourceSliceServer.Close)
	resourceSliceServer.AllowUnhandledRequests = true

	resourceSliceServer.RouteToHandler(http.MethodPost, fmt.Sprintf("/api/v1/clusters/%s/nodes/sync", ClusterIdForTests), ghttp.RespondWith(http.StatusNoContent, "ok"))
	resourceSliceServer.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/gpu-node-1", ClusterIdForTests), nodePutRecorder(&resourceSlicePuts, resourceSliceTestGpuNode))
	resourceSliceServer.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/gpu-node-2", ClusterIdForTests), nodePutRecorder(&resourceSlicePuts, resourceSliceTestOtherGpuNode))
	resourceSliceServer.RouteToHandler(http.MethodPut, fmt.Sprintf("/api/v1/clusters/%s/nodes/excluded-node", ClusterIdForTests), nodePutRecorder(&resourceSlicePuts, resourceSliceTestExcludedNode))

	builder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
		WithObjects(BuildNode(resourceSliceTestGpuNode), BuildNode(resourceSliceTestOtherGpuNode), BuildExcludedNode(resourceSliceTestExcludedNode))
	fakeCachedClient := fakecachedclient.NewFakeCachedClient(builder)

	backendClient := backendclient.NewBackendClient(resourceSliceServer.URL(), nil)
	nodeHandler := handlers.NewNodeHandler(backendClient, fakeCachedClient, nil)
	controllers.AddNodeHandlerToCache(backendClient, fakeCachedClient, nodeHandler)

	ctx, cancel := context.WithCancel(context.TODO())
	stopper := make(chan struct{})
	go backendClient.StartSendingLivenessPeriodically(stopper)
	fakeCachedClient.Start(ctx, stopper)
	t.Cleanup(func() {
		close(stopper)
		cancel()
	})
	// Let the startup sync and the informers' first events settle, so a PUT seen later is ours.
	time.Sleep(2 * time.Second)

	return ctx, fakeCachedClient
}

func setupResourceSliceEventsTestEnv(t *testing.T) (*handlerCapturingInformer, *resyncRecorder) {
	MockEnv(t)

	builder := fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).
		WithObjects(BuildNode("gpu-node-1"), BuildNode("gpu-node-2"), BuildNode("gpu-node-3"))
	informer := &handlerCapturingInformer{}

	recorder := &resyncRecorder{}
	nodeController := cachedclient.NewRateLimitedController(cachedclient.NodeRL, recorder)
	nodeController.Run()
	t.Cleanup(nodeController.ShutDown)

	cachedClient := &sliceEventsCachedClient{
		CachedClient:   fakecachedclient.NewFakeCachedClient(builder),
		informer:       informer,
		nodeController: nodeController,
	}
	backendClient := backendclient.NewBackendClient("", nil)
	nodeHandler := handlers.NewNodeHandler(backendClient, cachedClient, nil)
	controllers.AddNodeHandlerToCache(backendClient, cachedClient, nodeHandler)

	return informer, recorder
}

// A cached client of a cluster that does not serve resource.k8s.io/v1: it has no ResourceSlice informer.
type noResourceSliceCachedClient struct {
	cachedclient.CachedClient
}

func (c *noResourceSliceCachedClient) GetInformer(objectType cachedclient.SupportedType) cachedclient.CachedInformer {
	if objectType == cachedclient.ResourceSliceType {
		return nil
	}
	return c.CachedClient.GetInformer(objectType)
}

func buildResourceSlice(name, driver, nodeName string) *resourcev1.ResourceSlice {
	return &resourcev1.ResourceSlice{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: resourcev1.ResourceSliceSpec{
			Driver:   driver,
			NodeName: ptr.To(nodeName),
			Pool:     resourcev1.ResourcePool{Name: nodeName, Generation: 1, ResourceSliceCount: 1},
			Devices: []resourcev1.Device{{
				Name: "gpu-0",
				Attributes: map[resourcev1.QualifiedName]resourcev1.DeviceAttribute{
					"type": {StringValue: ptr.To("gpu")},
				},
			}},
		},
	}
}

func nodePuts(nodeName string) int {
	if count, ok := resourceSlicePuts.Load(nodeName); ok {
		return int(count.(*atomic.Int64).Load())
	}
	return 0
}

func nodePutRecorder(puts *sync.Map, nodeName string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		ghttp.RespondWith(http.StatusNoContent, "ok")(writer, request)
		count, _ := puts.LoadOrStore(nodeName, &atomic.Int64{})
		count.(*atomic.Int64).Add(1)
	}
}

// handlerCapturingInformer keeps the event handler the controller registers, so the test can send it
// events directly: an update whose old and new slice differ, and a delete that is a tombstone.
type handlerCapturingInformer struct {
	handler clientgocache.ResourceEventHandler
}

func (informer *handlerCapturingInformer) AddEventHandler(handler clientgocache.ResourceEventHandler) (clientgocache.ResourceEventHandlerRegistration, error) {
	informer.handler = handler
	return nil, nil
}

func (informer *handlerCapturingInformer) HasSynced() bool { return true }

// sliceEventsCachedClient gives the node controller the capturing informer and test rate-limited controller.
type sliceEventsCachedClient struct {
	cachedclient.CachedClient
	informer       *handlerCapturingInformer
	nodeController *cachedclient.RateLimitedController
}

func (c *sliceEventsCachedClient) GetInformer(objectType cachedclient.SupportedType) cachedclient.CachedInformer {
	if objectType == cachedclient.ResourceSliceType {
		return c.informer
	}
	return c.CachedClient.GetInformer(objectType)
}

func (c *sliceEventsCachedClient) NewRateLimitedController(_ cachedclient.RateLimiterName, _ cachedclient.Handler) *cachedclient.RateLimitedController {
	return c.nodeController
}

// resyncRecorder stands for the node handler: it records the nodes the controller asked to resync.
type resyncRecorder struct {
	nodes sync.Map
}

func (recorder *resyncRecorder) HandleUpdateItem(key client.ObjectKey) error {
	recorder.nodes.Store(key.Name, true)
	return nil
}

func (recorder *resyncRecorder) resynced(nodeName string) bool {
	_, ok := recorder.nodes.Load(nodeName)
	return ok
}
