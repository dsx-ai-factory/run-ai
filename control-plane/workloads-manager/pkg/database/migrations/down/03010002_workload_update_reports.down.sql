-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

ALTER TABLE sync_status
    DROP COLUMN desired_update_count,
    DROP COLUMN controller_update_count,
    DROP COLUMN controller_update_state,
    DROP COLUMN controller_observed_generation,
    DROP COLUMN controller_update_reason,
    DROP COLUMN controller_update_message,
    DROP COLUMN controller_update_issues,
    DROP COLUMN workload_runner_uid,
    DROP COLUMN last_accepted_update_count;
