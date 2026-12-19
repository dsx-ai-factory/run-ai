/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	kaicommon "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1/common"
	kaiv1alpha1 "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	clustercommonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runaicommon "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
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

func krmConfigFor(runaiConfig *runaiv1.RunaiConfig, objects ...client.Object) *kaiv1alpha1.KRMConfig {
	Expect(kaiv1alpha1.AddToScheme(scheme.Scheme)).To(Succeed())
	k8sClient := fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(objects...).Build()

	resource, err := KRMConfigForRunaiConfig(context.TODO(), k8sClient, runaiConfig)
	Expect(err).NotTo(HaveOccurred())
	Expect(resource).NotTo(BeNil())

	return resource.(*kaiv1alpha1.KRMConfig)
}

func argoAdmissionFixtures() (*admissionv1.ValidatingWebhookConfiguration, *admissionv1.MutatingWebhookConfiguration) {
	clientConfig := func(path string) admissionv1.WebhookClientConfig {
		return admissionv1.WebhookClientConfig{
			CABundle: []byte("test-ca"),
			Service:  &admissionv1.ServiceReference{Namespace: "runai", Name: "anyworkload-controller", Path: &path},
		}
	}
	return &admissionv1.ValidatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: clustercommonconstants.ArgoSetupValidationName},
		Webhooks: []admissionv1.ValidatingWebhook{
			{ClientConfig: clientConfig(clustercommonconstants.ArgoSetupPodValidationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
			{ClientConfig: clientConfig(clustercommonconstants.ArgoSetupResourceValidationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
		},
	}, &admissionv1.MutatingWebhookConfiguration{
		ObjectMeta: metav1.ObjectMeta{Name: clustercommonconstants.ArgoSetupMutationName},
		Webhooks: []admissionv1.MutatingWebhook{
			{ClientConfig: clientConfig(clustercommonconstants.ArgoSetupPodMutationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
			{ClientConfig: clientConfig(clustercommonconstants.ArgoSetupServiceMutationPath), FailurePolicy: ptr.To(admissionv1.Fail)},
		},
	}
}

var _ = Describe("KRMConfigForRunaiConfig", func() {
	It("names the singleton and takes the namespace from the RunaiConfig", func() {
		krmConfig := krmConfigFor(defaultRunaiConfig())

		Expect(krmConfig.GetName()).To(Equal(kaiv1alpha1.KRMConfigSingletonName))
		Expect(krmConfig.Spec.Namespace).To(Equal("runai"))
	})

	It("pins the vocabulary the scheduler was installed with", func() {
		global := krmConfigFor(defaultRunaiConfig()).Spec.Global
		Expect(global).NotTo(BeNil())

		Expect(global.SchedulerName).To(Equal(ptr.To(clustercommonconstants.RunaiScheduler)))
		Expect(global.QueueLabelKey).To(Equal(ptr.To(clustercommonconstants.RunaiQueueLabel)))
		Expect(global.NodePoolLabelKey).To(Equal(ptr.To(clustercommonconstants.NodePoolNameLabel)))
		// Deliberately the same key as QueueLabelKey.
		Expect(global.NamespaceProjectLabelKey).To(Equal(ptr.To(clustercommonconstants.RunaiQueueLabel)))
		Expect(global.ProjectLabelKey).To(Equal(ptr.To(clustercommonconstants.RunaiProjectLabel)))
		Expect(global.FinalizerDomain).To(Equal(ptr.To(clustercommonconstants.RunaiOrgDomain)))
		Expect(global.EnforceSchedulerAnnotationKey).
			To(Equal(ptr.To(clustercommonconstants.EnforceSchedulerAnnotationName)))
	})

	// The mode reaches KRM only through this CR: the chart renders no KRMConfig
	// in external mode, so a mode that does not survive the conversion leaves
	// every KRM-deployed service on the image default instead of the requested one.
	DescribeTable("carries the FIPS mode onto the CR",
		func(fipsMode string, expected *kaiv1alpha1.FipsMode) {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.Internal.Global.FipsMode = fipsMode

			Expect(krmConfigFor(runaiConfig).Spec.Global.FipsMode).To(Equal(expected))
		},
		Entry("off", "off", ptr.To(kaiv1alpha1.FipsModeOff)),
		Entry("on", "on", ptr.To(kaiv1alpha1.FipsModeOn)),
		Entry("only", "only", ptr.To(kaiv1alpha1.FipsModeOnly)),
		// Left unset so KRM applies its own default, rather than pinning a mode
		// the services cannot honour.
		Entry("unset", "", nil),
		Entry("unrecognised", "enabled", nil),
	)

	// KRM owns the repository, name and default tag of its services, so an image
	// is passed only to pin one by digest. The tag carries the digest because
	// KRM's image type has no digest field of its own.
	Context("image digests", func() {
		digest := "sha256:" + strings.Repeat("c", 64)

		It("leaves every KRM service image to KRM when no digest is set", func() {
			spec := krmConfigFor(defaultRunaiConfig()).Spec
			Expect(spec.NodePoolController.Service.Image).To(BeNil())
			Expect(spec.PodGroupAssigner.Service.Image).To(BeNil())
			Expect(spec.ProjectController.Service.Image).To(BeNil())
		})

		It("pins each service by digest independently", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.NodePoolController.Image.Tag = ptr.To("v1.2.3")
			runaiConfig.Spec.NodePoolController.Image.Digest = ptr.To(digest)
			runaiConfig.Spec.ProjectController.Image.Tag = ptr.To("v1.2.3")
			runaiConfig.Spec.ProjectController.Image.Digest = ptr.To(digest)

			spec := krmConfigFor(runaiConfig).Spec
			Expect(spec.NodePoolController.Service.Image).
				To(Equal(&kaicommon.Image{Tag: ptr.To("v1.2.3@" + digest)}))
			Expect(spec.ProjectController.Service.Image).
				To(Equal(&kaicommon.Image{Tag: ptr.To("v1.2.3@" + digest)}))
			Expect(spec.PodGroupAssigner.Service.Image).To(BeNil())
		})

		It("passes an explicit tag on its own, so each service can run its own version", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.NodePoolController.Image.Tag = ptr.To("v1.2.3")
			runaiConfig.Spec.ProjectController.Image.Tag = ptr.To("v1.2.4")

			spec := krmConfigFor(runaiConfig).Spec
			Expect(spec.NodePoolController.Service.Image).To(Equal(&kaicommon.Image{Tag: ptr.To("v1.2.3")}))
			Expect(spec.ProjectController.Service.Image).To(Equal(&kaicommon.Image{Tag: ptr.To("v1.2.4")}))
			Expect(spec.PodGroupAssigner.Service.Image).To(BeNil())
		})

		It("does not send a tag that is just the Run:ai default version", func() {
			GinkgoT().Setenv("IMG_DEFAULT_VERSION", "3.0.20")
			runaiConfig := defaultRunaiConfig()
			Expect(runaiConfig.Spec.NodePoolController.Image.Tag).To(Equal(ptr.To("3.0.20")))

			Expect(krmConfigFor(runaiConfig).Spec.NodePoolController.Service.Image).To(BeNil())
		})

		It("gives a digest-only image a valid tag when no default version is set", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.Image.Tag = ptr.To("")
			runaiConfig.Spec.PodGroupAssigner.Image.Digest = ptr.To(digest)

			image := krmConfigFor(runaiConfig).Spec.PodGroupAssigner.Service.Image
			Expect(image).NotTo(BeNil())
			Expect(image.Tag).To(Equal(ptr.To(runaicommon.DigestOnlyTag + "@" + digest)))
		})

		It("never sends the registry or name, which are KRM's", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.Image.Digest = ptr.To(digest)

			image := krmConfigFor(runaiConfig).Spec.PodGroupAssigner.Service.Image
			Expect(image).NotTo(BeNil())
			Expect(image.Repository).To(BeNil())
			Expect(image.Name).To(BeNil())
			Expect(image.PullPolicy).To(BeNil())
		})
	})

	It("leaves leader election to KRM", func() {
		Expect(krmConfigFor(defaultRunaiConfig()).Spec.Global.LeaderElection).To(BeNil())
	})

	It("asks for both service monitors", func() {
		serviceMonitor := krmConfigFor(defaultRunaiConfig()).Spec.Global.ServiceMonitor
		Expect(serviceMonitor).NotTo(BeNil())
		Expect(serviceMonitor.Enabled).To(Equal(ptr.To(true)))
		Expect(serviceMonitor.Accounting).To(Equal(ptr.To(true)))
	})

	Context("project-controller", func() {
		It("turns both validating webhooks off, since the agent serves them", func() {
			projectController := krmConfigFor(defaultRunaiConfig()).Spec.ProjectController
			Expect(projectController).NotTo(BeNil())
			Expect(projectController.Webhooks.EnableProjectValidation).To(Equal(ptr.To(false)))
			Expect(projectController.Webhooks.EnableDepartmentValidation).To(Equal(ptr.To(false)))
			Expect(projectController.ControllerService.Webhook).To(BeNil())
		})

		It("carries the per-project feature toggles", func() {
			features := krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.Features
			Expect(features.CreateNamespaces).To(Equal(ptr.To(true)))
			Expect(features.CreateRoleBindings).To(Equal(ptr.To(true)))
			Expect(features.LimitRange).To(Equal(ptr.To(false)))
		})

		It("leaves namespace deletion on project deletion off by default", func() {
			runaiConfig := defaultRunaiConfig()
			Expect(runaiConfig.Spec.ProjectController.DeleteNamespaceOnProjectDeletion).To(Equal(ptr.To(false)))
			Expect(projectControllerDeletesNamespaces(runaiConfig.Spec.ProjectController)).To(BeFalse())
		})

		It("deletes namespaces on project deletion only when it also creates them", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.DeleteNamespaceOnProjectDeletion = ptr.To(true)
			Expect(projectControllerDeletesNamespaces(runaiConfig.Spec.ProjectController)).To(BeTrue())

			runaiConfig.Spec.ProjectController.CreateNamespaces = ptr.To(false)
			Expect(projectControllerDeletesNamespaces(runaiConfig.Spec.ProjectController)).To(BeFalse())
		})

		It("carries the runai label vocabulary", func() {
			args := krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.Args
			Expect(args.ProjectNamePrefix).To(Equal(ptr.To(clustercommonconstants.NamespaceRunAi)))
			Expect(args.ProjectIDLabelKey).To(Equal(ptr.To(clustercommonconstants.ProjectIdLabel)))
			Expect(args.QueueDepartmentNameLabelKey).
				To(Equal(ptr.To(clustercommonconstants.QueueDepartmentNameLabel)))
			Expect(args.LimitRangeName).To(Equal(ptr.To(clustercommonconstants.RunaiLimitRangeName)))
		})

		It("translates verbosity into the debug flag", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.Args.Verbosity = ptr.To(-1)
			Expect(krmConfigFor(runaiConfig).Spec.ProjectController.Args.Debug).To(Equal(ptr.To(true)))

			runaiConfig.Spec.ProjectController.Args.Verbosity = ptr.To(0)
			Expect(krmConfigFor(runaiConfig).Spec.ProjectController.Args.Debug).To(Equal(ptr.To(false)))
		})

		It("carries the profiler port as a number", func() {
			profiling := krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.Profiling
			Expect(profiling).NotTo(BeNil())
			Expect(profiling.APIPort).NotTo(BeNil())
		})

		It("carries every deletion blocker onto the CR", func() {
			blockers := krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.DeleteBlockers
			Expect(blockers).To(HaveLen(12))

			var displayNames []string
			for _, blocker := range blockers {
				displayNames = append(displayNames, blocker.DisplayName)
			}
			Expect(displayNames).To(ContainElements("Workloads", "DataVolumes", "Secrets", "Pvcs"))
		})

		It("scopes the Secret and PVC blockers to project-scoped objects", func() {
			blockers := krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.DeleteBlockers
			for _, blocker := range blockers {
				if blocker.Kind == "Secret" || blocker.Kind == "PersistentVolumeClaim" {
					Expect(blocker.LabelSelector).NotTo(BeNil())
				}
			}
		})

		It("carries the per-project role bindings KRM now owns", func() {
			validating, mutating := argoAdmissionFixtures()
			projectController := krmConfigFor(defaultRunaiConfig(), validating, mutating).Spec.ProjectController
			Expect(projectController.ExtraProjectRoleBindings).To(HaveLen(19))

			var names []string
			for _, binding := range projectController.ExtraProjectRoleBindings {
				names = append(names, binding.Name)
				Expect(binding.ServiceAccountName).NotTo(BeEmpty())
				if binding.Name == "runai-argo-workflow" {
					Expect(binding.ServiceAccountName).To(Equal("default"))
					Expect(binding.BindProjectServiceAccount).To(HaveValue(BeTrue()))
				} else {
					Expect(binding.BindProjectServiceAccount).To(BeNil())
				}
			}
			Expect(names).To(ContainElements("runai-agent", "cluster-sync", "anyworkload-controller", "inference-endpoint-controller", "runai-argo-workflow"))
			// KRM's controller reaches project namespaces cluster-wide, and the Run:ai
			// service account this bound no longer exists.
			Expect(names).NotTo(ContainElement("runai-project-controller-project"))
			Expect(names).NotTo(ContainElements(openShiftSCCBindings))
		})

		It("omits the Argo grant until both fail-closed webhook configurations are installed", func() {
			validating, mutating := argoAdmissionFixtures()
			Expect(krmConfigFor(defaultRunaiConfig(), validating).Spec.ProjectController.ExtraProjectRoleBindings).To(HaveLen(18))
			mutating.Webhooks[0].FailurePolicy = ptr.To(admissionv1.Ignore)
			Expect(krmConfigFor(defaultRunaiConfig(), validating, mutating).Spec.ProjectController.ExtraProjectRoleBindings).To(HaveLen(18))
		})

		It("omits the Argo binding when the admission controller is disabled", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.AnyworkloadController.Enabled = ptr.To(false)
			validating, mutating := argoAdmissionFixtures()
			var names []string
			for _, binding := range krmConfigFor(runaiConfig, validating, mutating).Spec.ProjectController.ExtraProjectRoleBindings {
				names = append(names, binding.Name)
			}
			Expect(names).NotTo(ContainElement("runai-argo-workflow"))
		})

		It("omits the Argo binding when KRM role binding creation is disabled", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.CreateRoleBindings = ptr.To(false)
			validating, mutating := argoAdmissionFixtures()
			Expect(krmConfigFor(runaiConfig, validating, mutating).Spec.ProjectController.ExtraProjectRoleBindings).To(HaveLen(18))
		})

		It("adds the OpenShift SCC bindings against the project's own service account", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.Internal.Global.Platform.KubernetesFlavor = runv1internal.KubernetesFlavorOpenShift

			bindings := krmConfigFor(runaiConfig).Spec.ProjectController.ExtraProjectRoleBindings
			Expect(bindings).To(HaveLen(21))

			found := map[string]kaiv1alpha1.ProjectRoleBinding{}
			for _, binding := range bindings {
				found[binding.Name] = binding
			}
			for _, name := range openShiftSCCBindings {
				Expect(found).To(HaveKey(name))
				// Jupyter, S3 and hostpath all need the project namespace's own
				// default account, not the install namespace's.
				Expect(found[name].ServiceAccountName).To(Equal("default"))
				Expect(found[name].BindProjectServiceAccount).To(HaveValue(BeTrue()))
				// KRM defaults ClusterRoleName to Name.
				Expect(found[name].ClusterRoleName).To(BeEmpty())
			}
		})

		It("leaves the limit range binding to KRM's builtin", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.ProjectController.LimitRange = ptr.To(true)

			var names []string
			for _, b := range krmConfigFor(runaiConfig).Spec.ProjectController.ExtraProjectRoleBindings {
				names = append(names, b.Name)
			}
			Expect(names).NotTo(ContainElement(ContainSubstring("limit-range")))
		})

		It("leaves the role bindings ConfigMap name to KRM", func() {
			Expect(krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.RoleBindingsConfigMapName).To(BeNil())
		})

		It("passes no extra args, since KRM's operator derives them from the CR", func() {
			Expect(krmConfigFor(defaultRunaiConfig()).Spec.ProjectController.ExtraArgs).To(BeEmpty())
		})
	})

	Context("nodepool-controller", func() {
		It("turns the NodePool validating webhook off", func() {
			nodePoolController := krmConfigFor(defaultRunaiConfig()).Spec.NodePoolController
			Expect(nodePoolController).NotTo(BeNil())
			Expect(nodePoolController.Webhooks.EnableNodePoolValidation).To(Equal(ptr.To(false)))
			Expect(nodePoolController.ControllerService.Webhook).To(BeNil())
		})

		It("names both published ports", func() {
			controllerService := krmConfigFor(defaultRunaiConfig()).Spec.NodePoolController.ControllerService
			Expect(controllerService.Metrics.Name).To(Equal(ptr.To("metrics")))
			Expect(controllerService.Metrics.Port).To(Equal(ptr.To(int32(9400))))
			Expect(controllerService.NodePoolMetrics.Name).To(Equal(ptr.To("np-metrics")))
			Expect(controllerService.NodePoolMetrics.Port).To(Equal(ptr.To(int32(8080))))
		})

		It("carries the runai vocabulary the binary does not default to", func() {
			args := krmConfigFor(defaultRunaiConfig()).Spec.NodePoolController.Args
			Expect(args.MetricsNamespace).To(Equal(ptr.To(clustercommonconstants.NamespaceRunAi)))
			Expect(args.ExcludedNodepoolName).To(Equal(ptr.To(clustercommonconstants.ExcludedNodepoolName)))
			Expect(args.ManagedNodesConfigName).To(Equal(ptr.To(clustercommonconstants.ManagedNodesConfigName)))
			Expect(args.ToExcludeLabel).To(Equal(ptr.To(clustercommonconstants.ShouldBeExcludedLabelKey)))
			Expect(args.SchedulingShardArgs).NotTo(BeNil())
		})

		It("passes the flags KRMConfig does not model as extra args", func() {
			nodePoolController := krmConfigFor(defaultRunaiConfig()).Spec.NodePoolController
			Expect(nodePoolController.ExtraArgs).To(ContainElements(
				"--scheduler-namespace=runai",
				"--cpu-worker-node-label-key=node-role.kubernetes.io/runai-cpu-worker",
				"--gpu-worker-node-label-key=node-role.kubernetes.io/runai-gpu-worker",
				"--mig-worker-node-label-key=node-role.kubernetes.io/runai-mig-enabled",
				"--uninstall-detection-ref=run.ai/v1/Cluster//cluster",
			))
		})
	})

	Context("pod-group-assigner", func() {
		It("turns the Pod webhook off, since runai's admission-controller serves it", func() {
			podGroupAssigner := krmConfigFor(defaultRunaiConfig()).Spec.PodGroupAssigner
			Expect(podGroupAssigner).NotTo(BeNil())
			Expect(podGroupAssigner.Webhooks).NotTo(BeNil())
			Expect(podGroupAssigner.Webhooks.EnablePodWebhook).To(Equal(ptr.To(false)))
		})

		It("carries the client rate on the service, not as extra args", func() {
			podGroupAssigner := krmConfigFor(defaultRunaiConfig()).Spec.PodGroupAssigner
			Expect(podGroupAssigner.ExtraArgs).To(BeEmpty())
			Expect(podGroupAssigner.Service.K8sClientConfig).NotTo(BeNil())
			// KAI would otherwise default these to 20/100.
			Expect(podGroupAssigner.Service.K8sClientConfig.QPS).To(Equal(ptr.To(50)))
			Expect(podGroupAssigner.Service.K8sClientConfig.Burst).To(Equal(ptr.To(300)))
		})

		It("leaves image and disruption budget to KRM", func() {
			podGroupAssigner := krmConfigFor(defaultRunaiConfig()).Spec.PodGroupAssigner
			Expect(podGroupAssigner.Service).NotTo(BeNil())
			Expect(podGroupAssigner.Service.Image).To(BeNil())
			Expect(podGroupAssigner.Service.PodDisruptionBudget).To(BeNil())
		})

		It("carries the webhook ports and replica count", func() {
			podGroupAssigner := krmConfigFor(defaultRunaiConfig()).Spec.PodGroupAssigner
			Expect(podGroupAssigner.ControllerService).NotTo(BeNil())
			Expect(podGroupAssigner.ControllerService.Webhook).NotTo(BeNil())
			Expect(podGroupAssigner.ControllerService.Webhook.Port).To(Equal(ptr.To(int32(443))))
			Expect(podGroupAssigner.ControllerService.Webhook.TargetPort).To(Equal(ptr.To(int32(8443))))
			Expect(podGroupAssigner.Replicas).NotTo(BeNil())
		})

		It("carries resources through", func() {
			runaiConfig := defaultRunaiConfig()
			podGroupAssigner := krmConfigFor(runaiConfig).Spec.PodGroupAssigner
			Expect(podGroupAssigner.Service.Resources).NotTo(BeNil())
		})

		It("preserves an overridden client rate", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.K8sClientConfig.QPS = ptr.To(17)

			podGroupAssigner := krmConfigFor(runaiConfig).Spec.PodGroupAssigner
			Expect(podGroupAssigner.Service.K8sClientConfig.QPS).To(Equal(ptr.To(17)))
		})

		It("carries the enablement toggle through", func() {
			runaiConfig := defaultRunaiConfig()
			runaiConfig.Spec.PodGroupAssigner.Enabled = ptr.To(false)

			podGroupAssigner := krmConfigFor(runaiConfig).Spec.PodGroupAssigner
			Expect(podGroupAssigner.Service.Enabled).To(Equal(ptr.To(false)))
		})
	})
})
