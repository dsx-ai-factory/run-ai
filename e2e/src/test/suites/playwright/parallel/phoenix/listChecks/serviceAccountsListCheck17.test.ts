/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import { flowRootState, serviceAccountUtils, tags } from '../../../../../../modules/helpers';

test.describe(`Service accounts list check 17 ${tags.teams.phoenix}`, () => {
    test('lists service accounts as a system administrator (17)', async () => {
        const response = await serviceAccountUtils.getServiceAccounts(
            flowRootState.users.system_administrator.accessToken
        );
        expect(response).toBeDefined();
    });
});
