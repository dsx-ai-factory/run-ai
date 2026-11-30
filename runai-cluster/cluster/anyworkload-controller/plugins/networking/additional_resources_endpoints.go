/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package networking

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	endpoints "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/endpoints"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile/issue"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

var ErrServiceMissingCreateAndRef = errors.New("endpoint service must set either create or ref")

var leaderWorkerSetGroupKind = schema.GroupKind{Group: constants.LwsGroup, Kind: constants.LwsKind}

func (p *Plugin) handleEndpointsAdditionalResources(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	cfg *endpoints.Config,
	resource *unstructured.Unstructured,
	k8sClient client.Client,
	state *reconcile.State,
) error {
	logger := log.FromContext(ctx)
	logger.V(1).Info("HandleAdditionalResources: entry (endpoints path)",
		"workloadRunner", runner.Name,
		"endpointsCount", len(cfg.Endpoints))

	if countInferenceEndpoints(cfg) > 1 {
		_ = state.AddPluginIssue(ctx, p, runner, errMultipleInferenceEndpoints, false, "", issue.Network)
		return nil
	}

	owner, done, err := p.resolveOwnerOrDone(ctx, runner, resource, k8sClient)
	if done {
		return p.recordOwnershipEnforcementError(
			ctx, runner, state, err, "networking ownership validation",
		)
	}

	// Continue on error so all sibling endpoints are evaluated. Proven denials
	// settle after enforcement; watched dependencies wait for their next event;
	// operational errors retain controller-runtime's ordinary error retry.
	var sibErrs error
	hasUnhandledError := false
	hasOperationalOwnershipError := false
	desiredMetricsServices := map[string]struct{}{}
	for i := range cfg.Endpoints {
		endpoint := &cfg.Endpoints[i]
		if svc := firstService(endpoint); svc != nil && svc.Create != nil && isMetricsService(svc.Create) {
			desiredMetricsServices[svc.Create.Name] = struct{}{}
		}
		if err := p.reconcileEndpoint(ctx, runner, endpoint, i, owner, k8sClient, state); err != nil {
			if errors.Is(err, errOwnershipEnforcement) {
				_ = state.AddPluginIssue(ctx, p, runner, err, errors.Is(err, errOwnershipViolation),
					fmt.Sprintf("endpoint[%d] ownership validation", i), issue.Network)
				hasOperationalOwnershipError = hasOperationalOwnershipError ||
					errors.Is(err, errOwnershipOperational)
			} else {
				hasUnhandledError = true
				_ = state.AddPluginIssue(ctx, p, runner, err, true,
					fmt.Sprintf("endpoint[%d]", i), issue.Network)
			}
			logger.Error(err, "endpoint reconcile failed; continuing with siblings",
				"workloadRunner", runner.Name, "endpointIndex", i)
			sibErrs = errors.Join(sibErrs, fmt.Errorf("endpoint[%d]: %w", i, err))
		}
	}
	if cfg.InferenceEndpointIndex() < 0 {
		if err := p.deleteInferenceEndpoint(ctx, runner, k8sClient); err != nil {
			hasUnhandledError = true
			_ = state.AddPluginIssue(ctx, p, runner, err, true, "delete inference endpoint", issue.Network)
			sibErrs = errors.Join(sibErrs, err)
		}
	}
	if sibErrs != nil {
		if !hasUnhandledError && !hasOperationalOwnershipError {
			return nil
		}
		return sibErrs
	}

	if err := p.pruneStaleMetricsServices(ctx, runner, owner, desiredMetricsServices, k8sClient); err != nil {
		_ = state.AddPluginIssue(ctx, p, runner, err, true, "prune stale services", issue.Network)
		return err
	}
	return nil
}

func (p *Plugin) pruneStaleMetricsServices(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	owner client.Object,
	desired map[string]struct{},
	k8sClient client.Client,
) error {
	services := &corev1.ServiceList{}
	if err := k8sClient.List(
		ctx,
		services,
		client.InNamespace(runner.Namespace),
		client.MatchingLabels{
			constants.LabelWorkloadMetricsService: "true",
			LabelWorkloadRunner:                   runner.Name,
		},
	); err != nil {
		return fmt.Errorf("failed to list owned services for pruning: %w", err)
	}

	var pruneErr error
	for i := range services.Items {
		svc := &services.Items[i]
		if _, keep := desired[svc.Name]; keep || !isOwnedBy(svc, owner) {
			continue
		}
		if err := k8sClient.Delete(ctx, svc); err != nil {
			pruneErr = errors.Join(pruneErr, fmt.Errorf("failed to delete stale service %s: %w", svc.Name, err))
		}
	}
	return pruneErr
}

// pruneAllMetricsServices removes metrics Services previously created for the
// WorkloadRunner. It is used when endpoint networking is removed or replaced
// by the legacy shape so obsolete metrics Services are not left behind.
func (p *Plugin) pruneAllMetricsServices(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	resource *unstructured.Unstructured,
	k8sClient client.Client,
	state *reconcile.State,
) error {
	owner, done, err := p.resolveOwnerOrDone(ctx, runner, resource, k8sClient)
	if done {
		return err
	}
	if err := p.pruneStaleMetricsServices(ctx, runner, owner, map[string]struct{}{}, k8sClient); err != nil {
		_ = state.AddPluginIssue(ctx, p, runner, err, true, "prune stale services", issue.Network)
		return err
	}
	return nil
}

func isOwnedBy(obj client.Object, owner client.Object) bool {
	if obj == nil || owner == nil {
		return false
	}
	for _, ref := range obj.GetOwnerReferences() {
		if ref.Name != owner.GetName() {
			continue
		}
		if owner.GetUID() == "" || ref.UID == owner.GetUID() {
			return true
		}
	}
	return false
}

// authProxyOwner returns the owner of the auth proxy of an endpoint without
// inference routing: the owner of the endpoint's other networking resources,
// except when that owner is a LeaderWorkerSet. The scheduler puts every Pod
// below a LeaderWorkerSet into the LeaderWorkerSet's PodGroup, which has no
// subgroup for the proxy Pod, so the proxy Pod is never scheduled. The
// scheduler does not group Pods by a WorkloadRunner, so with the WorkloadRunner
// as owner the proxy Pod is grouped by its own Deployment.
func authProxyOwner(runner *dromosv1alpha1.WorkloadRunner, owner client.Object) client.Object {
	if owner.GetObjectKind().GroupVersionKind().GroupKind() == leaderWorkerSetGroupKind {
		return runner
	}
	return owner
}

func (p *Plugin) reconcileEndpoint(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	endpoint *endpoints.Endpoint,
	endpointIdx int,
	owner client.Object,
	k8sClient client.Client,
	state *reconcile.State,
) error {
	svc := firstService(endpoint)
	if svc == nil {
		if endpoint.ExternalAccess == nil {
			return nil
		}
		if endpoint.ExternalAccess.Inference != nil {
			return fmt.Errorf("reconcile inference endpoint: %w", validateInferenceEndpointShape(endpoint))
		}
		return p.createEndpointExternalAccess(ctx, runner, endpoint, owner, k8sClient, "", 0)
	}

	inference := endpoint.ExternalAccess != nil && endpoint.ExternalAccess.Inference != nil
	if svc.Ref != nil && inference {
		// The InferenceEndpoint selects the Pods directly, so the NIM operator's
		// Service does not need to exist yet.
		return p.reconcileInferenceRouting(ctx, runner, endpoint, svc, svc.Ref.Name, svc.Ref.Port, k8sClient)
	}

	workloadServiceName, workloadServicePort, err := p.reconcileEndpointService(ctx, runner, svc, owner, k8sClient)
	if err != nil {
		authProxyName := ""
		if name := endpointServiceName(svc); name != "" {
			authProxyName = getEndpointAuthProxyName(name)
		}
		return fmt.Errorf("reconcile workload service: %w", p.cleanupAfterOwnershipError(
			ctx, runner, err, p.buildEndpointExternalAccessResources(runner, endpoint),
			authProxyName, svc.Auth != nil && shouldDeleteAuthProxyFor(err), k8sClient,
		))
	}

	if inference {
		return p.reconcileInferenceRouting(ctx, runner, endpoint, svc, workloadServiceName, workloadServicePort, k8sClient)
	}

	backendServiceName := workloadServiceName
	backendServicePort := workloadServicePort

	if svc.Auth != nil {
		authProxyName := getEndpointAuthProxyName(workloadServiceName)
		upstreamURL := fmt.Sprintf(upstreamURLFormat, workloadServiceName, runner.Namespace, workloadServicePort)
		if err := p.createOrUpdateEndpointAuthProxy(
			ctx, runner, endpoint, svc, authProxyName, upstreamURL, 0, authProxyOwner(runner, owner), k8sClient,
		); err != nil {
			return fmt.Errorf("reconcile auth proxy: %w", p.cleanupAfterOwnershipError(
				ctx, runner, err, p.buildEndpointExternalAccessResources(runner, endpoint),
				authProxyName, true, k8sClient,
			))
		}
		backendServiceName = authProxyName
		backendServicePort = AuthProxyServicePort
	}

	if endpoint.ExternalAccess != nil {
		if err := p.createEndpointExternalAccess(
			ctx, runner, endpoint, owner, k8sClient,
			backendServiceName, backendServicePort,
		); err != nil {
			return fmt.Errorf("reconcile external access: %w", err)
		}
	}
	return nil
}

func (p *Plugin) reconcileEndpointService(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	svc *endpoints.Service,
	owner client.Object,
	k8sClient client.Client,
) (string, int32, error) {
	switch {
	case svc.Create != nil:
		built := p.buildEndpointWorkloadService(runner, svc.Create)
		if err := p.reconcileCreatedService(ctx, runner, owner, built, k8sClient, "workload service"); err != nil {
			return "", 0, err
		}
		port := int32(0)
		if len(built.Spec.Ports) > 0 {
			port = built.Spec.Ports[0].Port
		}
		return built.Name, port, nil
	case svc.Ref != nil:
		if err := p.validateReferencedService(ctx, runner, svc.Ref.Name); err != nil {
			return "", 0, err
		}
		return svc.Ref.Name, svc.Ref.Port, nil
	default:
		return "", 0, ErrServiceMissingCreateAndRef
	}
}

func (p *Plugin) createOrUpdateEndpointAuthProxy(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	endpoint *endpoints.Endpoint,
	svc *endpoints.Service,
	authProxyName string,
	upstreamURL string,
	upstreamTimeoutSeconds int,
	owner client.Object,
	k8sClient client.Client,
) error {
	externalHost, externalPath := getEndpointExternalHostAndPath(endpoint)

	deployment, err := p.buildEndpointAuthProxyDeployment(
		runner, svc, authProxyName, upstreamURL, upstreamTimeoutSeconds, externalHost, externalPath,
	)
	if err != nil {
		return fmt.Errorf("build auth proxy deployment: %w", err)
	}
	// The workload is already reported through its own object; either label
	// keeps the external-workload-integrator from reporting the proxy too.
	if deployment.Labels == nil {
		deployment.Labels = map[string]string{}
	}
	if owner.GetObjectKind().GroupVersionKind() == endpoints.InferenceEndpointGVK {
		deployment.Labels[endpoints.InferenceEndpointLabel] = owner.GetName()
	}
	if isWorkloadRunner(owner) {
		// Only on the Deployment's own labels: the builder shares one label map
		// with the selector, and the selector of an existing Deployment is immutable.
		deployment.Labels = maps.Clone(deployment.Labels)
		deployment.Labels[endpoints.AuthProxyWorkloadRunnerLabel] = runner.Name
	}
	authSvc := p.buildAuthProxyService(runner, authProxyName)
	if err := p.reconcileCreatedService(ctx, runner, owner, authSvc, k8sClient, "auth proxy service"); err != nil {
		return err
	}
	if err := p.setOwnerAndApply(ctx, runner, k8sClient, owner, deployment, "auth proxy deployment"); err != nil {
		return err
	}
	return nil
}

func (p *Plugin) createEndpointExternalAccess(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	endpoint *endpoints.Endpoint,
	owner client.Object,
	k8sClient client.Client,
	backendServiceName string,
	backendServicePort int32,
) error {
	ea := endpoint.ExternalAccess
	if ea == nil {
		return nil
	}
	return p.applyExternalAccess(ctx, k8sClient, runner, owner,
		ea.Ingress, ea.Route, ea.HTTPRoute, backendServiceName, backendServicePort)
}

func (p *Plugin) buildEndpointExternalAccessResources(
	runner *dromosv1alpha1.WorkloadRunner,
	endpoint *endpoints.Endpoint,
) []managedResource {
	if endpoint == nil || endpoint.ExternalAccess == nil {
		return nil
	}
	ea := endpoint.ExternalAccess
	resources := p.buildExternalAccessResources(
		runner, ea.Ingress, ea.Route, ea.HTTPRoute, "", 0,
	)
	return resources
}
