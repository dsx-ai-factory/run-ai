/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SystemPolicy", func() {
	Describe("InjectSystemPolicyForTesting", func() {
		It("adds the system request timeout maximum to inference policies", func() {
			effective := &api.InferencePolicyDefaultsAndRulesV2{}
			InjectSystemPolicyForTesting(effective)

			rule := effective.Rules.ServingConfiguration.RequestTimeoutSeconds
			Expect(*rule.Max).To(Equal(int32(600)))
			Expect(rule.SourceOfRule.Scope).To(Equal(api.SCOPETYPE_SYSTEM))
		})

		It("preserves an explicit request timeout rule", func() {
			maximum := int32(1800)
			effective := &api.InferencePolicyDefaultsAndRulesV2{
				Rules: &api.InferencePolicyRulesV2{
					ServingConfiguration: &api.ServingConfigurationRules{
						RequestTimeoutSeconds: &api.IntegerRules{Max: convutils.Ref(maximum)},
					},
				},
			}
			InjectSystemPolicyForTesting(effective)

			Expect(*effective.Rules.ServingConfiguration.RequestTimeoutSeconds.Max).To(Equal(maximum))
		})

		It("preserves initialization timeout rules", func() {
			maximum := int32(43200)
			effective := &api.InferencePolicyDefaultsAndRulesV2{
				Rules: &api.InferencePolicyRulesV2{
					ServingConfiguration: &api.ServingConfigurationRules{
						InitializationTimeoutSeconds: &api.IntegerRules{Max: convutils.Ref(maximum)},
					},
				},
			}
			InjectSystemPolicyForTesting(effective)

			Expect(*effective.Rules.ServingConfiguration.InitializationTimeoutSeconds.Max).To(Equal(maximum))
			Expect(effective.Rules.ServingConfiguration.RequestTimeoutSeconds).ToNot(BeNil())
		})

		It("handles workspace", func() {
			effective := &api.WorkspacePolicyDefaultsAndRulesV2{}
			InjectSystemPolicyForTesting(effective)

			Expect(effective.Rules).ToNot(BeNil())
			Expect(effective.Rules.Security).ToNot(BeNil())
			Expect(effective.Rules.Security.Privileged).ToNot(BeNil())
		})
	})

	Describe("InjectSystemPolicyForDistributedTesting", func() {
		It("injects the system policy", func() {
			effective := &api.DistributedPolicyDefaultsAndRulesV2{
				Rules: &api.DistributedPolicyRulesV2{
					Master: &api.ReplicaRulesV2{Security: &api.SupersetRulesAllOfSecurity{}},
					Worker: &api.DistributedPolicyRulesV2Worker{Security: &api.SupersetRulesAllOfSecurity{}},
				},
				Defaults: &api.DistributedPolicyDefaultsV2{
					Master: &api.ReplicaDefaultsV2{Security: &api.SupersetDefaultsAllOfSecurity{}},
					Worker: &api.DistributedPolicyDefaultsV2Worker{Security: &api.SupersetDefaultsAllOfSecurity{}},
				},
			}
			InjectSystemPolicyForDistributedTesting(effective)

			Expect(effective.Rules.Master.Security.Privileged).ToNot(BeNil())
			Expect(effective.Rules.Worker.Security.Privileged).ToNot(BeNil())
			Expect(effective.Rules.Master.TerminationGracePeriodSeconds).ToNot(BeNil())
		})
	})

	Describe("InjectSystemPolicyForDistributedInferenceTesting", func() {
		It("injects the system policy", func() {
			effective := &api.DistributedInferencePolicyDefaultsAndRulesV2{
				Rules: &api.DistributedInferenceRulesV2{
					Leader: &api.DistributedInferenceLeaderWorkerRulesV2{Security: &api.DistributedInferenceLeaderWorkerRulesV2Security{}},
					Worker: &api.DistributedInferenceLeaderWorkerRulesV2{Security: &api.DistributedInferenceLeaderWorkerRulesV2Security{}},
				},
				Defaults: &api.DistributedInferenceDefaultsV2{
					Leader: &api.DistributedInferenceLeaderWorkerDefaultsV2{Security: &api.DistributedInferenceLeaderWorkerDefaultsV2Security{}},
					Worker: &api.DistributedInferenceLeaderWorkerDefaultsV2{Security: &api.DistributedInferenceLeaderWorkerDefaultsV2Security{}},
				},
			}
			InjectSystemPolicyForDistributedInferenceTesting(effective)

			Expect(effective.Rules.Leader.Security.Privileged).ToNot(BeNil())
			Expect(effective.Rules.Worker.Security.Privileged).ToNot(BeNil())
		})
	})

	Describe("HandleSystemPolicy", func() {
		const findSystemPolicyQuery = `SELECT * FROM policies WHERE (policies.workload_type = ? AND policies.scope = ?) AND policies.deleted_at IS NULL`

		type storedSystemPolicy struct {
			ID   string
			Name string
		}

		It("creates a new version", func() {
			m := setupDaoMock(GinkgoT())
			storedId := uuid.NewString()

			m.ExpectQuery(findSystemPolicyQuery).Returns([]struct{ ID string }{})

			m.ExpectQuery(`SELECT id FROM policies WHERE gvk_workload IS NOT TRUE`).
				Returns([]struct{ ID string }{})

			tx := m.ExpectTransaction()
			tx.Begin()
			m.ExpectExec(`INSERT INTO policies (id,created_at,updated_at,deleted_at,created_by,updated_by,deleted_by,name,workload_type,scope,tenant_id,cluster_id,department_id,project_id,defaults_v2,rules_v2,imposed_assets,gvk_workload,validation_status,validation_issues) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`).Returns(1)
			tx.Commit()

			m.ExpectQuery(findSystemPolicyQuery).
				Returns([]storedSystemPolicy{{ID: storedId, Name: SystemPolicy.Meta.Name}})

			HandleSystemPolicy()

			Expect(SystemPolicyRecord().ID.String()).To(Equal(storedId))
			Expect(SystemPolicyRecord().PolicyId.String()).To(Equal(storedId))
		})

		It("replaces an older version", func() {
			m := setupDaoMock(GinkgoT())
			storedId := uuid.NewString()

			m.ExpectQuery(findSystemPolicyQuery).
				Returns([]storedSystemPolicy{{ID: storedId, Name: "system-policy-older-version"}})

			m.ExpectQuery(`SELECT id FROM policies WHERE gvk_workload IS NOT TRUE`).
				Returns([]struct{ ID string }{})

			tx := m.ExpectTransaction()
			tx.Begin()
			m.ExpectExec(`UPDATE policies SET created_at=?,created_by=?,defaults_v2=?,deleted_at=?,gvk_workload=?,imposed_assets=?,name=?,rules_v2=?,updated_at=?,updated_by=?,validation_issues=?,validation_status=? WHERE policies.id = ?`).Returns(1)
			tx.Commit()

			m.ExpectQuery(findSystemPolicyQuery).
				Returns([]storedSystemPolicy{{ID: storedId, Name: SystemPolicy.Meta.Name}})

			HandleSystemPolicy()

			Expect(SystemPolicyRecord().ID.String()).To(Equal(storedId))
		})

		It("keeps the stored version", func() {
			m := setupDaoMock(GinkgoT())
			storedId := uuid.NewString()

			m.ExpectQuery(findSystemPolicyQuery).
				Returns([]storedSystemPolicy{{ID: storedId, Name: SystemPolicy.Meta.Name}})

			HandleSystemPolicy()

			Expect(SystemPolicyRecord().ID.String()).To(Equal(storedId))
		})
	})
})
