-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0


DROP INDEX IF EXISTS workloads_queue_unique_name;

ALTER TABLE workloads_queue
    DROP COLUMN IF EXISTS name_unique_exempt;
