/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/database/models"
	"github.com/stretchr/testify/assert"
)

const (
	editSuffix = " edit"
	readSuffix = " read"
)

// TestStaticPermissionSetsNoDuplicateResourceTypes requires every static permission set
// to list each resource type at most once, so a copy and paste slip cannot hide a missing entry.
func TestStaticPermissionSetsNoDuplicateResourceTypes(t *testing.T) {
	for _, permissionSet := range PermissionSets {
		seen := map[api.ResourceType]bool{}
		for _, permission := range permissionSet.Permissions {
			assert.Falsef(t, seen[permission.ResourceType], "permission set %q lists resource type %q more than once", permissionSet.Name, permission.ResourceType)
			seen[permission.ResourceType] = true
		}
	}
}

// TestStaticEditPermissionSetsCoverReadSets requires every static "X edit" permission set
// to grant each resource type and action granted by the matching "X read" set.
func TestStaticEditPermissionSetsCoverReadSets(t *testing.T) {
	byName := map[string]models.PermissionSet{}
	for _, permissionSet := range PermissionSets {
		byName[permissionSet.Name] = permissionSet
	}

	pairs := 0
	for name, editSet := range byName {
		if !strings.HasSuffix(name, editSuffix) {
			continue
		}
		readSet, ok := byName[strings.TrimSuffix(name, editSuffix)+readSuffix]
		if !ok {
			continue
		}
		pairs++
		assertCovers(t, editSet, readSet)
	}
	assert.NotZero(t, pairs, "expected at least one edit/read permission set pair")
}

// assertCovers fails the test when editSet lacks any resource type or action present in readSet.
func assertCovers(t *testing.T, editSet, readSet models.PermissionSet) {
	t.Helper()
	granted := map[api.ResourceType]models.RolePermission{}
	for _, permission := range editSet.Permissions {
		granted[permission.ResourceType] = permission
	}

	for _, want := range readSet.Permissions {
		got, ok := granted[want.ResourceType]
		if !assert.Truef(t, ok, "%q lacks resource type %q granted by %q", editSet.Name, want.ResourceType, readSet.Name) {
			continue
		}
		actions := map[string][2]bool{
			"create": {want.Create, got.Create},
			"read":   {want.Read, got.Read},
			"update": {want.Update, got.Update},
			"delete": {want.Delete, got.Delete},
			"sync":   {want.Sync, got.Sync},
		}
		for action, flags := range actions {
			assert.Falsef(t, flags[0] && !flags[1], "%q lacks %s on %q granted by %q", editSet.Name, action, want.ResourceType, readSet.Name)
		}
	}
}
