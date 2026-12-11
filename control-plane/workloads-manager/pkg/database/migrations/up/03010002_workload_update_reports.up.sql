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
