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
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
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
				Expect(action.GetResource().Resource).NotTo(Equal("pods"))
				if action.GetResource().Resource == "deployments" {
					Expect(action.GetVerb()).To(Equal("get"))
				}
			}
		}

		_, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(HaveLen(6))
	})

	It("mints a new certificate on restart when the stored one is still valid", func() {
		certPEM, keyPEM := mustServingMaterial(365 * 24 * time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
			},
			servingDeployment(admissionControllerDeploymentName, certSum(certPEM), true),
		)
		signer := &recordingSigner{}

		certs, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(ContainElement(admissionSignerCall()))
		Expect(string(certs.AdmissionControllerCertificateDetails.CaBundle)).To(ContainSubstring(string(certPEM)))
		Expect(string(certs.AdmissionControllerCertificateDetails.CaBundle)).To(ContainSubstring("ca-bundle"))
		secret, err := client.CoreV1().Secrets(namespace).Get(
			context.Background(), admissionControllerSecretName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(secret.Data[previousServingCertKey]).To(Equal(certPEM))
	})

	It("replaces a certificate that expires inside the renewal window", func() {
		certPEM, keyPEM := mustServingMaterial(time.Hour)
		client := fake.NewSimpleClientset(&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
			Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
		})
		signer := &recordingSigner{}

		_, err := signCertificates(context.Background(), client, signer, true)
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

		err := rotateCertificates(context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version", 0)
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

		before := len(client.Actions())
		err = rotateCertificates(context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version", 0)
		Expect(err).NotTo(HaveOccurred())
		Expect(deploymentUpdates(client.Actions()[before:])).To(BeEmpty())
	})

	It("does not delete webhook pods while signing certificates", func() {
		client := fake.NewSimpleClientset(&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerDeploymentName, Namespace: namespace},
			Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{
				"app": admissionControllerDeploymentName,
			}}},
		})
		signer := &recordingSigner{}

		_, err := signCertificates(context.Background(), client, signer, true)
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
			context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version", 0)
		Expect(err).NotTo(HaveOccurred())

		webhookAt := -1
		rolloutAt := -1
		for i, action := range client.Actions() {
			resource := action.GetResource().Resource
			Expect(resource).NotTo(Equal("pods"))
			if webhookAt < 0 && webhookWrite(action) {
				webhookAt = i
			}
			if action.GetVerb() == "update" && resource == "deployments" {
				rolloutAt = i
			}
		}
		Expect(webhookAt).To(BeNumerically(">=", 0))
		Expect(rolloutAt).To(BeNumerically(">", webhookAt))
		Expect(string(webhookCABundles(client.Actions())[0])).To(ContainSubstring(string(certPEM)))
	})

	It("does not reuse a certificate whose private key does not match", func() {
		certPEM, _ := mustServingMaterial(365 * 24 * time.Hour)
		_, otherKey := mustServingMaterial(365 * 24 * time.Hour)
		client := fake.NewSimpleClientset(&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
			Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": otherKey},
		})
		signer := &recordingSigner{}

		_, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(ContainElement(admissionSignerCall()))
	})

	It("does not reuse a certificate whose DNS name does not match the service", func() {
		want := admissionControllerServiceName + "." + namespace + ".svc"
		certPEM, keyPEM := mustMaterial(want, []string{"other.example"}, 365*24*time.Hour)
		client := fake.NewSimpleClientset(&corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
			Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
		})
		signer := &recordingSigner{}

		_, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(ContainElement(admissionSignerCall()))
	})

	It("keeps a certificate whose DNS name matches while its rollout is unfinished", func() {
		want := admissionControllerServiceName + "." + namespace + ".svc"
		certPEM, keyPEM := mustMaterial("other.example", []string{want}, 365*24*time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
			},
			servingDeployment(admissionControllerDeploymentName, "", false),
		)
		signer := &recordingSigner{}

		certs, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).NotTo(ContainElement(admissionSignerCall()))
		Expect(certs.AdmissionControllerCertificateDetails.CaBundle).To(Equal(certPEM))
	})

	It("publishes the replaced certificate until the deployment has rolled", func() {
		certPEM, keyPEM := mustServingMaterial(time.Hour)
		replicas := int32(1)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data:       map[string][]byte{"tls.crt": certPEM, "tls.key": keyPEM},
			},
			&appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerDeploymentName, Namespace: namespace},
				Spec:       appsv1.DeploymentSpec{Replicas: &replicas},
			},
		)
		signer := &recordingSigner{}

		certs, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).To(ContainElement(admissionSignerCall()))
		Expect(string(certs.AdmissionControllerCertificateDetails.CaBundle)).To(ContainSubstring(string(certPEM)))
		Expect(string(certs.AdmissionControllerCertificateDetails.CaBundle)).To(ContainSubstring("ca-bundle"))
		secret, err := client.CoreV1().Secrets(namespace).Get(
			context.Background(), admissionControllerSecretName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(secret.Data[previousServingCertKey]).To(Equal(certPEM))
	})

	It("keeps publishing the previous certificate when the rollout did not finish", func() {
		currentPEM, keyPEM := mustServingMaterial(365 * 24 * time.Hour)
		previousPEM, _ := mustMaterial("other.example", []string{"other.example"}, 365*24*time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data: map[string][]byte{
					"tls.crt":              currentPEM,
					"tls.key":              keyPEM,
					previousServingCertKey: previousPEM,
				},
			},
			servingDeployment(admissionControllerDeploymentName, "", false),
		)
		signer := &recordingSigner{}

		certs, err := signCertificates(context.Background(), client, signer, true)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).NotTo(ContainElement(admissionSignerCall()))
		bundle := string(certs.AdmissionControllerCertificateDetails.CaBundle)
		Expect(bundle).To(ContainSubstring(string(currentPEM)))
		Expect(bundle).To(ContainSubstring(string(previousPEM)))
	})

	It("drops the previous serving certificate after the deployment has rolled", func() {
		currentPEM, keyPEM := mustServingMaterial(365 * 24 * time.Hour)
		previousPEM, _ := mustMaterial("other.example", []string{"other.example"}, 365*24*time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data: map[string][]byte{
					"tls.crt":              currentPEM,
					"tls.key":              keyPEM,
					previousServingCertKey: previousPEM,
				},
			},
			servingDeployment(admissionControllerDeploymentName, certSum(currentPEM), true),
		)
		signer := &recordingSigner{}

		certs, err := signCertificates(context.Background(), client, signer, false)
		Expect(err).NotTo(HaveOccurred())
		Expect(signer.calls).NotTo(ContainElement(admissionSignerCall()))
		Expect(certs.AdmissionControllerCertificateDetails.CaBundle).To(Equal(currentPEM))
		secret, err := client.CoreV1().Secrets(namespace).Get(
			context.Background(), admissionControllerSecretName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(secret.Data).NotTo(HaveKey(previousServingCertKey))
	})

	It("removes the previous certificate from the webhook bundle after the rollout finishes", func() {
		oldPEM, oldKey := mustServingMaterial(time.Hour)
		newPEM, newKey := mustServingMaterial(365 * 24 * time.Hour)
		client := fake.NewSimpleClientset(
			&corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: admissionControllerSecretName, Namespace: namespace},
				Data:       map[string][]byte{"tls.crt": oldPEM, "tls.key": oldKey},
			},
			servingDeployment(admissionControllerDeploymentName, "", false),
		)
		client.PrependReactor("update", "deployments", func(action clienttesting.Action) (bool, runtime.Object, error) {
			deploy := action.(clienttesting.UpdateAction).GetObject().(*appsv1.Deployment)
			deploy.Status.Replicas = 1
			deploy.Status.UpdatedReplicas = 1
			deploy.Status.AvailableReplicas = 1
			deploy.Status.UnavailableReplicas = 0
			return false, nil, nil
		})
		signer := &writingSigner{certPEM: newPEM, keyPEM: newKey, client: client}

		err := rotateCertificates(
			context.Background(), client, signer, "../webhooks/test_input.yaml", "test-version", time.Minute)
		Expect(err).NotTo(HaveOccurred())

		bundles := webhookCABundles(client.Actions())
		Expect(bundles).NotTo(BeEmpty())
		Expect(string(bundles[0])).To(ContainSubstring(string(oldPEM)))
		Expect(string(bundles[0])).To(ContainSubstring(string(newPEM)))
		Expect(string(bundles[len(bundles)-1])).NotTo(ContainSubstring(string(oldPEM)))
		Expect(string(bundles[len(bundles)-1])).To(ContainSubstring(string(newPEM)))
		secret, err := client.CoreV1().Secrets(namespace).Get(
			context.Background(), admissionControllerSecretName, metav1.GetOptions{})
		Expect(err).NotTo(HaveOccurred())
		Expect(secret.Data).NotTo(HaveKey(previousServingCertKey))
		Expect(secret.Data["tls.crt"]).To(Equal(newPEM))
	})
})

func mustServingMaterial(lifetime time.Duration) (certPEM, keyPEM []byte) {
	commonName := admissionControllerServiceName + "." + namespace + ".svc"
	return mustMaterial(commonName, []string{commonName}, lifetime)
}

func mustMaterial(commonName string, dnsNames []string, lifetime time.Duration) (certPEM, keyPEM []byte) {
	certPEM, keyPEM, err := generate.GenerateSelfSignedCertWithDuration(commonName, dnsNames, lifetime)
	Expect(err).NotTo(HaveOccurred())
	return certPEM, keyPEM
}

func admissionSignerCall() signerCall {
	return signerCall{
		serviceName: admissionControllerServiceName,
		secretName:  admissionControllerSecretName,
		namespace:   namespace,
	}
}

func servingDeployment(name, sum string, complete bool) *appsv1.Deployment {
	replicas := int32(1)
	deploy := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{}},
			},
		},
		Status: appsv1.DeploymentStatus{Replicas: 1},
	}
	if sum != "" {
		deploy.Spec.Template.Annotations[rolledCertAnnotation] = sum
	}
	if complete {
		deploy.Status.UpdatedReplicas = 1
		deploy.Status.AvailableReplicas = 1
	}
	return deploy
}

func deploymentUpdates(actions []clienttesting.Action) []clienttesting.Action {
	var updates []clienttesting.Action
	for _, action := range actions {
		if action.GetVerb() == "update" && action.GetResource().Resource == "deployments" {
			updates = append(updates, action)
		}
	}
	return updates
}

func webhookWrite(action clienttesting.Action) bool {
	resource := action.GetResource().Resource
	if resource != "validatingwebhookconfigurations" && resource != "mutatingwebhookconfigurations" {
		return false
	}
	return action.GetVerb() == "create" || action.GetVerb() == "update"
}

func webhookCABundles(actions []clienttesting.Action) [][]byte {
	var bundles [][]byte
	for _, action := range actions {
		if !webhookWrite(action) {
			continue
		}
		config, ok := actionObject(action).(*admissionv1.ValidatingWebhookConfiguration)
		if ok && config.Name == "runai-pod-job" && len(config.Webhooks) > 0 {
			bundles = append(bundles, config.Webhooks[0].ClientConfig.CABundle)
		}
	}
	return bundles
}

func actionObject(action clienttesting.Action) runtime.Object {
	type withObject interface {
		GetObject() runtime.Object
	}
	if typed, ok := action.(withObject); ok {
		return typed.GetObject()
	}
	return nil
}

type writingSigner struct {
	recordingSigner
	certPEM []byte
	keyPEM  []byte
	client  *fake.Clientset
}

func (s *writingSigner) Sign(ctx context.Context, serviceName, secretName, namespaceName string, create bool) (*certificates.CertificateDetails, error) {
	if _, err := s.recordingSigner.Sign(ctx, serviceName, secretName, namespaceName, create); err != nil {
		return nil, err
	}
	if serviceName != admissionControllerServiceName {
		return certificates.NewCertificateDetails([]byte("ca-bundle")), nil
	}
	secret, err := s.client.CoreV1().Secrets(namespaceName).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	secret.Data[corev1.TLSCertKey] = append([]byte(nil), s.certPEM...)
	secret.Data[corev1.TLSPrivateKeyKey] = append([]byte(nil), s.keyPEM...)
	if _, err = s.client.CoreV1().Secrets(namespaceName).Update(ctx, secret, metav1.UpdateOptions{}); err != nil {
		return nil, err
	}
	return certificates.NewCertificateDetails(append([]byte(nil), s.certPEM...)), nil
}
