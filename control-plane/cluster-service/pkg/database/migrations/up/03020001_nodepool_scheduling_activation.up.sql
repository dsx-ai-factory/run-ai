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

-- The request can predate Started or come from an old pod. Use the same
-- transaction lock as org-unit-service. The migrator owns the exclusive
-- lock on its own connection, so it can still apply v1 and v2.
CREATE FUNCTION check_pool_scheduling_write() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    tenant text;
BEGIN
    IF TG_TABLE_NAME = 'settings' THEN
        IF (CASE WHEN TG_OP = 'DELETE' THEN OLD.key ELSE NEW.key END)
           NOT IN ('projectManualOverQuota', 'cpuResourcesQuota') THEN
            RETURN NULL;
        END IF;
    END IF;
    tenant := CASE WHEN TG_OP = 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
    IF NOT pg_try_advisory_xact_lock_shared(hashtext('nodepool-scheduling-v2-writes'), hashtext(tenant)) THEN
        RAISE EXCEPTION 'Node pool scheduling migration in progress, retry later' USING ERRCODE = 'P4271';
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER scheduling_write AFTER INSERT OR UPDATE OR DELETE
    ON nodepools FOR EACH ROW EXECUTE FUNCTION check_pool_scheduling_write();
CREATE TRIGGER scheduling_write AFTER INSERT OR UPDATE OR DELETE
    ON settings FOR EACH ROW EXECUTE FUNCTION check_pool_scheduling_write();
