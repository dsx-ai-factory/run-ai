/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dinf_to_lws

import (
	"fmt"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer/composer_v2"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	workloadsManagerApi "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	lwsv1 "sigs.k8s.io/lws/api/leaderworkerset/v1"
)

const servingPortServicePort = int32(80)

// lwsNetworkingCookie carries serving-port composition context. servingURL is
// resolved by the setter and consumed by the follow-up sidecar composition step.
type lwsNetworkingCookie struct {
	config       composer.ClusterStorageConfig
	projectName  string
	workloadName string
	lwsName      string
	serviceName  string
	servingURL   string
	// standaloneAuthProxy gives a protected serving port's Service an authorization
	// block, so the networking plugin's standalone auth proxy runs the auth check
	// instead of the leader sidecar.
	standaloneAuthProxy bool
}

func servingPortToLWS(src *composer.ServingPortInfo, target any, rawCookie any) *workloadsApi.Error {
	lwsTarget, ok := target.(*LeaderWorkerSetTarget)
	if !ok {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("servingPortToLWS: target type %T is not *LeaderWorkerSetTarget", target))
	}
	cookie, ok := rawCookie.(*lwsNetworkingCookie)
	if !ok {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("servingPortToLWS: cookie type %T is not *lwsNetworkingCookie", rawCookie))
	}
	port := src.PortInfo.Container.Get()
	if port == nil {
		return workloadsApi.NewError(http.StatusInternalServerError, "servingPortToLWS: projected port is missing")
	}

	authEnabled := src.AuthInfo.AuthorizationType != nil &&
		*src.AuthInfo.AuthorizationType != composer.ConnectionAuthorizationType_PUBLIC
	service := workloadsManagerApi.NewNetworkingService()
	if authEnabled && cookie.standaloneAuthProxy {
		authorization, err := servingPortAuthorization(src.AuthInfo)
		if err != nil {
			return err
		}
		service.SetAuthorization(*authorization)
	}
	// The networking plugin puts its standalone auth proxy in front of a Service
	// with an authorization block, so that Service targets the model port. Without
	// the block the auth check runs in the leader sidecar, which the Service targets.
	targetPort := *port
	if authEnabled && !service.HasAuthorization() {
		targetPort = composer.Oauth2ContainerDefaultPort
	}
	servicePort := workloadsManagerApi.NewServicePort(servingPortServicePort)
	servicePort.SetName("serving-port")
	servicePort.SetTargetPort(targetPort)
	servicePort.SetProtocol(workloadsManagerApi.SERVICEPROTOCOL_TCP)
	serviceSpec := workloadsManagerApi.NewServiceSpec(
		cookie.serviceName,
		map[string]string{
			lwsv1.SetNameLabelKey:     cookie.lwsName,
			lwsv1.WorkerIndexLabelKey: "0",
		},
		[]workloadsManagerApi.ServicePort{*servicePort},
	)
	if lwsTarget.LeaderWorkerSet.Labels[constants.LabelNIMWorkload] == constants.BoolTrueAsString {
		serviceLabels := make(map[string]string, len(lwsTarget.LeaderWorkerSet.Labels))
		for key, value := range lwsTarget.LeaderWorkerSet.Labels {
			serviceLabels[key] = value
		}
		serviceLabels[constants.LabelWorkloadKind] = constants.KindDistributedInferenceWorkload
		serviceSpec.SetLabels(serviceLabels)
	}
	service.SetSpec(*serviceSpec)

	endpoint := workloadsManagerApi.NetworkingEndpoint{
		Services: []workloadsManagerApi.NetworkingService{*service},
	}
	exposeExternally := convutils.Deref(src.ExposedExternally, true)
	urlString := convutils.Deref(src.ExposedUrl, "")
	if exposeExternally {
		if urlString == "" {
			autoURL, err := composer.ComposeAutoExposedURL(
				cookie.config.ClusterDomain(),
				cookie.projectName,
				cookie.workloadName,
				"",
				cookie.config.SubdomainSupportEnabled(),
			)
			if err != nil {
				return workloadsApi.NewError(http.StatusInternalServerError, fmt.Sprintf("failed to compose serving URL: %v", err))
			}
			urlString = autoURL.String()
		}
		if err := composer.ValidateUrlSyntax(&urlString, false); err != nil {
			return err
		}
		externalAccess, err := composer_v2.BuildExternalAccess(
			cookie.config,
			cookie.serviceName,
			urlString,
			servingPortServicePort,
		)
		if err != nil {
			return err
		}
		endpoint.SetExternalAccess(*externalAccess)
	} else {
		urlString = fmt.Sprintf("http://%s.%s.svc.cluster.local/", cookie.serviceName, lwsTarget.LeaderWorkerSet.Namespace)
	}
	cookie.servingURL = urlString
	lwsTarget.Config.Networking = append(lwsTarget.Config.Networking, endpoint)

	leaderContainer := &lwsTarget.LeaderWorkerSet.Spec.LeaderWorkerTemplate.LeaderTemplate.Spec.Containers[0]
	leaderContainer.Ports = append(leaderContainer.Ports, corev1.ContainerPort{
		Name:          fmt.Sprintf("port-%d", *port),
		ContainerPort: *port,
		Protocol:      corev1.ProtocolTCP,
	})
	if leaderContainer.ReadinessProbe == nil {
		leaderContainer.ReadinessProbe = &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				TCPSocket: &corev1.TCPSocketAction{
					Port: intstr.FromInt32(*port),
				},
			},
		}
	}
	return nil
}

// servingPortAuthorization is the networking auth block of a protected serving
// port behind the standalone auth proxy. The proxy returns JSON errors, as the
// leader sidecar does, so API clients of a model get the same responses.
func servingPortAuthorization(auth composer.PortAuthInfo) (*workloadsManagerApi.Workloadv2Authorization, *workloadsApi.Error) {
	authorization := workloadsManagerApi.NewWorkloadv2Authorization()
	switch convutils.Deref(auth.AuthorizationType, "") {
	case composer.ConnectionAuthorizationType_AUTHENTICATED_USERS:
		authorization.SetAuthorizationType(workloadsManagerApi.AUTHORIZATIONTYPE_AUTHENTICATED_USERS)
	case composer.ConnectionAuthorizationType_AUTHORIZED_USERS,
		composer.ConnectionAuthorizationType_AUTHORIZED_GROUPS,
		composer.ConnectionAuthorizationType_AUTHORIZED_USERS_OR_GROUPS:
		// Validation allows users or groups, not both.
		if len(auth.AuthorizedUsers) > 0 {
			authorization.SetAuthorizationType(workloadsManagerApi.AUTHORIZATIONTYPE_AUTHORIZED_USERS)
			authorization.AuthorizedUsers = auth.AuthorizedUsers
		} else {
			authorization.SetAuthorizationType(workloadsManagerApi.AUTHORIZATIONTYPE_AUTHORIZED_GROUPS)
			authorization.AuthorizedGroups = auth.AuthorizedGroups
		}
	default:
		return nil, workloadsApi.NewError(http.StatusBadRequest,
			fmt.Sprintf("servingPort: authorization type %q is not supported", convutils.Deref(auth.AuthorizationType, "")))
	}
	authorization.SetForceJsonResponse(true)
	return authorization, nil
}

func startupPolicyToLWS(src *string, target any, _ any) *workloadsApi.Error {
	policy, ok := target.(*lwsv1.StartupPolicyType)
	if !ok {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("startupPolicyToLWS: target type %T is not *v1.StartupPolicyType", target))
	}
	if src != nil {
		*policy = lwsv1.StartupPolicyType(*src)
	}
	return nil
}

func restartPolicyToLWS(src *string, target any, _ any) *workloadsApi.Error {
	policy, ok := target.(*lwsv1.RestartPolicyType)
	if !ok {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("restartPolicyToLWS: target type %T is not *v1.RestartPolicyType", target))
	}
	if src != nil {
		*policy = lwsv1.RestartPolicyType(*src)
	}
	return nil
}

func rollingUpdateConfigurationToLWS(src *rollingUpdateInfo, target any, _ any) *workloadsApi.Error {
	config, ok := target.(**lwsv1.RollingUpdateConfiguration)
	if !ok {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("rollingUpdateConfigurationToLWS: target type %T is not **v1.RollingUpdateConfiguration", target))
	}
	if src != nil {
		*config = &lwsv1.RollingUpdateConfiguration{
			MaxUnavailable: intstr.FromInt32(src.maxUnavailable),
			MaxSurge:       intstr.FromInt32(src.maxSurge),
		}
	}
	return nil
}

func rolloutStrategyToLWS(src *string, target any, _ any) *workloadsApi.Error {
	strategy, ok := target.(*lwsv1.RolloutStrategyType)
	if !ok {
		return workloadsApi.NewError(http.StatusInternalServerError,
			fmt.Sprintf("rolloutStrategyToLWS: target type %T is not *v1.RolloutStrategyType", target))
	}
	if src != nil {
		*strategy = lwsv1.RolloutStrategyType(*src)
	}
	return nil
}
