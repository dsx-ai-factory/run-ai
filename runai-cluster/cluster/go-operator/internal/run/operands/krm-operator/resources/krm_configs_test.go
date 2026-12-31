/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"strings"
	"testing"

	kaicommon "github.com/kai-scheduler/api/kai/v1/common"
	kaiv1alpha1 "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runaicommon "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	ArgoSetupMutationName           = "runai-argo-setup-pod"
	ArgoSetupPodMutationPath        = "/mutate-argo-setup-pod"
	ArgoSetupPodValidationPath      = "/validate-argo-setup-pod"
	ArgoSetupResourceValidationPath = "/validate-argo-setup-resource-v3"
	ArgoSetupServiceMutationPath    = "/mutate-argo-setup-service"
	ArgoSetupValidationName         = "runai-argo-setup"
)

func defaultRunaiConfig() *runaiv1.RunaiConfig {
	runaiConfig := &runaiv1.RunaiConfig{
		ObjectMeta: metav1.ObjectMeta{Namespace: "runai"},
	}
	runaiConfig.SetDefaultsWhereNeeded()
	return runaiConfig
}

// openShiftSCCBindings are the SCC bindings added only on OpenShift.
var openShiftSCCBindings = []string{
	"runai-jupyter-notebook-scc",
	"runai-openshift-s3-scc",
	"runai-user-job",
}

func krmConfigFor(t *testing.T, runaiConfig *runaiv1.RunaiConfig, objects ...client.Object) *kaiv1alpha1.KRMConfig {
	t.Helper()
	require.NoError(t, kaiv1alpha1.AddToScheme(scheme.Scheme))
	k8sClient := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(objects...).Build()

	resource, err := KRMConfigForRunaiConfig(context.TODO(), k8sClient, runaiConfig)
	require.NoError(t, err)
	require.NotNil(t, resource)

	return resource.(*kaiv1alpha1.KRMConfig)
}

func argoAdmissionFixtures() (*admissionv1.ValidatingWebhookConfiguration, *admissionv1.MutatingWebhookConfiguration) {
	clientConfig := func(path string) admissionv1.WebhookClientConfig {
		return admissionv1.WebhookClientConfig{
			CABundle: []byte("test-ca"),
			Service:  &admissionv1.ServiceReference{Namespace: "runai", Name: "anyworkload-controller", Path: &path},
		}
	}
	validating := &admissionv1.ValidatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: ArgoSetupValidationName},
		Webhooks: []admissionv1.ValidatingWebhook{
			{ClientConfig: clientConfig(ArgoSetupPodValidationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
			{ClientConfig: clientConfig(ArgoSetupResourceValidationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
		},
	}
	mutating := &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: ArgoSetupMutationName},
		Webhooks: []admissionv1.MutatingWebhook{
			{ClientConfig: clientConfig(ArgoSetupPodMutationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
			{ClientConfig: clientConfig(ArgoSetupServiceMutationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
		},
	}
	return validating, mutating
}

func TestKRMConfigForRunaiConfig(t *testing.T) {
	t.Run("names the singleton and takes the namespace from the RunaiConfig", func(t *testing.T) {
		krmConfig := krmConfigFor(t, defaultRunaiConfig())

		assert.Equal(t, kaiv1alpha1.KRMConfigSingletonName, krmConfig.GetName())
		assert.Equal(t, "runai", krmConfig.Spec.Namespace)
	})

	t.Run("pins the vocabulary the scheduler was installed with", func(t *testing.T) {
		global := krmConfigFor(t, defaultRunaiConfig()).Spec.Global
		require.NotNil(t, global)

		assert.Equal(t, ptr.To(RunaiScheduler), global.SchedulerName)
		assert.Equal(t, ptr.To(RunaiQueueLabel), global.QueueLabelKey)
		assert.Equal(t, ptr.To(NodePoolNameLabel), global.NodePoolLabelKey)
		// Deliberately the same key as QueueLabelKey.
		assert.Equal(t, ptr.To(RunaiQueueLabel), global.NamespaceProjectLabelKey)
		assert.Equal(t, ptr.To(RunaiProjectLabel), global.ProjectLabelKey)
		assert.Equal(t, ptr.To(RunaiOrgDomain), global.FinalizerDomain)
		assert.Equal(t, ptr.To(EnforceSchedulerAnnotationName), global.EnforceSchedulerAnnotationKey)
	})

	// The mode reaches KRM only through this CR: the chart renders no KRMConfig
	// in external mode, so a mode that does not survive the conversion leaves
	// every KRM-deployed service on the image default instead of the requested one.
	t.Run("carries the FIPS mode onto the CR", func(t *testing.T) {
		cases := []struct {
			name     string
			fipsMode string
			expected *kaiv1alpha1.FipsMode
		}{
			{"off", "off", ptr.To(kaiv1alpha1.FipsModeOff)},
			{"on", "on", ptr.To(kaiv1alpha1.FipsModeOn)},
			{"only", "only", ptr.To(kaiv1alpha1.FipsModeOnly)},
			// Left unset so KRM applies its own default, rather than pinning a mode
			// the services cannot honour.
			{"unset", "", nil},
			{"unrecognised", "enabled", nil},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				runaiConfig := defaultRunaiConfig()
				runaiConfig.Spec.Internal.Global.FipsMode = tc.fipsMode

				assert.Equal(t, tc.expected, krmConfigFor(t, runaiConfig).Spec.Global.FipsMode)
			})
		}
	})

	// KRM owns the repository, name and default tag of its services, so an image
	// is passed only to pin one by digest. The tag carries the digest because
	// KRM's image type has no digest field of its own.
	t.Run("image digests", func(t *testing.T) {
		digest := "sha256:" + strings.Repeat("c", 64)

		t.Run("leaves every KRM service image to KRM when no digest is set", func(t *testing.T) {
			spec := krmConfigFor(t, defaultRunaiConfig()).Spec
			assert.Nil(t, spec.NodePoolController.Service.Image)
			assert.Nil(t, spec.PodGroupAssigner.Service.Image)
			assert.Nil(t, spec.ProjectController.Service.Image)
		})

		t.Run("pins each service by digest independently", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.NodePoolController.Image.Tag = ptr.To("v1.2.3")
			runaiConfig.Spec.NodePoolController.Image.Digest = ptr.To(digest)
			runaiConfig.Spec.ProjectController.Image.Tag = ptr.To("v1.2.3")
			runaiConfig.Spec.ProjectController.Image.Digest = ptr.To(digest)

			spec := krmConfigFor(t, runaiConfig).Spec
			assert.Equal(t, &kaicommon.Image{Tag: ptr.To("v1.2.3@" + digest)}, spec.NodePoolController.Service.Image)
			assert.Equal(t, &kaicommon.Image{Tag: ptr.To("v1.2.3@" + digest)}, spec.ProjectController.Service.Image)
			assert.Nil(t, spec.PodGroupAssigner.Service.Image)
		})

		t.Run("passes an explicit tag on its own, so each service can run its own version", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.NodePoolController.Image.Tag = ptr.To("v1.2.3")
			runaiConfig.Spec.ProjectController.Image.Tag = ptr.To("v1.2.4")

			spec := krmConfigFor(t, runaiConfig).Spec
			assert.Equal(t, &kaicommon.Image{Tag: ptr.To("v1.2.3")}, spec.NodePoolController.Service.Image)
			assert.Equal(t, &kaicommon.Image{Tag: ptr.To("v1.2.4")}, spec.ProjectController.Service.Image)
			assert.Nil(t, spec.PodGroupAssigner.Service.Image)
		})

		t.Run("does not send a tag that is just the Run:ai default version", func(t *testing.T) {
			t.Setenv("IMG_DEFAULT_VERSION", "3.0.20")
			runaiConfig := defaultRunaiConfig()
			assert.Equal(t, ptr.To("3.0.20"), runaiConfig.Spec.NodePoolController.Image.Tag)

			assert.Nil(t, krmConfigFor(t, runaiConfig).Spec.NodePoolController.Service.Image)
		})

		t.Run("gives a digest-only image a valid tag when no default version is set", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.Image.Tag = ptr.To("")
			runaiConfig.Spec.PodGroupAssigner.Image.Digest = ptr.To(digest)

			image := krmConfigFor(t, runaiConfig).Spec.PodGroupAssigner.Service.Image
			require.NotNil(t, image)
			assert.Equal(t, ptr.To(runaicommon.DigestOnlyTag+"@"+digest), image.Tag)
		})

		t.Run("never sends the registry or name, which are KRM's", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.Image.Digest = ptr.To(digest)

			image := krmConfigFor(t, runaiConfig).Spec.PodGroupAssigner.Service.Image
			require.NotNil(t, image)
			assert.Nil(t, image.Repository)
			assert.Nil(t, image.Name)
			assert.Nil(t, image.PullPolicy)
		})
	})

	t.Run("leaves leader election to KRM", func(t *testing.T) {
		assert.Nil(t, krmConfigFor(t, defaultRunaiConfig()).Spec.Global.LeaderElection)
	})

	t.Run("asks for both service monitors", func(t *testing.T) {
		serviceMonitor := krmConfigFor(t, defaultRunaiConfig()).Spec.Global.ServiceMonitor
		require.NotNil(t, serviceMonitor)
		assert.Equal(t, ptr.To(true), serviceMonitor.Enabled)
		assert.Equal(t, ptr.To(true), serviceMonitor.Accounting)
	})

	t.Run("project-controller", func(t *testing.T) {
		t.Run("turns both validating webhooks off, since the agent serves them", func(t *testing.T) {
			projectController := krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController
			require.NotNil(t, projectController)
			assert.Equal(t, ptr.To(false), projectController.Webhooks.EnableProjectValidation)
			assert.Equal(t, ptr.To(false), projectController.Webhooks.EnableDepartmentValidation)
			assert.Nil(t, projectController.ControllerService.Webhook)
		})

		t.Run("carries the per-project feature toggles", func(t *testing.T) {
			features := krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.Features
			assert.Equal(t, ptr.To(true), features.CreateNamespaces)
			assert.Equal(t, ptr.To(true), features.CreateRoleBindings)
			assert.Equal(t, ptr.To(false), features.LimitRange)
		})

		t.Run("carries the runai label vocabulary", func(t *testing.T) {
			args := krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.Args
			assert.Equal(t, ptr.To(NamespaceRunAi), args.ProjectNamePrefix)
			assert.Equal(t, ptr.To(ProjectIdLabel), args.ProjectIDLabelKey)
			assert.Equal(t, ptr.To(QueueDepartmentNameLabel), args.QueueDepartmentNameLabelKey)
			assert.Equal(t, ptr.To(RunaiLimitRangeName), args.LimitRangeName)
		})

		t.Run("translates verbosity into the debug flag", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.Args.Verbosity = ptr.To(-1)
			assert.Equal(t, ptr.To(true), krmConfigFor(t, runaiConfig).Spec.ProjectController.Args.Debug)

			runaiConfig.Spec.ProjectController.Args.Verbosity = ptr.To(0)
			assert.Equal(t, ptr.To(false), krmConfigFor(t, runaiConfig).Spec.ProjectController.Args.Debug)
		})

		t.Run("carries the profiler port as a number", func(t *testing.T) {
			profiling := krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.Profiling
			require.NotNil(t, profiling)
			require.NotNil(t, profiling.APIPort)
		})

		t.Run("carries every deletion blocker onto the CR", func(t *testing.T) {
			blockers := krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.DeleteBlockers
			require.Len(t, blockers, 12)

			var displayNames []string
			for _, blocker := range blockers {
				displayNames = append(displayNames, blocker.DisplayName)
			}
			assert.Subset(t, displayNames, []string{"Workloads", "DataVolumes", "Secrets", "Pvcs"})
		})

		t.Run("scopes the Secret and PVC blockers to project-scoped objects", func(t *testing.T) {
			blockers := krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.DeleteBlockers
			for _, blocker := range blockers {
				if blocker.Kind == "Secret" || blocker.Kind == "PersistentVolumeClaim" {
					require.NotNil(t, blocker.LabelSelector)
				}
			}
		})

		t.Run("carries the per-project role bindings KRM now owns", func(t *testing.T) {
			validating, mutating := argoAdmissionFixtures()
			projectController := krmConfigFor(t, defaultRunaiConfig(), validating, mutating).Spec.ProjectController
			require.Len(t, projectController.ExtraProjectRoleBindings, 19)

			var names []string
			for _, binding := range projectController.ExtraProjectRoleBindings {
				names = append(names, binding.Name)
				assert.NotEmpty(t, binding.ServiceAccountName)
				if binding.Name == "runai-argo-workflow" {
					assert.Equal(t, "default", binding.ServiceAccountName)
					require.NotNil(t, binding.BindProjectServiceAccount)
					assert.True(t, *binding.BindProjectServiceAccount)
				} else {
					assert.Nil(t, binding.BindProjectServiceAccount)
				}
			}
			assert.Subset(t, names, []string{"runai-agent", "cluster-sync", "anyworkload-controller", "inference-endpoint-controller", "runai-argo-workflow"})
			// KRM's controller reaches project namespaces cluster-wide, and the Run:ai
			// service account this bound no longer exists.
			assert.NotContains(t, names, "runai-project-controller-project")
			assert.NotSubset(t, names, openShiftSCCBindings)
		})

		t.Run("omits the Argo grant until both fail-closed webhook configurations are installed", func(t *testing.T) {
			validating, mutating := argoAdmissionFixtures()
			require.Len(t, krmConfigFor(t, defaultRunaiConfig(), validating).Spec.ProjectController.ExtraProjectRoleBindings, 18)
			mutating.Webhooks[0].FailurePolicy = ptr.To(admissionv1.Ignore)
			require.Len(t, krmConfigFor(t, defaultRunaiConfig(), validating, mutating).Spec.ProjectController.ExtraProjectRoleBindings, 18)
		})

		t.Run("omits the Argo binding when the admission controller is disabled", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.AnyworkloadController.Enabled = ptr.To(false)
			validating, mutating := argoAdmissionFixtures()
			var names []string
			for _, binding := range krmConfigFor(t, runaiConfig, validating, mutating).Spec.ProjectController.ExtraProjectRoleBindings {
				names = append(names, binding.Name)
			}
			assert.NotContains(t, names, "runai-argo-workflow")
		})

		t.Run("omits the Argo binding when KRM role binding creation is disabled", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.CreateRoleBindings = ptr.To(false)
			validating, mutating := argoAdmissionFixtures()
			require.Len(t, krmConfigFor(t, runaiConfig, validating, mutating).Spec.ProjectController.ExtraProjectRoleBindings, 18)
		})

		t.Run("adds the OpenShift SCC bindings against the project's own service account", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1internal.KubernetesFlavorOpenShift

			bindings := krmConfigFor(t, runaiConfig).Spec.ProjectController.ExtraProjectRoleBindings
			require.Len(t, bindings, 21)

			found := map[string]kaiv1alpha1.ProjectRoleBinding{}
			for _, binding := range bindings {
				found[binding.Name] = binding
			}
			for _, name := range openShiftSCCBindings {
				assert.Contains(t, found, name)
				// Jupyter, S3 and hostpath all need the project namespace's own
				// default account, not the install namespace's.
				assert.Equal(t, "default", found[name].ServiceAccountName)
				require.NotNil(t, found[name].BindProjectServiceAccount)
				assert.True(t, *found[name].BindProjectServiceAccount)
				// KRM defaults ClusterRoleName to Name.
				assert.Empty(t, found[name].ClusterRoleName)
			}
		})

		t.Run("leaves the limit range binding to KRM's builtin", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.LimitRange = ptr.To(true)

			var names []string
			for _, b := range krmConfigFor(t, runaiConfig).Spec.ProjectController.ExtraProjectRoleBindings {
				names = append(names, b.Name)
			}
			for _, name := range names {
				assert.NotContains(t, name, "limit-range")
			}
		})

		t.Run("leaves the role bindings ConfigMap name to KRM", func(t *testing.T) {
			assert.Nil(t, krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.RoleBindingsConfigMapName)
		})

		t.Run("passes no extra args, since KRM's operator derives them from the CR", func(t *testing.T) {
			assert.Empty(t, krmConfigFor(t, defaultRunaiConfig()).Spec.ProjectController.ExtraArgs)
		})
	})

	t.Run("nodepool-controller", func(t *testing.T) {
		t.Run("turns the NodePool validating webhook off", func(t *testing.T) {
			nodePoolController := krmConfigFor(t, defaultRunaiConfig()).Spec.NodePoolController
			require.NotNil(t, nodePoolController)
			assert.Equal(t, ptr.To(false), nodePoolController.Webhooks.EnableNodePoolValidation)
			assert.Nil(t, nodePoolController.ControllerService.Webhook)
		})

		t.Run("names both published ports", func(t *testing.T) {
			controllerService := krmConfigFor(t, defaultRunaiConfig()).Spec.NodePoolController.ControllerService
			assert.Equal(t, ptr.To("metrics"), controllerService.Metrics.Name)
			assert.Equal(t, ptr.To(int32(9400)), controllerService.Metrics.Port)
			assert.Equal(t, ptr.To("np-metrics"), controllerService.NodePoolMetrics.Name)
			assert.Equal(t, ptr.To(int32(8080)), controllerService.NodePoolMetrics.Port)
		})

		t.Run("carries the runai vocabulary the binary does not default to", func(t *testing.T) {
			args := krmConfigFor(t, defaultRunaiConfig()).Spec.NodePoolController.Args
			assert.Equal(t, ptr.To(NamespaceRunAi), args.MetricsNamespace)
			assert.Equal(t, ptr.To(ExcludedNodepoolName), args.ExcludedNodepoolName)
			assert.Equal(t, ptr.To(ManagedNodesConfigName), args.ManagedNodesConfigName)
			assert.Equal(t, ptr.To(ShouldBeExcludedLabelKey), args.ToExcludeLabel)
			require.NotNil(t, args.SchedulingShardArgs)
		})

		t.Run("passes the flags KRMConfig does not model as extra args", func(t *testing.T) {
			nodePoolController := krmConfigFor(t, defaultRunaiConfig()).Spec.NodePoolController
			assert.Subset(t, nodePoolController.ExtraArgs, []string{
				"--scheduler-namespace=runai",
				"--cpu-worker-node-label-key=node-role.kubernetes.io/runai-cpu-worker",
				"--gpu-worker-node-label-key=node-role.kubernetes.io/runai-gpu-worker",
				"--mig-worker-node-label-key=node-role.kubernetes.io/runai-mig-enabled",
				"--uninstall-detection-ref=run.ai/v1/Cluster//cluster",
			})
		})
	})

	t.Run("pod-group-assigner", func(t *testing.T) {
		t.Run("turns the Pod webhook off, since runai's admission-controller serves it", func(t *testing.T) {
			podGroupAssigner := krmConfigFor(t, defaultRunaiConfig()).Spec.PodGroupAssigner
			require.NotNil(t, podGroupAssigner)
			require.NotNil(t, podGroupAssigner.Webhooks)
			assert.Equal(t, ptr.To(false), podGroupAssigner.Webhooks.EnablePodWebhook)
		})

		t.Run("carries the client rate on the service, not as extra args", func(t *testing.T) {
			podGroupAssigner := krmConfigFor(t, defaultRunaiConfig()).Spec.PodGroupAssigner
			assert.Empty(t, podGroupAssigner.ExtraArgs)
			require.NotNil(t, podGroupAssigner.Service.K8sClientConfig)
			// KAI would otherwise default these to 20/100.
			assert.Equal(t, ptr.To(50), podGroupAssigner.Service.K8sClientConfig.QPS)
			assert.Equal(t, ptr.To(300), podGroupAssigner.Service.K8sClientConfig.Burst)
		})

		t.Run("leaves image and disruption budget to KRM", func(t *testing.T) {
			podGroupAssigner := krmConfigFor(t, defaultRunaiConfig()).Spec.PodGroupAssigner
			require.NotNil(t, podGroupAssigner.Service)
			assert.Nil(t, podGroupAssigner.Service.Image)
			assert.Nil(t, podGroupAssigner.Service.PodDisruptionBudget)
		})

		t.Run("carries the webhook ports and replica count", func(t *testing.T) {
			podGroupAssigner := krmConfigFor(t, defaultRunaiConfig()).Spec.PodGroupAssigner
			require.NotNil(t, podGroupAssigner.ControllerService)
			require.NotNil(t, podGroupAssigner.ControllerService.Webhook)
			assert.Equal(t, ptr.To(int32(443)), podGroupAssigner.ControllerService.Webhook.Port)
			assert.Equal(t, ptr.To(int32(8443)), podGroupAssigner.ControllerService.Webhook.TargetPort)
			require.NotNil(t, podGroupAssigner.Replicas)
		})

		t.Run("carries resources through", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			podGroupAssigner := krmConfigFor(t, runaiConfig).Spec.PodGroupAssigner
			require.NotNil(t, podGroupAssigner.Service.Resources)
		})

		t.Run("preserves an overridden client rate", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.K8sClientConfig.QPS = ptr.To(17)

			podGroupAssigner := krmConfigFor(t, runaiConfig).Spec.PodGroupAssigner
			assert.Equal(t, ptr.To(17), podGroupAssigner.Service.K8sClientConfig.QPS)
		})

		t.Run("carries the enablement toggle through", func(t *testing.T) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.Enabled = ptr.To(false)

			podGroupAssigner := krmConfigFor(t, runaiConfig).Spec.PodGroupAssigner
			assert.Equal(t, ptr.To(false), podGroupAssigner.Service.Enabled)
		})
	})
}
