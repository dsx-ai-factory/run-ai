/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package argosetup

import (
	"context"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/utils"
	kc "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/kube-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	runv1internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const operandName = "runai-argo-setup-admission"

type operand struct{}

func Operand() operands.OperandOld { return &operand{} }
func (*operand) Name() string      { return operandName }

func (*operand) ResourcesForRunaiConfig(ctx context.Context, cluster kc.HybridClient,
	config *runv1.RunaiConfig) ([]operands.ResourceOld, error) {
	return resourcesForConfig(ctx, cluster.Uncached(), config)
}

func resourcesForConfig(ctx context.Context, reader client.Reader, config *runv1.RunaiConfig) ([]operands.ResourceOld, error) {
	keep := utils.ArgoSetupEnabled(config)
	if !keep {
		var err error
		keep, err = utils.ArgoSetupBindingsPending(ctx, reader, config.Namespace)
		if err != nil {
			return nil, err
		}
	}
	validating := validatingWebhook(config.Namespace)
	mutating := mutatingWebhook(config.Namespace, validating.Webhooks[0])
	if keep {
		var err error
		if config.Spec.Internal.Global.Platform.KubernetesFlavor == runv1internal.KubernetesFlavorOpenShift {
			err = configureServiceCA(ctx, reader, validating, mutating)
		} else {
			err = configureServingCertificate(ctx, reader, config.Namespace, validating, mutating)
		}
		if err != nil {
			return nil, err
		}
	}
	return []operands.ResourceOld{
		{Object: validating, OperandName: operandName, Enabled: keep},
		{Object: mutating, OperandName: operandName, Enabled: keep},
	}, nil
}

func (*operand) Status(ctx context.Context, cluster kc.HybridClient, config *runv1.RunaiConfig) (operands.Status, error) {
	if !utils.ArgoSetupEnabled(config) {
		return operands.ReadyStatus(), nil
	}
	ready, err := utils.ArgoSetupAdmissionReady(ctx, cluster, config.Namespace)
	if !ready {
		return operands.NotReadyStatus("waiting for Argo admission webhooks"), err
	}
	return operands.ReadyStatus(), nil
}

func configureServingCertificate(ctx context.Context, reader client.Reader, namespace string,
	validating *admissionv1.ValidatingWebhookConfiguration, mutating *admissionv1.MutatingWebhookConfiguration) error {
	var servingSecret corev1.Secret
	if err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: constants.AnyworkloadControllerTLSSecretName}, &servingSecret); err != nil {
		return fmt.Errorf("get AnyWorkload webhook certificate: %w", err)
	}
	// init-ca signs a self-signed serving certificate, which is also the trust bundle.
	cert := servingSecret.Data[corev1.TLSCertKey]
	if len(cert) == 0 {
		return fmt.Errorf("AnyWorkload webhook certificate is empty")
	}
	setCABundles(validating, mutating, cert, cert)
	return nil
}

func configureServiceCA(ctx context.Context, reader client.Reader, validating *admissionv1.ValidatingWebhookConfiguration,
	mutating *admissionv1.MutatingWebhookConfiguration) error {
	validating.Annotations = map[string]string{utils.OpenShiftInjectCABundle: "true"}
	mutating.Annotations = map[string]string{utils.OpenShiftInjectCABundle: "true"}
	// The OpenShift service CA operator injects and rotates these bundles. Preserve its updates.
	var oldValidating admissionv1.ValidatingWebhookConfiguration
	if err := reader.Get(ctx, client.ObjectKey{Name: validating.Name}, &oldValidating); err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("get existing Argo validating webhook: %w", err)
	}
	var oldMutating admissionv1.MutatingWebhookConfiguration
	if err := reader.Get(ctx, client.ObjectKey{Name: mutating.Name}, &oldMutating); err != nil && !errors.IsNotFound(err) {
		return fmt.Errorf("get existing Argo mutating webhook: %w", err)
	}
	var validatingCA, mutatingCA []byte
	if oldValidating.Annotations[utils.OpenShiftInjectCABundle] == "true" && len(oldValidating.Webhooks) != 0 {
		validatingCA = oldValidating.Webhooks[0].ClientConfig.CABundle
	}
	if oldMutating.Annotations[utils.OpenShiftInjectCABundle] == "true" && len(oldMutating.Webhooks) != 0 {
		mutatingCA = oldMutating.Webhooks[0].ClientConfig.CABundle
	}
	setCABundles(validating, mutating, validatingCA, mutatingCA)
	return nil
}

func setCABundles(validating *admissionv1.ValidatingWebhookConfiguration, mutating *admissionv1.MutatingWebhookConfiguration,
	validatingCA, mutatingCA []byte) {
	for i := range validating.Webhooks {
		validating.Webhooks[i].ClientConfig.CABundle = validatingCA
	}
	for i := range mutating.Webhooks {
		mutating.Webhooks[i].ClientConfig.CABundle = mutatingCA
	}
}
