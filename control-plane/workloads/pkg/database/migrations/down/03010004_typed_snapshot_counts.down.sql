-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

DROP TRIGGER clear_legacy_typed_snapshot_count ON workloads_v2_snapshots;
DROP FUNCTION clear_legacy_typed_snapshot_count();
DROP INDEX workloads_v2_snapshots_typed_id;

ALTER TABLE workloads_v2_snapshots
    DROP CONSTRAINT workloads_v2_snapshots_typed_only,
    DROP CONSTRAINT workloads_v2_snapshots_count_nonnegative,
    DROP COLUMN snapshot_kind,
    DROP COLUMN update_count;
