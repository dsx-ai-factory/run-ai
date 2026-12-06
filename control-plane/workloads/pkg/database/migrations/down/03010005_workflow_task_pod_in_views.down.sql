-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- #################################################################
--    Revert the workloads views to joining pods by workload_id only
-- #################################################################
-- The views are recreated as in 03000007, and the materialized views' indexes from 03000007 and
-- 03010003 are recreated as well.

DROP VIEW IF EXISTS workloads_materialized_wrapper_view;
DROP MATERIALIZED VIEW IF EXISTS workloads_partial_materialized_view;
DROP VIEW IF EXISTS workloads_partial_view;
DROP MATERIALIZED VIEW IF EXISTS workloads_materialized_view;
DROP VIEW IF EXISTS workloads_view;

-- ###############################################################################################################
--   Recreate workloads_view + workloads_materialized_view (regular family)
-- ###############################################################################################################

CREATE VIEW workloads_view AS (SELECT
    w.*,
    c.name as category,
    (case w.phase when 'Completed' then w.phase_updated_at else null end) as completed_at,
    -- preemptible is determined by preemptibility column if it exists, otherwise fallback to priority logic
    (CASE
        WHEN w.preemptibility = 'preemptible' THEN TRUE
        WHEN w.preemptibility = 'semi-preemptible' THEN TRUE
        WHEN w.preemptibility = 'non-preemptible' THEN FALSE
        ELSE
            CASE
                WHEN w.priority IS NULL THEN NULL
                WHEN w.priority > 100 THEN FALSE
            ELSE TRUE
        END
    END) AS preemptible,
    (case w.phase when 'Pending' then coalesce(w.total_calculated_pending_time_seconds, 0) + EXTRACT(EPOCH FROM (NOW() - w.phase_updated_at))::BIGINT else w.total_calculated_pending_time_seconds end) as total_pending_time_seconds,
    (case w.phase when 'Running' then coalesce(w.total_calculated_running_time_seconds, 0) + EXTRACT(EPOCH FROM (NOW() - w.phase_updated_at))::BIGINT else w.total_calculated_running_time_seconds end) as total_running_time_seconds,
    pods_agg.*
                              FROM
                                  workloads as w
                                  LEFT JOIN workloads_categories as c
                              ON c.id = w.category_id
                                  LEFT JOIN LATERAL (SELECT
    count(case p.phase when 'Running' then 1 else null end) as number_of_running_pods,
    array_agg(DISTINCT p.current_nodepool) FILTER (WHERE current_nodepool IS NOT NULL) as current_nodepools,
    array_agg(DISTINCT p.node_name) FILTER (WHERE node_name IS NOT NULL) as nodes,
    case WHEN -1 = ANY(array_agg(p.requested_gpu_limit)) THEN -1
    ELSE sum(p.requested_gpu_limit) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_gpu_limit,
    case WHEN -1 = ANY(array_agg(p.requested_gpu_request)) THEN -1
    ELSE sum(p.requested_gpu_request) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_gpu_request,
    array_agg(p.requested_gpu_memory_limit) FILTER (WHERE p.requested_gpu_memory_limit IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_gpu_memory_limit,
    array_agg(p.requested_gpu_memory_request) FILTER (WHERE p.requested_gpu_memory_request IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_gpu_memory_request,
    case WHEN -1 = ANY(array_agg(p.requested_cpu_limit)) THEN -1
    ELSE sum(p.requested_cpu_limit) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_cpu_limit,
    case WHEN -1 = ANY(array_agg(p.requested_cpu_request)) THEN -1
    ELSE sum(p.requested_cpu_request) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_cpu_request,
    array_agg(p.requested_cpu_memory_limit) FILTER (WHERE p.requested_cpu_memory_limit IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_cpu_memory_limit,
    array_agg(p.requested_cpu_memory_request) FILTER (WHERE p.requested_cpu_memory_request IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_cpu_memory_request,
    array_agg(p.requested_mig_device) FILTER (WHERE p.requested_mig_device IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_mig_device,
    sum(p.allocated_gpu) as allocated_gpu,
    array_agg(p.allocated_gpu_memory) FILTER (WHERE p.allocated_gpu_memory IS NOT NULL) as allocated_gpu_memory,
    sum(p.allocated_cpu) as allocated_cpu,
    array_agg(p.allocated_cpu_memory) FILTER (WHERE p.allocated_cpu_memory IS NOT NULL) as allocated_cpu_memory,
    array_agg(p.allocated_mig_device) FILTER (WHERE p.allocated_mig_device IS NOT NULL) as allocated_mig_devices
                                  FROM pods as p
                                  WHERE p.workload_id = w.id and p.deleted_at IS NULL
                                  ) as pods_agg ON true
                                  );

create MATERIALIZED VIEW IF NOT EXISTS workloads_materialized_view AS (SELECT * from workloads_view);

CREATE UNIQUE INDEX IF NOT EXISTS idx_view_workloads_id ON workloads_materialized_view (id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_type ON workloads_materialized_view (type);
CREATE INDEX IF NOT EXISTS idx_view_workloads_name ON workloads_materialized_view (name);
CREATE INDEX IF NOT EXISTS idx_view_workloads_project_name ON workloads_materialized_view (project_name);
CREATE INDEX IF NOT EXISTS idx_view_workloads_creation_time ON workloads_materialized_view (created_at);
CREATE INDEX IF NOT EXISTS idx_view_workloads_deletion_time ON workloads_materialized_view (deleted_at) where deleted_at is not null;
CREATE INDEX IF NOT EXISTS idx_view_workloads_submitted_by ON workloads_materialized_view (submitted_by) where submitted_by <> '';
CREATE INDEX IF NOT EXISTS idx_view_workloads_tenant ON workloads_materialized_view (tenant_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_cluster ON workloads_materialized_view (cluster_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_project ON workloads_materialized_view (project_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_department_id ON workloads_materialized_view (department_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_department_name ON workloads_materialized_view (department_name);
CREATE INDEX IF NOT EXISTS idx_view_workloads_search_vector_idx ON workloads_materialized_view using gin(search_vector);
CREATE INDEX IF NOT EXISTS idx_view_workloads_source ON workloads_materialized_view (source);
CREATE INDEX IF NOT EXISTS idx_view_workloads_tenant_cluster_phase
    ON workloads_materialized_view (tenant_id, cluster_id, phase DESC NULLS LAST, phase_updated_at DESC NULLS LAST, id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_view_workloads_tenant_cluster_created
    ON workloads_materialized_view (tenant_id, cluster_id, created_at DESC NULLS LAST, id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_view_workloads_tenant_cluster_name
    ON workloads_materialized_view (tenant_id, cluster_id, name DESC NULLS LAST, id DESC)
    WHERE deleted_at IS NULL;

-- ###############################################################################################################
--   Recreate the partial materialized view + wrapper view (partial family)
-- ###############################################################################################################

CREATE VIEW workloads_partial_view AS (SELECT
    w.*,
    c.name as category,
    (case w.phase when 'Completed' then w.phase_updated_at else null end) as completed_at,
    -- preemptible is determined by preemptibility column if it exists, otherwise fallback to priority logic
    (CASE
        WHEN w.preemptibility = 'preemptible' THEN TRUE
        WHEN w.preemptibility = 'semi-preemptible' THEN TRUE
        WHEN w.preemptibility = 'non-preemptible' THEN FALSE
        ELSE
            CASE
                WHEN w.priority IS NULL THEN NULL
                WHEN w.priority > 100 THEN FALSE
            ELSE TRUE
        END
    END) AS preemptible,
    pods_agg.*
                              FROM
                                  workloads as w
                                  LEFT JOIN workloads_categories as c
                              ON c.id = w.category_id
                                  LEFT JOIN LATERAL (SELECT
    count(case p.phase when 'Running' then 1 else null end) as number_of_running_pods,
    array_agg(DISTINCT p.current_nodepool) FILTER (WHERE current_nodepool IS NOT NULL) as current_nodepools,
    array_agg(DISTINCT p.node_name) FILTER (WHERE node_name IS NOT NULL) as nodes,
    case WHEN -1 = ANY(array_agg(p.requested_gpu_limit)) THEN -1
    ELSE sum(p.requested_gpu_limit) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_gpu_limit,
    case WHEN -1 = ANY(array_agg(p.requested_gpu_request)) THEN -1
    ELSE sum(p.requested_gpu_request) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_gpu_request,
    array_agg(p.requested_gpu_memory_limit) FILTER (WHERE p.requested_gpu_memory_limit IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_gpu_memory_limit,
    array_agg(p.requested_gpu_memory_request) FILTER (WHERE p.requested_gpu_memory_request IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_gpu_memory_request,
    case WHEN -1 = ANY(array_agg(p.requested_cpu_limit)) THEN -1
    ELSE sum(p.requested_cpu_limit) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_cpu_limit,
    case WHEN -1 = ANY(array_agg(p.requested_cpu_request)) THEN -1
    ELSE sum(p.requested_cpu_request) FILTER (WHERE p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled')) end as pods_requested_cpu_request,
    array_agg(p.requested_cpu_memory_limit) FILTER (WHERE p.requested_cpu_memory_limit IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_cpu_memory_limit,
    array_agg(p.requested_cpu_memory_request) FILTER (WHERE p.requested_cpu_memory_request IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_cpu_memory_request,
    array_agg(p.requested_mig_device) FILTER (WHERE p.requested_mig_device IS NOT NULL and (p.phase NOT IN ('Succeeded', 'Failed', 'Unknown', 'ContainerStatusUnknown', 'Error', 'ContainerCannotRun', 'CrashLoopBackOff', 'Completed', 'OOMKilled'))) as pods_requested_mig_device,
    sum(p.allocated_gpu) as allocated_gpu,
    array_agg(p.allocated_gpu_memory) FILTER (WHERE p.allocated_gpu_memory IS NOT NULL) as allocated_gpu_memory,
    sum(p.allocated_cpu) as allocated_cpu,
    array_agg(p.allocated_cpu_memory) FILTER (WHERE p.allocated_cpu_memory IS NOT NULL) as allocated_cpu_memory,
    array_agg(p.allocated_mig_device) FILTER (WHERE p.allocated_mig_device IS NOT NULL) as allocated_mig_devices
                                  FROM pods as p
                                  WHERE p.workload_id = w.id and p.deleted_at IS NULL
                                  ) as pods_agg ON true
                                  );

create MATERIALIZED VIEW IF NOT EXISTS workloads_partial_materialized_view AS (SELECT * from workloads_partial_view);

CREATE UNIQUE INDEX IF NOT EXISTS idx_view_workloads_partial_id ON workloads_partial_materialized_view (id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_type ON workloads_partial_materialized_view (type);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_name ON workloads_partial_materialized_view (name);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_project_name ON workloads_partial_materialized_view (project_name);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_creation_time ON workloads_partial_materialized_view (created_at);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_deletion_time ON workloads_partial_materialized_view (deleted_at) where deleted_at is not null;
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_submitted_by ON workloads_partial_materialized_view (submitted_by) where submitted_by <> '';
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_tenant ON workloads_partial_materialized_view (tenant_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_cluster ON workloads_partial_materialized_view (cluster_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_project ON workloads_partial_materialized_view (project_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_department_id ON workloads_partial_materialized_view (department_id);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_department_name ON workloads_partial_materialized_view (department_name);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_search_vector_idx ON workloads_partial_materialized_view using gin(search_vector);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_source ON workloads_partial_materialized_view (source);
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_tenant_cluster_phase
    ON workloads_partial_materialized_view (tenant_id, cluster_id, phase DESC NULLS LAST, phase_updated_at DESC NULLS LAST, id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_tenant_cluster_created
    ON workloads_partial_materialized_view (tenant_id, cluster_id, created_at DESC NULLS LAST, id DESC)
    WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_view_workloads_partial_tenant_cluster_name
    ON workloads_partial_materialized_view (tenant_id, cluster_id, name DESC NULLS LAST, id DESC)
    WHERE deleted_at IS NULL;

CREATE VIEW workloads_materialized_wrapper_view AS
SELECT
    mv.*,
    CASE WHEN mv.phase = 'Pending'
             THEN COALESCE(mv.total_calculated_pending_time_seconds, 0)
            + EXTRACT(EPOCH FROM (NOW() - mv.phase_updated_at))::BIGINT
         ELSE mv.total_calculated_pending_time_seconds END
        AS total_pending_time_seconds,
    CASE WHEN mv.phase = 'Running'
             THEN COALESCE(mv.total_calculated_running_time_seconds, 0)
            + EXTRACT(EPOCH FROM (NOW() - mv.phase_updated_at))::BIGINT
         ELSE mv.total_calculated_running_time_seconds END
        AS total_running_time_seconds
FROM workloads_partial_materialized_view mv;
