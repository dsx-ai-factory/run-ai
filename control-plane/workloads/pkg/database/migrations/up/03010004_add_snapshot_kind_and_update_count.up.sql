-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

ALTER TABLE workloads_v2_snapshots
    ADD COLUMN snapshot_kind text NOT NULL DEFAULT 'superset_spec',
    ADD COLUMN update_count bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT workloads_v2_snapshots_kind_check CHECK (snapshot_kind IN ('superset_spec', 'workflow_spec', 'manifest')),
    ADD CONSTRAINT workloads_v2_snapshots_count_nonnegative CHECK (update_count >= 0),
    DROP CONSTRAINT workloads_v2_snapshots_pkey,
    ADD PRIMARY KEY (id, update_count);

UPDATE workloads_v2_snapshots SET snapshot_kind = 'workflow_spec' WHERE workload_type = 'Workflow';

-- A native workload keeps its current spec as its update count advances.
CREATE UNIQUE INDEX workloads_v2_snapshots_native_spec_id
    ON workloads_v2_snapshots (id) WHERE snapshot_kind <> 'manifest';

-- An older workloads-service can replace a native spec without sending its update_count.
-- If the previous spec had count 120, keeping 120 would associate it with the replacement.
-- Store 0 to indicate that the replacement spec's count is unknown.
CREATE FUNCTION clear_legacy_native_spec_count() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.update_count := 0;
    RETURN NEW;
END;
$$;

CREATE TRIGGER clear_legacy_native_spec_count
    BEFORE UPDATE OF spec, master_spec, master_same_as_worker, assets_mapping ON workloads_v2_snapshots
    FOR EACH ROW WHEN (OLD.snapshot_kind IN ('superset_spec', 'workflow_spec')
                       AND OLD.update_count > 0 AND NEW.update_count = OLD.update_count)
    EXECUTE FUNCTION clear_legacy_native_spec_count();
