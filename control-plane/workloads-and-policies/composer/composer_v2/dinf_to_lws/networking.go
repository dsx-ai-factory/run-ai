/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dinf_to_lws

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/init_containers"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
)

// A protected serving port is put behind the standalone auth proxy that the
// networking plugin creates when the cluster can run that proxy for a
// LeaderWorkerSet workload; older clusters keep the leader sidecar. loadAwareRouting
// always uses the standalone proxy: the endpoint picker sends requests to the
// leader's model port directly, so the auth check has to run before it, and a
// cluster with load-aware routing already runs the standalone proxy.
func (dinfComposer *DistributedInferenceToLWSComposer) processNetworkingFields(
	src *workloadsApi.DistributedInferenceServingPort,
	loadAwareRouting bool,
	target *LeaderWorkerSetTarget,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src == nil {
			return workloadsApi.NewError(http.StatusBadRequest, "servingPort is required for distributed inference workloads")
		}

		projected := workloadsApi.SupersetServingPort{}
		if err := convutils.CopySpecs(&projected, src); err != nil {
			return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("failed to project servingPort: %v", err))
		}

		config := dinfComposer.fc.ClusterStorageConfig
		if config == nil {
			config = composer.DefaultClusterStorageConfig()
		}

		cookie := lwsNetworkingCookie{
			config:              config,
			projectName:         dinfComposer.fc.ProjectName,
			workloadName:        dinfComposer.fc.WorkloadName,
			lwsName:             dinfComposer.leaderWorkerSetName(),
			serviceName:         fmt.Sprintf("dinfw-%s-sp-0", dinfComposer.fc.WorkloadName),
			standaloneAuthProxy: loadAwareRouting || dinfComposer.fc.Options.DistributedInferenceStandaloneAuthProxySupported,
		}

		runner := &composer.StepRunner{}

		// Shared out-parameter: composeServingPort fills authInfo (and
		// cookie.servingURL) during the first step; buildAuthProxySidecar
		// reads both to build the oauth2-proxy sidecar. Closures capture the
		// pointers so the batch sees consistent values at execution time.
		authInfo := composer.PortAuthInfo{}

		runner.Batch(
			dinfComposer.composeServingPort(&projected, target, &cookie, &authInfo),
			dinfComposer.buildAuthProxySidecar(&projected, target, &cookie, &authInfo),
		)

		return runner.Error()
	}
}

func (dinfComposer *DistributedInferenceToLWSComposer) composeServingPort(
	src *workloadsApi.SupersetServingPort,
	target *LeaderWorkerSetTarget,
	cookie *lwsNetworkingCookie,
	authInfo *composer.PortAuthInfo,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if src.Port.Get() == nil || *src.Port.Get() <= 0 {
			return workloadsApi.NewError(http.StatusBadRequest, "servingPort: mandatory port is not provided")
		}

		protocol := src.Protocol.Get()
		if protocol != nil && *protocol != string(workloadsApi.DISTRIBUTEDINFERENCESERVINGPORTPROTOCOL_HTTP) {
			return workloadsApi.NewError(http.StatusBadRequest,
				fmt.Sprintf("servingPort: unsupported protocol %q, only 'http' is supported", *protocol))
		}

		return dinfComposer.fc.ComposeServingPort(
			convutils.Ref(workloadsApi.REPLICATYPE_LEADER),
			src,
			target,
			servingPortToLWS,
			cookie,
			authInfo,
		)()
	}
}

// buildAuthProxySidecar returns a batch step that installs an oauth2-proxy
// sidecar next to the leader container when the serving port is not public.
// No-op for public serving ports and for a serving Service with an
// authorization block, which the standalone auth proxy protects. Must run after
// composeServingPort so that cookie.servingURL, authInfo, and the serving
// Service have been populated.
func (dinfComposer *DistributedInferenceToLWSComposer) buildAuthProxySidecar(
	src *workloadsApi.SupersetServingPort,
	target *LeaderWorkerSetTarget,
	cookie *lwsNetworkingCookie,
	authInfo *composer.PortAuthInfo,
) func() *workloadsApi.Error {
	return func() *workloadsApi.Error {
		if authInfo.AuthorizationType == nil ||
			*authInfo.AuthorizationType == composer.ConnectionAuthorizationType_PUBLIC ||
			servingServiceHasAuthorization(target, cookie.serviceName) {
			return nil
		}
		port := src.Port.Get()
		if port == nil {
			return workloadsApi.NewError(http.StatusInternalServerError,
				"servingPort: projected port is missing")
		}
		// The sidecar listens on a fixed port in the leader Pod, so the model
		// cannot serve on that port.
		if *port == composer.Oauth2ContainerDefaultPort {
			return workloadsApi.NewError(http.StatusBadRequest,
				fmt.Sprintf("servingPort: port %d is reserved for the auth proxy on this cluster version", *port))
		}
		return init_containers.BuildOauth2ProxySidecar(
			&target.LeaderWorkerSet.Spec.LeaderWorkerTemplate.LeaderTemplate.Spec,
			init_containers.ServingProxySpec{
				ContainerPort:                 *port,
				ServingURL:                    cookie.servingURL,
				CookiePrefix:                  cookie.serviceName,
				AuthorizedUsers:               strings.Join(authInfo.AuthorizedUsers, ","),
				AuthorizedGroups:              strings.Join(authInfo.AuthorizedGroups, ","),
				WorkloadName:                  cookie.workloadName,
				ProjectName:                   cookie.projectName,
				Config:                        cookie.config,
				OAuth2ProxyTemplatesSupported: dinfComposer.fc.Options.OAuth2ProxyTemplatesSupported,
			},
		)
	}
}

// servingServiceHasAuthorization reports whether the serving Service carries an
// authorization block. The networking plugin puts its standalone auth proxy in
// front of such a Service, so the leader needs no auth sidecar.
func servingServiceHasAuthorization(target *LeaderWorkerSetTarget, serviceName string) bool {
	for _, endpoint := range target.Config.Networking {
		for _, service := range endpoint.Services {
			spec := service.GetSpec()
			if spec.GetName() == serviceName && service.HasAuthorization() {
				return true
			}
		}
	}
	return false
}
