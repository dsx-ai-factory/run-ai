-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- Legacy writers address snapshots by id. Keep that primary key and admit only
-- superset_spec rows until all readers, writers and cleanup paths understand both kinds.
ALTER TABLE workloads_v2_snapshots
    ADD COLUMN snapshot_kind text NOT NULL DEFAULT 'superset_spec',
    ADD COLUMN update_count bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT workloads_v2_snapshots_superset_spec_only CHECK (snapshot_kind = 'superset_spec'),
    ADD CONSTRAINT workloads_v2_snapshots_count_nonnegative CHECK (update_count >= 0);

-- This index remains the conflict target for superset_spec writes after the primary key changes.
CREATE UNIQUE INDEX workloads_v2_snapshots_superset_spec_id
    ON workloads_v2_snapshots (id) WHERE snapshot_kind = 'superset_spec';

-- During a rolling upgrade an older workloads-service replaces the spec without
-- setting update_count. Its replacement must not inherit the previous count.
CREATE FUNCTION clear_legacy_superset_spec_count() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.update_count := 0;
    RETURN NEW;
END;
$$;

CREATE TRIGGER clear_legacy_superset_spec_count
    BEFORE UPDATE OF spec, master_spec, master_same_as_worker, assets_mapping ON workloads_v2_snapshots
    FOR EACH ROW WHEN (OLD.snapshot_kind = 'superset_spec'
                       AND OLD.update_count > 0 AND NEW.update_count = OLD.update_count)
    EXECUTE FUNCTION clear_legacy_superset_spec_count();
