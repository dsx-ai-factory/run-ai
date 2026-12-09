/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

// calling the import here to ensure that the helper init takes place before anything else
// see inside the helper package for more info
import (
	"encoding/base64"
	"encoding/json"

	_ "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/tests/helper"

	assetsApi "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client/generated"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
)

var _ = Describe("composeSecretData", func() {
	Describe("docker registry credential", func() {
		composeDockerRegistry := func(url, user, password string) (*corev1.Secret, error) {
			registry := assetsApi.NewDockerRegistryCreationSpec()
			registry.SetUrl(url)
			registry.SetUser(user)
			registry.SetPassword(password)

			update := &AssetsFromBackend{
				Meta: *assetsApi.NewAssetMetaForSync(assetsApi.SCOPE_CLUSTER, "my-registry", "registry-id-1", assetsApi.ASSETKIND_DOCKER_REGISTRY),
				Spec: &assetsApi.CredentialsUpdateSpec{
					DockerRegistry: *assetsApi.NewNullableDockerRegistryCreationSpec(registry),
				},
			}
			secret := &corev1.Secret{
				Type: corev1.SecretTypeDockerConfigJson,
				Data: make(map[string][]byte),
			}

			err := (&AssetsHandler{}).composeSecretData(secret, update, false)
			return secret, err
		}

		// decoded independently of the production types, in the shape that
		// Docker and the kubelet read
		type parsedAuth struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Auth     string `json:"auth"`
		}
		type parsedConfig struct {
			Auths map[string]parsedAuth `json:"auths"`
		}

		DescribeTable("stores the url, user and password as valid JSON that round-trips",
			func(url, user, password string) {
				secret, err := composeDockerRegistry(url, user, password)
				Expect(err).NotTo(HaveOccurred())

				// the API server rejects a kubernetes.io/dockerconfigjson secret whose
				// .dockerconfigjson is not well-formed JSON
				Expect(secret.Data).To(HaveLen(1))
				raw := secret.Data[corev1.DockerConfigJsonKey]
				Expect(json.Valid(raw)).To(BeTrue(), "invalid JSON: %s", raw)

				var parsed parsedConfig
				Expect(json.Unmarshal(raw, &parsed)).To(Succeed())
				Expect(parsed.Auths).To(HaveLen(1))
				entry, found := parsed.Auths[url]
				Expect(found).To(BeTrue(), "no auths entry for url %q", url)
				Expect(entry.Username).To(Equal(user))
				Expect(entry.Password).To(Equal(password))

				decodedAuth, err := base64.StdEncoding.DecodeString(entry.Auth)
				Expect(err).NotTo(HaveOccurred())
				Expect(string(decodedAuth)).To(Equal(user + ":" + password))
			},
			Entry("plain values", "registry.example.com", "robot", "s3cret"),
			Entry("password with a double quote", "registry.example.com", "robot", `pa"ss`),
			Entry("password with a backslash", "registry.example.com", "robot", `pa\ss`),
			Entry("password with a double quote and a backslash", "registry.example.com", "robot", `a"b\c"`),
			Entry("password ending in a backslash", "registry.example.com", "robot", `pass\`),
			Entry("password with a newline and a tab", "registry.example.com", "robot", "pa\nss\tword"),
			Entry("password with HTML-sensitive characters", "registry.example.com", "robot", `<p&ss>`),
			Entry("user with a double quote", "registry.example.com", `ro"bot`, "s3cret"),
			Entry("user with a backslash", "registry.example.com", `DOMAIN\robot`, "s3cret"),
			Entry("user with a newline", "registry.example.com", "ro\nbot", "s3cret"),
			Entry("url with a double quote", `registry.example.com/"x"`, "robot", "s3cret"),
			Entry("url with a backslash", `registry.example.com\x`, "robot", "s3cret"),
			Entry("url with a newline", "registry.example.com/\nx", "robot", "s3cret"),
		)
	})
})
