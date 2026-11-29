-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

DROP TRIGGER clear_legacy_superset_spec_count ON workloads_v2_snapshots;
DROP FUNCTION clear_legacy_superset_spec_count();
DROP INDEX workloads_v2_snapshots_superset_spec_id;

ALTER TABLE workloads_v2_snapshots
    DROP CONSTRAINT workloads_v2_snapshots_superset_spec_only,
    DROP CONSTRAINT workloads_v2_snapshots_count_nonnegative,
    DROP COLUMN snapshot_kind,
    DROP COLUMN update_count;
