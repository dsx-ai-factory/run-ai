-- SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
-- SPDX-License-Identifier: Apache-2.0

-- A 3.0 cluster-service pod can still create a pool during the rollout.
-- It omits allow_limits. Preserve explicit choices made by newer writers.
ALTER TABLE nodepools ALTER COLUMN allow_limits SET DEFAULT true;
