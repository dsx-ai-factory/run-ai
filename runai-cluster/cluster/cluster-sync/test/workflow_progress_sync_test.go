/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"

	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/handlers"
	workflow "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/thirdpartyapi/argo/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// progressWorkflow is a Run:ai workflow of a single group "a", with a retry strategy, whose single task "a" runs in its
// first attempt. Its progress has the group's entry "a", with the group's phase, and the entries of the attempt
// "a(0)" and of its task "a(0).a", which have the attempt's phase.
func progressWorkflow(name, workloadId string, groupPhase, attemptPhase workflow.NodePhase) *workflow.Workflow {
	return &workflow.Workflow{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   namespaceForTest,
			UID:         types.UID(name + "-uid"),
			Labels:      map[string]string{commonconstants.ConvertedFromNativeLabel: "true"},
			Annotations: map[string]string{commonconstants.ControlPlaneWorkloadIdAnnotationForWorkload: workloadId},
		},
		Spec: workflow.WorkflowSpec{
			Entrypoint: "main",
			Templates: []workflow.Template{
				{Name: "main", DAG: &workflow.DAGTemplate{Tasks: []workflow.DAGTask{{Name: "a", Template: "task-a"}}}},
				{Name: "task-a", Metadata: workflow.Metadata{Labels: map[string]string{
					constants.WorkflowGroupLabelKey: "a",
					constants.WorkflowTaskLabelKey:  "a",
				}}},
			},
		},
		Status: workflow.WorkflowStatus{Nodes: workflow.Nodes{
			"a": {Name: name + ".a", Type: workflow.NodeTypeRetry, Phase: groupPhase, Children: []string{"a-0"}},
			"a-0": {Name: name + ".a(0)", Type: workflow.NodeTypePod, Phase: attemptPhase,
				TemplateName: "task-a"},
		}},
	}
}

func notRunaiWorkflow(name string) *workflow.Workflow {
	argoWorkflow := progressWorkflow(name, workloadId2, workflow.NodeRunning, workflow.NodeRunning)
	argoWorkflow.Labels = nil
	return argoWorkflow
}

func entryPaths(entries []openapi.WorkflowProgressEntry) []string {
	paths := []string{}
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

var _ = Describe("WorkflowProgressHandler", func() {
	updatePath := regexp.MustCompile(`^/api/v1/workloads/[^/]+/workflow-progress$`)
	const syncPath = "/api/v1/workflows/progress-sync"

	var (
		server           *ghttp.Server
		backendClient    *backendclient.BackendClient
		updates          chan openapi.WorkflowProgressUpdateRequest
		updateStatus     int
		syncs            chan []openapi.WorkflowProgressSyncRequest
		syncResponse     func(writer http.ResponseWriter, request *http.Request)
		fakeCachedClient cachedclient.CachedClient
		progressHandler  *handlers.WorkflowProgressHandler
		objects          []client.Object
	)

	// setWorkflow has the Workflow changed in the cache.
	setWorkflow := func(argoWorkflow *workflow.Workflow) {
		existing := &workflow.Workflow{}
		Expect(fakeCachedClient.Get(context.Background(), client.ObjectKeyFromObject(argoWorkflow), existing)).
			To(Succeed())
		existing.Status = argoWorkflow.Status
		Expect(fakeCachedClient.Update(context.Background(), existing)).To(Succeed())
	}
	handleUpdate := func(name string) error {
		return progressHandler.HandleUpdateItem(client.ObjectKey{Namespace: namespaceForTest, Name: name})
	}

	BeforeEach(func() {
		updates = make(chan openapi.WorkflowProgressUpdateRequest, 10)
		syncs = make(chan []openapi.WorkflowProgressSyncRequest, 10)
		updateStatus = http.StatusNoContent
		syncResponse = ghttp.RespondWith(http.StatusNoContent, nil)
		objects = nil

		server = CreateBasicRunaiBackend()
		DeferCleanup(server.Close)
		server.AllowUnhandledRequests = true
		server.RouteToHandler(http.MethodPatch, updatePath, func(writer http.ResponseWriter, request *http.Request) {
			body := openapi.WorkflowProgressUpdateRequest{}
			Expect(json.NewDecoder(request.Body).Decode(&body)).To(Succeed())
			updates <- body
			ghttp.RespondWith(updateStatus, nil)(writer, request)
		})
		server.RouteToHandler(http.MethodPost, syncPath, func(writer http.ResponseWriter, request *http.Request) {
			body := []openapi.WorkflowProgressSyncRequest{}
			Expect(json.NewDecoder(request.Body).Decode(&body)).To(Succeed())
			syncs <- body
			syncResponse(writer, request)
		})
		backendClient = backendclient.NewBackendClient(server.URL(), nil)
	})

	JustBeforeEach(func() {
		fakeCachedClient = fakecachedclient.NewFakeCachedClient(
			fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).WithObjects(objects...))
		progressHandler = handlers.NewWorkflowProgressHandler(backendClient, fakeCachedClient)
	})

	Context("a change of a workflow", func() {
		BeforeEach(func() {
			objects = []client.Object{
				progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeRunning),
				notRunaiWorkflow(workloadName2),
			}
		})

		It("sends all the entries first, and then only those that changed", func() {
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(server.ReceivedRequests()).To(ContainElement(HaveField("URL.Path",
				"/api/v1/workloads/"+workloadId1+"/workflow-progress")))
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))

			setWorkflow(progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeSucceeded))
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0)", "a(0).a"}))

			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(updates).NotTo(Receive())
		})

		It("sends nothing for a Workflow that isn't of a Run:ai workflow", func() {
			Expect(handleUpdate(workloadName2)).To(Succeed())
			Expect(updates).NotTo(Receive())
		})

		It("sends all the entries again after the control plane didn't have the workflow", func() {
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(updates).To(Receive())

			updateStatus = http.StatusPreconditionFailed
			setWorkflow(progressWorkflow(workloadName1, workloadId1, workflow.NodeSucceeded, workflow.NodeRunning))
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))

			updateStatus = http.StatusNoContent
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
		})

		It("fails on an error, so that the change is retried", func() {
			updateStatus = http.StatusInternalServerError

			Expect(handleUpdate(workloadName1)).NotTo(Succeed())
			Expect(updates).To(Receive())

			updateStatus = http.StatusNoContent
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
		})

		It("sends all the entries of a workflow that was deleted and created again", func() {
			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(updates).To(Receive())

			progressHandler.HandleDelete(progressWorkflow(workloadName1, workloadId1, "", ""))

			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
		})

		When("the changed entries are too large for a single request", func() {
			BeforeEach(func() {
				large := progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeRunning)
				for id, node := range large.Status.Nodes {
					node.Message = strings.Repeat("x", 600_000)
					large.Status.Nodes[id] = node
				}
				objects[0] = large
			})

			It("sends them in several requests, and again those of the request that failed and after it", func() {
				failed := false
				server.RouteToHandler(http.MethodPatch, updatePath, func(writer http.ResponseWriter, request *http.Request) {
					body := openapi.WorkflowProgressUpdateRequest{}
					Expect(json.NewDecoder(request.Body).Decode(&body)).To(Succeed())
					updates <- body
					if !failed && body.Entries[0].Path == "a(0)" {
						failed = true
						ghttp.RespondWith(http.StatusInternalServerError, nil)(writer, request)
						return
					}
					ghttp.RespondWith(http.StatusNoContent, nil)(writer, request)
				})

				Expect(handleUpdate(workloadName1)).NotTo(Succeed())
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0)"}))
				Expect(updates).NotTo(Receive())

				Expect(handleUpdate(workloadName1)).To(Succeed())
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0)"}))
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0).a"}))
				Expect(updates).NotTo(Receive())
			})
		})

		When("the ingress rejects a request as too large", func() {
			BeforeEach(func() {
				// the entries fit in a request under the initial limit, but not once it's lowered
				large := progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeRunning)
				for id, node := range large.Status.Nodes {
					node.Message = strings.Repeat("x", 300_000)
					large.Status.Nodes[id] = node
				}
				objects[0] = large
			})

			It("sends smaller requests", func() {
				updateStatus = http.StatusRequestEntityTooLarge
				Expect(handleUpdate(workloadName1)).NotTo(Succeed())
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))

				updateStatus = http.StatusNoContent
				Expect(handleUpdate(workloadName1)).To(Succeed())
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)"}))
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0).a"}))
				Expect(updates).NotTo(Receive())
			})
		})

		When("the ingress keeps rejecting the requests as too large", func() {
			BeforeEach(func() {
				// two of the entries fit under the lowest limit, and a lower one would send each alone
				large := progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeRunning)
				for id, node := range large.Status.Nodes {
					node.Message = strings.Repeat("x", 40_000)
					large.Status.Nodes[id] = node
				}
				objects[0] = large
			})

			It("doesn't lower the limit below the lowest limit", func() {
				updateStatus = http.StatusRequestEntityTooLarge
				for range 15 {
					Expect(handleUpdate(workloadName1)).NotTo(Succeed())
					Expect(updates).To(Receive())
				}

				updateStatus = http.StatusNoContent
				Expect(handleUpdate(workloadName1)).To(Succeed())
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)"}))
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0).a"}))
				Expect(updates).NotTo(Receive())
			})
		})
	})

	Context("the periodic sync", func() {
		BeforeEach(func() {
			objects = []client.Object{
				progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeRunning),
				notRunaiWorkflow(workloadName2),
				progressWorkflow(trainName1, trainId1, workflow.NodeSucceeded, workflow.NodeSucceeded),
			}
		})

		It("sends the whole progress of each workflow, and then a change sends only what changed", func() {
			progressHandler.Sync()

			var synced []openapi.WorkflowProgressSyncRequest
			Expect(syncs).To(Receive(&synced))
			Expect(synced).To(ConsistOf(
				And(HaveField("WorkloadId", workloadId1), HaveField("Entries", HaveLen(3))),
				And(HaveField("WorkloadId", trainId1), HaveField("Entries", HaveLen(3))),
			))

			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(updates).NotTo(Receive())
		})

		It("resets the hashes of the workflows that the control plane didn't sync", func() {
			syncResponse = ghttp.RespondWithJSONEncoded(http.StatusMultiStatus, openapi.WorkflowProgressSyncResponse{
				SuccessfullySyncedWorkloads: []string{workloadId1},
				FailedWorkloads:             []string{trainId1},
			})

			progressHandler.Sync()
			Expect(syncs).To(Receive())

			Expect(handleUpdate(workloadName1)).To(Succeed())
			Expect(updates).NotTo(Receive())
			Expect(handleUpdate(trainName1)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
		})

		It("resets the hashes of all the workflows when its request fails", func() {
			for _, name := range []string{workloadName1, trainName1} {
				Expect(handleUpdate(name)).To(Succeed())
				Expect(updates).To(Receive())
			}
			syncResponse = ghttp.RespondWith(http.StatusInternalServerError, nil)

			progressHandler.Sync()
			Expect(syncs).To(Receive())

			for _, name := range []string{workloadName1, trainName1} {
				Expect(handleUpdate(name)).To(Succeed())
				Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
			}
		})

		It("sends a change during its request only after the request, and reads its progress after it", func() {
			release := make(chan struct{})
			releaseOnce := sync.OnceFunc(func() { close(release) })
			DeferCleanup(releaseOnce)
			syncResponse = func(writer http.ResponseWriter, request *http.Request) {
				<-release
				ghttp.RespondWith(http.StatusNoContent, nil)(writer, request)
			}
			synced := make(chan struct{})
			go func() {
				defer GinkgoRecover()
				progressHandler.Sync()
				close(synced)
			}()
			Eventually(syncs).Should(Receive())

			updated := make(chan error, 1)
			go func() {
				updated <- handleUpdate(workloadName1)
			}()
			Consistently(updates, "200ms").ShouldNot(Receive())
			// the Workflow changes while the change waits for the sync's request
			setWorkflow(progressWorkflow(workloadName1, workloadId1, workflow.NodeSucceeded, workflow.NodeSucceeded))

			releaseOnce()
			Eventually(synced).Should(BeClosed())
			var update openapi.WorkflowProgressUpdateRequest
			Eventually(updates).Should(Receive(&update))
			Expect(entryPaths(update.Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
			Expect(<-updated).To(Succeed())
		})

		It("skips a Workflow that was created again under the same name after the list", func() {
			release := make(chan struct{})
			releaseOnce := sync.OnceFunc(func() { close(release) })
			DeferCleanup(releaseOnce)
			server.RouteToHandler(http.MethodPatch, updatePath, func(writer http.ResponseWriter, request *http.Request) {
				body := openapi.WorkflowProgressUpdateRequest{}
				Expect(json.NewDecoder(request.Body).Decode(&body)).To(Succeed())
				updates <- body
				<-release
				ghttp.RespondWith(http.StatusNoContent, nil)(writer, request)
			})
			// the change holds the workflow's hashes until its request ends, so the sync waits for them after the list
			updated := make(chan error, 1)
			go func() {
				updated <- handleUpdate(workloadName1)
			}()
			Eventually(updates).Should(Receive())
			synced := make(chan struct{})
			go func() {
				defer GinkgoRecover()
				progressHandler.Sync()
				close(synced)
			}()
			Consistently(syncs, "200ms").ShouldNot(Receive())

			replaced := objects[0].(*workflow.Workflow)
			Expect(fakeCachedClient.Delete(context.Background(), replaced)).To(Succeed())
			Expect(fakeCachedClient.Create(context.Background(),
				progressWorkflow(workloadName1, workloadId2, workflow.NodeRunning, workflow.NodeRunning))).To(Succeed())

			releaseOnce()
			Expect(<-updated).To(Succeed())
			Eventually(synced).Should(BeClosed())
			Expect(syncs).To(Receive(ConsistOf(HaveField("WorkloadId", trainId1))))
		})

		When("the workflows' progress is too large for a single request", func() {
			BeforeEach(func() {
				for _, object := range objects {
					argoWorkflow := object.(*workflow.Workflow)
					node := argoWorkflow.Status.Nodes["a"]
					node.Message = strings.Repeat("x", 600_000)
					argoWorkflow.Status.Nodes["a"] = node
				}
			})

			It("sends them in several requests", func() {
				progressHandler.Sync()

				Expect(syncs).To(Receive(HaveLen(1)))
				Expect(syncs).To(Receive(HaveLen(1)))
				Expect(syncs).NotTo(Receive())
			})
		})

		When("the ingress rejects its request as too large", func() {
			BeforeEach(func() {
				// the workflows fit in a request under the initial limit, but not once it's lowered
				for _, object := range objects {
					argoWorkflow := object.(*workflow.Workflow)
					node := argoWorkflow.Status.Nodes["a"]
					node.Message = strings.Repeat("x", 450_000)
					argoWorkflow.Status.Nodes["a"] = node
				}
			})

			It("sends smaller requests", func() {
				syncResponse = ghttp.RespondWith(http.StatusRequestEntityTooLarge, nil)
				progressHandler.Sync()
				Expect(syncs).To(Receive(HaveLen(2)))

				syncResponse = ghttp.RespondWith(http.StatusNoContent, nil)
				progressHandler.Sync()
				Expect(syncs).To(Receive(HaveLen(1)))
				Expect(syncs).To(Receive(HaveLen(1)))
				Expect(syncs).NotTo(Receive())
			})
		})

		When("a workflow's progress is too large for a request", func() {
			BeforeEach(func() {
				large := objects[0].(*workflow.Workflow)
				for id, node := range large.Status.Nodes {
					node.Message = strings.Repeat("x", 600_000)
					large.Status.Nodes[id] = node
				}
			})

			It("sends all its entries in update requests, and syncs the others", func() {
				// the second sync sends the entries again, since the control plane may have lost them since the first
				for range 2 {
					progressHandler.Sync()

					for _, path := range []string{"a", "a(0)", "a(0).a"} {
						var update openapi.WorkflowProgressUpdateRequest
						Expect(updates).To(Receive(&update))
						Expect(entryPaths(update.Entries)).To(Equal([]string{path}))
					}
					Expect(syncs).To(Receive(ConsistOf(HaveField("WorkloadId", trainId1))))
				}
			})
		})
	})

	Context("an update of a workflow's ExternalWorkload", func() {
		var upserts chan string

		BeforeEach(func() {
			upserts = make(chan string, 10)
			server.RouteToHandler(http.MethodPut, regexp.MustCompile(`^/api/v1/workloads/[^/]+$`),
				func(writer http.ResponseWriter, request *http.Request) {
					upserts <- request.URL.Path
					ghttp.RespondWith(http.StatusOK, "ok")(writer, request)
				})
			externalWorkload, _, _ := BuildExternalWorkload(workloadName1, namespaceForTest, workloadId1,
				"")
			externalWorkload.Spec.Group = workflow.GroupVersion.Group
			externalWorkload.Spec.OriginalWorkloadKind = workflow.WorkflowKind
			externalWorkload.Spec.OriginalWorkloadName = workloadName1
			objects = []client.Object{
				BuildNamespace(namespaceForTest, map[string]string{constants.RunaiQueueLabel: projectForTest}),
				BuildProjectWithDepId(projectForTest, projectIdStr1, namespaceForTest, depId),
				BuildKaiProjectWithDepId(projectForTest, projectIdStr1, namespaceForTest, depId),
				externalWorkload,
				progressWorkflow(workloadName1, workloadId1, workflow.NodeRunning, workflow.NodeRunning),
			}
		})

		It("upserts the workload and then sends the workflow's progress", func() {
			podHandler := handlers.NewPodHandler(backendClient, fakeCachedClient)
			podRateLimiter := fakeCachedClient.NewRateLimitedController(cachedclient.PodRL, podHandler)
			workloadHandler := handlers.NewWorkloadHandler(backendClient, fakeCachedClient, podHandler, podRateLimiter)
			progressRateLimiter := fakeCachedClient.NewRateLimitedController(cachedclient.WorkflowProgressRL,
				progressHandler)
			progressRateLimiter.Run()
			DeferCleanup(progressRateLimiter.ShutDown)
			workloadHandler.SetWorkflowProgressHandler(progressHandler, progressRateLimiter)
			externalWorkloadHandler := handlers.NewExternalWorkloadHandler(workloadHandler)

			Expect(externalWorkloadHandler.HandleUpdateItem(
				types.NamespacedName{Name: workloadName1, Namespace: namespaceForTest})).To(Succeed())

			Expect(upserts).To(Receive())
			var update openapi.WorkflowProgressUpdateRequest
			Eventually(updates).Should(Receive(&update))
			Expect(entryPaths(update.Entries)).To(Equal([]string{"a", "a(0)", "a(0).a"}))
		})
	})
})

var _ = Describe("WorkflowProgressHandler requests", func() {
	It("carry the optional fields only when they are set", func() {
		var received []byte
		var receivedOnce sync.Once
		server := CreateBasicRunaiBackend()
		DeferCleanup(server.Close)
		server.RouteToHandler(http.MethodPatch, regexp.MustCompile(`/workflow-progress$`),
			func(writer http.ResponseWriter, request *http.Request) {
				receivedOnce.Do(func() {
					var err error
					received, err = io.ReadAll(request.Body)
					Expect(err).NotTo(HaveOccurred())
				})
				ghttp.RespondWith(http.StatusNoContent, nil)(writer, request)
			})
		// a group without a retry strategy, whose node is also its attempt and its task
		argoWorkflow := progressWorkflow(workloadName1, workloadId1, "", "")
		argoWorkflow.Status.Nodes = workflow.Nodes{
			"a": {Name: workloadName1 + ".a", Type: workflow.NodeTypePod, Phase: workflow.NodeFailed,
				TemplateName: "task-a", HostNodeName: "node-a", Outputs: &workflow.Outputs{ExitCode: ptr.To("0")}},
		}
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Name:        "pod-a",
			Namespace:   namespaceForTest,
			UID:         "pod-uid",
			Labels:      map[string]string{constants.ArgoWorkflowLabelKey: workloadName1},
			Annotations: map[string]string{constants.ArgoNodeIdAnnotationKey: "a"},
		}}
		fakeCachedClient := fakecachedclient.NewFakeCachedClient(
			fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).WithObjects(argoWorkflow, pod))
		progressHandler := handlers.NewWorkflowProgressHandler(backendclient.NewBackendClient(server.URL(), nil),
			fakeCachedClient)

		Expect(progressHandler.HandleUpdateItem(client.ObjectKeyFromObject(argoWorkflow))).To(Succeed())

		Expect(received).To(MatchJSON(`{"entries": [
			{"path": "a", "type": "group", "name": "a", "status": "Failed"},
			{"path": "a(0)", "type": "attempt", "name": "a", "parentPath": "a", "attempt": 1, "status": "Failed"},
			{"path": "a(0).a", "type": "task", "name": "a", "parentPath": "a(0)", "status": "Failed",
				"podId": "pod-uid", "nodeName": "node-a", "exitCode": 0, "action": "FAIL"}
		]}`))
	})
})
