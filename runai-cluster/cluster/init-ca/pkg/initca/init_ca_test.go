/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package initca

import (
	"context"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cert-utils/pkg/certificates"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cert-utils/pkg/generate"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

type signerCall struct {
	serviceName string
	secretName  string
	namespace   string
}

type recordingSigner struct {
	calls  []signerCall
	onSign func()
}

func (s *recordingSigner) Sign(_ context.Context, serviceName, secretName, namespace string, _ bool) (*certificates.CertificateDetails, error) {
	if s.onSign != nil {
		s.onSign()
	}
	s.calls = append(s.calls, signerCall{serviceName: serviceName, secretName: secretName, namespace: namespace})
	return certificates.NewCertificateDetails([]byte("ca-bundle")), nil
}

func TestInitCA(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Init CA Suite")
}

var _ = Describe("Controller certificates", func() {
	It("signs all certificates before restarting deployments", func() {
		client := fake.NewSimpleClientset()
		signer := &recordingSigner{}
		signer.onSign = func() {
			for _, action := range client.Actions() {
				Expect(action.GetResource().Resource).NotTo(BeElementOf("deployments", "pods"))
			}
		}

		_, err := signCertificates(context.Background(), client, signer)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(HaveLen(6))
	})

	It("does not replace a certificate that is still valid", func() {
		certPEM, keyPEM := mustServingMaterial(365 * 24 * time.Hour)
		client := fake.NewSimpleClientset(&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
			Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
		})
		signer := &recordingSigner{}

		certs, err := signCertificates(context.Background(), client, signer)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).NotTo(ContainElement(signerCall{
			serviceName: admissionControllerServiceName,
			secretName:  admissionControllerSecretName,
			namespace:   namespace,
		}))
		Expect(signer.calls).To(HaveLen(5))
		Expect(certs.AdmissionControllerCertificateDetails.CaBundle).To(Equal(certPEM))
	})

	It("replaces a certificate that expires inside the renewal window", func() {
		certPEM, keyPEM := mustServingMaterial(time.Hour)
		client := fake.NewSimpleClientset(&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
			Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
		})
		signer := &recordingSigner{}

		_, err := signCertificates(context.Background(), client, signer)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(ContainElement(signerCall{
			serviceName: admissionControllerServiceName,
			secretName:  admissionControllerSecretName,
			namespace:   namespace,
		}))
	})

	It("rolls a deployment that is not yet running the stored certificate", func() {
		certPEM, keyPEM := mustServingMaterial(365 * 24 * time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
			},
			&appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerDeploymentName, Namespace: namespace},
			},
		)
		signer := &recordingSigner{}

		err := rotateCertificates(context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version")
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).NotTo(ContainElement(signerCall{
			serviceName: admissionControllerServiceName,
			secretName:  admissionControllerSecretName,
			namespace:   namespace,
		}))
		deployment, err := client.AppsV1().Deployments(namespace).Get(
			context.Background(), admissionControllerDeploymentName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(deployment.Spec.Template.Annotations[rolledCertAnnotation]).To(Equal(certSum(certPEM)))
		Expect(deployment.Spec.Template.Annotations).To(HaveKey("kubectl.kubernetes.io/restartedAt"))
		resourceVersion := deployment.ResourceVersion

		err = rotateCertificates(context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version")
		Expect(err).NotTo(HaveOccurred())
		deployment, err = client.AppsV1().Deployments(namespace).Get(
			context.Background(), admissionControllerDeploymentName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(deployment.ResourceVersion).To(Equal(resourceVersion))
	})

	It("does not delete webhook pods while signing certificates", func() {
		client := fake.NewSimpleClientset(&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerDeploymentName, Namespace: namespace},
			Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{
				"app": admissionControllerDeploymentName,
			}}},
		})
		signer := &recordingSigner{}

		_, err := signCertificates(context.Background(), client, signer)
		Expect(err).NotTo(HaveOccurred())
		for _, action := range client.Actions() {
			Expect(action.GetResource().Resource).NotTo(Equal("pods"))
		}
	})

	It("writes webhook CA bundles before rolling a replaced certificate", func() {
		certPEM, keyPEM := mustServingMaterial(time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
			},
			&appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerDeploymentName, Namespace: namespace},
				Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{
					"app": admissionControllerDeploymentName,
				}}},
			},
		)
		signer := &recordingSigner{}

		err := rotateCertificates(
			context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version")
		Expect(err).NotTo(HaveOccurred())

		webhookAt := -1
		rolloutAt := -1
		for i, action := range client.Actions() {
			resource := action.GetResource().Resource
			Expect(resource).NotTo(Equal("pods"))
			if webhookAt < 0 && (resource == "validatingwebhookconfigurations" || resource == "mutatingwebhookconfigurations") {
				webhookAt = i
			}
			if action.GetVerb() == "update" && resource == "deployments" {
				rolloutAt = i
			}
		}
		Expect(webhookAt).To(BeNumerically(">=", 0))
		Expect(rolloutAt).To(BeNumerically(">", webhookAt))
	})
})

func mustServingMaterial(lifetime time.Duration) (certPEM, keyPEM []byte) {
	commonName := admissionControllerServiceName + "." + namespace + ".svc"
	certPEM, keyPEM, err := generate.GenerateSelfSignedCertWithDuration(
		commonName, []string{commonName}, lifetime)
	Expect(err).NotTo(HaveOccurred())
	return certPEM, keyPEM
}
