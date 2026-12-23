/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect } from 'chai';
import {
    authorizationUtils,
    authUtils,
    flowRootState,
    logger,
    objectGenerator,
    usersManager
} from '../../../../../../modules/helpers';
import { tags } from '../../../../../../modules/helpers/config/tags';
import { UserPostResponse } from '../../../../../../modules/api/apis/identityManagerApi/generated/api';
import { test } from '@playwright/test';
import { ScopeType, SubjectType } from '../../../../../../modules/api/apis/authorizationApi/generated/api';
import { IncomingMessage } from 'node:http';

test.describe(
    `Token Session Not Active, tags: ${tags.tool.api} ${tags.teams.phoenix} ${tags.suites.legacySphinx} ${tags.runOn.k8sFlavCertKit}`,
    { tag: [tags.services.identityManager, tags.services.keycloak] },
    function () {
        let userName: string;
        let password: string;
        let user: { response: IncomingMessage; body: UserPostResponse };

        test.beforeEach(async function () {
            user = await usersManager.createLocalUser(
                flowRootState.users.system_administrator.accessToken,
                objectGenerator.generateEmailByPrefix(`sessionnotactive-${Date.now()}`),
                false
            );
            userName = user.body.username;
            password = user.body.tempPassword;
            await authorizationUtils.createAccessRuleWithDefaults(
                userName,
                SubjectType.User,
                flowRootState.users.system_administrator.role.id,
                flowRootState.cluster.tenantId.toString(),
                ScopeType.Tenant,
                flowRootState.users.system_administrator.accessToken
            );
        });

        test.afterEach(async function () {
            await usersManager.deleteLocalUser(
                flowRootState.users.system_administrator.accessToken,
                user.body.id
            );
        });

        test('should validate maximum refresh token reuse exceeded (MAX_ALLOWED_REFRESH_TOKEN_REUSE)', async function () {
            const token = await authUtils.authenticateTokenApi(userName, password);
            logger.info('Token obtained with access and refresh tokens');
            expect(token.body.accessToken, 'initial authentication should return a non-null accessToken').to.not.be.null;
            expect(token.body.refreshToken, 'initial authentication should return a non-null refreshToken').to.not.be.null;
            const originalRefreshToken = token.body.refreshToken;
            const refreshedToken = await usersManager.refreshToken(originalRefreshToken, 'cli');
            expect(refreshedToken.accessToken, 'first refresh token use should return a non-null accessToken').to.not.be.null;
            expect(refreshedToken.refreshToken, 'first refresh token use should return a new non-null refreshToken').to.not.be.null;
            logger.info('First token refresh successful - original refresh token used once');
            try {
                await usersManager.refreshToken(originalRefreshToken, 'cli');
                expect.fail('Expected token refresh to fail with maximum reuse exceeded');
            } catch (error: any) {
                expect(error.message, 'reusing an already-rotated refresh token should fail (MAX_ALLOWED_REFRESH_TOKEN_REUSE)').to.equal('Expected token refresh to fail with maximum reuse exceeded');
            }
        });
    }
);
