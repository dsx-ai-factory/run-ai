/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tree

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database/dbmodel"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/scopes"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// HandleGetRequestOfTenantWithoutPolicies returns the policy of an org unit in a tenant that has no policies, without
// storing anything. the returned policy has no id, and its effective policy is derived from the system policy alone.
// all the other org units have empty policies, so the hierarchy holds only the requested org unit and the system.
func HandleGetRequestOfTenantWithoutPolicies(ctx context.Context, request *GenericPolicyRequest) (*dbmodel.PolicyWithOptionalEffective, *api.Error) {
	orgUnit, err := scopes.MakeOrgUnit(request.PolicyMeta.Scope, request.TenantId, request.PolicyMeta.ClusterId,
		request.PolicyMeta.DepartmentId, request.PolicyMeta.ProjectId)
	if err != nil {
		return nil, err
	}

	orgUnits := []scopes.OrgUnit{orgUnit, {Scope: api.SCOPETYPE_SYSTEM}}

	var fallbackPolicy *dbmodel.PolicyWithOptionalEffective
	if request.WorkloadType != WorkloadTypeFallback {
		fallbackPolicy, err = calculateEmptyPolicyInMemory(ctx, request.ToFallback(), orgUnits, nil)
		if err != nil {
			return nil, err
		}
	}

	policy, err := calculateEmptyPolicyInMemory(ctx, request, orgUnits, fallbackPolicy)
	if err != nil {
		return nil, err
	}

	policy.ID = uuid.Nil
	policy.PolicyId = uuid.Nil
	return policy, nil
}

// calculateEmptyPolicyInMemory calculates the effective policy of an empty policy of orgUnits[0]. the effective
// policy is as up to date as the system policy, which is the only policy that it is derived from.
func calculateEmptyPolicyInMemory(ctx context.Context, request *GenericPolicyRequest, orgUnits []scopes.OrgUnit,
	fallbackPolicy *dbmodel.PolicyWithOptionalEffective,
) (*dbmodel.PolicyWithOptionalEffective, *api.Error) {
	systemPolicy := dao.SystemPolicyRecord()
	updatedAt := systemPolicy.Policy.UpdatedAt

	emptyPolicy := NewEmptyPolicy(ctx, request, orgUnits)
	// the effective context maps the policies by id
	emptyPolicy.ID = uuid.New()
	emptyPolicy.CreatedAt = updatedAt
	emptyPolicy.UpdatedAt = updatedAt
	emptyPolicy.DeletedAt = gorm.DeletedAt{Time: updatedAt, Valid: true}
	policy := &dbmodel.PolicyWithOptionalEffective{Policy: *emptyPolicy}

	policies := map[string]*dbmodel.PolicyWithOptionalEffective{
		emptyPolicy.ID.String():  policy,
		systemPolicy.ID.String(): systemPolicy,
	}
	if fallbackPolicy != nil {
		policies[fallbackPolicy.ID.String()] = fallbackPolicy
	}

	effectiveContext := NewEffectiveContext(ctx, request.WorkloadType, orgUnits, policies)
	effectiveContext.InMemory = true

	ht := NewHierarchyTree(request.TenantId, request.WorkloadType)
	effectivePolicy, err := ht.calculateEffectivePolicy(context.WithValue(ctx, EffectiveContextKey, effectiveContext), nil,
		emptyPolicy.ID.String(), 0, nil, nil, nil, nil)
	if err != nil {
		return nil, err
	}

	effectivePolicy.UpdatedAt = updatedAt
	policy.EffectivePolicy = *effectivePolicy
	return policy, nil
}
