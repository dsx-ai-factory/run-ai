/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package initca

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"log"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	k8serr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/init-ca/pkg/webhooks"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cert-utils/pkg/certificates"

	cmv1 "github.com/cert-manager/cert-manager/pkg/client/clientset/versioned/typed/certmanager/v1"
)

const (
	namespace                             = "runai"
	admissionControllerSecretName         = "runai-tls-secret"
	anyworkloadControllerSecretName       = "runai-anyworkload-controller-tls-secret"
	accessruleControllerSecretName        = "runai-accessrule-controller-tls-secret"     /* #nosec */
	agentSecretName                       = "runai-agent-tls-secret"                     /* #nosec */
	applicationControllerSecretName       = "application-controller-tls-secret"          /* #nosec */
	adviceRestartControllerSecretName     = "runai-advice-restart-controller-tls-secret" /* #nosec */
	admissionControllerServiceName        = "runai-admission-controller"
	anyworkloadControllerServiceName      = "anyworkload-controller"
	accessruleControllerServiceName       = "accessrule-controller"
	agentServiceName                      = "runai-agent"
	adviceRestartControllerServiceName    = "advice-restart-controller"
	admissionControllerDeploymentName     = "runai-admission-controller"
	applicationControllerServiceName      = "application-controller"
	adviceRestartControllerDeploymentName = adviceRestartControllerServiceName
	anyworkloadControllerDeploymentName   = anyworkloadControllerServiceName
	accessruleControllerDeploymentName    = accessruleControllerServiceName
	applicationControllerDeploymentName   = applicationControllerServiceName
	agentDeploymentName                   = agentServiceName

	// Renew only once the serving certificate is inside this window.
	// The certificate is also the webhook CA, so replacing it earlier
	// makes Fail-closed admission reject requests until every server rolls.
	renewBefore = 30 * 24 * time.Hour
	// rolledCertAnnotation is the serving certificate the deployment last rolled to.
	rolledCertAnnotation = "init-ca.run.ai/serving-cert-sha256"
	// previousServingCertKey holds serving certificates that running pods can
	// still present. Webhook servers read tls.crt and tls.key by path, so this
	// extra key is not the certificate they serve.
	previousServingCertKey = "previous-tls.crt"
	// rolloutSettleTimeout bounds one run's wait for a serving deployment to
	// finish rolling. Until then caBundle keeps trusting the previous certificate.
	rolloutSettleTimeout = 2 * time.Minute
)

type servingService struct {
	service    string
	secret     string
	deployment string
}

func InitCA(ctx context.Context, conf *rest.Config, webhooksPath string) error {
	log.Printf("Run::AI init-ca")

	kbClient := kubernetes.NewForConfigOrDie(conf)
	cmv1Client := cmv1.NewForConfigOrDie(conf)

	deployVersion, err := certificates.GenerateRandomString()
	if err != nil {
		log.Printf("Failed to generate random string: %v", err)
		return err
	}
	log.Printf("Deployment version: %s", deployVersion)

	// We used to use cert-manager to create the certificate,
	// so we need to delete the old certificate so it won't regenerate the webhook tls secret.
	// After all clusters are upgraded to 2.10 we can remove this code.
	{
		if err = certificates.DeleteOldCertificates(ctx, cmv1Client, namespace); err != nil {
			log.Printf("Failed to delete old certificate: %v", err)
			return err
		}
	}

	log.Printf("Signing certificates")
	certSigner := certificates.NewSigner(conf)
	return rotateCertificates(ctx, kbClient, certSigner, webhooksPath, deployVersion, rolloutSettleTimeout)
}

func servingServices() []servingService {
	return []servingService{
		{admissionControllerServiceName, admissionControllerSecretName, admissionControllerDeploymentName},
		{anyworkloadControllerServiceName, anyworkloadControllerSecretName, anyworkloadControllerDeploymentName},
		{accessruleControllerServiceName, accessruleControllerSecretName, accessruleControllerDeploymentName},
		{applicationControllerServiceName, applicationControllerSecretName, applicationControllerDeploymentName},
		{adviceRestartControllerServiceName, adviceRestartControllerSecretName, adviceRestartControllerDeploymentName},
		{agentServiceName, agentSecretName, agentDeploymentName},
	}
}

func rotateCertificates(
	ctx context.Context, client kubernetes.Interface, certSigner certificates.CASigner,
	webhooksPath, deployVersion string, settleTimeout time.Duration,
) error {
	// mint is true for this run, including a process restart. The republish
	// below is the same run and must not sign a second certificate.
	webhookCertificates, err := signCertificates(ctx, client, certSigner, true)
	if err != nil {
		return err
	}
	if err := webhooks.ApplyWebhooks(ctx, client, webhooksPath, deployVersion, webhookCertificates); err != nil {
		return err
	}
	if err := rollServingCertificates(ctx, client); err != nil {
		return err
	}
	// The deployment update starts the rollout. Old pods still serve the
	// previous certificate until it finishes, so the first publish above
	// keeps that certificate in caBundle. Drop it only after the new pods
	// are available, then publish the current certificate alone.
	changed, err := retirePreviousServingCerts(ctx, client, settleTimeout)
	if err != nil || !changed || contextDone(ctx) {
		return err
	}
	webhookCertificates, err = signCertificates(ctx, client, certSigner, false)
	if err != nil {
		return err
	}
	return webhooks.ApplyWebhooks(ctx, client, webhooksPath, deployVersion, webhookCertificates)
}

func signCertificates(
	ctx context.Context, client kubernetes.Interface, certSigner certificates.CASigner, mint bool,
) (
	*webhooks.WebhookCertificates, error,
) {
	webhookCertificates := &webhooks.WebhookCertificates{}
	for _, svc := range servingServices() {
		details, err := ensureServingCert(ctx, client, certSigner, svc, mint)
		if err != nil {
			log.Printf("Failed to prepare certificate for %s: %v", svc.service, err)
			return webhookCertificates, err
		}
		assignServingCert(webhookCertificates, svc.service, details)
	}
	return webhookCertificates, nil
}

func assignServingCert(dst *webhooks.WebhookCertificates, serviceName string, details *certificates.CertificateDetails) {
	switch serviceName {
	case admissionControllerServiceName:
		dst.AdmissionControllerCertificateDetails = details
	case anyworkloadControllerServiceName:
		dst.AnyworkloadControllerCertificateDetails = details
	case accessruleControllerServiceName:
		dst.AccessruleControllerCertificateDetails = details
	case applicationControllerServiceName:
		dst.ApplicationControllerCertificateDetails = details
	case adviceRestartControllerServiceName:
		dst.AdviceRestartControllerCertificateDetails = details
	case agentServiceName:
		dst.AgentCertificateDetails = details
	}
}

func ensureServingCert(
	ctx context.Context, client kubernetes.Interface, certSigner certificates.CASigner, svc servingService, mint bool,
) (*certificates.CertificateDetails, error) {
	secret, secretErr := client.CoreV1().Secrets(namespace).Get(ctx, svc.secret, metav1.GetOptions{})
	if secretErr != nil && !k8serr.IsNotFound(secretErr) {
		return nil, secretErr
	}
	deployment, depErr := client.AppsV1().Deployments(namespace).Get(ctx, svc.deployment, metav1.GetOptions{})
	if depErr != nil && !k8serr.IsNotFound(depErr) {
		return nil, depErr
	}
	var deploy *appsv1.Deployment
	if depErr == nil {
		deploy = deployment
	}

	var current, key, previous []byte
	if secretErr == nil {
		current = secret.Data[corev1.TLSCertKey]
		key = secret.Data[corev1.TLSPrivateKeyKey]
		previous = secret.Data[previousServingCertKey]
	}
	reusable := secretErr == nil && servingCertReusable(current, key, svc.service, namespace, time.Now())
	rolled := servingRolloutComplete(deploy, certSum(current))
	// Restart mints a new leaf once the last one is already running.
	// A restart during that rollout keeps the leaf already being rolled.
	if reusable && (!mint || !rolled) {
		if rolled {
			if err := deletePreviousServingCert(ctx, client, secret); err != nil {
				return nil, err
			}
			log.Printf("Keeping certificate for %s", svc.service)
			return certificates.NewCertificateDetails(append([]byte(nil), current...)), nil
		}
		log.Printf("Keeping certificate for %s", svc.service)
		return certificates.NewCertificateDetails(servingBundle(current, previous)), nil
	}

	retained := []byte(nil)
	if secretErr == nil && deploy != nil && len(current) > 0 {
		retained = rememberReplacedCert(previous, current)
		if err := storePreviousServingCert(ctx, client, secret, retained); err != nil {
			return nil, err
		}
	} else if secretErr == nil {
		if err := deletePreviousServingCert(ctx, client, secret); err != nil {
			return nil, err
		}
	}

	details, err := certSigner.Sign(ctx, svc.service, svc.secret, namespace, true)
	if err != nil {
		return nil, err
	}
	log.Printf("Signed certificate for %s", svc.service)
	details.CaBundle = servingBundle(details.CaBundle, retained)
	return details, nil
}

func rollServingCertificates(ctx context.Context, client kubernetes.Interface) error {
	for _, svc := range servingServices() {
		secret, err := client.CoreV1().Secrets(namespace).Get(ctx, svc.secret, metav1.GetOptions{})
		if k8serr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		sum := certSum(secret.Data[corev1.TLSCertKey])
		deployment, err := client.AppsV1().Deployments(namespace).Get(ctx, svc.deployment, metav1.GetOptions{})
		if k8serr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if deployment.Spec.Template.Annotations[rolledCertAnnotation] == sum {
			continue
		}
		log.Printf("Restarting %s", svc.deployment)
		if err := rolloutRestartDeployment(ctx, client, svc.deployment, namespace, sum); err != nil {
			log.Printf("Failed to restart deployment %s: %v", svc.deployment, err)
			return err
		}
	}
	return nil
}

func contextDone(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

func certSum(cert []byte) string {
	sum := sha256.Sum256(cert)
	return hex.EncodeToString(sum[:])
}

func retirePreviousServingCerts(
	ctx context.Context, client kubernetes.Interface, settleTimeout time.Duration,
) (bool, error) {
	changed := false
	for _, svc := range servingServices() {
		if contextDone(ctx) {
			return changed, nil
		}
		secret, err := client.CoreV1().Secrets(namespace).Get(ctx, svc.secret, metav1.GetOptions{})
		if k8serr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if len(secret.Data[previousServingCertKey]) == 0 {
			continue
		}
		sum := certSum(secret.Data[corev1.TLSCertKey])
		if err := waitServingRollout(ctx, client, svc.deployment, sum, settleTimeout); err != nil {
			return false, err
		}
		if contextDone(ctx) {
			return changed, nil
		}
		deployment, err := client.AppsV1().Deployments(namespace).Get(ctx, svc.deployment, metav1.GetOptions{})
		settled := false
		if k8serr.IsNotFound(err) {
			settled = true
		} else if err != nil {
			return false, err
		} else {
			settled = servingRolloutComplete(deployment, sum)
		}
		if !settled {
			continue
		}
		if err := deletePreviousServingCert(ctx, client, secret); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

func waitServingRollout(
	ctx context.Context, client kubernetes.Interface, deploymentName, sum string, settleTimeout time.Duration,
) error {
	if settleTimeout <= 0 {
		return nil
	}
	deadline := time.Now().Add(settleTimeout)
	for {
		if contextDone(ctx) {
			return nil
		}
		deployment, err := client.AppsV1().Deployments(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
		if k8serr.IsNotFound(err) || (err == nil && servingRolloutComplete(deployment, sum)) {
			return nil
		}
		if err != nil {
			return err
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil
		}
		step := time.Second
		if remaining < step {
			step = remaining
		}
		timer := time.NewTimer(step)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// servingRolloutComplete reports whether every pod for deployment is running sum.
// A missing deployment has no pods left to present an older certificate.
func servingRolloutComplete(deployment *appsv1.Deployment, sum string) bool {
	if deployment == nil {
		return true
	}
	if deployment.Spec.Replicas == nil {
		return false
	}
	if deployment.Spec.Template.Annotations[rolledCertAnnotation] != sum {
		return false
	}
	if deployment.Generation > deployment.Status.ObservedGeneration {
		return false
	}
	replicas := *deployment.Spec.Replicas
	return deployment.Status.UpdatedReplicas >= replicas &&
		deployment.Status.Replicas <= deployment.Status.UpdatedReplicas &&
		deployment.Status.AvailableReplicas >= deployment.Status.UpdatedReplicas &&
		deployment.Status.UnavailableReplicas == 0
}

func rememberReplacedCert(existing, current []byte) []byte {
	if len(current) == 0 || bytes.Contains(existing, current) {
		return append([]byte(nil), existing...)
	}
	if block, _ := pem.Decode(current); block == nil {
		return append([]byte(nil), existing...)
	}
	blocks := pemBlocks(existing)
	blocks = append(blocks, append([]byte(nil), current...))
	if len(blocks) > 2 {
		blocks = blocks[len(blocks)-2:]
	}
	var out []byte
	for _, block := range blocks {
		out = append(out, block...)
	}
	return out
}

func pemBlocks(data []byte) [][]byte {
	var blocks [][]byte
	rest := data
	for len(rest) > 0 {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		raw := rest[:len(rest)-len(next)]
		blocks = append(blocks, append([]byte(nil), raw...))
		rest = next
	}
	return blocks
}

func servingBundle(current, previous []byte) []byte {
	out := append([]byte(nil), current...)
	rest := previous
	for len(rest) > 0 {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		encoded := pem.EncodeToMemory(block)
		if !bytes.Contains(out, encoded) {
			if len(out) > 0 && out[len(out)-1] != '\n' {
				out = append(out, '\n')
			}
			out = append(out, encoded...)
		}
		rest = next
	}
	return out
}

func storePreviousServingCert(
	ctx context.Context, client kubernetes.Interface, secret *corev1.Secret, retained []byte,
) error {
	if bytes.Equal(secret.Data[previousServingCertKey], retained) {
		return nil
	}
	op := "add"
	if len(secret.Data[previousServingCertKey]) > 0 {
		op = "replace"
	}
	return patchSecretData(ctx, client, secret.Name, op, previousServingCertKey, retained)
}

func deletePreviousServingCert(ctx context.Context, client kubernetes.Interface, secret *corev1.Secret) error {
	if secret == nil || len(secret.Data[previousServingCertKey]) == 0 {
		return nil
	}
	return patchSecretData(ctx, client, secret.Name, "remove", previousServingCertKey, nil)
}

func patchSecretData(ctx context.Context, client kubernetes.Interface, name, op, key string, value []byte) error {
	path := "/data/" + key
	var payload any
	if op == "remove" {
		payload = []map[string]string{{"op": op, "path": path}}
	} else {
		payload = []map[string]any{{"op": op, "path": path, "value": value}}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = client.CoreV1().Secrets(namespace).Patch(ctx, name, types.JSONPatchType, raw, metav1.PatchOptions{})
	return err
}

// servingCertReusable reports whether the stored certificate can keep serving
// while its deployment rolls. The next init-ca run still mints a replacement
// after that rollout finishes. The same bytes are the webhook CA bundle, so
// the replaced leaf stays published until the new pods are up.
// The private key has to match, and the leaf has to verify as
// service.namespace.svc. A matching Common Name is not enough when a DNS
// SAN names a different host.
func servingCertReusable(certPEM, keyPEM []byte, serviceName, namespaceName string, now time.Time) bool {
	if _, err := tls.X509KeyPair(certPEM, keyPEM); err != nil {
		return false
	}
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false
	}
	if now.Before(cert.NotBefore) || !cert.NotAfter.After(now.Add(renewBefore)) {
		return false
	}
	want := serviceName + "." + namespaceName + ".svc"
	return cert.VerifyHostname(want) == nil
}
