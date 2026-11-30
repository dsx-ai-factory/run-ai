/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"os"
	"strings"
	"testing"

	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"
)

func TestRunaiInitCACanUpdateServingDeployments(t *testing.T) {
	chart := chartInitCARole(t)
	assertServingDeploymentUpdate(t, chart.Rules)

	scheme := runtime.NewScheme()
	if err := rbacv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cfg := &runv1.RunaiConfig{}
	cfg.SetNamespace("runai")
	obj, err := RoleForRunaiConfig(context.Background(), fake.NewClientBuilder().WithScheme(scheme).Build(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	role := obj.(*rbacv1.Role)
	assertServingDeploymentUpdate(t, role.Rules)
	if !hasUnrestrictedDeploymentList(role.Rules) {
		t.Fatal("operator role no longer grants list on deployments")
	}
}

func chartInitCARole(t *testing.T) rbacv1.ClusterRole {
	t.Helper()
	raw, err := os.ReadFile(baseYAMLRelPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range strings.Split(string(raw), "---") {
		var role rbacv1.ClusterRole
		if err := yaml.Unmarshal([]byte(section), &role); err != nil {
			continue
		}
		if role.Name == "runai-init-ca" && len(role.Rules) > 0 {
			return role
		}
	}
	t.Fatal("ClusterRole runai-init-ca was not found in base.yaml")
	return rbacv1.ClusterRole{}
}

func assertServingDeploymentUpdate(t *testing.T, rules []rbacv1.PolicyRule) {
	t.Helper()
	for _, rule := range rules {
		if !containsString(rule.Resources, "deployments") || !containsString(rule.Verbs, "update") {
			continue
		}
		for _, name := range servingDeploymentNames() {
			if !containsString(rule.ResourceNames, name) {
				t.Errorf("deployment update is missing %s", name)
			}
		}
		return
	}
	t.Fatal("no deployments update rule")
}

func hasUnrestrictedDeploymentList(rules []rbacv1.PolicyRule) bool {
	for _, rule := range rules {
		if containsString(rule.Resources, "deployments") &&
			containsString(rule.Verbs, "list") &&
			len(rule.ResourceNames) == 0 {
			return true
		}
	}
	return false
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
