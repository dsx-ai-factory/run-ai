/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	orgUnitApi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	clientsclusterservice "github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/notifications"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/clusterservice"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/models_crud"
	testing_pkg "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/test"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	workloadMgrApi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	checkerClusterClient "github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/clients/cluster"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestProjectDistributedInferenceSpec(t *testing.T) {
	superset := &workloadsApi.SupersetSpec{}
	superset.SetWorkers(2)
	leader := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	leader.SetImage("leader:latest")
	superset.SetLeader(*leader)
	worker := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	worker.SetImage("worker:latest")
	superset.SetWorker(*worker)

	projected, err := projectDistributedInferenceSpec(superset)

	require.NoError(t, err)
	require.Equal(t, int32(2), projected.GetWorkers())
	projectedLeader := projected.GetLeader()
	projectedWorker := projected.GetWorker()
	require.Equal(t, "leader:latest", projectedLeader.GetImage())
	require.Equal(t, "worker:latest", projectedWorker.GetImage())
}

func TestBuildDinfWorkloadV2Metadata(t *testing.T) {
	name := "dist-inf"
	projectID := "project-a"
	category := "Inference"
	priority := "high"
	preemptibility := workloadsApi.PREEMPTIBILITY_NON_PREEMPTIBLE
	spec := &workloadsApi.DistributedInferenceSpecSpec{}
	spec.SetCategory(category)
	spec.SetPriorityClass(priority)
	spec.SetPreemptibility(preemptibility)
	configuration := &workloadMgrApi.WorkloadV2Configuration{}

	metadata := buildDinfWorkloadV2Metadata(&name, &projectID, configuration, spec)

	require.Equal(t, name, *metadata.Name)
	require.Equal(t, projectID, *metadata.ProjectId)
	require.Same(t, configuration, metadata.Configuration)
	require.Equal(t, category, *metadata.Category.Get())
	require.Equal(t, priority, *metadata.Priority.Get())
	require.Equal(t, workloadMgrApi.PREEMPTIBILITY_NON_PREEMPTIBLE, *metadata.Preemptibility.Get())
}

func TestManifestName(t *testing.T) {
	name, ok := manifestName(map[string]interface{}{
		"metadata": map[string]interface{}{"name": "dist-inf-abcd"},
	})
	require.True(t, ok)
	require.Equal(t, "dist-inf-abcd", name)

	_, ok = manifestName(map[string]interface{}{"metadata": "invalid"})
	require.False(t, ok)
}

func TestAnyWorkloadSubmitterDinfCreateReturnsConnectionMetadata(t *testing.T) {
	wc, notificationsComposer := newDinfCreateContextForTest(t, newDinfSpecForTest())

	submission, submissionErr := (&AnyWorkloadSubmitterDinf{}).Create(context.Background(), wc)

	require.Nil(t, submissionErr)
	require.NotNil(t, submission)
	require.NotNil(t, submission.ConnectionMetadata)
	require.Same(t, notificationsComposer.Output, submission.ConnectionCreationFields)
	require.Len(t, submission.ConnectionMetadata.Environments, 2)

	leaderEnvironment := environmentByReplicaTypeForTest(submission.ConnectionMetadata.Environments, workloadsApi.REPLICATYPE_LEADER)
	require.NotNil(t, leaderEnvironment)
	require.Len(t, leaderEnvironment.Connections, 1)
	require.Equal(t, int32(8080), leaderEnvironment.Connections[0].GetContainerPort())

	workerEnvironment := environmentByReplicaTypeForTest(submission.ConnectionMetadata.Environments, workloadsApi.REPLICATYPE_WORKER)
	require.NotNil(t, workerEnvironment)
	require.Empty(t, workerEnvironment.Connections)
}

const dinfClusterIDForTest = "dinf-connections-cluster"

func newDinfSpecForTest() *workloadsApi.DistributedInferenceSpecSpec {
	spec := workloadsApi.NewDistributedInferenceSpecSpec()
	spec.SetWorkers(1)
	spec.SetReplicas(1)
	leader := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	leader.SetImage("leader:latest")
	spec.SetLeader(*leader)
	worker := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	worker.SetImage("worker:latest")
	spec.SetWorker(*worker)
	servingPort := workloadsApi.NewDistributedInferenceServingPort()
	servingPort.SetPort(8080)
	servingPort.SetAuthorizationType(workloadsApi.DISTRIBUTEDINFERENCESERVINGPORTACCESSAUTHORIZATIONTYPEENUM_PUBLIC)
	servingPort.SetExposeExternally(false)
	spec.SetServingPort(*servingPort)
	return spec
}

func newDinfCreateContextForTest(t *testing.T, spec *workloadsApi.DistributedInferenceSpecSpec) (*workloadContext, *notifications.NotificationsComposer) {
	t.Helper()
	return newDinfCreateContextForClusterVersionForTest(t, spec, "3.0.0")
}

func newDinfCreateContextForClusterVersionForTest(
	t *testing.T,
	spec *workloadsApi.DistributedInferenceSpecSpec,
	clusterVersion string,
) (*workloadContext, *notifications.NotificationsComposer) {
	t.Helper()
	const clusterID = dinfClusterIDForTest
	displayedCluster := testing_pkg.BuildDisplayedCluster(clusterID, clusterVersion, nil)
	// The leader auth sidecar is built from the image that the cluster reports.
	clusterConfig := displayedCluster.Status.Get().GetConfig()
	clusterConfig.SetRunaiOauth2ProxyImage("test.registry/oauth2-proxy:test")
	displayedCluster.Status.Get().SetConfig(clusterConfig)

	originalCapabilitiesClient := checkerClusterClient.Get()
	checkerClusterClient.SetMock(checkerClusterClient.NewSimpleMockClient().WithCluster(clusterID, displayedCluster))
	checker.InitClustersCache(testing_pkg.GetDefaultClustersCacheConfig())
	t.Cleanup(func() {
		checkerClusterClient.SetMock(originalCapabilitiesClient)
		checker.InitClustersCache(testing_pkg.GetDefaultClustersCacheConfig())
	})

	originalClusterService := clusterservice.Get()
	clusterservice.SetMock(clientsclusterservice.NewSimpleMock().WithCluster(clusterID, &displayedCluster).WithDefaultNodePool(clusterID))
	t.Cleanup(func() { clusterservice.SetMock(originalClusterService) })

	supersetSpec := workloadsApi.NewSupersetSpec()
	require.NoError(t, convutils.CopySpecs(supersetSpec, spec))

	notificationsComposer := notifications.NewNotificationsComposer(
		string(workloadsApi.WORKLOADTYPE_DISTRIBUTED_INFERENCE),
		"dist-inf",
		"00000000-0000-0000-0000-000000000123",
		"requester@example.com",
		clusterID,
		"project-id",
		"department-id",
		time.Time{},
		nil,
		composer.FieldsComposerOptions{},
	).WithConnectionsPreProcessor("project", "")
	params := &createWorkloadParams{Response: workloadsApi.SupersetWorkload{
		Name:       "dist-inf",
		WorkloadId: "00000000-0000-0000-0000-000000000123",
		ProjectId:  "project-id",
		ClusterId:  clusterID,
		Spec:       supersetSpec,
	}}
	wc := &workloadContext{
		workloadType:             string(workloadsApi.WORKLOADTYPE_DISTRIBUTED_INFERENCE),
		workloadName:             "dist-inf",
		createdBy:                "requester@example.com",
		spec:                     supersetSpec,
		distributedInferenceSpec: spec,
		clusterCapabilities:      checker.NewClusterCapabilitiesChecker(clusterID),
		create: &workloadCreateContext{
			createParams:          params,
			project:               &orgUnitApi.Project{Name: "project"},
			namespace:             "runai-project",
			notificationsComposer: notificationsComposer,
		},
	}
	return wc, notificationsComposer
}

func TestDinfInferenceRouting(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*workloadsApi.DistributedInferenceSpecSpec)
		want   string
	}{
		{name: "no routing fields", mutate: func(*workloadsApi.DistributedInferenceSpecSpec) {}},
		{name: "enabled false", mutate: func(spec *workloadsApi.DistributedInferenceSpecSpec) {
			spec.SetLoadAwareRouting(loadAwareRoutingForTest(false, nil))
		}},
		{
			name: "enabled true",
			mutate: func(spec *workloadsApi.DistributedInferenceSpecSpec) {
				spec.SetLoadAwareRouting(loadAwareRoutingForTest(true, nil))
			},
			want: `{"loadAwareRouting":{"enabled":true}}`,
		},
		{
			name: "enabled true with sglang",
			mutate: func(spec *workloadsApi.DistributedInferenceSpecSpec) {
				spec.SetLoadAwareRouting(loadAwareRoutingForTest(true, convutils.Ref(workloadsApi.LOADAWAREROUTINGMODELSERVER_SGLANG)))
			},
			want: `{"loadAwareRouting":{"enabled":true,"modelServer":"sglang"}}`,
		},
		{
			name: "enabled true with custom weights",
			mutate: func(spec *workloadsApi.DistributedInferenceSpecSpec) {
				routing := loadAwareRoutingForTest(true, nil)
				routing.SetProfile(workloadsApi.LOADAWAREROUTINGPROFILE_CUSTOM)
				weights := workloadsApi.LoadAwareRoutingWeights{}
				weights.SetQueue(3)
				weights.SetPrefixCache(4)
				routing.SetWeights(weights)
				spec.SetLoadAwareRouting(routing)
			},
			want: `{"loadAwareRouting":{"enabled":true,"profile":"custom","weights":{"queue":3,"prefixCache":4}}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := newDinfSpecForTest()
			tc.mutate(spec)

			routing, err := dinfInferenceRouting(spec)
			require.NoError(t, err)

			require.Equal(t, tc.want != "", dinfLoadAwareRoutingRequested(spec))
			if tc.want == "" {
				require.Nil(t, routing)
				return
			}
			raw, marshalErr := json.Marshal(routing)
			require.NoError(t, marshalErr)
			require.JSONEq(t, tc.want, string(raw))
		})
	}
}

func loadAwareRoutingForTest(enabled bool, modelServer *workloadsApi.LoadAwareRoutingModelServer) workloadsApi.LoadAwareRouting {
	loadAwareRouting := workloadsApi.LoadAwareRouting{}
	loadAwareRouting.SetEnabled(enabled)
	if modelServer != nil {
		loadAwareRouting.SetModelServer(*modelServer)
	}
	return loadAwareRouting
}

func TestNormalizeLoadAwareRouting(t *testing.T) {
	type block = map[string]interface{}
	for _, tc := range []struct {
		name    string
		request block
		merged  block
		want    block
		wantErr string
	}{
		{name: "no block", request: block{}, merged: block{}, want: block{}},
		{
			name:    "routing off",
			request: block{"loadAwareRouting": block{"enabled": false}},
			merged:  block{"loadAwareRouting": block{"enabled": false}},
			want:    block{"loadAwareRouting": block{"enabled": false}},
		},
		{
			name:    "routing on",
			request: block{"loadAwareRouting": block{"enabled": true}},
			merged:  block{"loadAwareRouting": block{"enabled": true}},
			want:    block{"loadAwareRouting": block{"enabled": true, "profile": "balanced", "modelServer": "vllm"}},
		},
		{
			name:    "routing on with set values",
			request: block{"loadAwareRouting": block{"enabled": true, "profile": "custom", "modelServer": "sglang"}},
			merged:  block{"loadAwareRouting": block{"enabled": true, "profile": "custom", "modelServer": "sglang"}},
			want:    block{"loadAwareRouting": block{"enabled": true, "profile": "custom", "modelServer": "sglang"}},
		},
		{
			name:    "policy profile default without a request block is dropped",
			request: block{},
			merged:  block{"loadAwareRouting": block{"profile": "cacheAffinity"}},
			want:    block{},
		},
		{
			name:    "policy defaults are dropped when the request turns routing off",
			request: block{"loadAwareRouting": block{"enabled": false}},
			merged:  block{"loadAwareRouting": block{"enabled": false, "profile": "cacheAffinity", "modelServer": "vllm", "weights": block{"queue": 1}}},
			want:    block{"loadAwareRouting": block{"enabled": false}},
		},
		{
			name:    "policy defaults apply when the request turns routing on",
			request: block{"loadAwareRouting": block{"enabled": true}},
			merged:  block{"loadAwareRouting": block{"enabled": true, "profile": "cacheAffinity"}},
			want:    block{"loadAwareRouting": block{"enabled": true, "profile": "cacheAffinity", "modelServer": "vllm"}},
		},
		{
			name:    "policy weights are dropped for a profile other than custom",
			request: block{"loadAwareRouting": block{"enabled": true, "profile": "leastLoaded"}},
			merged:  block{"loadAwareRouting": block{"enabled": true, "profile": "leastLoaded", "weights": block{"queue": 1}}},
			want:    block{"loadAwareRouting": block{"enabled": true, "profile": "leastLoaded", "modelServer": "vllm"}},
		},
		{
			name:    "policy weights stay for the custom profile",
			request: block{"loadAwareRouting": block{"enabled": true, "profile": "custom"}},
			merged:  block{"loadAwareRouting": block{"enabled": true, "profile": "custom", "weights": block{"queue": 1}}},
			want:    block{"loadAwareRouting": block{"enabled": true, "profile": "custom", "modelServer": "vllm", "weights": block{"queue": 1}}},
		},
		{
			name:    "request weights stay for a profile other than custom, so they are rejected later",
			request: block{"loadAwareRouting": block{"enabled": true, "weights": block{"queue": 1}}},
			merged:  block{"loadAwareRouting": block{"enabled": true, "weights": block{"queue": 1}}},
			want:    block{"loadAwareRouting": block{"enabled": true, "profile": "balanced", "modelServer": "vllm", "weights": block{"queue": 1}}},
		},
		{
			name:    "request profile without routing on",
			request: block{"loadAwareRouting": block{"profile": "leastLoaded"}},
			merged:  block{"loadAwareRouting": block{"profile": "leastLoaded"}},
			wantErr: loadAwareRoutingRequiresEnabledMessage,
		},
		{
			name:    "request empty weights that the merge removed, without routing on",
			request: block{"loadAwareRouting": block{"weights": block{}}},
			merged:  block{},
			wantErr: loadAwareRoutingRequiresEnabledMessage,
		},
		{
			name:    "request empty weights that the merge removed, with routing on",
			request: block{"loadAwareRouting": block{"enabled": true, "weights": block{}}},
			merged:  block{"loadAwareRouting": block{"enabled": true}},
			wantErr: loadAwareRoutingWeightsNeedCustomMessage,
		},
		{
			name:    "request engine with routing off",
			request: block{"loadAwareRouting": block{"enabled": false, "modelServer": "sglang"}},
			merged:  block{"loadAwareRouting": block{"enabled": false, "modelServer": "sglang"}},
			wantErr: loadAwareRoutingRequiresEnabledMessage,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := normalizeLoadAwareRouting(tc.merged, sentLoadAwareRoutingSettings(tc.request))
			if tc.wantErr != "" {
				require.NotNil(t, err)
				require.EqualValues(t, http.StatusBadRequest, err.Code)
				require.Contains(t, err.Message, tc.wantErr)
				return
			}
			require.Nil(t, err)
			require.Equal(t, tc.want, tc.merged)
		})
	}
}

func TestResolveDinfLoadAwareRouting(t *testing.T) {
	vllm := workloadsApi.LOADAWAREROUTINGMODELSERVER_VLLM
	sglang := workloadsApi.LOADAWAREROUTINGMODELSERVER_SGLANG
	for _, tc := range []struct {
		name         string
		routing      *workloadsApi.LoadAwareRouting
		wantErr      string
		wantResolved string
	}{
		{name: "no block"},
		{name: "enabled false", routing: convutils.Ref(loadAwareRoutingForTest(false, nil)), wantResolved: `{"enabled":false}`},
		{name: "enabled true defaults the profile to balanced and the engine to vllm", routing: convutils.Ref(loadAwareRoutingForTest(true, nil)), wantResolved: `{"enabled":true,"profile":"balanced","modelServer":"vllm"}`},
		{name: "enabled true keeps sglang", routing: convutils.Ref(loadAwareRoutingForTest(true, &sglang)), wantResolved: `{"enabled":true,"profile":"balanced","modelServer":"sglang"}`},
		{name: "enabled true keeps the profile", routing: func() *workloadsApi.LoadAwareRouting {
			routing := loadAwareRoutingForTest(true, nil)
			routing.SetProfile(workloadsApi.LOADAWAREROUTINGPROFILE_CACHE_AFFINITY)
			return &routing
		}(), wantResolved: `{"enabled":true,"profile":"cacheAffinity","modelServer":"vllm"}`},
		{name: "enabled false with profile", routing: func() *workloadsApi.LoadAwareRouting {
			routing := loadAwareRoutingForTest(false, nil)
			routing.SetProfile(workloadsApi.LOADAWAREROUTINGPROFILE_BALANCED)
			return &routing
		}(), wantErr: loadAwareRoutingRequiresEnabledMessage},
		{name: "enabled false with weights", routing: func() *workloadsApi.LoadAwareRouting {
			routing := loadAwareRoutingForTest(false, nil)
			weights := workloadsApi.LoadAwareRoutingWeights{}
			weights.SetQueue(1)
			routing.SetWeights(weights)
			return &routing
		}(), wantErr: loadAwareRoutingRequiresEnabledMessage},
		{name: "enabled false with modelServer", routing: convutils.Ref(loadAwareRoutingForTest(false, &vllm)), wantErr: loadAwareRoutingRequiresEnabledMessage},
		{name: "enabled missing with modelServer", routing: &workloadsApi.LoadAwareRouting{ModelServer: *workloadsApi.NewNullableLoadAwareRoutingModelServer(&sglang)}, wantErr: loadAwareRoutingRequiresEnabledMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := workloadsApi.NewSupersetSpec()
			if tc.routing != nil {
				spec.SetLoadAwareRouting(*tc.routing)
			}

			err := resolveDinfLoadAwareRouting(spec)

			if tc.wantErr != "" {
				require.NotNil(t, err)
				require.EqualValues(t, http.StatusBadRequest, err.Code)
				require.Equal(t, tc.wantErr, err.Message)
				return
			}
			require.Nil(t, err)
			if tc.wantResolved == "" {
				require.Nil(t, spec.LoadAwareRouting.Get())
				return
			}
			raw, marshalErr := json.Marshal(spec.LoadAwareRouting.Get())
			require.NoError(t, marshalErr)
			require.JSONEq(t, tc.wantResolved, string(raw))
		})
	}
}

func TestAnyWorkloadSubmitterDinfCreateCarriesInferenceRouting(t *testing.T) {
	for _, tc := range []struct {
		name    string
		optedIn bool
	}{
		{name: "not opted in", optedIn: false},
		{name: "opted in", optedIn: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := newDinfSpecForTest()
			if tc.optedIn {
				spec.SetLoadAwareRouting(loadAwareRoutingForTest(true, nil))
			}
			wc, _ := newDinfCreateContextForTest(t, spec)

			submission, submissionErr := (&AnyWorkloadSubmitterDinf{}).Create(context.Background(), wc)

			require.Nil(t, submissionErr)
			require.NotNil(t, submission)
			configuration := submission.Request.Metadata.Configuration
			require.NotNil(t, configuration)
			require.Equal(t, tc.optedIn, configuration.HasInferenceRouting())
			if tc.optedIn {
				routing := configuration.GetInferenceRouting()
				loadAwareRouting := routing.GetLoadAwareRouting()
				require.True(t, loadAwareRouting.GetEnabled())
			}
		})
	}
}

// The cluster version decides how a protected serving port is protected, on
// submit and on update: the networking plugin's standalone auth proxy from 3.1,
// the leader's oauth2-proxy sidecar before. Load-aware routing uses the
// standalone proxy on every cluster.
func TestAnyWorkloadSubmitterDinfProtectsServingPortByClusterVersion(t *testing.T) {
	const servingPort = int32(8080)
	for _, tc := range []struct {
		name             string
		clusterVersion   string
		loadAwareRouting bool
		standaloneProxy  bool
	}{
		{name: "leader sidecar on the last version before support", clusterVersion: "3.0.99"},
		{name: "standalone auth proxy from 3.1", clusterVersion: "3.1.0", standaloneProxy: true},
		{name: "load-aware routing before 3.1 uses the standalone auth proxy", clusterVersion: "3.0.99", loadAwareRouting: true, standaloneProxy: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := newDinfSpecForTest()
			spec.ServingPort.Get().SetAuthorizationType(workloadsApi.DISTRIBUTEDINFERENCESERVINGPORTACCESSAUTHORIZATIONTYPEENUM_AUTHENTICATED_USERS)
			if tc.loadAwareRouting {
				spec.SetLoadAwareRouting(loadAwareRoutingForTest(true, nil))
			}
			wc, _ := newDinfCreateContextForClusterVersionForTest(t, spec, tc.clusterVersion)

			// Create and update carry the networking in different configuration types.
			requireServingPortProtection := func(t *testing.T, manifest map[string]interface{}, networking []workloadMgrApi.NetworkingEndpoint) {
				t.Helper()
				require.Len(t, networking, 1)
				require.Len(t, networking[0].Services, 1)
				service := networking[0].Services[0]
				serviceSpec := service.GetSpec()
				require.Len(t, serviceSpec.Ports, 1)
				leaderContainers, found, err := unstructured.NestedSlice(manifest, "spec", "leaderWorkerTemplate", "leaderTemplate", "spec", "containers")
				require.NoError(t, err)
				require.True(t, found)

				require.Equal(t, tc.standaloneProxy, service.HasAuthorization())
				if tc.standaloneProxy {
					require.Equal(t, servingPort, serviceSpec.Ports[0].GetTargetPort())
					require.Len(t, leaderContainers, 1)
					return
				}
				require.Equal(t, composer.Oauth2ContainerDefaultPort, serviceSpec.Ports[0].GetTargetPort())
				require.Len(t, leaderContainers, 2)
			}

			t.Run("submit", func(t *testing.T) {
				submission, submissionErr := (&AnyWorkloadSubmitterDinf{}).Create(context.Background(), wc)

				require.Nil(t, submissionErr)
				require.NotNil(t, submission)
				require.NotNil(t, submission.Request.Metadata.Configuration)
				requireServingPortProtection(t, submission.Request.Manifest, submission.Request.Metadata.Configuration.Networking)
			})

			t.Run("update", func(t *testing.T) {
				existingWorkload := &workloadMgrApi.WorkloadV2GetResponse{}
				existingWorkload.Workload.Metadata.ProjectName = "project"
				existingWorkload.Workload.WorkloadManifest = map[string]interface{}{
					"metadata": map[string]interface{}{"name": "dist-inf-0123"},
				}
				mergedWorkload := &models_crud.Workload{
					Name:      "dist-inf",
					Namespace: "runai-project",
					CreatedBy: "requester@example.com",
					ClusterId: dinfClusterIDForTest,
					Spec:      wc.spec,
				}

				update, updateErr := (&AnyWorkloadSubmitterDinf{}).Update(context.Background(), wc, "00000000-0000-0000-0000-000000000123", existingWorkload, mergedWorkload)

				require.Nil(t, updateErr)
				require.NotNil(t, update)
				require.NotNil(t, update.Request.Metadata)
				configuration := update.Request.Metadata.Configuration.Get()
				require.NotNil(t, configuration)
				requireServingPortProtection(t, update.Request.Manifest, configuration.Networking)
			})
		})
	}
}

func TestComposeDinfConnectionMetadataCreatesLeaderAndWorkerEnvironments(t *testing.T) {
	spec := workloadsApi.NewDistributedInferenceSpecSpec()
	spec.SetWorkers(2)
	spec.SetReplicas(3)
	spec.SetNodePools([]string{"pool-a"})

	leader := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	leader.SetImage("leader:latest")
	spec.SetLeader(*leader)
	worker := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	worker.SetImage("worker:latest")
	spec.SetWorker(*worker)

	servingPort := workloadsApi.NewDistributedInferenceServingPort()
	servingPort.SetPort(8081)
	servingPort.SetAuthorizationType(workloadsApi.DISTRIBUTEDINFERENCESERVINGPORTACCESSAUTHORIZATIONTYPEENUM_AUTHORIZED_USERS)
	servingPort.SetAuthorizedUsers([]string{"user@example.com"})
	spec.SetServingPort(*servingPort)

	notificationsComposer := newDinfNotificationsComposerForTest()
	wc := &workloadContext{
		create: &workloadCreateContext{notificationsComposer: notificationsComposer},
	}

	metadataErr := composeDinfConnectionMetadata(context.Background(), wc, spec)

	require.Nil(t, metadataErr)
	require.Len(t, notificationsComposer.Output.Environments, 2)
	require.Equal(t, int32(9), notificationsComposer.Output.RequestedPods.GetNumber())
	require.Equal(t, []string{"pool-a"}, notificationsComposer.Output.RequestedNodePools)

	leaderEnvironment := environmentByReplicaTypeForTest(notificationsComposer.Output.Environments, workloadsApi.REPLICATYPE_LEADER)
	require.NotNil(t, leaderEnvironment)
	require.Equal(t, "Leader", leaderEnvironment.Name)
	require.Len(t, leaderEnvironment.Connections, 1)
	leaderConnection := leaderEnvironment.Connections[0]
	require.Equal(t, "ServingPort", leaderConnection.ConnectionType)
	require.Equal(t, "ServingPort", leaderConnection.Name)
	require.Equal(t, "custom", leaderConnection.ToolType)
	require.Equal(t, int32(8081), leaderConnection.GetContainerPort())
	require.Equal(t, "authorizedUsers", leaderConnection.GetAuthorizationType())
	require.Equal(t, []string{"user@example.com"}, leaderConnection.AuthorizedUsers)
	require.Equal(t, "serving-port", leaderConnection.GetCorrelationName())

	workerEnvironment := environmentByReplicaTypeForTest(notificationsComposer.Output.Environments, workloadsApi.REPLICATYPE_WORKER)
	require.NotNil(t, workerEnvironment)
	require.Equal(t, "Worker", workerEnvironment.Name)
	require.Empty(t, workerEnvironment.Connections)

	connectionMetadata := newWorkloadsServiceConnectionMetadata(notificationsComposer.Output)
	require.NotNil(t, connectionMetadata)
	require.Len(t, connectionMetadata.Environments, 2)
}

func TestComposeDinfConnectionMetadataCreatesWorkerEnvironmentForCopiedLeaderSpec(t *testing.T) {
	spec := workloadsApi.NewDistributedInferenceSpecSpec()
	spec.SetWorkers(1)

	leader := workloadsApi.NewDistributedInferenceLeaderWorkerSpec()
	leader.SetImage("shared:latest")
	spec.SetLeader(*leader)

	servingPort := workloadsApi.NewDistributedInferenceServingPort()
	servingPort.SetPort(8080)
	spec.SetServingPort(*servingPort)

	notificationsComposer := newDinfNotificationsComposerForTest()
	wc := &workloadContext{
		create: &workloadCreateContext{notificationsComposer: notificationsComposer},
	}

	metadataErr := composeDinfConnectionMetadata(context.Background(), wc, spec)

	require.Nil(t, metadataErr)
	require.Len(t, notificationsComposer.Output.Environments, 2)
	require.NotNil(t, environmentByReplicaTypeForTest(notificationsComposer.Output.Environments, workloadsApi.REPLICATYPE_LEADER))
	workerEnvironment := environmentByReplicaTypeForTest(notificationsComposer.Output.Environments, workloadsApi.REPLICATYPE_WORKER)
	require.NotNil(t, workerEnvironment)
	require.Empty(t, workerEnvironment.Connections)
}

func newDinfNotificationsComposerForTest() *notifications.NotificationsComposer {
	return notifications.NewNotificationsComposer(
		string(workloadsApi.WORKLOADTYPE_DISTRIBUTED_INFERENCE),
		"dist-inf",
		"workload-id",
		"requester@example.com",
		"cluster-id",
		"project-id",
		"department-id",
		time.Time{},
		nil,
		composer.FieldsComposerOptions{},
	)
}
