-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- Preserve migration history, including the v1 settings copy.
DELETE FROM nodepool_system_settings_migration_control
WHERE version = 'nodepool-scheduling-v2' AND status = 'Before';
