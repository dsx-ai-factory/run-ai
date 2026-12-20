-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

DROP TRIGGER IF EXISTS scheduling_write ON resources;
DROP TRIGGER IF EXISTS scheduling_write ON project;
DROP TRIGGER IF EXISTS scheduling_write ON department;
DROP FUNCTION IF EXISTS check_scheduling_write();
