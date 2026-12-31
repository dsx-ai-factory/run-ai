/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"strings"
	"testing"

	runaiv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
)

func TestNMCWebhookIdentities(t *testing.T) {
	for _, tc := range []struct {
		name     string
		account  string
		extra    []string
		expected []string
	}{
		{"default installation retains UID authorization", "", nil, []string{}},
		{"NMC account without an extra allowlist", "main-account", nil,
			[]string{"system:serviceaccount:custom-runai:main-account"}},
		{"chart-provided account and configured extras", "main-account",
			[]string{"main-account", "extra-account", "system:serviceaccount:management:ops"},
			[]string{"system:serviceaccount:custom-runai:main-account", "system:serviceaccount:custom-runai:extra-account", "system:serviceaccount:management:ops"}},
		{"extras without an NMC account", "", []string{"extra-account", ""},
			[]string{"system:serviceaccount:custom-runai:extra-account"}},
	} {
		t.Run("authorizes configured accounts without trusting names in other namespaces/"+tc.name, func(t *testing.T) {
			config := &runaiv1.RunaiConfig{}
			config.SetDefaultsWhereNeeded()
			config.Namespace = "custom-runai"
			config.Spec.Internal.Global.NMC.ServiceAccountName = tc.account
			config.Spec.Internal.Global.NMC.AllowedServiceAccounts = tc.extra
			var allowed []string
			args := buildContainerArgs(config.Spec.AccessRuleController, config)
			for i, arg := range args {
				if arg == "--allowed-service-accounts" {
					allowed = strings.Split(args[i+1], ",")
				}
			}
			assert.ElementsMatch(t, tc.expected, allowed)
			for _, username := range tc.expected {
				assert.True(t, allowedServiceAccounts(username, allowed), username)
			}
			for _, username := range []string{
				"system:serviceaccount:tenant:main-account",
				"system:serviceaccount:tenant:extra-account",
				"system:serviceaccount:custom-runai:main-account-copy",
				"system:serviceaccount:custom-runai:unrelated",
				"",
			} {
				assert.False(t, allowedServiceAccounts(username, allowed), username)
			}
		})
	}
}

func allowedServiceAccounts(username string, allowedServiceAccounts []string) bool {
	if username == "" {
		return false
	}
	for _, allowedUsername := range allowedServiceAccounts {
		if username == allowedUsername {
			return true
		}
	}
	return false
}
