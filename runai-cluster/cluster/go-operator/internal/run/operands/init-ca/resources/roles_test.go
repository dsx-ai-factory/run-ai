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
	clusterRole := chartRBACRole(t, "ClusterRole", "runai-init-ca")
	for _, rule := range clusterRole.Rules {
		if containsString(rule.Resources, "deployments") && containsString(rule.Verbs, "update") {
			t.Fatal("ClusterRole runai-init-ca grants deployment update in every namespace")
		}
	}

	namespaced := chartRBACRole(t, "Role", "runai-init-ca")
	if namespaced.Namespace != "runai" {
		t.Fatalf("Role namespace = %q, want runai", namespaced.Namespace)
	}
	assertServingDeploymentUpdate(t, namespaced.Rules)

	binding := chartRoleBinding(t, "runai-init-ca")
	if binding.Namespace != "runai" || binding.RoleRef.Kind != "Role" || binding.RoleRef.Name != "runai-init-ca" {
		t.Fatalf("RoleBinding = %#v", binding.RoleRef)
	}
	if len(binding.Subjects) != 1 || binding.Subjects[0].Name != "init-ca" || binding.Subjects[0].Namespace != "runai" {
		t.Fatalf("RoleBinding subjects = %#v", binding.Subjects)
	}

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

func chartRBACRole(t *testing.T, kind, name string) rbacv1.Role {
	t.Helper()
	raw, err := os.ReadFile(baseYAMLRelPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range strings.Split(string(raw), "---") {
		var role rbacv1.Role
		if err := yaml.Unmarshal([]byte(section), &role); err != nil {
			continue
		}
		if role.Kind == kind && role.Name == name && len(role.Rules) > 0 {
			return role
		}
	}
	t.Fatalf("%s %s was not found in base.yaml", kind, name)
	return rbacv1.Role{}
}

func chartRoleBinding(t *testing.T, name string) rbacv1.RoleBinding {
	t.Helper()
	raw, err := os.ReadFile(baseYAMLRelPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range strings.Split(string(raw), "---") {
		var binding rbacv1.RoleBinding
		if err := yaml.Unmarshal([]byte(section), &binding); err != nil {
			continue
		}
		if binding.Kind == "RoleBinding" && binding.Name == name {
			return binding
		}
	}
	t.Fatalf("RoleBinding %s was not found in base.yaml", name)
	return rbacv1.RoleBinding{}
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
