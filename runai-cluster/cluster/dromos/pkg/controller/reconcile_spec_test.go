/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package controller

import (
	"context"
	"errors"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/plugin/framework"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/test/plugins"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

var _ = Describe("Attached resource apply outcome", func() {
	var (
		ctx           context.Context
		state         *reconcile.State
		template      *unstructured.Unstructured
		newController = func(patchErr error, registry framework.Registry) *WorkloadRunnerController {
			k8sClient := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
				Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
					return patchErr
				},
			}).Build()
			return NewWorkloadRunnerController(k8sClient, framework.NewFramework(registry, nil), record.NewFakeRecorder(1))
		}
	)

	BeforeEach(func() {
		ctx = context.Background()
		state = reconcile.New()
		template = &unstructured.Unstructured{}
		template.SetAPIVersion("v1")
		template.SetKind("ConfigMap")
		template.SetName("workload")
		template.SetNamespace("default")
	})

	It("records an accepted apply", func() {
		_, err := newController(nil, framework.NewRegistry()).applyAttachedResource(ctx, template, state)

		Expect(err).NotTo(HaveOccurred())
		Expect(state.AttachedResourceApply()).To(Equal(&reconcile.AttachedResourceApply{}))
	})

	It("records the rejection returned by the API server", func() {
		rejection := apierrors.NewInvalid(schema.GroupKind{Kind: "ConfigMap"}, "workload", nil)

		_, err := newController(rejection, framework.NewRegistry()).applyAttachedResource(ctx, template, state)

		Expect(err).To(MatchError(rejection))
		Expect(state.AttachedResourceApply()).To(Equal(&reconcile.AttachedResourceApply{Err: rejection}))
	})

	It("leaves the outcome unset when a plugin fails before the apply", func() {
		failingPlugin := plugins.NewInjectableAdditionalResourcePlugin()
		failingPlugin.SetError(errors.New("could not create the Service"))
		runner := newWorkloadRunner("workload", "default", runtime.RawExtension{})

		err := newController(nil, framework.NewRegistry(failingPlugin)).buildResources(ctx, runner, template, nil, state)

		Expect(err).To(MatchError(ContainSubstring("could not create the Service")))
		Expect(state.AttachedResourceApply()).To(BeNil())
	})
})
