/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import { authUtils, clusterService, flowRootState, settings, tags } from '../../../../../../modules/helpers';
import { Keycloak } from '../../../../../../modules/helpers/utils/Keycloak';
import { shouldRunTests } from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';

// The cluster CRUD, list, versions and install-info cases run as Go integration tests in
// control-plane/cluster-service/integration-tests. Only the check that needs a real agent
// credential from Keycloak stays here.
test.describe(`Cluster Service API, tags: ${tags.tool.api} ${tags.resource.cluster} ${tags.teamTitle(tags.teams.infra)} ${tags.services.clusterService}`,
    { tag: [tags.services.clusterService] }, () => {
    test('should accept the agent token on cluster liveness', () => {
        shouldRunTests(settings.isSelfHosted)(async () => {
            const clientSecret = await Keycloak.getClientSecretFromSpecificClient(
                'runai',
                `runai-internal.${flowRootState.cluster.uuid}.agent`
            );
            const token = await authUtils.getClusterServiceToken(
                `runai-internal.${flowRootState.cluster.uuid}.agent`,
                clientSecret
            );
            const status = await clusterService.updateClusterLiveness(token.idToken, flowRootState.cluster.uuid);
            expect(status).toBe(204);
        });
    });
});
