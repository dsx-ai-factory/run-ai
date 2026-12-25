/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("RegistriesServiceImpl", func() {
	DescribeTable("carries description from create request to model and back",
		func(scope api.ScopeType, migrating bool, description string, wantModel *string) {
			request := api.RegistryIntegrationCreationRequest{
				Name:        "my-registry",
				Url:         "https://registry.example.com",
				ScopeType:   scope,
				Description: description,
			}

			model, err := apiToModelRegistryIntegration(helmRepoTestContext(), request, migrating)
			Expect(err).NotTo(HaveOccurred())
			Expect(model.Description).To(Equal(wantModel))

			Expect(modelToApiRegistryIntegration(helmRepoTestContext(), *model).Description).To(Equal(description))
		},
		Entry("non-empty description maps to the model field", api.SCOPETYPE_TENANT, false, "internal mirror", convutils.Ref("internal mirror")),
		Entry("empty description maps to a nil model field", api.SCOPETYPE_TENANT, false, "", nil),
		Entry("whitespace is kept as sent", api.SCOPETYPE_TENANT, false, "  mirror  ", convutils.Ref("  mirror  ")),
		Entry("system-scope preset keeps its description", api.SCOPETYPE_SYSTEM, true, "preset registry", convutils.Ref("preset registry")),
	)
})
