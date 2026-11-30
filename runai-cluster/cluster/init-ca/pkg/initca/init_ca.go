/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package initca

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"log"
	"time"

	corev1 "k8s.io/api/core/v1"
	k8serr "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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
	return rotateCertificates(ctx, kbClient, certSigner, webhooksPath, deployVersion)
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
	webhooksPath, deployVersion string,
) error {
	webhookCertificates, err := signCertificates(ctx, client, certSigner)
	if err != nil {
		return err
	}
	if err := webhooks.ApplyWebhooks(ctx, client, webhooksPath, deployVersion, webhookCertificates); err != nil {
		return err
	}
	return rollServingCertificates(ctx, client)
}

func signCertificates(ctx context.Context, client kubernetes.Interface, certSigner certificates.CASigner) (
	*webhooks.WebhookCertificates, error,
) {
	webhookCertificates := &webhooks.WebhookCertificates{}
	for _, svc := range servingServices() {
		details, err := ensureServingCert(ctx, client, certSigner, svc.service, svc.secret)
		if err != nil {
			log.Printf("Failed to sign certificate for %s: %v", svc.service, err)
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
	ctx context.Context, client kubernetes.Interface, certSigner certificates.CASigner,
	serviceName, secretName string,
) (*certificates.CertificateDetails, error) {
	secret, err := client.CoreV1().Secrets(namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil && !k8serr.IsNotFound(err) {
		return nil, err
	}
	if err == nil && servingCertReusable(
		secret.Data[corev1.TLSCertKey], secret.Data[corev1.TLSPrivateKeyKey], serviceName, namespace, time.Now(),
	) {
		log.Printf("Keeping certificate for %s", serviceName)
		return certificates.NewCertificateDetails(append([]byte(nil), secret.Data[corev1.TLSCertKey]...)), nil
	}

	details, err := certSigner.Sign(ctx, serviceName, secretName, namespace, true)
	if err != nil {
		return nil, err
	}
	log.Printf("Signed certificate for %s", serviceName)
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

func certSum(cert []byte) string {
	sum := sha256.Sum256(cert)
	return hex.EncodeToString(sum[:])
}

// servingCertReusable reports whether the stored certificate can keep serving.
// The same bytes are the webhook CA bundle, so replacing a current certificate
// makes Fail-closed admission reject requests until the servers roll.
func servingCertReusable(certPEM, keyPEM []byte, serviceName, namespaceName string, now time.Time) bool {
	if len(certPEM) == 0 || len(keyPEM) == 0 {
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
	if cert.Subject.CommonName == want {
		return true
	}
	for _, name := range cert.DNSNames {
		if name == want {
			return true
		}
	}
	return false
}
