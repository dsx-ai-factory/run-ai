/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	runaipublic "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/common/runaipublic"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"
	outils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/utils"
	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	anyworkload_controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/anyworkload-controller"
	runv1_internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	ArgoSetupSigningKeyEnv        = "ARGO_SETUP_SIGNING_KEY"
	ArgoSetupTrustedControllerEnv = "ARGO_SETUP_TRUSTED_CONTROLLER"
	RunaiAdsEncryptionKeyEnvVar   = "RUNAI_ADS_ENCRYPTION_KEY"
	RunaiAdsEncryptionKeyName     = "key"
	RunaiAdsSecretName            = "runai-ads-key" // #nosec G101 -- Kubernetes object name, not a credential.
	RuntimeRulesOperandName       = "runtime-rules"
	TemplatesEnabledEnvVar        = "RUNAI_OAUTH2_PROXY_TEMPLATES_ENABLED"
)

type DeploymentResource struct {
	operandName string
	k8sReader   client.Reader
	runaiConfig *runaiv1.RunaiConfig
}

func NewDeploymentResource(operandName string, k8sReader client.Reader, runaiConfig *runaiv1.RunaiConfig) *DeploymentResource {
	return &DeploymentResource{
		operandName: operandName,
		k8sReader:   k8sReader,
		runaiConfig: runaiConfig,
	}
}

func (d *DeploymentResource) OperandName() string {
	return d.operandName
}

func (d *DeploymentResource) Object(ctx context.Context) (client.Object, error) {
	var (
		name                = d.operandName
		deploymentNamespace = d.runaiConfig.GetNamespace()

		internal = d.runaiConfig.Spec.Internal
		config   = d.runaiConfig.Spec.AnyworkloadController
		image    = config.Image
	)
	deployment := &appsv1.Deployment{}

	// Get the existing deployment if it exists to consume any cluster-set values
	err := d.k8sReader.Get(ctx, types.NamespacedName{
		Name:      name,
		Namespace: deploymentNamespace,
	}, deployment)
	if err != nil && !errors.IsNotFound(err) {
		return nil, err
	}

	deployment.Name = name
	deployment.Namespace = deploymentNamespace

	deployment.Labels = outils.InitMapIfNil(deployment.Labels)
	deployment.Labels["app"] = name

	deployment.Spec.Replicas = ptr.To(int32(1))
	deployment.Spec.Selector = &metav1.LabelSelector{
		MatchLabels: map[string]string{
			"app": name,
		},
	}

	deployment.Spec.Template.Name = name
	deployment.Spec.Template.Labels = outils.InitMapIfNil(deployment.Spec.Template.Labels)
	deployment.Spec.Template.Labels["app"] = name
	deployment.Spec.Template.Labels["run.ai/legacy-ownership-webhook-serving"] = "true"
	deployment.Spec.Template.Labels["run.ai/workloadrunner-ownership-webhook-serving"] = "v1"

	webhookCertVolumeMounts := []v1.VolumeMount{
		{
			Name:      "webhook-certs",
			MountPath: "/etc/webhook/certs",
			ReadOnly:  true,
		},
	}
	allVolumeMounts := append(outils.GlobalVolumeMounts(d.runaiConfig), webhookCertVolumeMounts...)

	webhookCertVolumes := []v1.Volume{
		{
			Name: "webhook-certs",
			VolumeSource: v1.VolumeSource{
				Secret: &v1.SecretVolumeSource{
					SecretName: "runai-anyworkload-controller-tls-secret",
				},
			},
		},
	}
	allVolumes := append(outils.GlobalVolumes(d.runaiConfig), webhookCertVolumes...)
	snapshotCRDInstalled, snapshotAgentNodeSelector := d.snapshotSettings(ctx)
	envVars, err := d.buildEnvVars(config, internal, snapshotCRDInstalled, snapshotAgentNodeSelector)
	if err != nil {
		return nil, fmt.Errorf("build anyworkload-controller environment: %w", err)
	}
	snapshotOperator := d.snapshotOperator(ctx)
	envVars = append(envVars,
		v1.EnvVar{
			// Whether Snapshot sets its seccomp profile on capture pods. The restore
			// webhook sets it on restore pods only then.
			Name:  "SNAPSHOT_SECCOMP_PROFILE_APPLIED",
			Value: strconv.FormatBool(snapshotSeccompProfileApplied(snapshotOperator)),
		},
		v1.EnvVar{
			// The installed Snapshot release, which a snapshot profile can be too
			// new for. Empty when the operator isn't labelled with it.
			Name:  "SNAPSHOT_VERSION",
			Value: snapshotOperator.Labels[snapshotVersionLabel],
		})

	deployment.Spec.Template.Spec = v1.PodSpec{
		ServiceAccountName: name,
		Affinity: outils.MergeAffinities(config.Affinity, d.runaiConfig.Spec.Global.Affinity,
			deployment.Spec.Selector.MatchLabels, d.runaiConfig.Spec.Global.RequireDefaultPodAntiAffinity),
		Tolerations: outils.GetTolerations(d.runaiConfig),
		Containers: []v1.Container{
			{
				Name:            name,
				SecurityContext: outils.GlobalSecurityContext(d.runaiConfig),
				Image:           image.Reference(),
				ImagePullPolicy: image.PullPolicy,
				VolumeMounts:    allVolumeMounts,
				Env:             envVars,
				Ports: []v1.ContainerPort{
					{
						ContainerPort: int32(*config.Metrics.TargetPort),
						Name:          "metrics",
					},
				},
				Resources: v1.ResourceRequirements(*config.Resources),
			},
		},
		ImagePullSecrets: outils.GetGlobalImagePullSecrets(d.runaiConfig),
		Volumes:          allVolumes,
	}

	return deployment, nil
}

func (d *DeploymentResource) Status(ctx context.Context) error {
	resource, err := d.Object(ctx)
	if err != nil {
		return err
	}

	deployment := resource.(*appsv1.Deployment)
	if deployment.GetUID() == "" {
		return fmt.Errorf("deployment [%s] is missing", deployment.GetName())
	}

	deploymentStatus := deployment.Status
	if len(deploymentStatus.Conditions) == 0 {
		return fmt.Errorf("deployment [%s] has no conditions", deployment.GetName())
	}

	conditions := deploymentStatus.Conditions
	for _, condition := range conditions {
		if condition.Type == appsv1.DeploymentAvailable &&
			condition.Status == v1.ConditionStatus(metav1.ConditionTrue) {
			return nil
		}
	}

	return fmt.Errorf("deployment [%s] has not reached the Available condition", deployment.GetName())
}

func (d *DeploymentResource) Enabled() bool {
	return true
}

// snapshotSettings reports what the runai-public ConfigMap says about Snapshot.
//
// A ConfigMap that cannot be read yet — a fresh install reconciles this
// deployment before runai-public has been written — means no Snapshot rather
// than a failed reconcile, on the same principle as the detection itself: a
// cluster without Snapshot must behave exactly as it does today.
func (d *DeploymentResource) snapshotSettings(ctx context.Context) (bool, string) {
	handler := runaipublic.NewRunaiPublicHandler(ctx, d.k8sReader)

	crdInstalled, _, err := handler.IsSnapshotCRDInstalled()
	if err != nil || !crdInstalled {
		return false, ""
	}

	nodeSelector, err := handler.SnapshotAgentNodeSelector()
	if err != nil {
		return true, ""
	}
	return true, nodeSelector
}

// snapshotSourcePodSeccompFlag is the Snapshot operator's argument naming the
// seccomp profile it sets on capture pods. The Snapshot chart writes it empty
// with seccomp.applyToSourcePods off, and shows that value nowhere else the
// operator can read.
const snapshotSourcePodSeccompFlag = "--source-pod-seccomp-profile="

// snapshotVersionLabel is where the Snapshot chart puts the release it installs.
const snapshotVersionLabel = "app.kubernetes.io/version"

// snapshotOperator is the Snapshot operator's Deployment, read here rather than
// published in runai-public: only this deployment uses what it says. One that
// cannot be read comes back empty, and so says nothing.
func (d *DeploymentResource) snapshotOperator(ctx context.Context) *appsv1.Deployment {
	cfg := d.runaiConfig.Spec.Snapshot
	snapshotOperator := &appsv1.Deployment{}
	key := types.NamespacedName{Name: cfg.OperatorDeploymentName(), Namespace: cfg.GetNamespace()}
	if err := d.k8sReader.Get(ctx, key, snapshotOperator); err != nil {
		return &appsv1.Deployment{}
	}
	return snapshotOperator
}

// snapshotSeccompProfileApplied reports whether Snapshot sets its seccomp
// profile on capture pods. A Snapshot operator without the argument counts as
// setting it: that is what a Snapshot operator does when not told otherwise.
func snapshotSeccompProfileApplied(snapshotOperator *appsv1.Deployment) bool {
	for _, container := range snapshotOperator.Spec.Template.Spec.Containers {
		for _, arg := range container.Args {
			if profile, found := strings.CutPrefix(arg, snapshotSourcePodSeccompFlag); found {
				return profile != ""
			}
		}
	}
	return true
}

func (d *DeploymentResource) buildEnvVars(config *anyworkload_controller.AnyworkloadController, internal *runv1_internal.Internal,
	snapshotCRDInstalled bool, snapshotAgentNodeSelector string) ([]v1.EnvVar, error) {
	isOpenShift := internal != nil &&
		internal.Global != nil &&
		internal.Global.Platform != nil &&
		internal.Global.Platform.KubernetesFlavor == runv1_internal.KubernetesFlavorOpenShift
	gatewayAPIEnabled := d.runaiConfig.Spec.Global != nil &&
		d.runaiConfig.Spec.Global.GatewayAPI != nil &&
		ptr.Deref(d.runaiConfig.Spec.Global.GatewayAPI.Enabled, false)

	envVars := []v1.EnvVar{
		{
			Name:  "IS_OPENSHIFT",
			Value: strconv.FormatBool(isOpenShift),
		},
		{
			Name:  "GATEWAY_API_ENABLED",
			Value: strconv.FormatBool(gatewayAPIEnabled),
		},
		{
			Name:  "K8S_CLIENT_CONFIG_QPS",
			Value: strconv.Itoa(*config.K8sClientConfig.QPS),
		},
		{
			Name:  "K8S_CLIENT_CONFIG_BURST",
			Value: strconv.Itoa(*config.K8sClientConfig.Burst),
		},
		{
			Name:  "USE_DEBUG_LOG_LEVEL",
			Value: strconv.FormatBool(*config.UseDebugLogLevel),
		},
		{
			Name:  "ENABLE_MNNVL_SUPPORT",
			Value: strconv.FormatBool(*config.GPUNetworkAccelerationEnabled),
		},
		{
			Name:  "ENABLE_ELASTIC_COMPUTE_DOMAIN",
			Value: strconv.FormatBool(*config.EnableElasticComputeDomain),
		},
		{
			Name:  "ENABLE_STORAGE_PLUGIN",
			Value: strconv.FormatBool(*config.StoragePluginEnabled),
		},
		{
			Name:  "SNAPSHOT_ENABLED",
			Value: strconv.FormatBool(snapshotCRDInstalled),
		},
		{
			// Where the Snapshot node agent runs. Capture and restore pods can
			// only be scheduled on those nodes.
			Name:  "SNAPSHOT_AGENT_NODE_SELECTOR",
			Value: snapshotAgentNodeSelector,
		},
		{
			Name:  "METRICS_PORT",
			Value: strconv.Itoa(*config.Metrics.TargetPort),
		},
		{
			Name:  "MAX_MUTATION_ROUNDS",
			Value: strconv.Itoa(*config.MaxMutationRounds),
		},
		{
			Name: RunaiAdsEncryptionKeyEnvVar,
			ValueFrom: &v1.EnvVarSource{
				SecretKeyRef: &v1.SecretKeySelector{
					LocalObjectReference: v1.LocalObjectReference{
						Name: RunaiAdsSecretName,
					},
					Key: RunaiAdsEncryptionKeyName,
				},
			},
		},
		{
			Name: ArgoSetupSigningKeyEnv,
			ValueFrom: &v1.EnvVarSource{
				SecretKeyRef: &v1.SecretKeySelector{
					LocalObjectReference: v1.LocalObjectReference{Name: argoSetupSecretName},
					Key:                  argoSetupSecretKey,
				},
			},
		},
		{
			Name:  "GODEBUG",
			Value: outils.FipsGodebugValue(d.runaiConfig, "off"),
		},
	}

	if trustedController := os.Getenv(ArgoSetupTrustedControllerEnv); trustedController != "" {
		envVars = append(envVars, v1.EnvVar{Name: ArgoSetupTrustedControllerEnv, Value: trustedController})
	}

	// The agent and runtime-rules also update runners while restart ownership is active.
	var allowedServiceAccounts []string
	agentServiceAccount := outils.GetNMCServiceAccountNameOrDefault(d.runaiConfig, operands.RunaiAgentName)
	for _, name := range []string{d.operandName, agentServiceAccount, RuntimeRulesOperandName} {
		allowedServiceAccounts = append(allowedServiceAccounts, fmt.Sprintf("system:serviceaccount:%s:%s", d.runaiConfig.GetNamespace(), name))
	}
	for _, username := range outils.GetNMCAllowedServiceAccountUsernames(d.runaiConfig) {
		if !slices.Contains(allowedServiceAccounts, username) {
			allowedServiceAccounts = append(allowedServiceAccounts, username)
		}
	}
	envVars = append(envVars, v1.EnvVar{
		Name:  "RESTART_ALLOWED_SERVICE_ACCOUNTS",
		Value: strings.Join(allowedServiceAccounts, ","),
	})

	if internal != nil && internal.Global.ControlPlane.Config.GetResearcherService().OauthProxy.GetOidcIssuerUrl() != "" {
		envVars = append(envVars, v1.EnvVar{
			Name:  "OAUTH2_PROXY_OIDC_ISSUER_URL",
			Value: internal.Global.ControlPlane.Config.GetResearcherService().OauthProxy.GetOidcIssuerUrl(),
		})
	}

	if config.RunaiOauth2ProxyImage != nil {
		envVars = append(envVars, v1.EnvVar{
			Name:  "RUNAI_OAUTH2_PROXY_IMAGE",
			Value: config.RunaiOauth2ProxyImage.Reference(),
		})
	}
	envVars = append(envVars, v1.EnvVar{
		Name:  TemplatesEnabledEnvVar,
		Value: "true",
	})

	if config.RunaiOauth2ProxyRedisFQDN != nil {
		envVars = append(envVars, v1.EnvVar{
			Name:  "RUNAI_OAUTH2_PROXY_REDIS_FQDN",
			Value: *config.RunaiOauth2ProxyRedisFQDN,
		})
	}

	if config.RunaiOauth2ProxyWorkloadAuthSecretName != nil {
		envVars = append(envVars, v1.EnvVar{
			Name:  "RUNAI_OAUTH2_PROXY_WORKLOAD_AUTH_SECRET_NAME",
			Value: *config.RunaiOauth2ProxyWorkloadAuthSecretName,
		})
	}

	if config.RunaiOauth2ProxySessionStoreType != nil {
		envVars = append(envVars, v1.EnvVar{
			Name:  "RUNAI_OAUTH2_PROXY_SESSION_STORE_TYPE",
			Value: *config.RunaiOauth2ProxySessionStoreType,
		})
	}

	if config.RunaiOauth2ProxyUsernameLoaderImage != nil {
		envVars = append(envVars, v1.EnvVar{
			Name:  "RUNAI_OAUTH2_PROXY_USERNAME_LOADER_IMAGE",
			Value: config.RunaiOauth2ProxyUsernameLoaderImage.Reference(),
		})
	}

	if d.runaiConfig.Spec.Global != nil && d.runaiConfig.Spec.Global.Ingress != nil {
		if d.runaiConfig.Spec.Global.Ingress.Class != "" {
			envVars = append(envVars, v1.EnvVar{
				Name:  "INGRESS_CLASS",
				Value: d.runaiConfig.Spec.Global.Ingress.Class,
			})
		}
	}

	if gatewayAPIEnabled {
		gateway := d.runaiConfig.Spec.Global.GatewayAPI
		if gateway.Name == "" || gateway.Namespace == "" {
			return nil, fmt.Errorf("gatewayAPI is enabled but name=%q or namespace=%q is empty", gateway.Name, gateway.Namespace)
		}
		envVars = append(envVars,
			v1.EnvVar{Name: "GATEWAY_NAME", Value: gateway.Name},
			v1.EnvVar{Name: "GATEWAY_NAMESPACE", Value: gateway.Namespace},
		)
	}

	if config != nil {
		envVars = append(envVars, v1.EnvVar{
			Name:  "OPENSHIFT_ROUTE_TERMINATION_POLICY",
			Value: string(config.OpenshiftRouteConfiguration.GetTerminationPolicy()),
		})
	}

	if err := outils.AddWorkloadInjectedContainerResourcesEnvVarsIfConfigured(d.runaiConfig.Spec.Global, &envVars); err != nil {
		return nil, err
	}

	return envVars, nil
}
