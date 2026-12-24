/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package networkstatus

import (
	"context"
	"fmt"
	"net/url"
	"slices"

	endpoints "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/endpoints"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1alpha1"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	distributedInferenceWorkloadType = "DistributedInference"
	distributedInferenceServicePort  = "serving-port"
	defaultHTTPServicePort           = int32(80)
)

// networkingInputService is a Service of the WorkloadRunner networking input.
type networkingInputService struct {
	name string
	// authProxyName is the Service the networking plugin puts in front of name
	// when protected is set. It is empty for the legacy networking shape.
	authProxyName string
	// protected reports that the networking input has auth on the Service, so
	// callers must go through the auth proxy and the Service itself skips the auth check.
	protected bool
}

// reconcileDistributedInferenceInternalURL publishes the cluster-local URL owned by an
// internal-only distributed-inference networking instruction. ExternalWorkload.spec.urls
// is the EWI-owned URL carrier consumed by cluster-sync and endpoint discovery.
func (n *NetworkStatusUpdater) reconcileDistributedInferenceInternalURL(
	ctx context.Context,
	externalWorkload *v1alpha1.ExternalWorkload,
) error {
	if externalWorkload == nil || externalWorkload.Spec.Type != distributedInferenceWorkloadType {
		return nil
	}

	workloadRunnerName := externalWorkload.Labels[commonconstants.WorkloadRunnerNameLabel]
	if workloadRunnerName == "" {
		return nil
	}

	workloadRunner := &dromosv1alpha1.WorkloadRunner{}
	if err := n.cachedClient.Get(ctx, types.NamespacedName{
		Name: workloadRunnerName, Namespace: externalWorkload.Namespace,
	}, workloadRunner); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("get WorkloadRunner %s/%s: %w", externalWorkload.Namespace, workloadRunnerName, err)
	}

	services, hasExternalAccess, err := distributedInferenceNetworkingInput(workloadRunner)
	if err != nil {
		return fmt.Errorf("read WorkloadRunner %s/%s networking input: %w",
			externalWorkload.Namespace, workloadRunnerName, err)
	}

	desiredURLs := preserveHigherPriorityDistributedInferenceURLs(
		externalWorkload.Spec.Urls,
		externalWorkload.Namespace,
		services,
	)
	if len(desiredURLs) == 0 && !hasExternalAccess {
		desiredURL, err := n.distributedInferenceInternalServiceURL(
			ctx, externalWorkload.Namespace, services)
		if err != nil {
			return err
		}
		if desiredURL != "" {
			desiredURLs = []string{desiredURL}
		}
	}
	if slices.Equal(externalWorkload.Spec.Urls, desiredURLs) {
		return nil
	}

	updatedExternalWorkload := externalWorkload.DeepCopy()
	updatedExternalWorkload.Spec.Urls = desiredURLs
	if err := n.cachedClient.Patch(ctx, updatedExternalWorkload, client.MergeFrom(externalWorkload)); err != nil {
		return fmt.Errorf("patch ExternalWorkload %s/%s internal URL: %w",
			externalWorkload.Namespace, externalWorkload.Name, err)
	}
	externalWorkload.Spec.Urls = desiredURLs
	return nil
}

// distributedInferenceNetworkingInput normalizes the two networking input shapes
// supported by the WorkloadRunner networking plugin. Generated-native workloads use
// the run.ai/endpoints annotation, while older clients use spec.instructions.networking.
// A Service is protected when the plugin puts an auth proxy in front of it: the Service
// has auth and its endpoint has no inference routing. The internal URL is published only
// without external access, which inference routing requires, so auth alone decides here.
func distributedInferenceNetworkingInput(
	workloadRunner *dromosv1alpha1.WorkloadRunner,
) ([]networkingInputService, bool, error) {
	var legacyNetworking *dromosv1alpha1.NetworkingConfig
	if workloadRunner.Spec.Instructions != nil {
		legacyNetworking = workloadRunner.Spec.Instructions.Networking
	}

	endpointConfig, err := endpoints.Get(workloadRunner)
	if err != nil {
		return nil, false, err
	}
	if legacyNetworking != nil && endpointConfig != nil {
		return nil, false, fmt.Errorf("spec.instructions.networking and the %s annotation are mutually exclusive",
			endpoints.Annotation)
	}

	if endpointConfig != nil {
		services := make([]networkingInputService, 0)
		hasExternalAccess := false
		for i := range endpointConfig.Endpoints {
			endpoint := &endpointConfig.Endpoints[i]
			hasExternalAccess = hasExternalAccess || endpoint.ExternalAccess != nil
			for j := range endpoint.Services {
				service := &endpoint.Services[j]
				serviceName := ""
				if service.Create != nil {
					serviceName = service.Create.Name
				} else if service.Ref != nil {
					serviceName = service.Ref.Name
				}
				services = appendUniqueService(services, networkingInputService{
					name:          serviceName,
					authProxyName: endpoints.AuthProxyName(serviceName),
					protected:     service.Auth != nil,
				})
			}
		}
		return services, hasExternalAccess, nil
	}

	if legacyNetworking == nil {
		return nil, false, nil
	}
	services := make([]networkingInputService, 0, len(legacyNetworking.Services))
	for i := range legacyNetworking.Services {
		// The legacy shape rejects auth without external access at admission, so
		// a legacy Service never has an internal URL behind an auth proxy.
		services = appendUniqueService(services, networkingInputService{
			name: configuredServiceName(legacyNetworking.Services[i]),
		})
	}
	return services, legacyNetworking.ExternalAccess != nil, nil
}

func appendUniqueService(
	services []networkingInputService,
	service networkingInputService,
) []networkingInputService {
	if service.name == "" || slices.ContainsFunc(services, func(existing networkingInputService) bool {
		return existing.name == service.name
	}) {
		return services
	}
	return append(services, service)
}

func (n *NetworkStatusUpdater) distributedInferenceInternalServiceURL(
	ctx context.Context,
	namespace string,
	services []networkingInputService,
) (string, error) {
	for _, configured := range services {
		service := &corev1.Service{}
		if err := n.cachedClient.Get(ctx, types.NamespacedName{Name: configured.name, Namespace: namespace}, service); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return "", fmt.Errorf("get Service %s/%s: %w", namespace, configured.name, err)
		}
		if service.Spec.Type != corev1.ServiceTypeClusterIP {
			continue
		}

		for _, port := range service.Spec.Ports {
			if port.Name != distributedInferenceServicePort || port.Port <= 0 {
				continue
			}
			if configured.protected {
				return clusterLocalServiceURL(configured.authProxyName, namespace, endpoints.AuthProxyServicePort), nil
			}
			return clusterLocalServiceURL(service.Name, namespace, port.Port), nil
		}
	}

	return "", nil
}

func clusterLocalServiceHost(serviceName, namespace string) string {
	return fmt.Sprintf("%s.%s.svc.cluster.local", serviceName, namespace)
}

func clusterLocalServiceURL(serviceName, namespace string, port int32) string {
	host := clusterLocalServiceHost(serviceName, namespace)
	if port != defaultHTTPServicePort {
		host = fmt.Sprintf("%s:%d", host, port)
	}
	return protocolHTTP + "://" + host
}

func preserveHigherPriorityDistributedInferenceURLs(
	existingURLs []string,
	namespace string,
	services []networkingInputService,
) []string {
	preservedURLs := make([]string, 0, len(existingURLs))
	for _, existingURL := range existingURLs {
		if !isManagedDistributedInferenceURL(existingURL, namespace, services) {
			preservedURLs = append(preservedURLs, existingURL)
		}
	}

	if len(preservedURLs) == 0 {
		return nil
	}
	return preservedURLs
}

func configuredServiceName(configuredService dromosv1alpha1.NetworkingServiceItem) string {
	if configuredService.Create != nil {
		return configuredService.Create.Name
	}
	if configuredService.Ref != nil {
		return configuredService.Ref.Name
	}
	return ""
}

func isManagedDistributedInferenceURL(
	rawURL string,
	namespace string,
	services []networkingInputService,
) bool {
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Scheme != protocolHTTP || parsedURL.User != nil ||
		(parsedURL.Path != "" && parsedURL.Path != "/") || parsedURL.RawQuery != "" || parsedURL.Fragment != "" {
		return false
	}

	// Both addresses are managed whatever the current auth setting is, so the
	// URL published before auth was added or removed is replaced.
	for _, service := range services {
		if parsedURL.Hostname() == clusterLocalServiceHost(service.name, namespace) {
			return true
		}
		if service.authProxyName != "" &&
			parsedURL.Hostname() == clusterLocalServiceHost(service.authProxyName, namespace) {
			return true
		}
	}
	return false
}
