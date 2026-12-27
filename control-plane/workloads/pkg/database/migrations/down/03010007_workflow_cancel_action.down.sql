-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- Preserve recorded cancellations while preventing new ones after rollback.
ALTER TABLE workloads_action_history
    DROP CONSTRAINT IF EXISTS workloads_action_history_action_check,
    ADD CONSTRAINT workloads_action_history_action_check
        CHECK (action IN ('create', 'update', 'delete', 'suspend', 'resume')) NOT VALID;
