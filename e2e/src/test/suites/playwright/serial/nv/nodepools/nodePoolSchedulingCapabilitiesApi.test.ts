/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { test, expect } from '@playwright/test';
import { V1EnvVar } from '@kubernetes/client-node';
import { StatusCodes } from 'http-status-codes';
import { merge, remove } from 'lodash-es';
import {
    logger,
    objectGenerator,
    tags,
    flowRootState,
    nodePoolUtils,
    orgUnitUtils,
    clusterUtils,
    waitUtils,
    authUtils,
    authorizationUtils,
    usersManager
} from '../../../../../../modules/helpers';
import {
    Nodepool,
    NodePoolSettingsGetResponse,
    SchedulingCapabilities,
    SchedulingCapabilitiesNullable
} from '../../../../../../modules/api/apis/clusterApi';
import {
    ResourcesNullable,
    ResourcesResetAction,
    Units
} from '../../../../../../modules/api/apis/orgUnitApi';
import {
    AccessRule,
    Action,
    ResourceType,
    ScopeType
} from '../../../../../../modules/api/apis/authorizationApi/generated/api';
import {
    SchedulingHierarchyCreation,
    SchedulingOrgUnit,
    SchedulingPool,
    SchedulingSnapshot
} from '../../../../../../modules/helpers/models/orgUnitScheduling';
import {
    validateNodePoolAllocationsUnchanged,
    validateSchedulingResourcesForUnit,
    validateSchedulingResourcesForUnits,
    validateSchedulingUnchanged,
    validateNodePoolCapabilities,
    validateCpuMemoryReset,
    validateLimitsReset,
    validateRankReset
} from '../../../../../../modules/helpers/Validations';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';

test.describe(`Node Pool Scheduling Capabilities API Tests, tags: ${tags.tool.api} ${tags.resource.nodepools} ${tags.teams.loong}`, () => {
    supportedFrom(SupportedVersions.V3_1)(function () {
        const labelKey = 'qa-pool';
        const allCapabilities: SchedulingCapabilities = {
            quota: true,
            ranks: true,
            adjustableWeights: true,
            cpuQuota: true,
            limits: true
        };
        const gpuCapabilitiesWithCustomWeights = { ...allCapabilities, cpuQuota: false };
        const gpuCapabilities = { ...gpuCapabilitiesWithCustomWeights, adjustableWeights: false };
        const capabilitiesWithoutCustomWeights = { ...allCapabilities, adjustableWeights: false };
        const noQuotaCapabilities = { ...allCapabilities, quota: false, ranks: false, cpuQuota: false };
        const gpuAllocation = { deserved: 2, limit: 4 };
        const smallGpuAllocation = { deserved: 1, limit: 2 };
        const parentGpuAllocation = { deserved: 4, limit: 8 };
        const noQuotaGpuAllocation = { deserved: 0, limit: 2 };
        const noQuotaGpuResources = { gpu: noQuotaGpuAllocation };
        const cpuAllocation = { deserved: 1000, limit: 2000 };
        const memoryAllocation = { deserved: 1024, limit: 2048, units: Units.Mib };
        const unlimitedQuotaAndLimit = { deserved: -1, limit: -1 };
        const unlimitedResource = { ...unlimitedQuotaAndLimit, overQuotaWeight: 1 };
        const fullResources = { gpu: gpuAllocation, cpu: cpuAllocation, memory: memoryAllocation };
        const weights = { custom: 7, alternate: 8, control: 5, default: 2, updated: 3, updatedControl: 4 };
        const gpuAllocationWithCustomWeight = { ...gpuAllocation, overQuotaWeight: weights.custom };
        const { deserved: gpuQuota, limit: gpuLimit } = gpuAllocation;
        const { deserved: smallGpuQuota, limit: smallGpuLimit } = smallGpuAllocation;
        const { deserved: cpuQuota, limit: cpuLimit } = cpuAllocation;
        const { deserved: memoryQuota, limit: memoryLimit } = memoryAllocation;
        const resourceQuotas = {
            gpu: { deserved: gpuQuota },
            cpu: { deserved: cpuQuota },
            memory: { deserved: memoryQuota, units: memoryAllocation.units }
        };
        const gpuLimitWithoutQuota = { ...noQuotaGpuAllocation, limit: gpuLimit };
        const controlGpuLimitWithoutQuota = { ...noQuotaGpuAllocation, limit: 3 };
        const parentGpuLimitWithoutQuota = { ...noQuotaGpuAllocation, limit: parentGpuAllocation.limit };
        const smallGpuResources = { gpu: smallGpuAllocation };
        const smallGpuQuotaResources = { gpu: { deserved: smallGpuQuota } };
        const parentGpuResources = { gpu: parentGpuAllocation };
        const parentGpuLimitResources = { gpu: parentGpuLimitWithoutQuota };
        const gpuLimitWithoutQuotaResources = { gpu: gpuLimitWithoutQuota };
        const highRankGpuResources = { gpu: gpuAllocationWithCustomWeight, rank: 'High' };
        const unlimitedMemory = { ...unlimitedResource, units: memoryAllocation.units };
        const initialDisabledCapabilities = { ...noQuotaCapabilities, limits: false };
        const unlimitedQueueResource = {
            quota: unlimitedResource.deserved,
            limit: unlimitedResource.limit,
            overQuotaWeight: unlimitedResource.overQuotaWeight
        };
        const defaultRankPriority = 100;
        const methods = ['PATCH', 'PUT'] as const;
        const flagName = 'EDITABLE_NODEPOOL_SCHEDULING_CAPABILITIES_ENABLED';
        const schedulingUpdateTimeout = 20;
        let originalFlag: V1EnvVar | undefined;
        let flagCaptured = false;

        const baselineResources = {
            gpu: { ...unlimitedResource, deserved: 0 },
            cpu: unlimitedResource,
            memory: unlimitedMemory,
            rank: 'MediumLow'
        } satisfies Partial<ResourcesNullable>;
        const poolsToDelete: SchedulingPool[] = [];
        const createdPools: SchedulingPool[] = [];
        const createdClusterIds: string[] = [];
        const departmentAdminRules: AccessRule[] = [];
        const departmentAdminUserIds: string[] = [];
        const createdRules: AccessRule[] = [];
        const createdUserIds: string[] = [];
        const createdRoleIds: number[] = [];
        const sharedUnits: SchedulingOrgUnit[] = [];
        const orgUnitCleanupLists = [sharedUnits];
        let targetPool: SchedulingPool;
        let controlPool: SchedulingPool;
        let sharedHierarchy: SchedulingHierarchyCreation;
        let depmt_1: SchedulingOrgUnit;
        let proj_1: SchedulingOrgUnit;

        const disabledCapabilities = {
            quota: false,
            ranks: false,
            adjustableWeights: false,
            cpuQuota: false,
            limits: false
        };

        test.beforeAll('Enable editable capabilities and create shared scheduling resources', async () => {
            originalFlag = await clusterUtils.getClusterServiceEnvVar(flagName);
            flagCaptured = true;
            await clusterUtils.setClusterServiceEnvVar(flagName, { value: 'true' });

            const pools = await nodePoolUtils.createSchedulingPools(
                [allCapabilities, allCapabilities],
                labelKey,
                poolsToDelete
            );
            targetPool = pools[0];
            controlPool = pools[1];

            const defaultDepartment = await orgUnitUtils.getDefaultDepartment();
            const patchResponse = await orgUnitUtils.patchResources(
                { kind: 'department', id: defaultDepartment.id },
                pools.map((pool) => orgUnitUtils.buildNodePoolResources(pool))
            );
            expect(patchResponse.response.statusCode).toBe(StatusCodes.OK);

            sharedHierarchy = await orgUnitUtils.createSchedulingHierarchy(
                pools.map((pool) => orgUnitUtils.buildNodePoolResources(pool, baselineResources)),
                sharedUnits
            );
            depmt_1 = sharedHierarchy.department;
            proj_1 = sharedHierarchy.project;
            await waitUtils.waitForSchedulingSnapshots(sharedUnits, pools);
        });

        test.afterAll('Delete shared scheduling resources and restore the feature flag', async () => {
            const cleanupErrors: unknown[] = [];

            if (flagCaptured) {
                try {
                    await clusterUtils.setClusterServiceEnvVar(flagName, originalFlag);
                } catch (error) {
                    logger.error('Failed to restore editable scheduling capabilities', error);
                }
            }

            try {
                const rules = [...departmentAdminRules, ...createdRules];
                if (rules.length) {
                    const { body } = await authorizationUtils.batchDeleteAccessRules(
                        rules.map((rule) => String(rule.id))
                    );
                    remove(departmentAdminRules, (rule) => body.succeeded?.includes(String(rule.id)));
                    remove(createdRules, (rule) => body.succeeded?.includes(String(rule.id)));
                    expect(body.failed ?? [], 'Access rule deletion failures').toEqual([]);
                }
            } catch (error) {
                cleanupErrors.push(error);
            }

            try {
                await usersManager.cleanupUsers([...departmentAdminUserIds, ...createdUserIds]);
            } catch (error) {
                cleanupErrors.push(error);
            }

            try {
                await orgUnitUtils.cleanupSchedulingOrgUnits(orgUnitCleanupLists.flat());
            } catch (error) {
                cleanupErrors.push(error);
            }

            try {
                await authorizationUtils.cleanupRoles(createdRoleIds);
            } catch (error) {
                cleanupErrors.push(error);
            }

            try {
                await nodePoolUtils.cleanupSchedulingPools([...poolsToDelete, ...createdPools]);
            } catch (error) {
                cleanupErrors.push(error);
            }

            try {
                await clusterUtils.cleanupClusters(createdClusterIds);
            } catch (error) {
                cleanupErrors.push(error);
            }

            if (cleanupErrors.length) {
                const messages = cleanupErrors.map((error) =>
                    error instanceof Error ? error.message : String(error)
                );
                throw new Error(`Resource cleanup failed:\n${messages.join('\n')}`);
            }
        });

        test.describe('Node pool creation and defaults', () => {
            const defaultCapabilityChecks: {
                title: string;
                poolRequests: {
                    capabilities?: SchedulingCapabilitiesNullable;
                    expected: Pick<SchedulingCapabilities, 'quota' | 'ranks' | 'limits'>;
                }[];
            }[] = [
                {
                    title: 'Verify defaults when scheduling capabilities are omitted',
                    poolRequests: [{ expected: { quota: true, ranks: true, limits: true } }]
                },
                {
                    title: 'Verify defaults for capabilities omitted from a partial request',
                    poolRequests: [
                        {
                            capabilities: { quota: true, ranks: false },
                            expected: { quota: true, ranks: false, limits: true }
                        }
                    ]
                },
                {
                    title: 'Verify omitted and explicit limits when quota is disabled',
                    poolRequests: [
                        {
                            capabilities: { quota: false, cpuQuota: false },
                            expected: { quota: false, ranks: true, limits: false }
                        },
                        {
                            capabilities: { quota: false, cpuQuota: false, limits: true },
                            expected: { quota: false, ranks: true, limits: true }
                        }
                    ]
                }
            ];

            const clusterDefaultPoolCapabilities = { ...noQuotaCapabilities, ranks: true };

            const explicitCapabilities = [
                allCapabilities,
                ...[true, false].flatMap((ranks) =>
                    [false, true].map((limits) => ({ ...noQuotaCapabilities, ranks, limits }))
                )
            ];

            const newPoolCapabilities = { ...initialDisabledCapabilities, ranks: true };
            const initialOrgUnitResources = { gpu: { deserved: 0, overQuotaWeight: weights.default } };

            test.afterEach('Delete temporary pools and clusters', async () => {
                try {
                    await nodePoolUtils.cleanupSchedulingPools(createdPools);
                } catch (error) {
                    logger.error('Failed to clean up temporary node pools', error);
                }

                try {
                    await clusterUtils.cleanupClusters(createdClusterIds);
                } catch (error) {
                    logger.error('Failed to clean up temporary clusters', error);
                }
            });

            test('Create node pools with default capabilities (T6685937)', async () => {
                let settings: NodePoolSettingsGetResponse;

                await test.step('Record tenant node pool settings', async () => {
                    const response = await nodePoolUtils.getNodePoolSettings();
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    settings = response.body;
                });

                const defaultCapabilities = nodePoolUtils.getExpectedDefaultNodePoolCapabilities(settings);

                for (const { title, poolRequests } of defaultCapabilityChecks) {
                    await test.step(title, async () => {
                        for (const { capabilities, expected } of poolRequests) {
                            const pool = await nodePoolUtils.createSchedulingPool(
                                capabilities,
                                labelKey,
                                createdPools
                            );
                            expect(pool.statusCode).toBe(StatusCodes.CREATED);
                            await validateNodePoolCapabilities(pool, {
                                ...defaultCapabilities,
                                ...expected,
                                cpuQuota: capabilities?.cpuQuota ?? defaultCapabilities.cpuQuota
                            });
                        }
                    });
                }

                await test.step('Verify tenant node pool settings are unchanged', async () => {
                    const currentSettings = await nodePoolUtils.getNodePoolSettings();
                    expect(currentSettings.response.statusCode).toBe(StatusCodes.OK);
                    expect(currentSettings.body).toEqual(settings);
                });
            });

            test('Configure default pool capabilities when creating a cluster (T6685946)', async () => {
                test.skip(
                    true,
                    'Not implemented: defaultNodepoolConfig.schedulingCapabilities — https://github.com/dsx-ai-factory/run-ai/issues/4271'
                );
                let clusterId: string;

                await test.step('Create the cluster with explicit capabilities', async () => {
                    const cluster = await clusterUtils.createCluster(
                        flowRootState.users.system_administrator.accessToken,
                        objectGenerator.generateShortNameByPrefix('np-cluster', 5),
                        undefined,
                        undefined,
                        { schedulingCapabilities: clusterDefaultPoolCapabilities }
                    );
                    clusterId = cluster.uuid;
                    createdClusterIds.push(clusterId);
                });

                await test.step('Verify the default pool capabilities', async () => {
                    const pools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate(
                        undefined,
                        clusterId
                    );
                    expect(pools.filter((pool) => pool.isDefault)).toHaveLength(1);
                    expect(pools.find((pool) => pool.isDefault).schedulingCapabilities).toEqual(
                        clusterDefaultPoolCapabilities
                    );
                });
            });

            test('Persist explicit capabilities on node pool creation (T6685938)', async () => {
                let existingPools: Nodepool[];
                const pools: SchedulingPool[] = [];

                await test.step('Record the capabilities of existing pools', async () => {
                    existingPools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();
                });

                await test.step('Create pools with explicit capabilities', async () => {
                    for (const capabilities of explicitCapabilities) {
                        const pool = await nodePoolUtils.createSchedulingPool(
                            capabilities,
                            labelKey,
                            createdPools
                        );
                        expect(pool.statusCode).toBe(StatusCodes.CREATED);
                        pools.push(pool);
                    }
                });

                await test.step('Verify submitted capabilities and preserve existing pools', async () => {
                    for (const [index, pool] of pools.entries()) {
                        await validateNodePoolCapabilities(pool, explicitCapabilities[index]);
                    }

                    for (const { id, schedulingCapabilities } of existingPools) {
                        await validateNodePoolCapabilities({ nodePoolId: id }, schedulingCapabilities);
                    }
                });
            });

            test('Write GPU limits on newly created limits-enabled pools (T6685939)', async () => {
                let existingPools: Nodepool[];
                const pools: SchedulingPool[] = [];

                await test.step('Record existing pools and create pools with limits enabled', async () => {
                    existingPools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();

                    for (const capabilities of explicitCapabilities.filter(({ limits }) => limits)) {
                        const pool = await nodePoolUtils.createSchedulingPool(
                            capabilities,
                            labelKey,
                            createdPools
                        );
                        expect(pool.statusCode).toBe(StatusCodes.CREATED);
                        await validateNodePoolCapabilities(pool, capabilities);
                        pools.push(pool);
                    }
                });

                await test.step('Set GPU limits on the department and project', async () => {
                    for (const pool of pools) {
                        for (const unit of sharedUnits) {
                            const response = await orgUnitUtils.patchPoolResources(
                                unit,
                                pool,
                                noQuotaGpuResources
                            );
                            expect(response.response.statusCode).toBe(StatusCodes.OK);
                        }
                    }
                });

                await test.step('Verify the new allocations and existing pool capabilities', async () => {
                    await validateSchedulingResourcesForUnits(sharedUnits, pools, noQuotaGpuResources);

                    for (const { id, schedulingCapabilities } of existingPools) {
                        await validateNodePoolCapabilities({ nodePoolId: id }, schedulingCapabilities);
                    }
                });
            });

            test('Initialize existing org units when creating a new pool (T6685967)', async () => {
                let units: SchedulingOrgUnit[];
                let before: SchedulingSnapshot[];
                let pool: SchedulingPool;

                await test.step('Record existing allocations', async () => {
                    const defaultDepartment = await orgUnitUtils.getDefaultDepartment();
                    units = [
                        ...sharedUnits,
                        { kind: 'department', id: defaultDepartment.id, name: defaultDepartment.name }
                    ];
                    before = await waitUtils.waitForSchedulingSnapshots(units, [targetPool, controlPool]);
                });

                await test.step('Create a pool with quota and limits disabled', async () => {
                    const response = await nodePoolUtils.createSchedulingPool(
                        newPoolCapabilities,
                        labelKey,
                        createdPools
                    );
                    pool = response;
                    expect(response.statusCode).toBe(StatusCodes.CREATED);
                });

                await test.step('Verify new allocations and preserve existing allocations', async () => {
                    await validateSchedulingResourcesForUnits(units, [pool], initialOrgUnitResources);
                    await validateSchedulingUnchanged(before);
                });
            });
        });

        test.describe('Node pool capability updates', () => {
            const invalidCpuQuotaCapabilities = { quota: false, cpuQuota: true };
            const capabilityPatches = [{ ranks: false }, { cpuQuota: true }, { adjustableWeights: true }];

            test.afterEach('Delete temporary pools and restore the target pool', async () => {
                try {
                    await nodePoolUtils.cleanupSchedulingPools(createdPools);
                } catch (error) {
                    logger.error('Failed to clean up temporary node pools', error);
                }

                try {
                    await nodePoolUtils.updateCapabilities(targetPool, allCapabilities);
                    await orgUnitUtils.setHierarchyPoolResources(
                        sharedHierarchy,
                        targetPool,
                        baselineResources
                    );
                } finally {
                    await waitUtils.waitForSchedulingSnapshots(sharedUnits, [targetPool]);
                }
            });

            for (const { limits, templateId } of [
                { limits: false, templateId: 'T6685940' },
                { limits: true, templateId: 'T6688721' }
            ]) {
                test(`Replace explicit node pool capabilities using PUT with GPU limits ${limits ? 'enabled' : 'disabled'} (${templateId})`, async () => {
                    let controlBefore: SchedulingSnapshot[];

                    await test.step('Record control pool allocations', async () => {
                        controlBefore = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [
                            controlPool
                        ]);
                    });

                    const capabilities = {
                        ...noQuotaCapabilities,
                        adjustableWeights: false,
                        limits
                    };

                    await test.step(`Replace the capabilities with limits=${limits}`, async () => {
                        await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                        await orgUnitUtils.resetNodePoolResources(
                            targetPool.nodePoolId,
                            ResourcesResetAction.QuotasToDefault
                        );
                        const response = await nodePoolUtils.updateCapabilities(
                            targetPool,
                            capabilities,
                            'PUT'
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                    });

                    await test.step(`Verify the capabilities with limits=${limits}`, async () => {
                        await validateNodePoolCapabilities(targetPool, capabilities);
                        await Promise.all([
                            waitUtils.waitForSchedulingSnapshots(sharedUnits, [targetPool]),
                            validateSchedulingUnchanged(controlBefore)
                        ]);
                    });

                    if (limits) {
                        await test.step('Patch GPU limits for the department and project', async () => {
                            for (const unit of sharedUnits) {
                                const response = await orgUnitUtils.patchPoolResources(
                                    unit,
                                    targetPool,
                                    noQuotaGpuResources
                                );
                                expect(response.response.statusCode).toBe(StatusCodes.OK);
                            }
                        });

                        await test.step('Verify GPU limits in the API and scheduling CRs', async () => {
                            await Promise.all([
                                ...sharedUnits.map(async (unit) => {
                                    const snapshot = await validateSchedulingResourcesForUnit(
                                        unit,
                                        targetPool,
                                        noQuotaGpuResources
                                    );

                                    expect(snapshot.entry.resources.gpu).toMatchObject(noQuotaGpuAllocation);
                                    expect(snapshot.queue.resources.gpu).toMatchObject({
                                        quota: noQuotaGpuAllocation.deserved,
                                        limit: noQuotaGpuAllocation.limit
                                    });
                                }),
                                validateSchedulingUnchanged(controlBefore)
                            ]);
                        });
                    }
                });
            }

            test('Restore default node pool capabilities when omitted from PUT (T6685941)', async () => {
                let defaultCapabilities: SchedulingCapabilities;
                let targetBefore: SchedulingSnapshot[];
                let controlBefore: SchedulingSnapshot[];

                await test.step('Read tenant defaults and configure different target capabilities', async () => {
                    const settings = await nodePoolUtils.getNodePoolSettings();
                    expect(settings.response.statusCode).toBe(StatusCodes.OK);
                    defaultCapabilities = nodePoolUtils.getExpectedDefaultNodePoolCapabilities(settings.body);

                    const initialCapabilities = {
                        ...allCapabilities,
                        ranks: false,
                        adjustableWeights: defaultCapabilities.adjustableWeights
                    };
                    await nodePoolUtils.updateCapabilities(targetPool, initialCapabilities);
                    await validateNodePoolCapabilities(targetPool, initialCapabilities);
                });

                await test.step('Assign CPU and memory resources and record both pools', async () => {
                    const cpuMemoryAllocations = { cpu: cpuAllocation, memory: memoryAllocation };
                    await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, {
                        gpu: { ...unlimitedQuotaAndLimit, deserved: baselineResources.gpu.deserved },
                        ...cpuMemoryAllocations
                    });
                    [targetBefore, controlBefore] = await Promise.all([
                        validateSchedulingResourcesForUnits(sharedUnits, [targetPool], cpuMemoryAllocations),
                        waitUtils.waitForSchedulingSnapshots(sharedUnits, [controlPool])
                    ]);
                });

                await test.step('Update the target pool using PUT without capabilities', async () => {
                    const response = await nodePoolUtils.updateCapabilities(targetPool, undefined, 'PUT');
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                });

                await test.step('Verify tenant defaults and preserve the control pool', async () => {
                    await validateNodePoolCapabilities(targetPool, defaultCapabilities);
                    if (defaultCapabilities.cpuQuota) {
                        const after = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [targetPool]);
                        validateNodePoolAllocationsUnchanged(targetBefore, after);
                    } else {
                        const after = await waitUtils.waitForSchedulingSnapshotsFromBaseline(
                            targetBefore,
                            (previous, current): boolean =>
                                orgUnitUtils.matchesCpuMemoryReset(previous, current)
                        );
                        for (const [index, snapshot] of after.entries()) {
                            validateCpuMemoryReset(targetBefore[index], snapshot);
                        }
                    }
                    await validateSchedulingUnchanged(controlBefore);
                });
            });

            test('Preserve omitted scheduling capabilities across consecutive PATCH requests (T6685942)', async () => {
                let before: SchedulingSnapshot[];

                await test.step('Set the starting capabilities and record control allocations', async () => {
                    await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                    await orgUnitUtils.setHierarchyPoolResources(
                        sharedHierarchy,
                        targetPool,
                        smallGpuResources
                    );

                    before = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [controlPool]);
                });

                let capabilities = { ...gpuCapabilities };

                await test.step('Patch individual capabilities and verify omitted fields', async () => {
                    for (const change of capabilityPatches) {
                        const response = await nodePoolUtils.updateCapabilities(targetPool, change);
                        capabilities = { ...capabilities, ...change };
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, capabilities);
                        const snapshots = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [
                            targetPool
                        ]);

                        for (const snapshot of snapshots) {
                            expect(snapshot.entry.priority).toBe(defaultRankPriority);
                            expect(snapshot.queue.priority).toBe(defaultRankPriority);
                        }
                    }
                });

                await test.step('Verify the control pool is unchanged', async () => {
                    await validateSchedulingUnchanged(before);
                });
            });

            test('Disable quota with PATCH while retaining GPU limits (T6685943)', async () => {
                let controlBefore: SchedulingSnapshot[];

                await test.step('Prepare zero GPU quota and record the control pool', async () => {
                    await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                    await orgUnitUtils.setHierarchyPoolResources(
                        sharedHierarchy,
                        targetPool,
                        noQuotaGpuResources
                    );
                    controlBefore = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [controlPool]);
                });

                await test.step('Disable quota while keeping limits enabled', async () => {
                    const response = await nodePoolUtils.updateCapabilities(targetPool, {
                        quota: false,
                        cpuQuota: false,
                        limits: true
                    });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                });

                await test.step('Verify omitted capabilities and GPU allocations', async () => {
                    await validateNodePoolCapabilities(targetPool, { ...gpuCapabilities, quota: false });

                    await Promise.all([
                        ...sharedUnits.map((unit) =>
                            validateSchedulingResourcesForUnit(unit, targetPool, noQuotaGpuResources)
                        ),
                        validateSchedulingUnchanged(controlBefore)
                    ]);
                });
            });

            for (const { method, templateId } of [
                { method: 'PATCH', templateId: 'T6685944' },
                { method: 'PUT', templateId: 'T6688722' }
            ] as const) {
                test(`Reject cpuQuota without quota using ${method} (${templateId})`, async () => {
                    let before: SchedulingSnapshot[];

                    await test.step('Record allocations before the rejected changes', async () => {
                        before = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [
                            targetPool,
                            controlPool
                        ]);
                    });

                    const invalidPoolName = objectGenerator.generateShortNameByPrefix('np-invalid', 5);

                    await test.step('Reject creation and verify no pool was persisted', async () => {
                        await expect(
                            nodePoolUtils.createSchedulingPool(
                                invalidCpuQuotaCapabilities,
                                labelKey,
                                createdPools,
                                invalidPoolName
                            )
                        ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });

                        const pools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();
                        expect(pools.some((pool) => pool.name === invalidPoolName)).toBe(false);
                    });

                    await test.step('Reject capability changes and verify allocations are unchanged', async () => {
                        const capabilities =
                            method === 'PUT'
                                ? { ...allCapabilities, quota: false }
                                : invalidCpuQuotaCapabilities;
                        await expect(
                            nodePoolUtils.updateCapabilities(targetPool, capabilities, method)
                        ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                        await validateSchedulingUnchanged(before);
                        await expect(
                            nodePoolUtils.updateCapabilities(targetPool, { quota: false })
                        ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                        await validateSchedulingUnchanged(before);
                    });
                });
            }

            test('Enable capabilities without resetting resources (T6685966)', async () => {
                let before: SchedulingSnapshot[];

                await test.step('Set the initial capabilities and allocations', async () => {
                    await nodePoolUtils.updateCapabilities(targetPool, initialDisabledCapabilities);
                    await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, {
                        gpu: { deserved: 0, overQuotaWeight: weights.custom }
                    });

                    before = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [targetPool]);
                });

                let expected = { ...initialDisabledCapabilities };

                for (const change of [
                    { quota: true },
                    { ranks: true },
                    { cpuQuota: true },
                    { limits: true }
                ]) {
                    await test.step(`Enable ${Object.keys(change).join(', ')} without changing allocations`, async () => {
                        const response = await nodePoolUtils.updateCapabilities(targetPool, change);
                        expected = { ...expected, ...change };
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, expected);
                        validateNodePoolAllocationsUnchanged(
                            before,
                            await waitUtils.waitForSchedulingSnapshots(sharedUnits, [targetPool])
                        );
                    });
                }
            });
        });

        test.describe('Org-unit resource validation', () => {
            const createdUnits: SchedulingOrgUnit[] = [];
            const poolsToRestore = new Set<SchedulingPool>();
            orgUnitCleanupLists.push(createdUnits);

            type ResourceValues = Partial<ResourcesNullable>;
            type PoolValidation = {
                pool: 'targetPool' | 'controlPool';
                capabilities: SchedulingCapabilities;
                parentResources: ResourceValues;
                patchBaseline: ResourceValues;
                accepted: { request: ResourceValues; expected?: ResourceValues }[];
                rejected?: ResourceValues[];
            };

            const zeroGpuQuota = { gpu: { deserved: 0 } };
            const unlimitedCpuMemory = {
                cpu: unlimitedQuotaAndLimit,
                memory: { ...unlimitedQuotaAndLimit, units: Units.Mib }
            };
            const { limit: unlimitedLimit, deserved: unlimitedQuota } = unlimitedQuotaAndLimit;
            const unlimitedLimits = {
                gpu: { ...smallGpuAllocation, limit: unlimitedLimit },
                cpu: { ...cpuAllocation, limit: unlimitedLimit },
                memory: { ...memoryAllocation, limit: unlimitedLimit }
            };
            const parentResourcesWithLimits = { ...fullResources, ...parentGpuResources };
            const parentResourcesWithoutLimits = {
                ...unlimitedLimits,
                gpu: { ...parentGpuAllocation, limit: unlimitedLimit }
            };
            const customWeights = {
                gpu: { ...resourceQuotas.gpu, overQuotaWeight: weights.custom },
                cpu: { ...resourceQuotas.cpu, overQuotaWeight: weights.custom },
                memory: { ...resourceQuotas.memory, overQuotaWeight: weights.alternate }
            };
            const updatedCustomWeights = {
                ...customWeights,
                gpu: { ...customWeights.gpu, overQuotaWeight: weights.alternate }
            };
            const quotaDerivedWeights = {
                gpu: { ...resourceQuotas.gpu, overQuotaWeight: gpuQuota },
                cpu: { ...resourceQuotas.cpu, overQuotaWeight: cpuQuota },
                memory: { ...resourceQuotas.memory, overQuotaWeight: memoryQuota }
            };

            const initialGpuLimitWithoutQuota = 1;
            const validationCases: { title: string; pools: PoolValidation[] }[] = [
                {
                    title: 'Validate GPU quota against pool capability (T6685947)',
                    pools: [
                        {
                            pool: 'targetPool',
                            capabilities: gpuCapabilities,
                            parentResources: parentGpuResources,
                            patchBaseline: zeroGpuQuota,
                            accepted: [
                                { request: smallGpuResources },
                                { request: { gpu: { deserved: gpuQuota, limit: smallGpuLimit } } }
                            ],
                            rejected: [{ gpu: { limit: smallGpuLimit } }]
                        },
                        {
                            pool: 'controlPool',
                            capabilities: noQuotaCapabilities,
                            parentResources: parentGpuLimitResources,
                            patchBaseline: {
                                gpu: { ...noQuotaGpuAllocation, limit: initialGpuLimitWithoutQuota }
                            },
                            accepted: [
                                { request: noQuotaGpuResources },
                                {
                                    request: { gpu: { limit: noQuotaGpuAllocation.limit } },
                                    expected: noQuotaGpuResources
                                }
                            ],
                            rejected: [smallGpuResources]
                        }
                    ]
                },
                {
                    title: 'Validate custom and default ranks (T6685948)',
                    pools: [
                        {
                            pool: 'targetPool',
                            capabilities: gpuCapabilities,
                            parentResources: parentGpuResources,
                            patchBaseline: { ...smallGpuQuotaResources, rank: 'MediumLow' },
                            accepted: [{ request: { ...smallGpuQuotaResources, rank: 'High' } }]
                        },
                        {
                            pool: 'controlPool',
                            capabilities: { ...gpuCapabilities, ranks: false },
                            parentResources: parentGpuResources,
                            patchBaseline: zeroGpuQuota,
                            accepted: [
                                {
                                    request: smallGpuQuotaResources,
                                    expected: { ...smallGpuQuotaResources, rank: 'MediumLow' }
                                },
                                { request: { ...smallGpuQuotaResources, rank: 'MediumLow' } }
                            ],
                            rejected: [{ ...smallGpuQuotaResources, rank: 'High' }]
                        }
                    ]
                },
                {
                    title: 'Validate CPU and memory quotas (T6685951)',
                    pools: [
                        {
                            pool: 'targetPool',
                            capabilities: allCapabilities,
                            parentResources: parentResourcesWithLimits,
                            patchBaseline: zeroGpuQuota,
                            accepted: [
                                {
                                    request: { ...resourceQuotas, ...smallGpuQuotaResources }
                                }
                            ]
                        },
                        {
                            pool: 'controlPool',
                            capabilities: gpuCapabilitiesWithCustomWeights,
                            parentResources: parentGpuResources,
                            patchBaseline: zeroGpuQuota,
                            accepted: [
                                {
                                    request: smallGpuQuotaResources,
                                    expected: { ...smallGpuQuotaResources, ...unlimitedCpuMemory }
                                },
                                {
                                    request: {
                                        ...smallGpuQuotaResources,
                                        cpu: { deserved: unlimitedQuota },
                                        memory: { deserved: unlimitedQuota, units: Units.Mib }
                                    },
                                    expected: { ...smallGpuQuotaResources, ...unlimitedCpuMemory }
                                }
                            ],
                            rejected: [
                                { ...smallGpuQuotaResources, cpu: { deserved: cpuQuota } },
                                {
                                    ...smallGpuQuotaResources,
                                    memory: { deserved: memoryQuota, units: Units.Mib }
                                }
                            ]
                        }
                    ]
                }
            ];

            const mixedTargetAllocation = { ...resourceQuotas, rank: 'High' };
            const mixedControlAllocation = {
                gpu: { ...controlGpuLimitWithoutQuota, overQuotaWeight: weights.custom },
                rank: 'MediumLow'
            };
            const expectedControlAllocation = { ...mixedControlAllocation, ...unlimitedCpuMemory };
            const invalidControlAllocation = {
                ...mixedControlAllocation,
                gpu: { ...mixedControlAllocation.gpu, deserved: smallGpuQuota }
            };
            const allocationsWithoutCustomWeights = [
                { gpu: { ...gpuAllocation, deserved: 0 }, rank: 'High' },
                { gpu: gpuAllocation, rank: 'High' }
            ];

            test.afterEach('Delete temporary org units and restore shared pools', async () => {
                try {
                    await orgUnitUtils.cleanupSchedulingOrgUnits(createdUnits);
                } catch (error) {
                    logger.error('Failed to clean up temporary departments and projects', error);
                }

                const pools = [...poolsToRestore];

                if (pools.length) {
                    try {
                        await nodePoolUtils.updateCapabilitiesForPools(pools, allCapabilities);
                        await orgUnitUtils.setHierarchyPoolResources(
                            sharedHierarchy,
                            pools,
                            baselineResources
                        );
                    } finally {
                        await waitUtils.waitForSchedulingSnapshots(sharedHierarchy.units, pools);
                    }
                    poolsToRestore.clear();
                }
            });

            for (const { title, pools } of validationCases) {
                test(title, async () => {
                    const preparedPools = pools.map((pool) => ({
                        ...pool,
                        nodePool: pool.pool === 'targetPool' ? targetPool : controlPool
                    }));
                    const configuredPools = preparedPools.map(({ nodePool }) => nodePool);
                    const acceptedRounds = Array.from(
                        { length: Math.max(...preparedPools.map(({ accepted }) => accepted.length)) },
                        (_, index) =>
                            preparedPools
                                .filter(({ accepted }) => index < accepted.length)
                                .map(({ nodePool, patchBaseline, accepted }) => ({
                                    nodePool,
                                    patchBaseline,
                                    ...accepted[index]
                                }))
                    );

                    await test.step('Configure capabilities and parent allocations', async () => {
                        for (const { nodePool, capabilities } of preparedPools) {
                            poolsToRestore.add(nodePool);
                            await nodePoolUtils.updateCapabilities(nodePool, capabilities);
                        }
                        await orgUnitUtils.patchResources(
                            depmt_1,
                            preparedPools.map(({ nodePool, parentResources }) =>
                                orgUnitUtils.buildNodePoolResources(nodePool, parentResources)
                            )
                        );
                    });

                    for (const [index, inputs] of acceptedRounds.entries()) {
                        await test.step(`Create and verify org units for input group ${index + 1}`, async () => {
                            const resources = inputs.map(({ nodePool, request }) =>
                                orgUnitUtils.buildNodePoolResources(nodePool, request)
                            );
                            const hierarchy = await orgUnitUtils.createSchedulingHierarchy(
                                resources,
                                createdUnits
                            );
                            expect(hierarchy.department.statusCode).toBe(StatusCodes.CREATED);
                            expect(hierarchy.project.statusCode).toBe(StatusCodes.CREATED);
                            await Promise.all(
                                inputs.map(({ nodePool, request, expected = request }) =>
                                    validateSchedulingResourcesForUnits(hierarchy.units, [nodePool], expected)
                                )
                            );
                        });
                    }

                    const rejectedUnits: Pick<SchedulingOrgUnit, 'kind' | 'name'>[] = [];
                    for (const { nodePool, rejected = [] } of preparedPools) {
                        for (const request of rejected) {
                            await test.step(`Reject org-unit creation on ${nodePool.nodePoolName} with ${JSON.stringify(request)}`, async () => {
                                const resources = [orgUnitUtils.buildNodePoolResources(nodePool, request)];
                                for (const kind of ['department', 'project'] as const) {
                                    const name = objectGenerator.generateShortNameByPrefix('np-rejected', 5);
                                    await expect(
                                        orgUnitUtils.createSchedulingOrgUnit(kind, resources, createdUnits, {
                                            name,
                                            parentId: depmt_1.id
                                        })
                                    ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                                    rejectedUnits.push({ kind, name });
                                }
                            });
                        }
                    }

                    await test.step('Verify rejected creations left no API or Kubernetes resources', async () => {
                        await Promise.all(
                            rejectedUnits.map((unit) => waitUtils.waitForSchedulingOrgUnitDeletion(unit))
                        );
                    });

                    for (const [index, inputs] of acceptedRounds.entries()) {
                        await test.step(`Update existing org units for input group ${index + 1}`, async () => {
                            await orgUnitUtils.setSchedulingHierarchyResources(
                                depmt_1,
                                [proj_1],
                                inputs.map(({ nodePool, patchBaseline }) =>
                                    orgUnitUtils.buildNodePoolResources(nodePool, patchBaseline)
                                )
                            );
                            await Promise.all(
                                inputs.map(({ nodePool, patchBaseline }) =>
                                    validateSchedulingResourcesForUnits(
                                        sharedUnits,
                                        [nodePool],
                                        patchBaseline
                                    )
                                )
                            );

                            const resources = inputs.map(({ nodePool, request }) =>
                                orgUnitUtils.buildNodePoolResources(nodePool, request)
                            );
                            for (const unit of sharedUnits) {
                                const response = await orgUnitUtils.patchResources(unit, resources);
                                expect(response.response.statusCode).toBe(StatusCodes.OK);
                            }
                            await Promise.all(
                                inputs.map(({ nodePool, request, expected = request }) =>
                                    validateSchedulingResourcesForUnits(sharedUnits, [nodePool], expected)
                                )
                            );
                        });
                    }

                    const before =
                        await test.step('Record allocations before rejecting invalid updates', async () => {
                            return await waitUtils.waitForSchedulingSnapshots(sharedUnits, configuredPools);
                        });
                    for (const { nodePool, rejected = [] } of preparedPools) {
                        for (const request of rejected) {
                            await test.step(`Reject resource updates and preserve allocations on ${nodePool.nodePoolName} with ${JSON.stringify(request)}`, async () => {
                                for (const unit of sharedUnits) {
                                    await expect(
                                        orgUnitUtils.patchPoolResources(unit, nodePool, request)
                                    ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                                }
                                await validateSchedulingUnchanged(before);
                            });
                        }
                    }
                });
            }

            test('Validate GPU, CPU and memory limits (T6685952)', async () => {
                const gpuLimitPool =
                    await test.step('Create a pool for GPU limits without quota', async () => {
                        return await nodePoolUtils.createSchedulingPool(
                            noQuotaCapabilities,
                            labelKey,
                            poolsToDelete
                        );
                    });

                const limitedResources = {
                    ...fullResources,
                    gpu: { deserved: smallGpuQuota, limit: gpuLimit }
                };
                const checks = [
                    {
                        pool: targetPool,
                        parentResources: parentResourcesWithLimits,
                        baseline: zeroGpuQuota,
                        request: limitedResources,
                        expected: limitedResources,
                        rejected: []
                    },
                    {
                        pool: controlPool,
                        parentResources: parentResourcesWithoutLimits,
                        baseline: zeroGpuQuota,
                        request: unlimitedLimits,
                        expected: unlimitedLimits,
                        rejected: [
                            { ...unlimitedLimits, gpu: { ...unlimitedLimits.gpu, limit: gpuLimit } },
                            { ...unlimitedLimits, cpu: cpuAllocation },
                            { ...unlimitedLimits, memory: memoryAllocation }
                        ]
                    },
                    {
                        pool: gpuLimitPool,
                        parentResources: parentGpuLimitResources,
                        baseline: noQuotaGpuResources,
                        request: gpuLimitWithoutQuotaResources,
                        expected: { gpu: gpuLimitWithoutQuota, ...unlimitedCpuMemory },
                        rejected: [
                            { gpu: { deserved: 0 }, cpu: { limit: cpuLimit } },
                            { gpu: { deserved: 0 }, memory: { limit: memoryLimit, units: Units.Mib } }
                        ]
                    }
                ];
                const pools = checks.map(({ pool }) => pool);
                const resources = checks.map(({ pool, request }) =>
                    orgUnitUtils.buildNodePoolResources(pool, request)
                );

                await test.step('Configure pool capabilities and parent allocations', async () => {
                    poolsToRestore.add(targetPool);
                    poolsToRestore.add(controlPool);
                    await nodePoolUtils.updateCapabilities(targetPool, allCapabilities);
                    await nodePoolUtils.updateCapabilities(controlPool, {
                        ...allCapabilities,
                        limits: false
                    });
                    await orgUnitUtils.patchResources(
                        depmt_1,
                        checks.map(({ pool, parentResources }) =>
                            orgUnitUtils.buildNodePoolResources(pool, parentResources)
                        )
                    );
                });

                await test.step('Create one hierarchy and verify limits across all pools', async () => {
                    const hierarchy = await orgUnitUtils.createSchedulingHierarchy(resources, createdUnits);
                    expect(hierarchy.department.statusCode).toBe(StatusCodes.CREATED);
                    expect(hierarchy.project.statusCode).toBe(StatusCodes.CREATED);
                    await Promise.all(
                        checks.map(({ pool, expected }) =>
                            validateSchedulingResourcesForUnits(hierarchy.units, [pool], expected)
                        )
                    );
                });

                const rejectedUnits: Pick<SchedulingOrgUnit, 'kind' | 'name'>[] = [];
                for (const { pool, rejected } of checks) {
                    for (const request of rejected) {
                        await test.step(`Reject org-unit creation on ${pool.nodePoolName} with ${JSON.stringify(request)}`, async () => {
                            for (const kind of ['department', 'project'] as const) {
                                const name = objectGenerator.generateShortNameByPrefix('np-rejected', 5);
                                await expect(
                                    orgUnitUtils.createSchedulingOrgUnit(
                                        kind,
                                        [orgUnitUtils.buildNodePoolResources(pool, request)],
                                        createdUnits,
                                        { name, parentId: depmt_1.id }
                                    )
                                ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                                rejectedUnits.push({ kind, name });
                            }
                        });
                    }
                }

                await test.step('Verify rejected creations left no API or Kubernetes resources', async () => {
                    await Promise.all(
                        rejectedUnits.map((unit) => waitUtils.waitForSchedulingOrgUnitDeletion(unit))
                    );
                });

                await test.step('Reset shared allocations across all pools', async () => {
                    await orgUnitUtils.setSchedulingHierarchyResources(
                        depmt_1,
                        [proj_1],
                        checks.map(({ pool, baseline }) =>
                            orgUnitUtils.buildNodePoolResources(pool, baseline)
                        )
                    );
                    await Promise.all(
                        checks.map(({ pool, baseline }) =>
                            validateSchedulingResourcesForUnits(sharedUnits, [pool], baseline)
                        )
                    );
                });

                await test.step('Update existing org units and verify limits across all pools', async () => {
                    for (const unit of sharedUnits) {
                        const response = await orgUnitUtils.patchResources(unit, resources);
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                    }
                    await Promise.all(
                        checks.map(({ pool, expected }) =>
                            validateSchedulingResourcesForUnits(sharedUnits, [pool], expected)
                        )
                    );
                });

                const before = await waitUtils.waitForSchedulingSnapshots(sharedUnits, pools);
                for (const { pool, rejected } of checks) {
                    for (const request of rejected) {
                        await test.step(`Reject resource updates and preserve allocations on ${pool.nodePoolName} with ${JSON.stringify(request)}`, async () => {
                            for (const unit of sharedUnits) {
                                await expect(
                                    orgUnitUtils.patchPoolResources(unit, pool, request)
                                ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                            }
                            await validateSchedulingUnchanged(before);
                        });
                    }
                }
            });

            test('Accept or reject GPU, CPU and memory weights on org-unit writes (T6685949)', async () => {
                let controlHierarchy: SchedulingHierarchyCreation;

                await test.step('Enable custom weights only on the target pool', async () => {
                    poolsToRestore.add(controlPool);
                    await nodePoolUtils.updateCapabilities(controlPool, capabilitiesWithoutCustomWeights);
                    await orgUnitUtils.patchPoolResources(depmt_1, controlPool, fullResources);
                });

                await test.step('Create department and project with custom weights on the target pool', async () => {
                    const resources = [orgUnitUtils.buildNodePoolResources(targetPool, customWeights)];
                    const targetHierarchy = await orgUnitUtils.createSchedulingHierarchy(
                        resources,
                        createdUnits
                    );
                    expect(targetHierarchy.department.statusCode).toBe(StatusCodes.CREATED);
                    expect(targetHierarchy.project.statusCode).toBe(StatusCodes.CREATED);

                    await validateSchedulingResourcesForUnits(
                        targetHierarchy.units,
                        [targetPool],
                        customWeights
                    );
                    for (const unit of targetHierarchy.units) {
                        const response = await orgUnitUtils.patchPoolResources(
                            unit,
                            targetPool,
                            updatedCustomWeights
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                    }
                    await validateSchedulingResourcesForUnits(
                        targetHierarchy.units,
                        [targetPool],
                        updatedCustomWeights
                    );
                });

                await test.step('Accept omitted and quota-derived weights on the control pool', async () => {
                    const initialResources = {
                        gpu: { ...gpuAllocation, deserved: smallGpuQuota },
                        cpu: { ...cpuAllocation, deserved: cpuQuota / 2 },
                        memory: { ...memoryAllocation, deserved: memoryQuota / 2 }
                    };
                    const initialDerivedWeights = {
                        gpu: { ...initialResources.gpu, overQuotaWeight: initialResources.gpu.deserved },
                        cpu: { ...initialResources.cpu, overQuotaWeight: initialResources.cpu.deserved },
                        memory: {
                            ...initialResources.memory,
                            overQuotaWeight: initialResources.memory.deserved
                        }
                    };
                    for (const { initial, request } of [
                        { initial: initialResources, request: fullResources },
                        { initial: initialDerivedWeights, request: quotaDerivedWeights }
                    ]) {
                        const resources = [orgUnitUtils.buildNodePoolResources(controlPool, initial)];
                        controlHierarchy = await orgUnitUtils.createSchedulingHierarchy(
                            resources,
                            createdUnits
                        );
                        expect(controlHierarchy.department.statusCode).toBe(StatusCodes.CREATED);
                        expect(controlHierarchy.project.statusCode).toBe(StatusCodes.CREATED);

                        await validateSchedulingResourcesForUnits(
                            controlHierarchy.units,
                            [controlPool],
                            initialDerivedWeights
                        );
                        for (const unit of controlHierarchy.units) {
                            const response = await orgUnitUtils.patchPoolResources(
                                unit,
                                controlPool,
                                request
                            );
                            expect(response.response.statusCode).toBe(StatusCodes.OK);
                        }
                        await validateSchedulingResourcesForUnits(
                            controlHierarchy.units,
                            [controlPool],
                            quotaDerivedWeights
                        );
                    }
                });

                await test.step('Reject each custom weight on the control pool', async () => {
                    const before = await waitUtils.waitForSchedulingSnapshots(controlHierarchy.units, [
                        controlPool
                    ]);

                    const rejectedUnits: Pick<SchedulingOrgUnit, 'kind' | 'name'>[] = [];
                    for (const request of [
                        { gpu: customWeights.gpu },
                        { gpu: resourceQuotas.gpu, cpu: customWeights.cpu },
                        { gpu: resourceQuotas.gpu, memory: customWeights.memory }
                    ]) {
                        const resources = [orgUnitUtils.buildNodePoolResources(controlPool, request)];

                        for (const kind of ['department', 'project'] as const) {
                            const name = objectGenerator.generateShortNameByPrefix('np-rejected', 5);
                            await expect(
                                orgUnitUtils.createSchedulingOrgUnit(kind, resources, createdUnits, {
                                    name,
                                    parentId: depmt_1.id
                                })
                            ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                            rejectedUnits.push({ kind, name });
                        }

                        for (const unit of controlHierarchy.units) {
                            await expect(orgUnitUtils.patchResources(unit, resources)).rejects.toMatchObject({
                                statusCode: StatusCodes.BAD_REQUEST
                            });
                        }
                        await validateSchedulingUnchanged(before);
                    }
                    await Promise.all(
                        rejectedUnits.map((unit) => waitUtils.waitForSchedulingOrgUnitDeletion(unit))
                    );
                });
            });

            test('Recalculate existing GPU, CPU and memory weights when custom weights are disabled (T6685950)', async () => {
                test.fail(
                    true,
                    'Known bug #6500: project Queue retains stale weight — https://github.com/dsx-ai-factory/run-ai/issues/6500'
                );

                let targetHierarchy: SchedulingHierarchyCreation;

                await test.step('Create org units and verify their initial custom weights', async () => {
                    const resources = [orgUnitUtils.buildNodePoolResources(targetPool, customWeights)];
                    targetHierarchy = await orgUnitUtils.createSchedulingHierarchy(resources, createdUnits);
                    expect(targetHierarchy.department.statusCode).toBe(StatusCodes.CREATED);
                    expect(targetHierarchy.project.statusCode).toBe(StatusCodes.CREATED);

                    await validateSchedulingResourcesForUnits(
                        targetHierarchy.units,
                        [targetPool],
                        customWeights
                    );
                });

                await test.step('Disable custom weights on the target pool', async () => {
                    const before = await waitUtils.waitForSchedulingSnapshots(targetHierarchy.units, [
                        targetPool
                    ]);
                    poolsToRestore.add(targetPool);
                    const response = await nodePoolUtils.updateCapabilities(targetPool, {
                        adjustableWeights: false
                    });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);

                    const updatedAllocations = await validateSchedulingResourcesForUnits(
                        targetHierarchy.units,
                        [targetPool],
                        quotaDerivedWeights,
                        schedulingUpdateTimeout
                    );

                    for (const [index, after] of updatedAllocations.entries()) {
                        for (const resource of ['gpu', 'cpu', 'memory'] as const) {
                            expect(after.api[resource].limit).toBe(before[index].api[resource].limit);
                            expect(after.api[resource].deserved).toBe(before[index].api[resource].deserved);
                            expect(after.entry.resources[resource].limit).toBe(
                                before[index].entry.resources[resource].limit
                            );
                            expect(after.queue.resources[resource].limit).toBe(
                                before[index].queue.resources[resource].limit
                            );
                        }
                    }
                });
            });

            test('Validate one org unit across different pool capabilities (T6685953)', async () => {
                const resources = [
                    orgUnitUtils.buildNodePoolResources(targetPool, mixedTargetAllocation),
                    orgUnitUtils.buildNodePoolResources(controlPool, mixedControlAllocation)
                ];
                const invalidResources = [
                    orgUnitUtils.buildNodePoolResources(targetPool, {
                        ...mixedTargetAllocation,
                        gpu: { deserved: gpuQuota + smallGpuQuota }
                    }),
                    orgUnitUtils.buildNodePoolResources(controlPool, invalidControlAllocation)
                ];
                let hierarchy: SchedulingHierarchyCreation;

                await test.step('Set capabilities and parent allocations for both pools', async () => {
                    poolsToRestore.add(targetPool);
                    poolsToRestore.add(controlPool);
                    await nodePoolUtils.updateCapabilities(controlPool, noQuotaCapabilities);
                    await orgUnitUtils.patchResources(depmt_1, resources);
                });

                await test.step('Create a department and project with allocations on both pools', async () => {
                    hierarchy = await orgUnitUtils.createSchedulingHierarchy(resources, createdUnits);
                    expect(hierarchy.department.statusCode).toBe(StatusCodes.CREATED);
                    expect(hierarchy.project.statusCode).toBe(StatusCodes.CREATED);
                });

                await test.step('Verify both pool allocations on creation and update', async () => {
                    for (const unit of hierarchy.units) {
                        await Promise.all([
                            validateSchedulingResourcesForUnit(unit, targetPool, mixedTargetAllocation),
                            validateSchedulingResourcesForUnit(unit, controlPool, expectedControlAllocation)
                        ]);

                        const updatedTargetAllocation = {
                            ...mixedTargetAllocation,
                            gpu: {
                                deserved:
                                    unit.kind === 'department' ? parentGpuAllocation.deserved : smallGpuQuota
                            }
                        };
                        const updatedControlAllocation = {
                            ...expectedControlAllocation,
                            gpu: { ...expectedControlAllocation.gpu, limit: gpuLimit }
                        };
                        const response = await orgUnitUtils.patchResources(unit, [
                            orgUnitUtils.buildNodePoolResources(targetPool, updatedTargetAllocation),
                            orgUnitUtils.buildNodePoolResources(controlPool, updatedControlAllocation)
                        ]);
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await Promise.all([
                            validateSchedulingResourcesForUnit(unit, targetPool, updatedTargetAllocation),
                            validateSchedulingResourcesForUnit(unit, controlPool, updatedControlAllocation)
                        ]);
                    }
                });

                await test.step('Reject creation with an invalid quota on the control pool', async () => {
                    for (const kind of ['department', 'project'] as const) {
                        const name = objectGenerator.generateShortNameByPrefix('np-rejected', 5);
                        await expect(
                            orgUnitUtils.createSchedulingOrgUnit(kind, invalidResources, createdUnits, {
                                name,
                                parentId: depmt_1.id
                            })
                        ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                        await waitUtils.waitForSchedulingOrgUnitDeletion({ kind, name });
                    }
                });

                await test.step('Reject updates and preserve both pools on the same department and project', async () => {
                    const before = await waitUtils.waitForSchedulingSnapshots(hierarchy.units, [
                        targetPool,
                        controlPool
                    ]);

                    for (const unit of hierarchy.units) {
                        await expect(
                            orgUnitUtils.patchResources(unit, invalidResources)
                        ).rejects.toMatchObject({
                            statusCode: StatusCodes.BAD_REQUEST
                        });
                        await validateSchedulingUnchanged(before);
                    }
                });
            });

            test('Update one pool resource and preserve other pools (T6685968)', async () => {
                let controlBefore: SchedulingSnapshot[];

                await test.step('Set the initial allocations and record the control pool', async () => {
                    const parentResources = [
                        orgUnitUtils.buildNodePoolResources(targetPool, {
                            gpu: { ...parentGpuAllocation, overQuotaWeight: weights.control }
                        }),
                        orgUnitUtils.buildNodePoolResources(controlPool, {
                            gpu: {
                                deserved: smallGpuQuota,
                                limit: gpuLimit,
                                overQuotaWeight: weights.updated
                            },
                            rank: 'Medium'
                        })
                    ];
                    poolsToRestore.add(targetPool);
                    poolsToRestore.add(controlPool);
                    await orgUnitUtils.setSchedulingHierarchyResources(depmt_1, [proj_1], parentResources);
                    await orgUnitUtils.patchPoolResources(proj_1, targetPool, smallGpuResources);
                    controlBefore = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [controlPool]);
                });

                await test.step('Update the target allocation and preserve the other pool', async () => {
                    for (const unit of sharedUnits) {
                        const response = await orgUnitUtils.patchPoolResources(
                            unit,
                            targetPool,
                            highRankGpuResources
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateSchedulingResourcesForUnit(unit, targetPool, highRankGpuResources);
                    }
                    await validateSchedulingUnchanged(controlBefore);
                });

                await test.step('PATCH the allocation returned by GET without changes', async () => {
                    for (const unit of sharedUnits) {
                        const before = await waitUtils.waitForSchedulingSnapshot(unit, targetPool);
                        const response = await orgUnitUtils.patchResources(unit, [before.api]);
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateSchedulingUnchanged([before]);
                    }
                    await validateSchedulingUnchanged(controlBefore);
                });

                await test.step('Disable custom weights on the target pool', async () => {
                    const response = await nodePoolUtils.updateCapabilities(targetPool, {
                        adjustableWeights: false
                    });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    await validateNodePoolCapabilities(targetPool, capabilitiesWithoutCustomWeights);
                });

                for (const resources of allocationsWithoutCustomWeights) {
                    await test.step(`Preserve the GET allocation with custom weights disabled and GPU quota=${resources.gpu.deserved}`, async () => {
                        await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, resources);

                        for (const unit of sharedUnits) {
                            const before = await validateSchedulingResourcesForUnit(
                                unit,
                                targetPool,
                                resources
                            );

                            const response = await orgUnitUtils.patchResources(unit, [before.api]);
                            expect(response.response.statusCode).toBe(StatusCodes.OK);
                            await validateSchedulingUnchanged([before]);
                        }
                        await validateSchedulingUnchanged(controlBefore);
                    });
                }
            });
        });

        test.describe('Capability transitions and resource resets', () => {
            const createdUnits: SchedulingOrgUnit[] = [];
            const poolsToRestore = new Set<SchedulingPool>();
            orgUnitCleanupLists.push(createdUnits);

            const cpuQuotaResetAllocations = {
                ...highRankGpuResources,
                cpu: { ...cpuAllocation, overQuotaWeight: weights.custom },
                memory: { ...memoryAllocation, overQuotaWeight: weights.alternate }
            };

            const limitResetModes = [
                {
                    name: 'with quota enabled',
                    templateIds: { PATCH: 'T6685960', PUT: 'T6688730' },
                    capabilities: capabilitiesWithoutCustomWeights,
                    allocation: fullResources
                },
                {
                    name: 'without quota',
                    templateIds: { PATCH: 'T6688731', PUT: 'T6688732' },
                    capabilities: { ...capabilitiesWithoutCustomWeights, quota: false, cpuQuota: false },
                    allocation: {
                        gpu: gpuLimitWithoutQuota,
                        cpu: unlimitedResource,
                        memory: unlimitedMemory
                    },
                    quotaReset: ResourcesResetAction.QuotasToDefault
                }
            ];
            const limitResetCases = limitResetModes.flatMap((mode) =>
                methods.map((method) => ({ ...mode, method, templateId: mode.templateIds[method] }))
            );
            const limitToggles = [true, false, true].map((limits) => ({ method: 'PATCH' as const, limits }));
            const departmentWeightCases = [
                { initialQuota: unlimitedQuotaAndLimit.deserved, expectedWeight: weights.default },
                { initialQuota: 0, expectedWeight: 0 },
                { initialQuota: gpuLimit, expectedWeight: gpuLimit }
            ];
            const minimumOverQuotaWeight = 0.01;
            const quotaWeightedGpuAllocation = { ...gpuAllocation, overQuotaWeight: gpuQuota };
            const edgeGpuAllocations = [{ ...unlimitedQuotaAndLimit, deserved: 0 }, unlimitedQuotaAndLimit];

            const quotaBlocker = {
                initial: { gpu: gpuAllocation, rank: 'MediumLow' },
                reset: gpuLimitWithoutQuotaResources
            };
            const rankBlocker = {
                initial: { gpu: gpuAllocation, rank: 'High' },
                reset: { rank: 'MediumLow' }
            };
            const quotaBlockersWithWeights = [weights.custom, weights.alternate].map((overQuotaWeight) => ({
                initial: { gpu: { ...gpuAllocation, overQuotaWeight }, rank: 'MediumLow' },
                reset: { gpu: { ...gpuLimitWithoutQuota, overQuotaWeight } }
            }));
            const blockerCases = [
                {
                    change: { quota: false },
                    action: ResourcesResetAction.QuotasToDefault,
                    scenarios: [
                        {
                            title: 'Disable GPU quota using PATCH after resetting a single department hierarchy',
                            templateId: 'T6685954',
                            method: 'PATCH' as const,
                            capabilities: gpuCapabilities,
                            allocations: [quotaBlocker]
                        },
                        {
                            title: 'Disable GPU quota using PUT after resetting a single department hierarchy',
                            templateId: 'T6688724',
                            method: 'PUT' as const,
                            capabilities: gpuCapabilities,
                            allocations: [quotaBlocker]
                        },
                        {
                            title: 'Disable GPU quota using PATCH after resetting multiple departments with custom weights',
                            templateId: 'T6688725',
                            method: 'PATCH' as const,
                            capabilities: gpuCapabilitiesWithCustomWeights,
                            allocations: quotaBlockersWithWeights
                        }
                    ]
                },
                {
                    change: { ranks: false },
                    action: ResourcesResetAction.RanksToDefault,
                    scenarios: methods.map((method) => ({
                        title: `Disable ranks using ${method} after resetting a single department hierarchy`,
                        templateId: method === 'PATCH' ? 'T6685957' : 'T6688726',
                        method,
                        capabilities: gpuCapabilities,
                        allocations: [rankBlocker]
                    }))
                }
            ];

            const directDisableCases = [
                {
                    change: { quota: false },
                    scenarios: [
                        {
                            title: 'Disable GPU quota using PATCH without quota blockers',
                            templateId: 'T6685955',
                            method: 'PATCH' as const
                        },
                        {
                            title: 'Disable GPU quota using PUT without quota blockers',
                            templateId: 'T6688727',
                            method: 'PUT' as const
                        }
                    ]
                },
                {
                    change: { ranks: false },
                    scenarios: [
                        {
                            title: 'Disable ranks using PATCH when all ranks are default',
                            templateId: 'T6685958',
                            method: 'PATCH' as const
                        },
                        {
                            title: 'Disable ranks using PUT when all ranks are default',
                            templateId: 'T6688728',
                            method: 'PUT' as const
                        }
                    ]
                }
            ];

            test.afterEach('Delete temporary org units and restore shared pools', async () => {
                try {
                    await orgUnitUtils.cleanupSchedulingOrgUnits(createdUnits);
                } catch (error) {
                    logger.error('Failed to clean up temporary departments and projects', error);
                }

                const pools = [...poolsToRestore];

                if (pools.length) {
                    try {
                        await nodePoolUtils.updateCapabilitiesForPools(pools, allCapabilities);
                        await orgUnitUtils.setHierarchyPoolResources(
                            sharedHierarchy,
                            pools,
                            baselineResources
                        );
                    } finally {
                        await waitUtils.waitForSchedulingSnapshots(sharedHierarchy.units, pools);
                    }
                    poolsToRestore.clear();
                }
            });

            for (const { change, action, scenarios } of blockerCases) {
                for (const { title, templateId, method, capabilities, allocations } of scenarios) {
                    test(`${title} (${templateId})`, async () => {
                        const fields = method === 'PUT' ? { ...capabilities, ...change } : change;
                        const [sharedAllocation, ...extraAllocations] = allocations;
                        const hierarchies = [{ ...sharedHierarchy, reset: sharedAllocation.reset }];
                        let targetBefore: SchedulingSnapshot[];
                        let controlBefore: SchedulingSnapshot[];

                        await test.step('Prepare blocking allocations', async () => {
                            poolsToRestore.add(targetPool);
                            poolsToRestore.add(controlPool);
                            await nodePoolUtils.updateCapabilities(targetPool, capabilities);
                            const controlResources = orgUnitUtils.buildNodePoolResources(controlPool, {
                                gpu: smallGpuAllocation,
                                rank: 'High'
                            });
                            await orgUnitUtils.setSchedulingHierarchyResources(
                                depmt_1,
                                [proj_1],
                                [
                                    orgUnitUtils.buildNodePoolResources(targetPool, sharedAllocation.initial),
                                    controlResources
                                ]
                            );

                            for (const { initial, reset } of extraAllocations) {
                                const hierarchy = await orgUnitUtils.createSchedulingHierarchy(
                                    [
                                        orgUnitUtils.buildNodePoolResources(targetPool, initial),
                                        controlResources
                                    ],
                                    createdUnits
                                );
                                hierarchies.push({ ...hierarchy, reset });
                            }

                            const units = hierarchies.flatMap(({ units }) => units);
                            [targetBefore, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(
                                units,
                                [targetPool, controlPool]
                            );
                        });

                        await test.step('Reject the update and identify all blocking org units', async () => {
                            const request = nodePoolUtils.updateCapabilities(targetPool, fields, method);
                            await expect(request).rejects.toMatchObject({
                                statusCode: StatusCodes.BAD_REQUEST,
                                body: { message: expect.stringContaining(String(action)) }
                            });

                            for (const { orgUnitName } of targetBefore) {
                                await expect(request).rejects.toMatchObject({
                                    body: { message: expect.stringContaining(orgUnitName) }
                                });
                            }
                            await validateSchedulingUnchanged(targetBefore);
                        });

                        await test.step('Reset projects and verify departments still block the update', async () => {
                            const statuses = await orgUnitUtils.resetNodePoolResources(
                                targetPool.nodePoolId,
                                action,
                                'project'
                            );
                            expect(statuses).toEqual([StatusCodes.NO_CONTENT]);

                            await Promise.all(
                                hierarchies.map(({ project, reset }) =>
                                    validateSchedulingResourcesForUnit(project, targetPool, reset)
                                )
                            );

                            const retry = nodePoolUtils.updateCapabilities(targetPool, fields, method);
                            await expect(retry).rejects.toMatchObject({
                                statusCode: StatusCodes.BAD_REQUEST
                            });

                            for (const { department } of hierarchies) {
                                await expect(retry).rejects.toMatchObject({
                                    body: { message: expect.stringContaining(department.name) }
                                });
                            }
                        });

                        await test.step('Reset departments and retry the update', async () => {
                            const statuses = await orgUnitUtils.resetNodePoolResources(
                                targetPool.nodePoolId,
                                action,
                                'department'
                            );
                            expect(statuses).toEqual([StatusCodes.NO_CONTENT]);

                            await Promise.all(
                                hierarchies.map(({ department, reset }) =>
                                    validateSchedulingResourcesForUnit(department, targetPool, reset)
                                )
                            );

                            const response = await nodePoolUtils.updateCapabilities(
                                targetPool,
                                fields,
                                method
                            );
                            expect(response.response.statusCode).toBe(StatusCodes.OK);
                            await validateNodePoolCapabilities(targetPool, { ...capabilities, ...change });
                        });

                        await test.step('Verify the reset values and preserve control allocations', async () => {
                            const allocationsToVerify = hierarchies.flatMap(({ units, reset }) =>
                                units.map((unit) => ({ unit, reset }))
                            );

                            await Promise.all([
                                ...allocationsToVerify.map(async ({ unit, reset }) => {
                                    const snapshot = await validateSchedulingResourcesForUnit(
                                        unit,
                                        targetPool,
                                        reset
                                    );

                                    expect(snapshot.entry.priority).toBe(defaultRankPriority);
                                    expect(snapshot.queue.priority).toBe(defaultRankPriority);

                                    if (action === ResourcesResetAction.RanksToDefault) {
                                        const before = targetBefore.find(
                                            ({ orgUnitId, orgUnitKind }) =>
                                                orgUnitId === unit.id && orgUnitKind === unit.kind
                                        );
                                        validateRankReset(before, snapshot);
                                    }
                                }),
                                validateSchedulingUnchanged(controlBefore)
                            ]);
                        });
                    });
                }
            }

            for (const { change, scenarios } of directDisableCases) {
                for (const { title, method, templateId } of scenarios) {
                    test(`${title} (${templateId})`, async () => {
                        let before: SchedulingSnapshot[];
                        let controlBefore: SchedulingSnapshot[];

                        await test.step(`Prepare default allocations before ${method}`, async () => {
                            poolsToRestore.add(targetPool);
                            await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                            await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, {
                                ...noQuotaGpuResources,
                                rank: 'MediumLow'
                            });
                            [before, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(
                                sharedUnits,
                                [targetPool, controlPool]
                            );
                        });

                        await test.step(`Send the ${method} request without resetting resources`, async () => {
                            const capabilities = { ...gpuCapabilities, ...change };
                            const response = await nodePoolUtils.updateCapabilities(
                                targetPool,
                                method === 'PUT' ? capabilities : change,
                                method
                            );
                            expect(response.response.statusCode).toBe(StatusCodes.OK);
                            await validateNodePoolCapabilities(targetPool, capabilities);
                        });

                        await test.step('Verify allocations and control pool remain unchanged', async () => {
                            const after = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [
                                targetPool
                            ]);
                            validateNodePoolAllocationsUnchanged(before, after);
                            await validateSchedulingUnchanged(controlBefore);
                        });
                    });
                }
            }

            test('Reject combined quota disable while CPU or memory quota remains assigned (T6685956)', async () => {
                let before: SchedulingSnapshot[];
                let controlBefore: SchedulingSnapshot[];

                await test.step('Assign finite CPU and memory with zero GPU quota', async () => {
                    poolsToRestore.add(targetPool);
                    await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, {
                        ...fullResources,
                        gpu: noQuotaGpuAllocation
                    });
                    [before, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(sharedUnits, [
                        targetPool,
                        controlPool
                    ]);
                });

                await test.step('Reject disabling both quota flags together', async () => {
                    await expect(
                        nodePoolUtils.updateCapabilities(targetPool, {
                            quota: false,
                            cpuQuota: false
                        })
                    ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                    await validateSchedulingUnchanged(before);
                });

                await test.step('Disable CPU quota first and verify the CPU and memory reset', async () => {
                    const response = await nodePoolUtils.updateCapabilities(targetPool, { cpuQuota: false });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    await validateNodePoolCapabilities(targetPool, gpuCapabilitiesWithCustomWeights);

                    const snapshots = await waitUtils.waitForSchedulingSnapshotsFromBaseline(
                        before,
                        (previous, current): boolean => orgUnitUtils.matchesCpuMemoryReset(previous, current)
                    );
                    for (const [index, snapshot] of snapshots.entries()) {
                        validateCpuMemoryReset(before[index], snapshot);
                    }
                });

                await test.step('Disable GPU quota and verify both pools', async () => {
                    const response = await nodePoolUtils.updateCapabilities(targetPool, { quota: false });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    await validateNodePoolCapabilities(targetPool, {
                        ...gpuCapabilitiesWithCustomWeights,
                        quota: false
                    });

                    await Promise.all([
                        ...sharedUnits.map((unit) =>
                            validateSchedulingResourcesForUnit(unit, targetPool, noQuotaGpuResources)
                        ),
                        validateSchedulingUnchanged(controlBefore)
                    ]);
                });
            });

            for (const { method, templateId } of [
                { method: 'PATCH', templateId: 'T6685959' },
                { method: 'PUT', templateId: 'T6688729' }
            ] as const) {
                test(`Disable CPU quota using ${method} and preserve reset values after re-enabling (${templateId})`, async () => {
                    let proj_2: SchedulingOrgUnit;

                    await test.step('Create an additional project for the CPU quota reset', async () => {
                        proj_2 = await orgUnitUtils.createSchedulingOrgUnit(
                            'project',
                            [targetPool, controlPool].map((pool) =>
                                orgUnitUtils.buildNodePoolResources(pool)
                            ),
                            createdUnits,
                            { parentId: depmt_1.id }
                        );
                    });

                    const units = [...sharedUnits, proj_2];
                    let before: SchedulingSnapshot[];
                    let controlBefore: SchedulingSnapshot[];

                    await test.step('Configure CPU and memory allocations and record the baseline', async () => {
                        poolsToRestore.add(targetPool);
                        poolsToRestore.add(controlPool);
                        await nodePoolUtils.updateCapabilities(targetPool, allCapabilities);
                        const resources = [
                            orgUnitUtils.buildNodePoolResources(targetPool, cpuQuotaResetAllocations),
                            orgUnitUtils.buildNodePoolResources(controlPool, cpuQuotaResetAllocations)
                        ];
                        await orgUnitUtils.setSchedulingHierarchyResources(depmt_1, [proj_1], resources);
                        await orgUnitUtils.patchPoolResources(proj_2, targetPool, {
                            gpu: { ...noQuotaGpuAllocation, overQuotaWeight: weights.control },
                            cpu: {
                                ...cpuAllocation,
                                deserved: 0,
                                overQuotaWeight: weights.custom
                            },
                            memory: {
                                ...memoryAllocation,
                                deserved: 0,
                                overQuotaWeight: weights.alternate
                            }
                        });

                        [before, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(units, [
                            targetPool,
                            controlPool
                        ]);
                    });

                    await test.step('Disable CPU quota and verify CPU and memory are cleared', async () => {
                        const response = await nodePoolUtils.updateCapabilities(
                            targetPool,
                            method === 'PUT' ? gpuCapabilitiesWithCustomWeights : { cpuQuota: false },
                            method
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, gpuCapabilitiesWithCustomWeights);

                        const snapshots = await waitUtils.waitForSchedulingSnapshotsFromBaseline(
                            before,
                            (previous, current): boolean =>
                                orgUnitUtils.matchesCpuMemoryReset(previous, current)
                        );
                        for (const [index, snapshot] of snapshots.entries()) {
                            validateCpuMemoryReset(before[index], snapshot);
                        }
                    });

                    await test.step('Re-enable CPU quota and verify resources stay at defaults', async () => {
                        await nodePoolUtils.updateCapabilities(targetPool, { cpuQuota: true });
                        await validateNodePoolCapabilities(targetPool, allCapabilities);

                        const [snapshots] = await Promise.all([
                            waitUtils.waitForSchedulingSnapshotsFromBaseline(
                                before,
                                (previous, current): boolean =>
                                    orgUnitUtils.matchesCpuMemoryReset(previous, current)
                            ),
                            validateSchedulingUnchanged(controlBefore)
                        ]);
                        for (const [index, snapshot] of snapshots.entries()) {
                            validateCpuMemoryReset(before[index], snapshot);
                        }
                    });
                });
            }

            for (const {
                name,
                method,
                capabilities,
                allocation,
                quotaReset,
                templateId
            } of limitResetCases) {
                test(`Reset limits using ${method} ${name} (${templateId})`, async () => {
                    let before: SchedulingSnapshot[];
                    let controlBefore: SchedulingSnapshot[];

                    await test.step(`Prepare finite limits ${name} for ${method}`, async () => {
                        poolsToRestore.add(targetPool);
                        await nodePoolUtils.updateCapabilities(targetPool, allCapabilities);
                        await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, allocation);
                    });

                    if (quotaReset) {
                        await test.step('Reset org-unit quotas before disabling quota', async () => {
                            await orgUnitUtils.resetNodePoolResources(targetPool.nodePoolId, quotaReset);
                        });
                    }

                    await test.step(`Record API and CR allocations ${name}`, async () => {
                        await nodePoolUtils.updateCapabilities(targetPool, capabilities);
                        [before, controlBefore] = await Promise.all([
                            validateSchedulingResourcesForUnits(sharedUnits, [targetPool], allocation),
                            waitUtils.waitForSchedulingSnapshots(sharedUnits, [controlPool])
                        ]);
                    });

                    const requests = [{ method, limits: false }, ...limitToggles];
                    for (const { method: requestMethod, limits } of requests) {
                        const expected = { ...capabilities, limits };
                        const fields = requestMethod === 'PUT' ? expected : { limits };

                        await test.step(`${requestMethod} limits=${limits} ${name} and verify allocations`, async () => {
                            const response = await nodePoolUtils.updateCapabilities(
                                targetPool,
                                fields,
                                requestMethod
                            );
                            expect(response.response.statusCode).toBe(StatusCodes.OK);
                            await validateNodePoolCapabilities(targetPool, expected);

                            const snapshots = await waitUtils.waitForSchedulingSnapshotsFromBaseline(
                                before,
                                (previous, current): boolean =>
                                    orgUnitUtils.matchesLimitsReset(previous, current)
                            );
                            for (const [index, snapshot] of snapshots.entries()) {
                                validateLimitsReset(before[index], snapshot);
                            }
                        });
                    }

                    await test.step('Verify the control pool allocations are unchanged', async () => {
                        await validateSchedulingUnchanged(controlBefore);
                    });
                });
            }

            test('Reset limits after disabling CPU quota in a department with sibling projects (T6685961)', async () => {
                let resetUnits: SchedulingOrgUnit[];
                let controlBeforeReset: SchedulingSnapshot[];
                let beforeLimitsReset: SchedulingSnapshot[];

                await test.step('Prepare the hierarchy for the CPU quota and limits resets', async () => {
                    poolsToRestore.add(targetPool);
                    poolsToRestore.add(controlPool);
                    await nodePoolUtils.updateCapabilities(targetPool, allCapabilities);
                    await nodePoolUtils.updateCapabilities(controlPool, noQuotaCapabilities);
                    const resources = [
                        orgUnitUtils.buildNodePoolResources(targetPool, {
                            ...fullResources,
                            gpu: gpuAllocationWithCustomWeight
                        }),
                        orgUnitUtils.buildNodePoolResources(controlPool, {
                            gpu: {
                                deserved: 0,
                                limit: gpuLimit,
                                overQuotaWeight: weights.control
                            }
                        })
                    ];
                    await orgUnitUtils.patchResources(depmt_1, [
                        orgUnitUtils.buildNodePoolResources(targetPool, {
                            gpu: { ...parentGpuAllocation, overQuotaWeight: weights.custom },
                            cpu: { ...cpuAllocation, deserved: cpuLimit },
                            memory: { ...memoryAllocation, deserved: memoryLimit }
                        }),
                        resources[1]
                    ]);
                    await orgUnitUtils.patchResources(proj_1, resources);
                    const sibling = await orgUnitUtils.createSchedulingOrgUnit(
                        'project',
                        [
                            orgUnitUtils.buildNodePoolResources(targetPool, {
                                ...fullResources,
                                gpu: { ...smallGpuAllocation, overQuotaWeight: weights.alternate }
                            }),
                            resources[1]
                        ],
                        createdUnits,
                        { parentId: depmt_1.id }
                    );
                    resetUnits = [...sharedUnits, sibling];

                    controlBeforeReset = await waitUtils.waitForSchedulingSnapshots(resetUnits, [
                        controlPool
                    ]);
                });

                await test.step('Disable CPU quota and verify CPU and memory were reset', async () => {
                    const beforeCpuReset = await waitUtils.waitForSchedulingSnapshots(resetUnits, [
                        targetPool
                    ]);
                    const response = await nodePoolUtils.updateCapabilities(targetPool, {
                        cpuQuota: false
                    });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    await validateNodePoolCapabilities(targetPool, gpuCapabilitiesWithCustomWeights);
                    [beforeLimitsReset] = await Promise.all([
                        waitUtils.waitForSchedulingSnapshotsFromBaseline(
                            beforeCpuReset,
                            (previous, current): boolean =>
                                orgUnitUtils.matchesCpuMemoryReset(previous, current)
                        ),
                        validateSchedulingUnchanged(controlBeforeReset)
                    ]);
                    for (const [index, snapshot] of beforeLimitsReset.entries()) {
                        validateCpuMemoryReset(beforeCpuReset[index], snapshot);
                    }
                });

                await test.step('Disable limits and verify both pools after the reset', async () => {
                    const response = await nodePoolUtils.updateCapabilities(targetPool, {
                        limits: false
                    });
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    await validateNodePoolCapabilities(targetPool, {
                        ...gpuCapabilitiesWithCustomWeights,
                        limits: false
                    });

                    const [snapshots] = await Promise.all([
                        waitUtils.waitForSchedulingSnapshotsFromBaseline(
                            beforeLimitsReset,
                            (previous, current): boolean => orgUnitUtils.matchesLimitsReset(previous, current)
                        ),
                        validateSchedulingUnchanged(controlBeforeReset)
                    ]);
                    for (const [index, snapshot] of snapshots.entries()) {
                        validateLimitsReset(beforeLimitsReset[index], snapshot);
                    }
                });
            });

            for (const { method, templateId } of [
                { method: 'PATCH', templateId: 'T6685963' },
                { method: 'PUT', templateId: 'T6688733' }
            ] as const) {
                test(`Apply combined capability changes using ${method} after resetting quota blockers (${templateId})`, async () => {
                    const capabilities = capabilitiesWithoutCustomWeights;
                    let before: SchedulingSnapshot[];
                    let controlBefore: SchedulingSnapshot[];

                    await test.step('Prepare active quotas and record both pool allocations', async () => {
                        poolsToRestore.add(targetPool);
                        await nodePoolUtils.updateCapabilities(targetPool, capabilities);
                        await orgUnitUtils.setHierarchyPoolResources(
                            sharedHierarchy,
                            targetPool,
                            fullResources
                        );

                        [before, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(
                            sharedUnits,
                            [targetPool, controlPool]
                        );
                    });

                    const fields =
                        method === 'PUT'
                            ? { ...capabilities, quota: false, cpuQuota: false, limits: false }
                            : { quota: false, cpuQuota: false, limits: false };

                    await test.step('Reject the combined request while quota blocks it', async () => {
                        await expect(
                            nodePoolUtils.updateCapabilities(targetPool, fields, method)
                        ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                        await validateSchedulingUnchanged(before);
                    });

                    await test.step('Reset quotas while preserving limits', async () => {
                        const resetStatusCodes = await orgUnitUtils.resetNodePoolResources(
                            targetPool.nodePoolId,
                            ResourcesResetAction.QuotasToDefault
                        );
                        expect(resetStatusCodes).toEqual([StatusCodes.NO_CONTENT, StatusCodes.NO_CONTENT]);

                        const snapshots = await validateSchedulingResourcesForUnits(
                            sharedUnits,
                            [targetPool],
                            gpuLimitWithoutQuotaResources
                        );

                        for (const afterReset of snapshots) {
                            for (const resource of ['cpu', 'memory'] as const) {
                                expect(afterReset.api[resource]?.deserved ?? -1).toBe(-1);
                                expect(afterReset.api[resource]?.limit ?? -1).toBe(-1);
                                expect(afterReset.entry.resources[resource]).toMatchObject(
                                    unlimitedQuotaAndLimit
                                );
                                expect(afterReset.queue.resources[resource]).toMatchObject({
                                    quota: -1,
                                    limit: -1
                                });
                            }
                        }
                    });

                    await test.step('Retry the combined change and verify the reset', async () => {
                        const response = await nodePoolUtils.updateCapabilities(targetPool, fields, method);
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, {
                            ...capabilities,
                            ...fields
                        });

                        const [snapshots] = await Promise.all([
                            waitUtils.waitForSchedulingSnapshots(sharedUnits, [targetPool]),
                            validateSchedulingUnchanged(controlBefore)
                        ]);

                        for (const after of snapshots) {
                            expect(after.entry.resources.gpu).toMatchObject({
                                deserved: 0,
                                limit: unlimitedQuotaAndLimit.limit
                            });
                            expect(after.queue.resources.gpu).toMatchObject({
                                quota: 0,
                                limit: unlimitedQuotaAndLimit.limit
                            });

                            for (const resource of ['cpu', 'memory'] as const) {
                                expect(after.entry.resources[resource]).toEqual(unlimitedResource);
                                expect(after.queue.resources[resource]).toEqual(unlimitedQueueResource);
                            }
                        }
                    });
                });
            }

            for (const { method, disableTemplateId, enableTemplateId } of [
                { method: 'PATCH', disableTemplateId: 'T6685964', enableTemplateId: 'T6688734' },
                { method: 'PUT', disableTemplateId: 'T6688735', enableTemplateId: 'T6688736' }
            ] as const) {
                test(`Disable adjustable weights using ${method} with quota enabled (${disableTemplateId})`, async () => {
                    test.fail(
                        true,
                        'Known bug #6500: project Queue retains stale weight — https://github.com/dsx-ai-factory/run-ai/issues/6500'
                    );

                    let customWeightHierarchy: SchedulingHierarchyCreation;

                    await test.step('Create a second hierarchy with untouched custom weights', async () => {
                        poolsToRestore.add(targetPool);
                        await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilitiesWithCustomWeights);
                        customWeightHierarchy = await orgUnitUtils.createSchedulingHierarchy(
                            [
                                orgUnitUtils.buildNodePoolResources(targetPool, {
                                    gpu: gpuAllocationWithCustomWeight
                                }),
                                orgUnitUtils.buildNodePoolResources(controlPool, baselineResources)
                            ],
                            createdUnits
                        );
                    });

                    const weightedUnits = [...sharedUnits, ...customWeightHierarchy.units];
                    let before: SchedulingSnapshot[];
                    let controlBefore: SchedulingSnapshot[];

                    await test.step(`Set quota-derived shared weights and record the allocations for ${method}`, async () => {
                        await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, {
                            gpu: quotaWeightedGpuAllocation
                        });

                        [before, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(
                            weightedUnits,
                            [targetPool, controlPool]
                        );
                        expect(before.map(({ api }) => api.gpu.overQuotaWeight)).toEqual([
                            gpuQuota,
                            gpuQuota,
                            weights.custom,
                            weights.custom
                        ]);
                    });

                    await test.step(`Disable custom weights with ${method} and verify derived weights`, async () => {
                        const response = await nodePoolUtils.updateCapabilities(
                            targetPool,
                            method === 'PUT' ? gpuCapabilities : { adjustableWeights: false },
                            method
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, gpuCapabilities);

                        for (const unit of weightedUnits) {
                            await expect(
                                orgUnitUtils.patchPoolResources(unit, targetPool, {
                                    gpu: { deserved: gpuQuota, overQuotaWeight: weights.alternate }
                                })
                            ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                        }
                        await validateSchedulingUnchanged(controlBefore);
                        const disabled = await validateSchedulingResourcesForUnits(
                            weightedUnits,
                            [targetPool],
                            {
                                gpu: { overQuotaWeight: gpuQuota }
                            },
                            schedulingUpdateTimeout
                        );

                        for (const [index, after] of disabled.entries()) {
                            expect(after.api.gpu).toEqual({
                                ...before[index].api.gpu,
                                overQuotaWeight: gpuQuota
                            });
                            expect(after.api.rank).toBe(before[index].api.rank);
                        }
                    });
                });

                test(`Enable adjustable weights using ${method} with positive zero and unlimited quotas (${enableTemplateId})`, async () => {
                    test.fail(
                        true,
                        'Known bug #6041: enabling adjustableWeights does not initialize zero quota weights — https://github.com/dsx-ai-factory/run-ai/issues/6041'
                    );

                    const hierarchies = [sharedHierarchy];
                    let before: SchedulingSnapshot[];
                    let controlBefore: SchedulingSnapshot[];

                    await test.step('Prepare positive, zero and unlimited quotas with custom weights disabled', async () => {
                        poolsToRestore.add(targetPool);
                        await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                        await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, targetPool, {
                            gpu: gpuAllocation
                        });
                        for (const gpu of edgeGpuAllocations) {
                            const hierarchy = await orgUnitUtils.createSchedulingHierarchy(
                                [orgUnitUtils.buildNodePoolResources(targetPool, { gpu })],
                                createdUnits
                            );
                            hierarchies.push(hierarchy);
                        }
                        const units = hierarchies.flatMap((hierarchy) => hierarchy.units);
                        [before, controlBefore] = await waitUtils.waitForSchedulingSnapshotsByPool(units, [
                            targetPool,
                            controlPool
                        ]);
                    });

                    await test.step('Enable custom weights and verify initialized weights', async () => {
                        const response = await nodePoolUtils.updateCapabilities(
                            targetPool,
                            method === 'PUT' ? gpuCapabilitiesWithCustomWeights : { adjustableWeights: true },
                            method
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, gpuCapabilitiesWithCustomWeights);
                        await validateSchedulingUnchanged(controlBefore);
                        // #6041 has not yet defined the initialized weight for unlimited quota.
                        const weightSnapshots = before.filter(({ api }) => api.gpu.deserved !== -1);
                        const expected = weightSnapshots.map((snapshot) => {
                            const overQuotaWeight = Math.max(
                                snapshot.api.gpu.deserved,
                                minimumOverQuotaWeight
                            );
                            return merge({}, snapshot, {
                                capabilities: { adjustableWeights: true },
                                api: { gpu: { overQuotaWeight } },
                                entry: { resources: { gpu: { overQuotaWeight } } },
                                queue: { resources: { gpu: { overQuotaWeight } } }
                            });
                        });
                        const requests = hierarchies.flatMap((hierarchy) =>
                            hierarchy.units
                                .filter((unit) =>
                                    weightSnapshots.some(({ orgUnitId }) => orgUnitId === unit.id)
                                )
                                .map((unit) => ({ unit, pool: targetPool }))
                        );
                        await expect
                            .poll(() => orgUnitUtils.getNodePoolSchedulingSnapshots(requests), {
                                message: 'Verify initialized GPU weights after enabling adjustableWeights',
                                timeout: schedulingUpdateTimeout * 1000
                            })
                            .toEqual(expected);
                    });
                });
            }

            for (const { method, templateId } of [
                { method: 'PATCH', templateId: 'T6685965' },
                { method: 'PUT', templateId: 'T6688737' }
            ] as const) {
                test(`Enable adjustable weights using ${method} without GPU quota (${templateId})`, async () => {
                    const [sharedDepartmentCase, ...extraDepartmentCases] = departmentWeightCases;
                    const departments = [{ department: depmt_1, ...sharedDepartmentCase }];

                    await test.step('Prepare departments for quota removal', async () => {
                        poolsToRestore.add(targetPool);
                        await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);

                        for (const weightCase of extraDepartmentCases) {
                            const department = await orgUnitUtils.createSchedulingOrgUnit(
                                'department',
                                [orgUnitUtils.buildNodePoolResources(targetPool)],
                                createdUnits
                            );
                            departments.push({ department, ...weightCase });
                        }
                    });

                    const units = [...departments.map(({ department }) => department), proj_1];
                    let controlBefore: SchedulingSnapshot[];

                    await test.step('Set department quotas and record the control allocations', async () => {
                        await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                        await orgUnitUtils.patchPoolResources(proj_1, targetPool);

                        const departmentUpdates = await Promise.allSettled(
                            departments.map(({ department, initialQuota }) =>
                                orgUnitUtils.patchPoolResources(department, targetPool, {
                                    gpu: { deserved: initialQuota }
                                })
                            )
                        );

                        for (const update of departmentUpdates) {
                            if (update.status === 'rejected') {
                                throw update.reason;
                            }
                        }

                        await orgUnitUtils.patchPoolResources(proj_1, targetPool, {
                            gpu: { deserved: -1 }
                        });

                        controlBefore = await waitUtils.waitForSchedulingSnapshots(units, [controlPool]);
                    });

                    await test.step('Reset and disable quota', async () => {
                        await orgUnitUtils.resetNodePoolResources(
                            targetPool.nodePoolId,
                            ResourcesResetAction.QuotasToDefault
                        );
                        await nodePoolUtils.updateCapabilities(targetPool, { quota: false });
                    });

                    await test.step('Enable weights and verify the stored allocations', async () => {
                        const response = await nodePoolUtils.updateCapabilities(
                            targetPool,
                            method === 'PUT'
                                ? { ...gpuCapabilities, quota: false, adjustableWeights: true }
                                : { adjustableWeights: true },
                            method
                        );
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        await validateNodePoolCapabilities(targetPool, {
                            ...gpuCapabilities,
                            quota: false,
                            adjustableWeights: true
                        });

                        const [projectAfter] = await Promise.all([
                            waitUtils.waitForSchedulingSnapshot(proj_1, targetPool),
                            ...departments.map(({ department, expectedWeight }) =>
                                validateSchedulingResourcesForUnit(department, targetPool, {
                                    gpu: { deserved: 0, overQuotaWeight: expectedWeight }
                                })
                            ),
                            validateSchedulingUnchanged(controlBefore)
                        ]);
                        expect(projectAfter.api.gpu.deserved).toBe(0);
                    });
                });
            }
        });

        test.describe('Batch org-unit resource updates', () => {
            const batchCases = [
                {
                    kind: 'department',
                    title: 'Batch-patch department resources using per-pool capability validation (T6685969)'
                },
                {
                    kind: 'project',
                    title: 'Batch-patch project resources using per-pool capability validation (T6685970)'
                }
            ] as const;
            const createdUnits: SchedulingOrgUnit[] = [];

            orgUnitCleanupLists.push(createdUnits);

            test.beforeAll('Configure pools for batch resource updates', async () => {
                await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilities);
                await nodePoolUtils.updateCapabilities(controlPool, noQuotaCapabilities);
            });

            test.afterAll('Delete batch org units and restore shared pools', async () => {
                try {
                    await orgUnitUtils.cleanupSchedulingOrgUnits(createdUnits);
                } catch (error) {
                    logger.error('Failed to clean up batch org units', error);
                }

                const pools = [targetPool, controlPool];
                try {
                    await nodePoolUtils.updateCapabilitiesForPools(pools, allCapabilities);
                    await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, pools, baselineResources);
                } finally {
                    await waitUtils.waitForSchedulingSnapshots(sharedHierarchy.units, pools);
                }
            });

            for (const { kind, title } of batchCases) {
                test(title, async () => {
                    const resources = [
                        orgUnitUtils.buildNodePoolResources(targetPool, parentGpuResources),
                        orgUnitUtils.buildNodePoolResources(controlPool, parentGpuLimitResources)
                    ];
                    const targetUnit = kind === 'department' ? depmt_1 : proj_1;
                    let rejectedUnit: SchedulingOrgUnit;
                    let controlUnit: SchedulingOrgUnit;
                    let rejectedBefore: SchedulingSnapshot[];

                    await test.step(`Prepare ${kind} batch targets and record the rejected allocation`, async () => {
                        await orgUnitUtils.patchResources(depmt_1, resources);
                        const unitResources =
                            kind === 'department'
                                ? resources
                                : [targetPool, controlPool].map((pool) =>
                                      orgUnitUtils.buildNodePoolResources(pool)
                                  );
                        rejectedUnit = await orgUnitUtils.createSchedulingOrgUnit(
                            kind,
                            unitResources,
                            createdUnits,
                            {
                                parentId: depmt_1.id
                            }
                        );
                        controlUnit = await orgUnitUtils.createSchedulingOrgUnit(
                            kind,
                            unitResources,
                            createdUnits,
                            {
                                parentId: depmt_1.id
                            }
                        );
                        rejectedBefore = await waitUtils.waitForSchedulingSnapshots(
                            [rejectedUnit],
                            [targetPool, controlPool]
                        );
                    });

                    await test.step(`Submit the ${kind} batch and verify individual results`, async () => {
                        const request = {
                            patchRequests: [
                                {
                                    orgUnitId: targetUnit.id,
                                    nodePoolId: targetPool.nodePoolId,
                                    resources: { gpu: { deserved: gpuQuota } }
                                },
                                {
                                    orgUnitId: rejectedUnit.id,
                                    nodePoolId: controlPool.nodePoolId,
                                    resources: smallGpuQuotaResources
                                },
                                {
                                    orgUnitId: controlUnit.id,
                                    nodePoolId: controlPool.nodePoolId,
                                    resources: { gpu: controlGpuLimitWithoutQuota }
                                }
                            ]
                        };
                        const response =
                            kind === 'department'
                                ? await orgUnitUtils.batchPatchDepartmentNodePoolResources(request)
                                : await orgUnitUtils.batchPatchProjectNodePoolResources(request);
                        expect(response.response.statusCode).toBe(StatusCodes.OK);
                        expect(response.body.totalSuccessful).toBe(2);
                        expect(response.body.totalFailed).toBe(1);
                        expect(
                            response.body.succeeded.map((item) => [item.orgUnitId, item.nodePoolId]).sort()
                        ).toEqual(
                            [
                                [targetUnit.id, targetPool.nodePoolId],
                                [controlUnit.id, controlPool.nodePoolId]
                            ].sort()
                        );
                        expect(response.body.failed[0]).toMatchObject({
                            code: StatusCodes.BAD_REQUEST,
                            payload: {
                                orgUnitId: rejectedUnit.id,
                                nodePoolId: controlPool.nodePoolId
                            }
                        });
                        expect(response.body.failed[0].message.toLowerCase()).toContain('quota');
                    });

                    await test.step(`Verify ${kind} updates and preserve the rejected allocation`, async () => {
                        await Promise.all([
                            validateSchedulingResourcesForUnit(targetUnit, targetPool, {
                                gpu: { deserved: gpuQuota }
                            }),
                            validateSchedulingResourcesForUnit(controlUnit, controlPool, {
                                gpu: controlGpuLimitWithoutQuota
                            }),
                            validateSchedulingUnchanged(rejectedBefore)
                        ]);
                    });
                });
            }
        });

        test.describe('Scheduling capability permissions', () => {
            const proj2Name = objectGenerator.generateShortNameByPrefix('np-cap-proj', 5);
            const proj3Name = objectGenerator.generateShortNameByPrefix('np-cap-proj', 5);
            let departmentAdminToken: string;

            const createdUnits: SchedulingOrgUnit[] = [];
            orgUnitCleanupLists.push(createdUnits);
            const invalidControlResources = [smallGpuQuotaResources, { rank: 'High' }];
            const initialResources: Partial<ResourcesNullable>[] = [
                highRankGpuResources,
                {
                    gpu: { ...controlGpuLimitWithoutQuota, overQuotaWeight: weights.control },
                    rank: 'MediumLow'
                }
            ];

            const departmentAdminPermissions = [{ resource: ResourceType.Project, action: Action.Update }];

            let departmentAdminProjectUpdate: ResourcesNullable[];

            test.beforeAll('Create the D1 scoped Department Administrator', async () => {
                departmentAdminProjectUpdate = [
                    orgUnitUtils.buildNodePoolResources(targetPool, {
                        gpu: { ...smallGpuAllocation, overQuotaWeight: weights.updated },
                        rank: 'High'
                    }),
                    orgUnitUtils.buildNodePoolResources(controlPool, {
                        gpu: {
                            ...noQuotaGpuAllocation,
                            overQuotaWeight: weights.updatedControl
                        },
                        rank: 'MediumLow'
                    })
                ];

                const adminToken = flowRootState.users.system_administrator.accessToken;
                const email = objectGenerator.generateEmailByPrefixWithRandom('np-dept-admin-shared', 5);
                const user = await usersManager.createLocalUser(adminToken, email);
                departmentAdminUserIds.push(user.body.id);
                const rule = await authorizationUtils.createAccessRuleForUser(
                    adminToken,
                    user.body.username,
                    flowRootState.users.department_admin.role.id,
                    undefined,
                    depmt_1.id,
                    ScopeType.Department
                );
                departmentAdminRules.push(rule);
                const tokens = await authUtils.authenticateUser(user.body.username, user.body.tempPassword);
                departmentAdminToken = tokens.accessToken;
                await waitUtils.waitForUserPermissions(departmentAdminToken, departmentAdminPermissions);
            });

            test.afterAll('Delete the shared Department Administrator and access rule', async () => {
                try {
                    if (departmentAdminRules.length) {
                        const { body } = await authorizationUtils.batchDeleteAccessRules(
                            departmentAdminRules.map((rule) => String(rule.id))
                        );
                        remove(departmentAdminRules, (rule) => body.succeeded?.includes(String(rule.id)));
                        expect(body.failed ?? [], 'Access rule deletion failures').toEqual([]);
                    }
                } catch (error) {
                    logger.error('Failed to clean up department administrator access rule', error);
                }

                try {
                    await usersManager.cleanupUsers(departmentAdminUserIds);
                } catch (error) {
                    logger.error('Failed to clean up department administrator', error);
                }
            });

            test.beforeEach('Set shared department/project allocations for scoped-role tests', async () => {
                await nodePoolUtils.updateCapabilities(targetPool, gpuCapabilitiesWithCustomWeights);
                await nodePoolUtils.updateCapabilities(controlPool, noQuotaCapabilities);
                await orgUnitUtils.patchResources(depmt_1, [
                    orgUnitUtils.buildNodePoolResources(targetPool, parentGpuResources),
                    orgUnitUtils.buildNodePoolResources(controlPool, gpuLimitWithoutQuotaResources)
                ]);
                await orgUnitUtils.patchResources(proj_1, [
                    orgUnitUtils.buildNodePoolResources(targetPool, smallGpuResources),
                    orgUnitUtils.buildNodePoolResources(controlPool, noQuotaGpuResources)
                ]);
            });

            test.afterEach('Delete temporary scoped-role resources and restore shared pools', async () => {
                try {
                    if (createdRules.length) {
                        const { body } = await authorizationUtils.batchDeleteAccessRules(
                            createdRules.map((rule) => String(rule.id))
                        );
                        remove(createdRules, (rule) => body.succeeded?.includes(String(rule.id)));
                        expect(body.failed ?? [], 'Access rule deletion failures').toEqual([]);
                    }
                } catch (error) {
                    logger.error('Failed to clean up scoped-role access rules', error);
                }

                try {
                    await usersManager.cleanupUsers(createdUserIds);
                } catch (error) {
                    logger.error('Failed to clean up scoped-role users', error);
                }

                try {
                    await orgUnitUtils.cleanupSchedulingOrgUnits(createdUnits);
                } catch (error) {
                    logger.error('Failed to clean up temporary departments and projects', error);
                }

                try {
                    await authorizationUtils.cleanupRoles(createdRoleIds);
                } catch (error) {
                    logger.error('Failed to clean up scoped-role test roles', error);
                }

                const pools = [targetPool, controlPool];

                try {
                    await nodePoolUtils.updateCapabilitiesForPools(pools, allCapabilities);
                    await orgUnitUtils.setHierarchyPoolResources(sharedHierarchy, pools, baselineResources);
                } finally {
                    await waitUtils.waitForSchedulingSnapshots(sharedHierarchy.units, pools);
                }
            });

            test('Editor role - enforce per-pool capabilities on resource updates (T6685971)', async () => {
                const permissions = [ResourceType.Department, ResourceType.Project].map((resource) => ({
                    resource,
                    action: Action.Update
                }));
                const resources = [targetPool, controlPool].map((pool, index) =>
                    orgUnitUtils.buildNodePoolResources(pool, initialResources[index])
                );

                let token: string;

                await test.step('Create an editor scoped to the cluster', async () => {
                    const adminToken = flowRootState.users.system_administrator.accessToken;
                    const email = objectGenerator.generateEmailByPrefixWithRandom('np-editor-shared', 5);
                    const user = await usersManager.createLocalUser(adminToken, email);
                    createdUserIds.push(user.body.id);
                    const rule = await authorizationUtils.createAccessRuleForUser(
                        adminToken,
                        user.body.username,
                        flowRootState.users.editor.role.id,
                        undefined,
                        flowRootState.cluster.uuid,
                        ScopeType.Cluster
                    );
                    createdRules.push(rule);
                    const tokens = await authUtils.authenticateUser(
                        user.body.username,
                        user.body.tempPassword
                    );
                    token = tokens.accessToken;
                    await waitUtils.waitForUserPermissions(token, permissions);
                });

                await test.step('Update allocations as the scoped editor', async () => {
                    for (const unit of sharedUnits) {
                        await expect(
                            orgUnitUtils.patchResources(unit, resources, token)
                        ).resolves.toMatchObject({ response: { statusCode: StatusCodes.OK } });

                        await Promise.all(
                            [targetPool, controlPool].map((pool, index) =>
                                validateSchedulingResourcesForUnit(unit, pool, initialResources[index])
                            )
                        );
                    }
                });

                await test.step('Reject incompatible allocations as the scoped editor', async () => {
                    const before = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [
                        targetPool,
                        controlPool
                    ]);

                    for (const unit of sharedUnits) {
                        for (const invalid of invalidControlResources) {
                            await expect(
                                orgUnitUtils.patchResources(
                                    unit,
                                    [resources[0], merge({}, resources[1], invalid)],
                                    token
                                )
                            ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                            await validateSchedulingUnchanged(before);
                        }
                    }
                });
            });

            test('Department Administrator can write valid allocations within the authorized department (T6685972)', async () => {
                const resources = [targetPool, controlPool].map((pool, index) =>
                    orgUnitUtils.buildNodePoolResources(pool, initialResources[index])
                );

                let proj3Id: string;

                await test.step('Create a project within the authorized department', async () => {
                    const response = await orgUnitUtils.createSchedulingOrgUnit(
                        'project',
                        resources,
                        createdUnits,
                        { parentId: depmt_1.id, accessToken: departmentAdminToken, name: proj3Name }
                    );
                    proj3Id = response.id;
                    expect(response.statusCode).toBe(StatusCodes.CREATED);
                    expect((await orgUnitUtils.getProject(proj3Id)).parentId).toBe(depmt_1.id);

                    await Promise.all(
                        [targetPool, controlPool].map((pool, index) =>
                            validateSchedulingResourcesForUnit(response, pool, initialResources[index])
                        )
                    );
                });

                await test.step('Update allocations within the authorized department', async () => {
                    const project = { kind: 'project' as const, id: proj3Id, name: proj3Name };
                    await expect(
                        orgUnitUtils.patchResources(
                            project,
                            departmentAdminProjectUpdate,
                            departmentAdminToken
                        )
                    ).resolves.toMatchObject({
                        response: { statusCode: StatusCodes.OK }
                    });

                    await Promise.all(
                        [targetPool, controlPool].map((pool, index) =>
                            validateSchedulingResourcesForUnit(
                                project,
                                pool,
                                departmentAdminProjectUpdate[index]
                            )
                        )
                    );
                });

                await test.step('Reject incompatible allocations in the authorized department', async () => {
                    const project = { kind: 'project' as const, id: proj3Id, name: proj3Name };
                    const before = await waitUtils.waitForSchedulingSnapshots(
                        [project],
                        [targetPool, controlPool]
                    );

                    for (const invalid of invalidControlResources) {
                        await expect(
                            orgUnitUtils.patchResources(
                                project,
                                [
                                    departmentAdminProjectUpdate[0],
                                    merge({}, departmentAdminProjectUpdate[1], invalid)
                                ],
                                departmentAdminToken
                            )
                        ).rejects.toMatchObject({ statusCode: StatusCodes.BAD_REQUEST });
                        await validateSchedulingUnchanged(before);
                    }
                });
            });

            test.describe('Department Administrator out-of-scope protection', () => {
                let proj2Id: string;
                let outOfScopeUnits: SchedulingOrgUnit[];
                let inaccessibleBefore: SchedulingSnapshot[];
                let beforeCpuQuotaChange: SchedulingSnapshot[];

                test.beforeEach('Create out-of-scope allocations', async () => {
                    await test.step('Create the out-of-scope project and record its allocations', async () => {
                        const parentResources = [
                            orgUnitUtils.buildNodePoolResources(targetPool, parentGpuResources),
                            orgUnitUtils.buildNodePoolResources(controlPool, gpuLimitWithoutQuotaResources)
                        ];
                        const depmt_2 = await orgUnitUtils.createSchedulingOrgUnit(
                            'department',
                            parentResources,
                            createdUnits
                        );
                        const project = await orgUnitUtils.createSchedulingOrgUnit(
                            'project',
                            [targetPool, controlPool].map((pool) =>
                                orgUnitUtils.buildNodePoolResources(pool)
                            ),
                            createdUnits,
                            { parentId: depmt_2.id, name: proj2Name }
                        );
                        proj2Id = project.id;
                        outOfScopeUnits = [depmt_2, project];
                        expect((await orgUnitUtils.getProject(proj2Id)).parentId).toBe(depmt_2.id);

                        inaccessibleBefore = await waitUtils.waitForSchedulingSnapshots(
                            [project],
                            [targetPool, controlPool]
                        );
                    });
                });

                test('Department Administrator cannot update a project outside the authorized department (T6685973)', async () => {
                    await test.step('Reject updates outside the authorized department', async () => {
                        await expect(
                            orgUnitUtils.patchResources(
                                { kind: 'project', id: proj2Id },
                                departmentAdminProjectUpdate,
                                departmentAdminToken
                            )
                        ).rejects.toMatchObject({
                            statusCode: StatusCodes.FORBIDDEN
                        });
                        await validateSchedulingUnchanged(inaccessibleBefore);
                    });
                });

                test('Department Administrator cannot clear CPU quota outside its department (T6688738)', async () => {
                    test.fail(
                        true,
                        'Known bug #5758: CPU-quota reset ignores caller permissions — https://github.com/dsx-ai-factory/run-ai/issues/5758'
                    );

                    await test.step('Set out-of-scope CPU and memory allocations and grant node pool access', async () => {
                        await nodePoolUtils.updateCapabilities(targetPool, { cpuQuota: true });

                        for (const unit of outOfScopeUnits) {
                            await orgUnitUtils.patchPoolResources(unit, targetPool, fullResources);
                        }

                        beforeCpuQuotaChange = await validateSchedulingResourcesForUnits(
                            outOfScopeUnits,
                            [targetPool],
                            fullResources
                        );

                        const clusterId = flowRootState.cluster.uuid;
                        const adminToken = flowRootState.users.system_administrator.accessToken;
                        const grants = [
                            { resource: ResourceType.Nodepools, action: Action.Update },
                            { resource: ResourceType.NodepoolsMinimal, action: Action.Read }
                        ];
                        const availablePermissions = await authorizationUtils.getUserPermissions(adminToken);

                        for (const grant of grants) {
                            const permission = availablePermissions.find(
                                (item) => item.resourceType === grant.resource
                            );
                            if (!permission) {
                                throw new Error(`Permission for ${grant.resource} is unavailable`);
                            }

                            const role = await authorizationUtils.createCustomRole(
                                objectGenerator.generateShortNameByPrefix('scoped-role', 5),
                                'Scoped API test permissions',
                                [{ ...permission, actions: [...new Set([Action.Read, grant.action])] }]
                            );
                            createdRoleIds.push(role.id);
                            const rule = await authorizationUtils.createAccessRuleForUser(
                                adminToken,
                                departmentAdminRules[0].subjectId,
                                role.id,
                                undefined,
                                clusterId,
                                ScopeType.Cluster
                            );
                            createdRules.push(rule);
                        }

                        await waitUtils.waitForUserPermissions(departmentAdminToken, grants);
                        await waitUtils.waitForPermittedUpdateScopes(departmentAdminToken, [
                            { resourceType: ResourceType.Nodepools, scopes: { clusters: [clusterId] } },
                            { resourceType: ResourceType.Project, scopes: { departments: [depmt_1.id] } }
                        ]);
                    });

                    await test.step('Reject disabling CPU quota and preserve out-of-scope allocations', async () => {
                        await expect(
                            nodePoolUtils.updateCapabilities(
                                targetPool,
                                { cpuQuota: false },
                                'PATCH',
                                departmentAdminToken
                            )
                        ).rejects.toMatchObject({ statusCode: StatusCodes.FORBIDDEN });
                        await validateSchedulingUnchanged(beforeCpuQuotaChange);
                    });
                });
            });
        });

        for (const { method, templateId } of [
            { method: 'PATCH', templateId: 'T6685945' },
            { method: 'PUT', templateId: 'T6688741' }
        ] as const) {
            test(`Ignore supplied scheduling capabilities when the feature flag is disabled using ${method} (${templateId})`, async () => {
                await test.step('Enable editable capabilities for the initial baseline', async () => {
                    await clusterUtils.setClusterServiceEnvVar(flagName, { value: 'true' });
                });

                let defaultCapabilities: SchedulingCapabilities;
                let baseline: SchedulingSnapshot[];

                await test.step('Record tenant defaults and the original allocations', async () => {
                    const settings = await nodePoolUtils.getNodePoolSettings();
                    expect(settings.response.statusCode).toBe(StatusCodes.OK);
                    defaultCapabilities = nodePoolUtils.getExpectedDefaultNodePoolCapabilities(settings.body);
                    await nodePoolUtils.updateCapabilities(targetPool, defaultCapabilities);
                    baseline = await waitUtils.waitForSchedulingSnapshots(sharedUnits, [
                        targetPool,
                        controlPool
                    ]);
                });

                await test.step('Disable editable scheduling capabilities', async () => {
                    await clusterUtils.setClusterServiceEnvVar(flagName, { value: 'false' });
                });

                await test.step('Create a pool and verify the flags are ignored', async () => {
                    const pool = await nodePoolUtils.createSchedulingPool(
                        disabledCapabilities,
                        labelKey,
                        poolsToDelete
                    );
                    expect(pool.statusCode).toBe(StatusCodes.CREATED);
                    await validateNodePoolCapabilities(pool, defaultCapabilities);
                });

                await test.step('Verify updates leave capabilities and allocations unchanged', async () => {
                    const response = await nodePoolUtils.updateCapabilities(
                        targetPool,
                        method === 'PATCH' ? { ranks: false } : disabledCapabilities,
                        method
                    );
                    expect(response.response.statusCode).toBe(StatusCodes.OK);
                    await validateNodePoolCapabilities(targetPool, defaultCapabilities);
                    await validateSchedulingUnchanged(baseline);
                });
            });
        }
    });
});
