/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services_crud

import (
	"os"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gorm.io/gorm"
)

var _ = Describe("Workload snapshot migration", func() {
	var tx *gorm.DB
	var up, down string
	var workspaceID, workflowID uuid.UUID

	readMigration := func(file string) string {
		data, err := os.ReadFile("../database/migrations/" + file)
		Expect(err).NotTo(HaveOccurred())
		return string(data)
	}
	expectPrimaryKey := func(key string) {
		var definition string
		Expect(tx.Raw(`SELECT pg_get_constraintdef(oid) FROM pg_constraint
			WHERE conrelid = 'workloads_v2_snapshots'::regclass AND contype = 'p'`).Row().Scan(&definition)).To(Succeed())
		Expect(definition).To(Equal(key))
	}

	BeforeEach(func() {
		tx = runaidb.DB().Actual().Begin()
		Expect(tx.Error).NotTo(HaveOccurred())
		DeferCleanup(func() { Expect(tx.Rollback().Error).To(Succeed()) })

		Expect(tx.Exec("CREATE SCHEMA snapshot_migration_test").Error).To(Succeed())
		Expect(tx.Exec("SET LOCAL search_path TO snapshot_migration_test").Error).To(Succeed())
		Expect(tx.Exec(readMigration("up/02260006_workloads_v2_snapshots.up.sql")).Error).To(Succeed())
		workspaceID, workflowID = uuid.New(), uuid.New()
		Expect(tx.Exec(`INSERT INTO workloads_v2_snapshots
			(id, created_by, created_at, updated_by, updated_at, tenant_id, cluster_id, project_id, workload_type, name, spec)
			VALUES (?, 'creator', now(), 'creator', now(), 1, gen_random_uuid(), 'project', 'Workspace', 'workspace', '{"image":"original"}'),
			       (?, 'creator', now(), 'creator', now(), 1, gen_random_uuid(), 'project', 'Workflow', 'workflow', '{"groups":[{"name":"first"}]}')`,
			workspaceID, workflowID).Error).To(Succeed())
		up = readMigration("up/03010004_add_snapshot_kind_and_update_count.up.sql")
		down = readMigration("down/03010004_add_snapshot_kind_and_update_count.down.sql")
		Expect(tx.Exec(up).Error).To(Succeed())
	})

	It("restores the original primary key and preserves both native spec formats through rollback and re-upgrade", func() {
		Expect(tx.Exec(`UPDATE workloads_v2_snapshots SET update_count = 130`).Error).To(Succeed())
		Expect(tx.Exec(down).Error).To(Succeed())
		expectPrimaryKey("PRIMARY KEY (id)")
		Expect(tx.Exec(up).Error).To(Succeed())
		expectPrimaryKey("PRIMARY KEY (id, update_count)")

		var image string
		Expect(tx.Raw(`SELECT spec->>'image' FROM workloads_v2_snapshots
			WHERE id = ? AND snapshot_kind = 'superset_spec' AND update_count = 0`, workspaceID).Row().Scan(&image)).To(Succeed())
		Expect(image).To(Equal("original"))

		var group string
		Expect(tx.Raw(`SELECT spec #>> '{groups,0,name}' FROM workloads_v2_snapshots
			WHERE id = ? AND snapshot_kind = 'workflow_spec' AND update_count = 0`, workflowID).Row().Scan(&group)).To(Succeed())
		Expect(group).To(Equal("first"))
	})

	It("removes all manifest snapshots and keeps both native spec formats on rollback", func() {
		const insertManifest = `INSERT INTO workloads_v2_snapshots
			(id, created_by, created_at, updated_by, updated_at, tenant_id, cluster_id, project_id, workload_type, name, snapshot_kind, update_count, spec)
			VALUES (?, 'creator', now(), 'creator', now(), 1, gen_random_uuid(), 'project', 'Deployment', 'example', 'manifest', ?, '{"raw_manifest":{"kind":"Deployment"}}')`
		Expect(tx.Exec(insertManifest, workflowID, 120).Error).To(Succeed())
		Expect(tx.Exec(insertManifest, workflowID, 130).Error).To(Succeed())
		Expect(tx.Exec(insertManifest, uuid.New(), 140).Error).To(Succeed())

		Expect(tx.Exec(down).Error).To(Succeed())
		expectPrimaryKey("PRIMARY KEY (id)")
		var ids []string
		Expect(tx.Raw("SELECT id::text FROM workloads_v2_snapshots").Scan(&ids).Error).To(Succeed())
		Expect(ids).To(ConsistOf(workspaceID.String(), workflowID.String()))
	})

	It("clears the stored count when a legacy workflow writer replaces its spec", func() {
		Expect(tx.Exec("UPDATE workloads_v2_snapshots SET update_count = 130 WHERE id = ?", workflowID).Error).To(Succeed())
		Expect(tx.Exec(`UPDATE workloads_v2_snapshots SET spec = '{"groups":[]}' WHERE id = ?`, workflowID).Error).To(Succeed())

		var count int64
		Expect(tx.Raw(`SELECT update_count FROM workloads_v2_snapshots
			WHERE id = ? AND snapshot_kind = 'workflow_spec'`, workflowID).Row().Scan(&count)).To(Succeed())
		Expect(count).To(BeZero())
	})

	It("allows only one native spec per workload ID across both native kinds", func() {
		result := tx.Exec(`INSERT INTO workloads_v2_snapshots
			(id, created_by, created_at, updated_by, updated_at, tenant_id, cluster_id, project_id, workload_type, name, snapshot_kind, update_count, spec)
			VALUES (?, 'creator', now(), 'creator', now(), 1, gen_random_uuid(), 'project', 'Workspace', 'workspace', 'superset_spec', 130, '{}')
			ON CONFLICT (id) WHERE snapshot_kind IN ('superset_spec', 'workflow_spec') DO NOTHING`, workflowID)
		Expect(result.Error).NotTo(HaveOccurred())
		Expect(result.RowsAffected).To(BeZero())
	})
})
