/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/clients/cluster"
	orgUnitService "github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/clients/org_unit"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database/dbmodel"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/tree"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/authorization"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/orgunit"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SystemPolicy", func() {
	router := CreateRouter()

	BeforeEach(func() {
		database.DeleteAllTablesForTesting()

		tree.Restart()

		backendMock := NewBackendMockClient(2, 1)
		orgUnitService.SetMock(NewPoliciesOrgUnitClient(backendMock))
		orgunit.SetMock(NewPoliciesOrgUnitClient(backendMock))
		authorization.SetMock(NewPoliciesAuthClient(backendMock))
		cluster.SetMock(cluster.NewSimpleMockClient().WithClusters(backendMock.ClusterIdPerTenant))
	})

	findStoredSystemPolicies := func() []dbmodel.Policy {
		var records []dbmodel.Policy
		err := runaidb.DB().Model(&dbmodel.Policy{}).
			Where(dbmodel.Policy{Scope: api.SCOPETYPE_SYSTEM, WorkloadType: dao.FallbackPolicyAsType}).
			Unscoped().
			Find(&records)
		Expect(err).To(BeNil())
		return records
	}

	getEffectiveOfProject := func() *dbmodel.EffectivePolicy {
		policy := getWorkspacePolicyForTest(router, 1, fmt.Sprintf("%s?scope=project&projectId=1111", urlPolicyWorkspace))

		effective, err := dao.GetEffectivePolicyById(tenantContextForTest(1), uuid.MustParse(policy.Meta.Id), dbmodel.IncludeDeletedPolicies)
		Expect(err).To(BeNil())
		Expect(effective).NotTo(BeNil())
		Expect(effective.IsDeleted()).To(BeFalse())
		return effective
	}

	It("is stored once, with its id in memory", func() {
		stored := findStoredSystemPolicies()
		Expect(stored).To(HaveLen(1))
		Expect(stored[0].Name).To(Equal(dao.SystemPolicy.Meta.Name))
		Expect(dao.SystemPolicyRecord().ID).To(Equal(stored[0].ID))
		Expect(dao.SystemPolicyRecord().PolicyId).To(Equal(stored[0].ID))
	})

	It("keeps the effective policies on restart", func() {
		effective := getEffectiveOfProject()

		dao.HandleSystemPolicy()

		effectiveAfterRestart, err := dao.GetEffectivePolicyById(tenantContextForTest(1), effective.PolicyId, dbmodel.IncludeDeletedPolicies)
		Expect(err).To(BeNil())
		Expect(effectiveAfterRestart.IsDeleted()).To(BeFalse())
		Expect(findStoredSystemPolicies()).To(HaveLen(1))
	})

	It("replaces the stored version and deletes the effective policies when the system policy changes", func() {
		effective := getEffectiveOfProject()

		currentName := dao.SystemPolicy.Meta.Name
		DeferCleanup(func() {
			dao.SystemPolicy.Meta.Name = currentName
			dao.HandleSystemPolicy()
		})
		dao.SystemPolicy.Meta.Name = "test-system-policy-next-version"

		dao.HandleSystemPolicy()

		effectiveAfterRestart, err := dao.GetEffectivePolicyById(tenantContextForTest(1), effective.PolicyId, dbmodel.IncludeDeletedPolicies)
		Expect(err).To(BeNil())
		Expect(effectiveAfterRestart.IsDeleted()).To(BeTrue())

		stored := findStoredSystemPolicies()
		Expect(stored).To(HaveLen(1))
		Expect(stored[0].Name).To(Equal("test-system-policy-next-version"))
		Expect(dao.SystemPolicyRecord().ID).To(Equal(stored[0].ID))
	})
})
