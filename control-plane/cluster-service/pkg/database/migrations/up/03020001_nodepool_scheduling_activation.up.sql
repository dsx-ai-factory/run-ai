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
ON CONFLICT (version, tenant_id) DO NOTHING;
