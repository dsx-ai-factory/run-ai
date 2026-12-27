/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"context"
	"os"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	structuralschema "k8s.io/apiextensions-apiserver/pkg/apiserver/schema"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/schema/cel"
	"k8s.io/apiextensions-apiserver/pkg/apiserver/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
	celconfig "k8s.io/apiserver/pkg/apis/cel"
	"sigs.k8s.io/yaml"
)

const runaiConfigCRDPath = "../../../../sdk/config/crd/bases/run.ai_runaiconfigs.yaml"

// findGatewayRefSchema walks the schema tree and returns the first object schema
// carrying the GatewayRef CEL validation (identified by its message).
func findGatewayRefSchema(s *apiextensionsv1.JSONSchemaProps) *apiextensionsv1.JSONSchemaProps {
	if s == nil {
		return nil
	}
	for _, rule := range s.XValidations {
		if strings.Contains(rule.Message, "gatewayAPI override") {
			return s
		}
	}
	for _, child := range s.Properties {
		if found := findGatewayRefSchema(&child); found != nil {
			return found
		}
	}
	if s.Items != nil {
		return findGatewayRefSchema(s.Items.Schema)
	}
	return nil
}

// loadRunaiConfigSchema reads the OpenAPI schema of the generated RunaiConfig CRD.
func loadRunaiConfigSchema() *apiextensionsv1.JSONSchemaProps {
	raw, err := os.ReadFile(runaiConfigCRDPath)
	Expect(err).NotTo(HaveOccurred())
	crd := &apiextensionsv1.CustomResourceDefinition{}
	Expect(yaml.Unmarshal(raw, crd)).To(Succeed())
	return crd.Spec.Versions[0].Schema.OpenAPIV3Schema
}

func toInternalSchema(s *apiextensionsv1.JSONSchemaProps) *apiextensions.JSONSchemaProps {
	internal := &apiextensions.JSONSchemaProps{}
	Expect(apiextensionsv1.Convert_v1_JSONSchemaProps_To_apiextensions_JSONSchemaProps(s, internal, nil)).To(Succeed())
	return internal
}

// validateSchemaAt runs the OpenAPI constraints of the property at path against value.
func validateSchemaAt(path []string, value string) field.ErrorList {
	schema := *loadRunaiConfigSchema()
	for _, name := range path {
		child, ok := schema.Properties[name]
		Expect(ok).To(BeTrue(), "property %q not found in CRD schema", name)
		schema = child
	}

	validator, _, err := validation.NewSchemaValidator(toInternalSchema(&schema))
	Expect(err).NotTo(HaveOccurred())
	return validation.ValidateCustomResource(field.NewPath(path[0], path[1:]...), value, validator)
}

// validateGatewayRef runs the generated GatewayRef CEL rules against obj.
func validateGatewayRef(obj map[string]interface{}) field.ErrorList {
	v1Schema := findGatewayRefSchema(loadRunaiConfigSchema())
	Expect(v1Schema).NotTo(BeNil())

	structural, err := structuralschema.NewStructural(toInternalSchema(v1Schema))
	Expect(err).NotTo(HaveOccurred())

	validator := cel.NewValidator(structural, false, celconfig.PerCallLimit)
	Expect(validator).NotTo(BeNil())
	errs, _ := validator.Validate(context.Background(), field.NewPath("gatewayAPI"), structural, obj, nil, celconfig.RuntimeCELCostBudget)
	return errs
}

var _ = Describe("GatewayRef CEL validation", func() {
	It("accepts an empty override", func() {
		Expect(validateGatewayRef(map[string]interface{}{})).To(BeEmpty())
	})

	It("accepts a full override with sectionName", func() {
		Expect(validateGatewayRef(map[string]interface{}{
			"name": "gw", "namespace": "ns", "sectionName": "https",
		})).To(BeEmpty())
	})

	It("rejects sectionName without name and namespace", func() {
		Expect(validateGatewayRef(map[string]interface{}{"sectionName": "https"})).NotTo(BeEmpty())
	})

	It("accepts an explicitly empty sectionName without name and namespace", func() {
		Expect(validateGatewayRef(map[string]interface{}{"sectionName": ""})).To(BeEmpty())
	})
})

var _ = Describe("sectionName schema validation", func() {
	for _, path := range [][]string{
		{"spec", "global", "gatewayAPI", "sectionName"},
		{"spec", "cluster-api", "gatewayAPI", "sectionName"},
		{"spec", "researcher-service", "gatewayAPI", "sectionName"},
		{"spec", "__internal", "global", "nmc", "mgmtPrometheusGatewayAPI", "sectionName"},
	} {
		path := path

		DescribeTable(strings.Join(path, "."),
			func(value string, valid bool) {
				errs := validateSchemaAt(path, value)
				if valid {
					Expect(errs).To(BeEmpty())
					return
				}
				Expect(errs).NotTo(BeEmpty())
			},
			Entry("accepts an empty value", "", true),
			Entry("accepts a listener name", "https", true),
			Entry("accepts a dotted listener name", "https.internal-1", true),
			Entry("rejects upper case", "HTTPS", false),
			Entry("rejects underscores", "https_internal", false),
			Entry("rejects more than 253 characters", strings.Repeat("a", 254), false),
		)
	}
})
