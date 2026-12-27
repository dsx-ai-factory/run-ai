-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

ALTER TABLE sync_status
    DROP COLUMN IF EXISTS latest_requested_update_count,
    DROP COLUMN IF EXISTS controller_update_count,
    DROP COLUMN IF EXISTS controller_update_state,
    DROP COLUMN IF EXISTS controller_observed_generation,
    DROP COLUMN IF EXISTS controller_update_reason,
    DROP COLUMN IF EXISTS controller_update_message,
    DROP COLUMN IF EXISTS workload_runner_uid,
    DROP COLUMN IF EXISTS last_accepted_update_count;
