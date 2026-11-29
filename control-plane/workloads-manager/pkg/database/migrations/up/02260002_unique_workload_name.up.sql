-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0


-- A workload name has to be unique within a project.
-- Until now the name was only checked against the workloads service before the record was inserted,
-- so simultaneous requests with the same name all passed the check and were all inserted.

-- All of it runs only once: if the name_unique_exempt column exists, it was already done.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'workloads_queue'
          AND column_name = 'name_unique_exempt'
    ) THEN
        -- Records that already share a name can't be part of a unique index. All of them but the oldest
        -- record of each name are marked as exempt, and they stay as they are until they are deleted.
        ALTER TABLE workloads_queue
            ADD COLUMN name_unique_exempt BOOLEAN NOT NULL DEFAULT FALSE;

        -- The update count trigger is disabled while the records are marked. Otherwise the marked records
        -- get a new update count, which sends them to the cluster again.
        ALTER TABLE workloads_queue DISABLE TRIGGER workloads_queue_update_count_trigger;

        UPDATE workloads_queue
        SET name_unique_exempt = TRUE
        WHERE id IN (
            SELECT id
            FROM (
                SELECT id,
                       ROW_NUMBER() OVER (PARTITION BY tenant_id, project_id, name ORDER BY created_at, id) AS name_order
                FROM workloads_queue
                WHERE deleted_at IS NULL
            ) AS records_by_name
            WHERE name_order > 1
        );

        ALTER TABLE workloads_queue ENABLE TRIGGER workloads_queue_update_count_trigger;

        CREATE UNIQUE INDEX workloads_queue_unique_name
            ON workloads_queue USING btree (tenant_id, project_id, name)
            WHERE deleted_at IS NULL AND NOT name_unique_exempt;
    END IF;
END $$;
