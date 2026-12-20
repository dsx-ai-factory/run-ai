-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- The post-upgrade job creates this table on older installations only.
CREATE TABLE IF NOT EXISTS nodepool_system_settings_migration_control (
    version text, tenant_id integer, status text
);
CREATE UNIQUE INDEX IF NOT EXISTS np_v_tenant
    ON nodepool_system_settings_migration_control (version, tenant_id);

-- Enrol once, before the new services accept writes. Tenants without legacy
-- pools can use explicit scheduling modes immediately, even on fresh installs.
INSERT INTO nodepool_system_settings_migration_control (version, tenant_id, status)
SELECT DISTINCT 'nodepool-scheduling-v2', tenant_id, 'Before'
FROM nodepools WHERE deleted_at IS NULL
  -- Replaying this migration after completion must not enroll newer tenants.
  AND NOT EXISTS (
      SELECT 1 FROM nodepool_system_settings_migration_control
      WHERE version = 'nodepool-scheduling-v2' AND tenant_id IS NULL AND status = 'Completed'
  )
ON CONFLICT (version, tenant_id) DO NOTHING;
