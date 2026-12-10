/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// The three per-component topology tests share a Dynamo v1beta1 fixture and require Run:ai 3.0+.
// Resolve prerequisites during discovery so shouldRunTests can decide whether the group runs.

import type { V1CustomResourceDefinition } from '@kubernetes/client-node';
import { load } from 'js-yaml';
import { get } from 'lodash-es';
import { kubeCli } from '../../cli';
import { versionUtils } from '../index';
import { logger } from '../logger/logger';
import { supportsDynamoRuntimeVersionOverride } from './DynamoFixtureUtils';
import { SupportedVersions } from './SupporetedEnvsUtils';

const omitTopologyTests = (reason: string): false => {
    logger.info(`Omitting Dynamo per-component topology tests: ${reason}`);
    return false;
};

async function isGroveTopologyAwareSchedulingEnabled(): Promise<boolean> {
    const {
        items: [grove]
    } = await kubeCli.AppsV1Api.listDeploymentForAllNamespaces({
        fieldSelector: 'metadata.name=grove-operator'
    });
    if (!grove) {
        return omitTopologyTests('Grove deployment grove-operator was not found');
    }

    const configMapName = grove.spec.template.spec.volumes?.find(
        (volume) => volume.name === 'operator-config'
    )?.configMap?.name;
    if (!configMapName) {
        return omitTopologyTests('Grove deployment grove-operator has no operator-config ConfigMap volume');
    }
    const { data } = await kubeCli.getConfigMap(configMapName, grove.metadata.namespace);
    const enabled = get(load(data?.['config.yaml'] ?? ''), 'topologyAwareScheduling.enabled');
    return enabled === true || omitTopologyTests('Grove topology-aware scheduling is disabled');
}

function supportsRunaiPerComponentTopology(): boolean {
    const operatorVersion = process.env.OPERATOR_VERSION;
    return !operatorVersion || versionUtils.isVersionSupported(operatorVersion, SupportedVersions.V3_0);
}

async function readServedDynamoV1Beta1CRD(): Promise<V1CustomResourceDefinition | undefined> {
    const definition = await kubeCli.ApiextensionsV1Api.readCustomResourceDefinition({
        name: 'dynamographdeployments.nvidia.com'
    });
    const servesV1Beta1 = definition.spec.versions.some(
        (version) => version.name === 'v1beta1' && version.served
    );
    return servesV1Beta1 ? definition : undefined;
}

/**
 * Decide whether the topology tests can run in the current environment.
 *
 * 1. Check the Run:ai version for per-component topology support.
 * 2. Confirm Dynamo serves v1beta1 and check its schema for runtimeVersionOverride.
 * 3. If Dynamo supports runtimeVersionOverride, require Grove topology-aware scheduling to be enabled.
 */
export async function shouldRunDynamoPerComponentTopologyTests(): Promise<boolean> {
    if (!supportsRunaiPerComponentTopology()) {
        return omitTopologyTests('Run:ai 3.0 or later is required');
    }

    try {
        const definition = await readServedDynamoV1Beta1CRD();
        if (!definition) {
            return omitTopologyTests('Dynamo v1beta1 is not served');
        }
        const requiresGroveBindings = supportsDynamoRuntimeVersionOverride(definition, 'v1beta1');
        return !requiresGroveBindings || (await isGroveTopologyAwareSchedulingEnabled());
    } catch (error) {
        if (Number(error?.code) === 404) {
            return omitTopologyTests(
                error.body?.message || 'A required Kubernetes resource was not found (HTTP 404)'
            );
        }
        throw error;
    }
}
