/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	"github.com/stretchr/testify/assert"
	gwv1 "sigs.k8s.io/gateway-api/apis/v1"
	"testing"
)

func TestHTTPRouteHelpers(t *testing.T) {
	t.Run("ParseClusterDomain", func(t *testing.T) {
		t.Run("should remove port if specified", func(t *testing.T) {
			url := "https://test.com:30080"
			parsedURL := ParseClusterDomain(url)
			assert.NotContains(t, parsedURL.Host, ":30080")
		})

		t.Run("should return hostname if port is not specified", func(t *testing.T) {
			urlNoScheme := "test.com"
			url := "https://" + urlNoScheme

			parsedURL := ParseClusterDomain(url)
			assert.Equal(t, urlNoScheme, parsedURL.Host)
		})
		t.Run("should return hostname if scheme is not specified", func(t *testing.T) {
			urlNoScheme := "test.com"

			parsedURL := ParseClusterDomain(urlNoScheme)
			assert.Equal(t, urlNoScheme, parsedURL.Host)
		})
	})

	t.Run("GetIngressPath", func(t *testing.T) {
		t.Run("should return default path if cluster domain is empty", func(t *testing.T) {
			result := GetIngressPath("", "api")
			assert.Equal(t, "/api", result)
		})

		t.Run("should return parsed path without trailing slash", func(t *testing.T) {
			result := GetIngressPath("https://test.com/app/", "api")
			assert.Equal(t, "/app", result)
		})

		t.Run("should return default path without trailing slash if prefix has trailing slash", func(t *testing.T) {
			result := GetIngressPath("", "api/")
			assert.Equal(t, "/api", result)
		})

		t.Run("should return parsed path as-is if no trailing slash exists", func(t *testing.T) {
			result := GetIngressPath("https://test.com/app", "api")
			assert.Equal(t, "/app", result)
		})

		t.Run("should return default path if no path in parsed domain", func(t *testing.T) {
			result := GetIngressPath("https://test.com", "api")
			assert.Equal(t, "/api", result)
		})

		t.Run("should return default path for root-path URL", func(t *testing.T) {
			result := GetIngressPath("https://test.com/", "api")
			assert.Equal(t, "/api", result)
		})
	})

	t.Run("BuildParentRef", func(t *testing.T) {
		t.Run("should return empty ParentReference when gatewayAPI is nil", func(t *testing.T) {
			ref := BuildParentRef(nil, nil)
			assert.Equal(t, gwv1.ParentReference{}, ref)
		})

		t.Run("should return empty ParentReference when Name is empty", func(t *testing.T) {
			gw := &global.GatewayAPI{
				Namespace: "gateway-ns",
			}
			ref := BuildParentRef(gw, nil)
			assert.Equal(t, gwv1.ParentReference{}, ref)
		})

		t.Run("should build ParentReference with name and namespace", func(t *testing.T) {
			gw := &global.GatewayAPI{
				Name:      "my-gateway",
				Namespace: "gateway-ns",
			}
			ref := BuildParentRef(gw, nil)
			assert.Equal(t, gwv1.ObjectName("my-gateway"), ref.Name)
			assert.NotNil(t, ref.Namespace)
			assert.Equal(t, gwv1.Namespace("gateway-ns"), *ref.Namespace)
		})

		t.Run("should build ParentReference without namespace when empty", func(t *testing.T) {
			gw := &global.GatewayAPI{
				Name: "my-gateway",
			}
			ref := BuildParentRef(gw, nil)
			assert.Equal(t, gwv1.ObjectName("my-gateway"), ref.Name)
			assert.Nil(t, ref.Namespace)
		})

		t.Run("should use override name/namespace when provided", func(t *testing.T) {
			gw := &global.GatewayAPI{
				Name:      "global-gateway",
				Namespace: "global-ns",
			}
			override := &common.GatewayRef{
				Name:      "override-gateway",
				Namespace: "override-ns",
			}
			ref := BuildParentRef(gw, override)
			assert.Equal(t, gwv1.ObjectName("override-gateway"), ref.Name)
			assert.NotNil(t, ref.Namespace)
			assert.Equal(t, gwv1.Namespace("override-ns"), *ref.Namespace)
		})

		t.Run("should fall back to global when override name is empty", func(t *testing.T) {
			gw := &global.GatewayAPI{
				Name:      "global-gateway",
				Namespace: "global-ns",
			}
			override := &common.GatewayRef{
				Name: "",
			}
			ref := BuildParentRef(gw, override)
			assert.Equal(t, gwv1.ObjectName("global-gateway"), ref.Name)
			assert.NotNil(t, ref.Namespace)
			assert.Equal(t, gwv1.Namespace("global-ns"), *ref.Namespace)
		})

		t.Run("should fall back to global when override is nil", func(t *testing.T) {
			gw := &global.GatewayAPI{
				Name:      "global-gateway",
				Namespace: "global-ns",
			}
			ref := BuildParentRef(gw, nil)
			assert.Equal(t, gwv1.ObjectName("global-gateway"), ref.Name)
			assert.NotNil(t, ref.Namespace)
			assert.Equal(t, gwv1.Namespace("global-ns"), *ref.Namespace)
		})
	})

	t.Run("HTTPRouteHostname", func(t *testing.T) {
		t.Run("should parse hostname from URL with scheme", func(t *testing.T) {
			hostname := HTTPRouteHostname("https://test.example.com")
			assert.Equal(t, gwv1.Hostname("test.example.com"), hostname)
		})

		t.Run("should parse hostname from URL without scheme", func(t *testing.T) {
			hostname := HTTPRouteHostname("test.example.com")
			assert.Equal(t, gwv1.Hostname("test.example.com"), hostname)
		})

		t.Run("should return empty hostname for empty URL", func(t *testing.T) {
			hostname := HTTPRouteHostname("")
			assert.Equal(t, gwv1.Hostname(""), hostname)
		})
	})
}
