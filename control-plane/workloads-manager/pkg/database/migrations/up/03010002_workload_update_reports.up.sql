-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

ALTER TABLE sync_status
    ADD COLUMN latest_requested_update_count bigint NOT NULL DEFAULT 0,
    ADD COLUMN controller_update_count bigint NOT NULL DEFAULT 0,
    ADD COLUMN controller_update_state text,
    ADD COLUMN controller_observed_generation bigint NOT NULL DEFAULT 0,
    ADD COLUMN controller_update_reason text,
    ADD COLUMN controller_update_message text,
    ADD COLUMN workload_runner_uid text,
    ADD COLUMN last_accepted_update_count bigint NOT NULL DEFAULT 0;

COMMENT ON COLUMN sync_status.latest_requested_update_count IS
    'The workloads_queue.update_count assigned when CP saved the latest tracked request for this workload.';

-- Existing YAML workloads can already have an attributable runner condition.
-- Capture their current configuration count; only a cluster report can confirm acceptance.
INSERT INTO sync_status (workload_id, tenant_id, cluster_id, department_id, project_id,
                         deleting, sent_to_agent, processed_by_agent, latest_requested_update_count)
SELECT id, tenant_id, cluster_id, department_id, project_id, false, 0, 0, update_count
FROM workloads_queue
WHERE deleted_at IS NULL AND desired_phase <> 'Deleted' AND NOT translated_from_v1
  AND input_request_path IN ('/api/v2/workloads', '/api/v2/workloads/')
ON CONFLICT (workload_id) DO UPDATE
SET latest_requested_update_count = EXCLUDED.latest_requested_update_count;
