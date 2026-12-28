/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

// calling the import here to ensure that the helper init takes place before anything else
// see inside the helper package for more info
import (
	_ "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/tests/helper"

	"context"
	"errors"
	"time"

	assetsClient "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client"
	assetsApi "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client/generated"
	runaiBackendClient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/config"
	configmaps "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/config-maps"
	v2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v2"
	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	kaiorg "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// scriptedDatasourceSync is an assets service client that answers every
// data source sync request with the same response and records the cursor
// the agent asked from.
type scriptedDatasourceSync struct {
	assetsClient.IAssetsExternalClient
	resp      *assetsApi.DatasourceUpdatesResp
	fromCalls []int64
}

func (s *scriptedDatasourceSync) DatasourceSyncUpdates(_ context.Context, _ string, fromUpdate int64, _ assetsApi.ClusterSyncReport) (*assetsApi.DatasourceUpdatesResp, *assetsApi.Error) {
	s.fromCalls = append(s.fromCalls, fromUpdate)
	return s.resp, nil
}

func persistedDatasourcesSyncCounter(reader client.Reader) int64 {
	GinkgoHelper()
	agentConfig, err := configmaps.GetAgentConfig(reader)
	Expect(err).NotTo(HaveOccurred())
	return agentConfig.DatasourcesSyncCounter
}

// unreadableProjectsReader is a client.Reader whose List always fails, as
// when the informer cache cannot list KAI projects.
type unreadableProjectsReader struct {
	client.Reader
}

func (unreadableProjectsReader) List(context.Context, client.ObjectList, ...client.ListOption) error {
	return errors.New("projects cannot be listed")
}

// kaiProjectObj builds a KAI project with the given project ID label and
// resolved namespace (empty while the namespace is not created yet).
func kaiProjectObj(name, id, namespace string) *kaiorg.Project {
	return &kaiorg.Project{
		ObjectMeta: metav1.ObjectMeta{
			Name:   name,
			Labels: map[string]string{v2.ProjectIdLabel: id},
		},
		Status: kaiorg.ProjectStatus{Namespace: namespace},
	}
}

// projectScopedAsset builds a project-scoped asset update for projectID.
func projectScopedAsset(id string, updateCount int64, projectID int32) AssetsFromBackend {
	return AssetsFromBackend{
		Meta: assetsApi.AssetMetaForSync{
			Id:        id,
			Name:      id,
			Kind:      assetsApi.ASSETKIND_PVC,
			Scope:     assetsApi.SCOPE_PROJECT,
			ProjectId: *assetsApi.NewNullableInt32(&projectID),
		},
		UpdateCount: updateCount,
	}
}

func assetIds(updates []AssetsFromBackend) []string {
	ids := make([]string, 0, len(updates))
	for _, update := range updates {
		ids = append(ids, update.Meta.Id)
	}
	return ids
}

var _ = Describe("Project namespace hold of the asset sync cursor", func() {
	Describe("assetsWaitingForProjectNamespace", func() {
		It("returns the project-scoped updates whose project namespace is not resolved yet", func() {
			handler := &AssetsHandler{
				CommonHandler: &CommonHandler{cachedClient: fakeClientWithObjects(
					kaiProjectObj("team-a", "1", "runai-team-a"),
					kaiProjectObj("team-b", "2", ""),
				)},
				assetGroup: AssetGroupDatasources,
			}

			deleted := projectScopedAsset("deleted-in-team-b", 5, 2)
			deleted.IsDeleted = true

			tenantScoped := AssetsFromBackend{
				Meta:        assetsApi.AssetMetaForSync{Id: "tenant-scoped", Name: "tenant-scoped", Scope: assetsApi.SCOPE_TENANT},
				UpdateCount: 6,
			}

			noProjectId := AssetsFromBackend{
				Meta:        assetsApi.AssetMetaForSync{Id: "no-project-id", Name: "no-project-id", Scope: assetsApi.SCOPE_PROJECT},
				UpdateCount: 7,
			}

			updates := []AssetsFromBackend{
				projectScopedAsset("in-team-a", 1, 1),
				projectScopedAsset("in-team-b", 2, 2),
				projectScopedAsset("in-project-not-synced-yet", 3, 3),
				deleted,
				tenantScoped,
				noProjectId,
			}

			Expect(assetIds(handler.assetsWaitingForProjectNamespace(updates))).To(
				Equal([]string{"in-team-b", "in-project-not-synced-yet"}))
		})

		It("does not wait for private credentials, which are stored in the default namespace", func() {
			handler := &AssetsHandler{
				CommonHandler: &CommonHandler{cachedClient: fakeClientWithObjects(kaiProjectObj("team-b", "2", ""))},
				assetGroup:    AssetGroupCredentials,
			}

			privateCredential := projectScopedAsset("private-in-team-b", 1, 2)
			privateCredential.Meta.Kind = assetsApi.ASSETKIND_PASSWORD
			privateCredential.Meta.Private = *assetsApi.NewNullableBool(ptr.To(true))

			sharedCredential := projectScopedAsset("shared-in-team-b", 2, 2)
			sharedCredential.Meta.Kind = assetsApi.ASSETKIND_PASSWORD

			Expect(assetIds(handler.assetsWaitingForProjectNamespace([]AssetsFromBackend{privateCredential, sharedCredential}))).To(
				Equal([]string{"shared-in-team-b"}))
		})

		It("returns nothing when the projects cannot be listed, so the cursor policy is unchanged", func() {
			handler := &AssetsHandler{
				CommonHandler: &CommonHandler{cachedClient: unreadableProjectsReader{}},
				assetGroup:    AssetGroupDatasources,
			}

			Expect(handler.assetsWaitingForProjectNamespace([]AssetsFromBackend{
				projectScopedAsset("in-team-b", 2, 2),
			})).To(BeEmpty())
		})
	})

	Describe("cursorAfterBatch", func() {
		const highestUpdate = int64(100)
		var (
			hold projectNamespaceHold
			t0   time.Time
		)

		BeforeEach(func() {
			hold = projectNamespaceHold{}
			t0 = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
		})

		It("moves to the highest update of the batch when no update waits", func() {
			cursor, holding := hold.cursorAfterBatch(highestUpdate, nil, t0)

			Expect(cursor).To(Equal(highestUpdate))
			Expect(holding).To(BeFalse())
		})

		It("stops right before the lowest waiting update, so the next poll fetches it again", func() {
			waiting := []AssetsFromBackend{projectScopedAsset("b", 57, 2), projectScopedAsset("a", 42, 3)}

			cursor, holding := hold.cursorAfterBatch(highestUpdate, waiting, t0)

			Expect(cursor).To(Equal(int64(41)))
			Expect(holding).To(BeTrue())
		})

		It("moves on once the namespace is resolved, and starts a new window if the asset waits again", func() {
			waiting := []AssetsFromBackend{projectScopedAsset("a", 42, 3)}

			_, holding := hold.cursorAfterBatch(highestUpdate, waiting, t0)
			Expect(holding).To(BeTrue())

			cursor, holding := hold.cursorAfterBatch(highestUpdate, nil, t0.Add(10*time.Second))
			Expect(cursor).To(Equal(highestUpdate))
			Expect(holding).To(BeFalse())

			cursor, holding = hold.cursorAfterBatch(highestUpdate, waiting, t0.Add(maxProjectNamespaceHold+time.Second))
			Expect(cursor).To(Equal(int64(41)))
			Expect(holding).To(BeTrue())
		})

		It("gives up on an update that waited for maxProjectNamespaceHold and keeps holding for newer ones", func() {
			old := projectScopedAsset("old", 42, 3)
			recent := projectScopedAsset("recent", 57, 4)

			_, holding := hold.cursorAfterBatch(highestUpdate, []AssetsFromBackend{old}, t0)
			Expect(holding).To(BeTrue())

			later := t0.Add(maxProjectNamespaceHold - time.Second)
			cursor, holding := hold.cursorAfterBatch(highestUpdate, []AssetsFromBackend{old, recent}, later)
			Expect(cursor).To(Equal(int64(41)))
			Expect(holding).To(BeTrue())

			cursor, holding = hold.cursorAfterBatch(highestUpdate, []AssetsFromBackend{old, recent}, t0.Add(maxProjectNamespaceHold))
			Expect(cursor).To(Equal(int64(56)))
			Expect(holding).To(BeTrue())

			cursor, holding = hold.cursorAfterBatch(highestUpdate, []AssetsFromBackend{old}, t0.Add(maxProjectNamespaceHold))
			Expect(cursor).To(Equal(highestUpdate))
			Expect(holding).To(BeFalse())
		})
	})

	Describe("Handle", func() {
		It("keeps the sync counter before a PVC whose project namespace is missing, and creates the PVC once it exists", func() {
			_ = rcpconfig.Set(&config.AgentConfig{ClusterUuid: "test-cluster-uuid"})
			DeferCleanup(func() {
				syncReportPerAssetType.Delete(AssetGroupDatasources)
			})

			scheme := runtime.NewScheme()
			Expect(corev1.AddToScheme(scheme)).To(Succeed())
			Expect(kaiorg.AddToScheme(scheme)).To(Succeed())
			project := kaiProjectObj("team-b", "2", "")
			k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(project).Build()
			_, err := configmaps.CreateAgentConfigMap(k8sClient)
			Expect(err).NotTo(HaveOccurred())

			// a PVC data source created right after its project, before the
			// project controller set the project namespace
			backend := &scriptedDatasourceSync{resp: &assetsApi.DatasourceUpdatesResp{
				ResponseInfo: &assetsApi.ResponseInfo{HighestUpdate: ptr.To(int64(42))},
				SystemInfo:   &assetsApi.SystemInfo{HighestUpdate: ptr.To(int64(42))},
				Assets: []assetsApi.DatasourceUpdate{{
					Meta:        projectScopedAsset("data", 42, 2).Meta,
					UpdateCount: 42,
					Spec: &assetsApi.DatasourceUpdateSpec{Pvc: *assetsApi.NewNullablePVCAssetSpec(&assetsApi.PVCAssetSpec{
						ClaimName: *assetsApi.NewNullableString(ptr.To("data")),
						ClaimInfo: *assetsApi.NewNullableClaimInfo(&assetsApi.ClaimInfo{Size: *assetsApi.NewNullableString(ptr.To("1Gi"))}),
					})},
				}},
			}}

			handler, err := NewDatasourceAssetsHandler(&runaiBackendClient.BackendClient{AssetsServiceClient: backend}, k8sClient, k8sClient)
			Expect(err).NotTo(HaveOccurred())

			Expect(handler.Handle()).To(Succeed())
			Expect(backend.fromCalls).To(Equal([]int64{0}))
			Expect(persistedDatasourcesSyncCounter(k8sClient)).To(Equal(int64(41)))

			project.Status.Namespace = "runai-team-b"
			Expect(k8sClient.Update(context.Background(), project)).To(Succeed())

			Expect(handler.Handle()).To(Succeed())
			Expect(backend.fromCalls).To(Equal([]int64{0, 41}))
			Expect(persistedDatasourcesSyncCounter(k8sClient)).To(Equal(int64(42)))

			pvc := &corev1.PersistentVolumeClaim{}
			Expect(k8sClient.Get(context.Background(), types.NamespacedName{Namespace: "runai-team-b", Name: "data"}, pvc)).To(Succeed())
		})
	})
})
