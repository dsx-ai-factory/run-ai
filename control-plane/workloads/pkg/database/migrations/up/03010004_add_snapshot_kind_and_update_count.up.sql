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
