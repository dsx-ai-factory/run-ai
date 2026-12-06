-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- workflow_progress_entries: the groups, attempts and tasks of each workflow as the cluster reported them. The groups
-- that haven't started yet are taken from the workflow's spec at query time. An entry's path is the names of its group,
-- attempt and task, such as train(1).worker.
CREATE TABLE IF NOT EXISTS workflow_progress_entries (
    workload_id     UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    path            VARCHAR NOT NULL,
    tenant_id       BIGINT NOT NULL,
    entry_type      VARCHAR NOT NULL CONSTRAINT workflow_progress_entries_entry_type_check
        CHECK (entry_type IN ('group', 'attempt', 'task')),
    name            VARCHAR NOT NULL,
    parent_path     VARCHAR,
    depends_on      JSONB,
    attempt         INT,
    status          VARCHAR NOT NULL,
    message         VARCHAR,
    started_at      TIMESTAMP WITH TIME ZONE,
    finished_at     TIMESTAMP WITH TIME ZONE,
    pod_id          UUID,
    node_name       VARCHAR,
    exit_code       INT,
    action          VARCHAR,
    CONSTRAINT workflow_progress_entries_pk PRIMARY KEY (workload_id, path)
);
