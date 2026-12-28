/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect } from 'chai';
import { test } from '@playwright/test';
import { TokenResponse } from '../../../../../modules/api/apis/identityManagerApi/generated/api';
import { authUtils, config, logger, settings, tags, tenantUtils } from '../../../../../modules/helpers';
import { Keycloak } from '../../../../../modules/helpers/utils/Keycloak';

test.describe(`Phoenix tests tenant SH Multi-Tenancy: ${tags.teams.phoenix} ${tags.suites.legacySphinx} ${tags.tool.api} ${tags.resource.tenant}`, () => {
    let token: TokenResponse;
    let tenantUrl: string;

    test.beforeAll(async function () {
        settings.tenantClientSecret = await Keycloak.getClientSecretFromSpecificClient('console', 'default');
        const baseUrl = config.tenantUrl.replace('https://', '');
        tenantUrl = `https://console.${baseUrl}`;

        token = await authUtils.authenticateSuperAdminAppAndGetToken(
            'default',
            settings.tenantClientSecret,
            tenantUrl
        );
        logger.debug('Phoenix tenant test setup successful');
    });

    test('should validate console tenant exist and created', async function () {
        const tenants = await tenantUtils.getTenants(token.accessToken, tenantUrl);
        expect(tenants.find((t) => t && t.name === 'console'), 'console tenant should exist in tenant list').to.not.be.undefined;
    });
});
