-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- Databases that already applied the original 03010003 still default to false.
-- Change only the default so explicit choices made by newer writers survive.
ALTER TABLE nodepools ALTER COLUMN allow_limits SET DEFAULT true;
