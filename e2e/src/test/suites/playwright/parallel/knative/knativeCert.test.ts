/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect } from 'chai';
import { logger, tags } from '../../../../../modules/helpers';
import { kubeCli } from '../../../../../modules/cli';
import { test } from '@playwright/test';

test.describe(`Knative Certification ${tags.teams.viper} ${tags.runOn.knativeCert}`, () => {
    const minorOf = (version: string): string => version.replace(/^v/, '').split('.').slice(0, 2).join('.');

    test('knative operator installed the knative serving of its own minor version', async () => {
        const operator = await kubeCli.getDeployment('knative-operator', 'knative-operator');
        const operatorVersion = operator.metadata.labels['app.kubernetes.io/version'];
        const serving = await kubeCli.CustomObjectsApi.getNamespacedCustomObject({
            group: 'operator.knative.dev',
            version: 'v1beta1',
            namespace: 'knative-serving',
            plural: 'knativeservings',
            name: 'knative-serving'
        });
        const servingVersion = serving.status?.version;
        logger.info(`Knative Operator ${operatorVersion} installed Knative Serving ${servingVersion}`);

        expect(servingVersion, 'Knative Serving should report its installed version').to.be.a('string');
        expect(
            minorOf(servingVersion),
            `Knative Serving ${servingVersion} should be of the same minor version as Knative Operator ${operatorVersion}`
        ).to.equal(minorOf(operatorVersion));
    });
});
