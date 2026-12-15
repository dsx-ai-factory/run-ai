/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package endpoints

import (
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/util/validation"
)

func TestAuthProxyName(t *testing.T) {
	longestUnchanged := strings.Repeat("a", validation.DNS1123LabelMaxLength-len(AuthProxySuffix))

	for _, tc := range []struct {
		name        string
		serviceName string
		want        string
	}{
		{name: "short name gets the suffix", serviceName: "dinfw-model-sp-0", want: "dinfw-model-sp-0-auth-proxy"},
		{name: "name at the Kubernetes limit is unchanged", serviceName: longestUnchanged, want: longestUnchanged + AuthProxySuffix},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AuthProxyName(tc.serviceName); got != tc.want {
				t.Fatalf("AuthProxyName(%q): got %q, want %q", tc.serviceName, got, tc.want)
			}
		})
	}
}

func TestAuthProxyNameShortensNamesOverTheKubernetesLimit(t *testing.T) {
	first := AuthProxyName(strings.Repeat("a", 62) + "b")
	second := AuthProxyName(strings.Repeat("a", 62) + "c")

	for _, name := range []string{first, second} {
		if len(name) != validation.DNS1123LabelMaxLength {
			t.Fatalf("length of %q: got %d, want %d", name, len(name), validation.DNS1123LabelMaxLength)
		}
		if !strings.HasSuffix(name, AuthProxySuffix) {
			t.Fatalf("%q does not end with %q", name, AuthProxySuffix)
		}
		if errs := validation.IsDNS1123Label(name); len(errs) > 0 {
			t.Fatalf("%q is not a valid Service name: %v", name, errs)
		}
	}
	if first == second {
		t.Fatalf("names with the same truncated prefix collide: %q", first)
	}
	if again := AuthProxyName(strings.Repeat("a", 62) + "b"); again != first {
		t.Fatalf("name is not deterministic: got %q, then %q", first, again)
	}
}
