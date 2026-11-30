-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

DO $$
BEGIN
    -- Prevent new manifest rows between the check and the key change.
    LOCK TABLE workloads_v2_snapshots IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM workloads_v2_snapshots WHERE snapshot_kind = 'manifest') THEN
        RAISE EXCEPTION 'Cannot roll back workloads_v2_snapshots while manifest snapshots exist';
    END IF;

    DROP TRIGGER clear_legacy_superset_spec_count ON workloads_v2_snapshots;
    DROP FUNCTION clear_legacy_superset_spec_count();
    DROP INDEX workloads_v2_snapshots_superset_spec_id;

    ALTER TABLE workloads_v2_snapshots
        DROP CONSTRAINT workloads_v2_snapshots_pkey,
        DROP COLUMN snapshot_kind,
        DROP COLUMN update_count,
        ADD PRIMARY KEY (id);
END;
$$;
