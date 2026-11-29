-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- Legacy writers address snapshots by id. Keep that primary key and admit only
-- typed rows until all readers, writers and cleanup paths understand both kinds.
ALTER TABLE workloads_v2_snapshots
    ADD COLUMN snapshot_kind text NOT NULL DEFAULT 'typed_spec',
    ADD COLUMN update_count bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT workloads_v2_snapshots_typed_only CHECK (snapshot_kind = 'typed_spec'),
    ADD CONSTRAINT workloads_v2_snapshots_count_nonnegative CHECK (update_count >= 0);

-- This index remains the conflict target for typed writes after the primary key changes.
CREATE UNIQUE INDEX workloads_v2_snapshots_typed_id
    ON workloads_v2_snapshots (id) WHERE snapshot_kind = 'typed_spec';
