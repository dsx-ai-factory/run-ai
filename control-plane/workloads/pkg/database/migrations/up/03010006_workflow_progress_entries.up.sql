-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- workflow_progress_entries: the groups, attempts and tasks of each workflow as the cluster reported them. The groups
-- that haven't started yet are taken from the workflow's spec at query time.
CREATE TABLE IF NOT EXISTS workflow_progress_entries (
    workload_id     UUID NOT NULL REFERENCES workloads(id) ON DELETE CASCADE,
    id              VARCHAR NOT NULL,
    tenant_id       BIGINT NOT NULL,
    type            VARCHAR NOT NULL,
    name            VARCHAR NOT NULL,
    parent_id       VARCHAR,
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
    CONSTRAINT workflow_progress_entries_pk PRIMARY KEY (workload_id, id)
);
