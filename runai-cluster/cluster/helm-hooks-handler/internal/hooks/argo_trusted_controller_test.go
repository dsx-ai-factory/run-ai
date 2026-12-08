/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package hooks_test

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	schemeinit "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/helm-hooks-handler/internal/clients"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/helm-hooks-handler/internal/hooks/factory"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/helm-hooks-handler/internal/installation/util"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

var _ = DescribeTable("configuring the trusted Argo controller",
	func(ctx SpecContext, preInstall bool, username, expected string, invalid bool) {
		server := ghttp.NewServer()
		DeferCleanup(server.Close)
		server.AppendHandlers(ghttp.CombineHandlers(
			ghttp.VerifyRequest("GET", "/_version"),
			ghttp.RespondWithJSONEncoded(http.StatusOK, Version{Version: "2.22.5"}),
		))

		const unrelatedAnnotation = "example.com/preserve"
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
			Name: constants.NamespaceRunAi,
			Annotations: map[string]string{
				constants.ArgoSetupControllerAnnotation: "system:serviceaccount:previous:argo",
				unrelatedAnnotation:                     "preserved",
			},
		}}
		resources := &clients.Clients{
			LocalClusterClient:  fake.NewClientBuilder().WithScheme(schemeinit.Scheme()).WithObjects(ns.DeepCopy()).Build(),
			RemoteClusterClient: fake.NewClientBuilder().WithScheme(schemeinit.Scheme()).WithObjects(ns.DeepCopy()).Build(),
		}
		hook, err := factory.HookFactory(&util.Options{
			PreInstall:            preInstall,
			PreUpgrade:            !preInstall,
			ControlPlaneURL:       server.URL(),
			ClusterVersion:        "2.21.8",
			ArgoTrustedController: username,
		})
		Expect(err).NotTo(HaveOccurred())
		err = hook.Call(ctx, resources)
		if invalid {
			Expect(err).To(MatchError(ContainSubstring("invalid trusted Argo controller username")))
		} else {
			Expect(err).NotTo(HaveOccurred())
		}

		key := client.ObjectKeyFromObject(ns)
		var local, remote corev1.Namespace
		Expect(resources.LocalClusterClient.Get(ctx, key, &local)).To(Succeed())
		Expect(resources.RemoteClusterClient.Get(ctx, key, &remote)).To(Succeed())
		Expect(local.Annotations).To(Equal(ns.Annotations))
		Expect(remote.Annotations).To(HaveKeyWithValue(constants.ArgoSetupControllerAnnotation, expected))
		Expect(remote.Annotations).To(HaveKeyWithValue(unrelatedAnnotation, "preserved"))
	},
	Entry("on install", true, "system:serviceaccount:kubeflow:argo", "system:serviceaccount:kubeflow:argo", false),
	Entry("on upgrade", false, "system:serviceaccount:kubeflow:argo", "system:serviceaccount:kubeflow:argo", false),
	Entry("with no override", false, "", "system:serviceaccount:previous:argo", false),
	Entry("with a malformed override", false, "system:serviceaccount:argo:", "system:serviceaccount:previous:argo", true),
)
