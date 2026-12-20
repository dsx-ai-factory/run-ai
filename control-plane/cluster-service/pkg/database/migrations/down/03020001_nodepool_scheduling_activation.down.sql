-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

DROP TRIGGER IF EXISTS scheduling_write ON nodepools;
DROP TRIGGER IF EXISTS scheduling_write ON settings;
DROP FUNCTION IF EXISTS check_pool_scheduling_write();

-- Preserve migration history, including the v1 settings copy.
DELETE FROM nodepool_system_settings_migration_control
WHERE version = 'nodepool-scheduling-v2' AND status = 'Before';
