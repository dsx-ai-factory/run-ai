/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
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
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/test/fakecachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakerunaiclient "sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func withProgress(externalWorkload *v1alpha1.ExternalWorkload, statuses ...string) *v1alpha1.ExternalWorkload {
	entries := []v1alpha1.WorkflowProgressEntry{}
	paths := []string{"a", "a(0)", "a(0).a"}
	entryTypes := []v1alpha1.WorkflowProgressEntryType{
		v1alpha1.WorkflowProgressEntryGroup,
		v1alpha1.WorkflowProgressEntryAttempt,
		v1alpha1.WorkflowProgressEntryTask,
	}
	for i, status := range statuses {
		entries = append(entries, v1alpha1.WorkflowProgressEntry{Path: paths[i], Type: entryTypes[i], Name: "a",
			Status: status})
	}
	externalWorkload.Status.WorkflowProgress = &v1alpha1.WorkflowProgress{Entries: entries}
	return externalWorkload
}

func progressWorkflow(name, workloadId string, statuses ...string) *v1alpha1.ExternalWorkload {
	externalWorkload, _, _ := BuildExternalWorkload(name, namespaceForTest, workloadId, v1alpha1.ExWRunningPhase)
	return withProgress(externalWorkload, statuses...)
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
		server          *ghttp.Server
		backendClient   *backendclient.BackendClient
		updates         chan openapi.WorkflowProgressUpdateRequest
		updateStatus    int
		syncs           chan []openapi.WorkflowProgressSyncRequest
		syncResponse    func(writer http.ResponseWriter, request *http.Request)
		progressHandler *handlers.WorkflowProgressHandler
		objects         []client.Object
	)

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
		fakeCachedClient := fakecachedclient.NewFakeCachedClient(
			fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).WithObjects(objects...))
		progressHandler = handlers.NewWorkflowProgressHandler(backendClient, fakeCachedClient)
	})

	Context("a change of a workflow", func() {
		It("sends all the entries first, and then only those that changed", func() {
			externalWorkload := progressWorkflow(workloadName1, workloadId1, "Running", "Running")

			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(server.ReceivedRequests()).To(ContainElement(HaveField("URL.Path",
				"/api/v1/workloads/"+workloadId1+"/workflow-progress")))
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)"}))

			Expect(progressHandler.HandleUpdate(withProgress(externalWorkload, "Running", "Completed", "Completed"))).
				To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0)", "a(0).a"}))

			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(updates).NotTo(Receive())
		})

		It("sends nothing for a workload that isn't a workflow", func() {
			externalWorkload, _, _ := BuildExternalWorkload(workloadName1, namespaceForTest, workloadId1, "")

			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(updates).NotTo(Receive())
		})

		It("sends all the entries again after the control plane didn't have the workflow", func() {
			externalWorkload := progressWorkflow(workloadName1, workloadId1, "Running", "Running")
			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(updates).To(Receive())

			updateStatus = http.StatusPreconditionFailed
			Expect(progressHandler.HandleUpdate(withProgress(externalWorkload, "Running", "Completed"))).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a(0)"}))

			updateStatus = http.StatusNoContent
			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)"}))
		})

		It("fails on an error, so that the change is retried", func() {
			updateStatus = http.StatusInternalServerError
			externalWorkload := progressWorkflow(workloadName1, workloadId1, "Running")

			Expect(progressHandler.HandleUpdate(externalWorkload)).NotTo(Succeed())
			Expect(updates).To(Receive())

			updateStatus = http.StatusNoContent
			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))
		})

		It("sends all the entries of a workflow that was deleted and created again", func() {
			externalWorkload := progressWorkflow(workloadName1, workloadId1, "Running")
			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(updates).To(Receive())

			progressHandler.HandleDelete(workloadId1)

			Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))
		})
	})

	Context("the periodic sync", func() {
		BeforeEach(func() {
			notWorkflow, _, _ := BuildExternalWorkload(workloadName2, namespaceForTest, workloadId2, "")
			objects = []client.Object{
				progressWorkflow(workloadName1, workloadId1, "Running", "Running"),
				notWorkflow,
				progressWorkflow(trainName1, trainId1, "Completed"),
			}
		})

		It("sends the whole progress of each workflow, and then a change sends only what changed", func() {
			progressHandler.Sync()

			var synced []openapi.WorkflowProgressSyncRequest
			Expect(syncs).To(Receive(&synced))
			Expect(synced).To(ConsistOf(
				And(HaveField("WorkloadId", workloadId1), HaveField("Entries", HaveLen(2))),
				And(HaveField("WorkloadId", trainId1), HaveField("Entries", HaveLen(1))),
			))

			Expect(progressHandler.HandleUpdate(progressWorkflow(workloadName1, workloadId1, "Running", "Running"))).
				To(Succeed())
			Expect(updates).NotTo(Receive())
		})

		It("resets the hashes of the workflows that the control plane didn't sync", func() {
			syncResponse = ghttp.RespondWithJSONEncoded(http.StatusMultiStatus, openapi.WorkflowProgressSyncResponse{
				SuccessfullySyncedWorkloads: []string{workloadId1},
				FailedWorkloads:             []string{trainId1},
			})

			progressHandler.Sync()
			Expect(syncs).To(Receive())

			Expect(progressHandler.HandleUpdate(progressWorkflow(workloadName1, workloadId1, "Running", "Running"))).
				To(Succeed())
			Expect(updates).NotTo(Receive())
			Expect(progressHandler.HandleUpdate(progressWorkflow(trainName1, trainId1, "Completed"))).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))
		})

		It("resets the hashes of all the workflows when its request fails", func() {
			workflows := []*v1alpha1.ExternalWorkload{
				progressWorkflow(workloadName1, workloadId1, "Running", "Running"),
				progressWorkflow(trainName1, trainId1, "Completed"),
			}
			for _, externalWorkload := range workflows {
				Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())
				Expect(updates).To(Receive())
			}
			syncResponse = ghttp.RespondWith(http.StatusInternalServerError, nil)

			progressHandler.Sync()
			Expect(syncs).To(Receive())

			Expect(progressHandler.HandleUpdate(workflows[0])).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)"}))
			Expect(progressHandler.HandleUpdate(workflows[1])).To(Succeed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))
		})

		It("sends a change during its request only after the request, so that the request doesn't overwrite it", func() {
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
				updated <- progressHandler.HandleUpdate(progressWorkflow(workloadName1, workloadId1, "Completed",
					"Completed"))
			}()
			Consistently(updates, "200ms").ShouldNot(Receive())

			releaseOnce()
			Eventually(synced).Should(BeClosed())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a", "a(0)"}))
			Expect(<-updated).To(Succeed())
		})

		When("the workflows' progress is too large for a single request", func() {
			BeforeEach(func() {
				for _, externalWorkload := range objects {
					if progress := externalWorkload.(*v1alpha1.ExternalWorkload).Status.WorkflowProgress; progress != nil {
						progress.Entries[0].Message = strings.Repeat("x", 600_000)
					}
				}
			})

			It("sends them in several requests", func() {
				progressHandler.Sync()

				Expect(syncs).To(Receive(HaveLen(1)))
				Expect(syncs).To(Receive(HaveLen(1)))
				Expect(syncs).NotTo(Receive())
			})
		})
	})

	Context("an update of an ExternalWorkload", func() {
		var upserts chan string

		BeforeEach(func() {
			upserts = make(chan string, 10)
			server.RouteToHandler(http.MethodPut, regexp.MustCompile(`^/api/v1/workloads/[^/]+$`),
				func(writer http.ResponseWriter, request *http.Request) {
					upserts <- request.URL.Path
					ghttp.RespondWith(http.StatusOK, "ok")(writer, request)
				})
			objects = []client.Object{
				BuildNamespace(namespaceForTest, map[string]string{constants.RunaiQueueLabel: projectForTest}),
				BuildProjectWithDepId(projectForTest, projectIdStr1, namespaceForTest, depId),
				BuildKaiProjectWithDepId(projectForTest, projectIdStr1, namespaceForTest, depId),
				progressWorkflow(workloadName1, workloadId1, "Running"),
			}
		})

		It("upserts the workload and then sends its progress", func() {
			fakeCachedClient := fakecachedclient.NewFakeCachedClient(
				fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()).WithObjects(objects...))
			podHandler := handlers.NewPodHandler(backendClient, fakeCachedClient)
			podRateLimiter := fakeCachedClient.NewRateLimitedController(cachedclient.PodRL, podHandler)
			workloadHandler := handlers.NewWorkloadHandler(backendClient, fakeCachedClient, podHandler, podRateLimiter)
			externalWorkloadHandler := handlers.NewExternalWorkloadHandler(workloadHandler)

			Expect(externalWorkloadHandler.HandleUpdateItem(
				types.NamespacedName{Name: workloadName1, Namespace: namespaceForTest})).To(Succeed())

			Expect(upserts).To(Receive())
			Expect(entryPaths((<-updates).Entries)).To(Equal([]string{"a"}))
		})
	})
})

var _ = Describe("WorkflowProgressHandler requests", func() {
	It("carries the optional fields only when they are set", func() {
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
		fakeCachedClient := fakecachedclient.NewFakeCachedClient(
			fakerunaiclient.NewClientBuilder().WithScheme(GetTestScheme()))
		progressHandler := handlers.NewWorkflowProgressHandler(backendclient.NewBackendClient(server.URL(), nil),
			fakeCachedClient)
		externalWorkload := progressWorkflow(workloadName1, workloadId1)
		externalWorkload.Status.WorkflowProgress.Entries = []v1alpha1.WorkflowProgressEntry{
			{Path: "a", Type: v1alpha1.WorkflowProgressEntryGroup, Name: "a", Status: "Running"},
			{Path: "a(0).a", Type: v1alpha1.WorkflowProgressEntryTask, Name: "a", ParentPath: "a(0)", Status: "Failed",
				PodUID: "pod-uid", NodeName: "node-a", ExitCode: ptr.To(int32(0)), Action: "FAIL"},
		}

		Expect(progressHandler.HandleUpdate(externalWorkload)).To(Succeed())

		Expect(received).To(MatchJSON(`{"entries": [
			{"path": "a", "type": "group", "name": "a", "status": "Running"},
			{"path": "a(0).a", "type": "task", "name": "a", "parentPath": "a(0)", "status": "Failed", "podId": "pod-uid",
				"nodeName": "node-a", "exitCode": 0, "action": "FAIL"}
		]}`))
	})
})
