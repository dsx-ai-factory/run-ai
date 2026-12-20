-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- Protect Summary inputs in the writer's own transaction, including writes
-- from a previous service revision during a rolling upgrade.
CREATE FUNCTION check_scheduling_write() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
DECLARE
    tenant text;
    unit_id uuid;
BEGIN
    IF TG_TABLE_NAME = 'resources' THEN
        unit_id := CASE WHEN TG_OP = 'DELETE' THEN OLD.org_unit_data_id ELSE NEW.org_unit_data_id END;
        -- Resources may be inserted before the owning project or department.
        -- Its insert below takes the same lock before the transaction commits.
        SELECT tenant_id INTO tenant FROM project WHERE org_unit_data_id = unit_id
        UNION ALL
        SELECT tenant_id FROM department WHERE org_unit_data_id = unit_id
        LIMIT 1;
    ELSE
        tenant := CASE WHEN TG_OP = 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
    END IF;

    IF tenant IS NOT NULL AND NOT pg_try_advisory_xact_lock_shared(
        hashtext('nodepool-scheduling-v2-writes'), hashtext(tenant)
    ) THEN
        RAISE EXCEPTION 'Node pool scheduling migration in progress, retry later' USING ERRCODE = 'P4271';
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER scheduling_write AFTER INSERT OR DELETE OR UPDATE OF
    deleted_at, org_unit_data_id, node_pool_id, gpu_deserved, gpu_limit,
    cpu_deserved, cpu_limit, memory_deserved, memory_limit, priority
    ON resources FOR EACH ROW EXECUTE FUNCTION check_scheduling_write();
CREATE TRIGGER scheduling_write AFTER INSERT OR DELETE OR UPDATE OF deleted_at, tenant_id, org_unit_data_id
    ON project FOR EACH ROW EXECUTE FUNCTION check_scheduling_write();
CREATE TRIGGER scheduling_write AFTER INSERT OR DELETE OR UPDATE OF deleted_at, tenant_id, org_unit_data_id
    ON department FOR EACH ROW EXECUTE FUNCTION check_scheduling_write();
