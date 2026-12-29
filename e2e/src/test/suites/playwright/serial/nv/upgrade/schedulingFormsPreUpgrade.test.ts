/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { NodepoolPhase, SchedulingCapabilities } from '../../../../../../modules/api/apis/clusterApi';
import { Resources, Units } from '../../../../../../modules/api/apis/orgUnitApi';
import {
    apiUtils,
    flowRootState,
    infoUtils,
    logger,
    nodePoolUtils,
    objectGenerator,
    orgUnitUtils,
    settings,
    tags
} from '../../../../../../modules/helpers';
import { shouldRunTests } from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import {
    LegacyOrgUnitSnapshot,
    LegacyPoolRole,
    LegacyPoolSnapshot,
    saveUpgradeSnapshot,
    SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH
} from './schedulingFormsUpgradeCommon';

shouldRunTests(settings.isUpgradesTests)(() => {
    test.describe(`Scheduling forms pre-upgrade seed ${tags.runOn.preUpgrade} ${tags.teams.loong} ${tags.resource.nodepools}`, () => {
        test('Seed legacy 3.0 node pools, departments, and projects and capture upgrade baseline', async () => {
            test.setTimeout(240_000);
            const preUpgradeControlPlaneVersion = await infoUtils.getControlPlaneVersion();
            logger.info(`Seeding legacy scheduling data on Control Plane ${preUpgradeControlPlaneVersion}`);

            const labelKey = '0.e2e.run.ai/scheduling-upgrade';
            const poolSpecs: Array<{
                role: LegacyPoolRole;
                prefix: string;
                capabilities?: Partial<SchedulingCapabilities>;
            }> = [
                {
                    role: 'finite-cpu-auto-weights',
                    prefix: 'upg-fin-cpu',
                    capabilities: {
                        quota: true,
                        ranks: true,
                        cpuQuota: true,
                        adjustableWeights: false
                    }
                },
                {
                    role: 'unlimited-limits-custom-weights',
                    prefix: 'upg-unlim',
                    capabilities: {
                        quota: true,
                        ranks: true,
                        cpuQuota: false,
                        adjustableWeights: true
                    }
                },
                {
                    role: 'zero-quota-non-default-rank',
                    prefix: 'upg-z-rank',
                    capabilities: {
                        quota: true,
                        ranks: true,
                        cpuQuota: false,
                        adjustableWeights: false
                    }
                },
                {
                    role: 'zero-quota-custom-weights',
                    prefix: 'upg-z-wgt',
                    capabilities: {
                        quota: true,
                        ranks: true,
                        cpuQuota: false,
                        adjustableWeights: true
                    }
                }
            ];

            const pools: LegacyPoolSnapshot[] = [];
            const poolByRole = new Map<LegacyPoolRole, LegacyPoolSnapshot>();

            await test.step('Enable CPU quota and Custom weights features on 3.0 Control Plane', async () => {
                await apiUtils.enableCpuQuotaFeature();
                await apiUtils.enableProjectOverQuotaFeature();
                logger.info(
                    'Enabled CpuResourcesQuota and ProjectManualOverQuota settings on 3.0 Control Plane'
                );
            });

            await test.step('Create legacy Node Pools on 3.0 Control Plane', async () => {
                for (const spec of poolSpecs) {
                    const name = objectGenerator.generateShortNameByPrefix(spec.prefix, 6);
                    let created: { body?: { id: string }; response: { statusCode?: number } };
                    try {
                        created = await nodePoolUtils.createClusterNodePoolWithRequest({
                            name,
                            clusterId: flowRootState.cluster.uuid,
                            labelKey,
                            labelValue: name,
                            schedulingCapabilities: spec.capabilities as SchedulingCapabilities
                        });
                    } catch {
                        logger.info(
                            `Falling back to legacy Node Pool create without schedulingCapabilities for ${name}`
                        );
                        created = await nodePoolUtils.createClusterNodePoolWithRequest({
                            name,
                            clusterId: flowRootState.cluster.uuid,
                            labelKey,
                            labelValue: name
                        });
                    }
                    expect(created.response.statusCode).toBe(StatusCodes.CREATED);
                    if (spec.capabilities) {
                        try {
                            await nodePoolUtils.updateCapabilities(
                                {
                                    nodePoolId: created.body.id,
                                    nodePoolName: name,
                                    labelKey,
                                    labelValue: name
                                },
                                spec.capabilities
                            );
                        } catch {
                            logger.info(
                                `Per-pool capability PATCH not supported on 3.0 for ${name}; using tenant defaults`
                            );
                        }
                    }
                    const pool = await nodePoolUtils.waitForClusterNodePoolPhase(created.body.id, [
                        NodepoolPhase.Empty,
                        NodepoolPhase.Ready
                    ]);
                    const snapshot: LegacyPoolSnapshot = {
                        role: spec.role,
                        id: pool.id,
                        name: pool.name,
                        labelKey: pool.labelKey,
                        labelValue: pool.labelValue,
                        description: pool.description ?? '',
                        capabilities: pool.schedulingCapabilities ?? {}
                    };
                    pools.push(snapshot);
                    poolByRole.set(spec.role, snapshot);
                    logger.info(
                        `Created legacy pool ${pool.name} (${pool.id}) [${spec.role}] capabilities=${JSON.stringify(snapshot.capabilities)}`
                    );
                }
            });

            const departments: LegacyOrgUnitSnapshot[] = [];
            const projects: LegacyOrgUnitSnapshot[] = [];

            const createLegacyPair = async (
                role: LegacyPoolRole,
                deptValues: {
                    gpu: { deserved: number; limit: number; overQuotaWeight?: number };
                    cpu?: { deserved: number };
                    memory?: { deserved: number; units: Units };
                    rank?: string;
                },
                projValues: {
                    gpu: { deserved: number; limit: number; overQuotaWeight?: number };
                    cpu?: { deserved: number };
                    memory?: { deserved: number; units: Units };
                    rank?: string;
                }
            ): Promise<void> => {
                const pool = poolByRole.get(role);
                expect(pool).toBeDefined();
                const scope = { nodePoolId: pool.id, nodePoolName: pool.name };

                const deptName = objectGenerator.generateShortNameByPrefix(`upg-dept-${role.slice(0, 6)}`, 6);
                const { body: dept, response: deptResp } = await orgUnitUtils.createDepartmentApi({
                    name: deptName,
                    clusterId: flowRootState.cluster.uuid,
                    resources: [
                        orgUnitUtils.buildNodePoolResources(
                            { nodePoolId: pool.id },
                            { gpu: { deserved: Math.max(deptValues.gpu.deserved, 0) } }
                        )
                    ]
                });
                expect(deptResp.statusCode).toBe(StatusCodes.CREATED);
                const { response: deptPatch } = await orgUnitUtils.patchPoolResources(
                    { kind: 'department', id: dept.id, name: dept.name },
                    scope,
                    deptValues
                );
                expect(deptPatch.statusCode).toBe(StatusCodes.OK);

                const projName = objectGenerator.generateShortNameByPrefix(`upg-proj-${role.slice(0, 6)}`, 6);
                const proj = await orgUnitUtils.createProject({
                    name: projName,
                    parentId: dept.id,
                    clusterId: dept.clusterId,
                    resources: [orgUnitUtils.buildNodePoolResources({ nodePoolId: pool.id })]
                });
                const { response: projPatch } = await orgUnitUtils.patchPoolResources(
                    { kind: 'project', id: proj.id, name: proj.name },
                    scope,
                    projValues
                );
                expect(projPatch.statusCode).toBe(StatusCodes.OK);

                const savedDept = await orgUnitUtils.getDepartment(dept.id);
                const savedProj = await orgUnitUtils.getProject(proj.id);
                const findResources = (rows: Resources[]): Resources | undefined =>
                    rows.find((entry) => entry.nodePool.id === pool.id);

                departments.push({
                    kind: 'department',
                    id: savedDept.id,
                    name: savedDept.name,
                    poolRole: role,
                    poolId: pool.id,
                    poolOrder: savedDept.resources.map((entry) => entry.nodePool.id),
                    poolResources: findResources(savedDept.resources)
                });
                projects.push({
                    kind: 'project',
                    id: savedProj.id,
                    name: savedProj.name,
                    parentId: savedDept.id,
                    poolRole: role,
                    poolId: pool.id,
                    poolOrder: savedProj.resources.map((entry) => entry.nodePool.id),
                    poolResources: findResources(savedProj.resources)
                });
                logger.info(
                    `Seeded ${role}: dept=${savedDept.name} (${savedDept.id}), proj=${savedProj.name} (${savedProj.id})`
                );
            };

            await test.step('Seed Departments and Projects across all legacy pool scenarios', async () => {
                // 1. Positive GPU quota + finite GPU limit + CPU/memory allocation
                await createLegacyPair(
                    'finite-cpu-auto-weights',
                    {
                        gpu: { deserved: 4, limit: 6 },
                        cpu: { deserved: 1000 },
                        memory: { deserved: 1024, units: Units.Mib },
                        rank: 'Medium'
                    },
                    {
                        gpu: { deserved: 2, limit: 4 },
                        cpu: { deserved: 500 },
                        memory: { deserved: 512, units: Units.Mib },
                        rank: 'Medium'
                    }
                );

                // 2. All GPU limits Unlimited + Custom weights + positive quota
                await createLegacyPair(
                    'unlimited-limits-custom-weights',
                    {
                        gpu: { deserved: 3, limit: -1, overQuotaWeight: 5 },
                        rank: 'Medium'
                    },
                    {
                        gpu: { deserved: 1, limit: -1, overQuotaWeight: 3 },
                        rank: 'Medium'
                    }
                );

                // 3. All GPU quotas 0 + non-default rank (must stay Guaranteed quota after upgrade)
                await createLegacyPair(
                    'zero-quota-non-default-rank',
                    {
                        gpu: { deserved: 0, limit: -1 },
                        rank: 'High'
                    },
                    {
                        gpu: { deserved: 0, limit: -1 },
                        rank: 'High'
                    }
                );

                // 4. All GPU quotas 0 + default rank + Custom weights (must stay Guaranteed quota after upgrade)
                await createLegacyPair(
                    'zero-quota-custom-weights',
                    {
                        gpu: { deserved: 0, limit: -1, overQuotaWeight: 7 },
                        rank: 'Medium'
                    },
                    {
                        gpu: { deserved: 0, limit: -1, overQuotaWeight: 4 },
                        rank: 'Medium'
                    }
                );
            });

            await test.step('Capture and write pre-upgrade baseline snapshot', () => {
                const snapshot = {
                    createdAt: new Date().toISOString(),
                    preUpgradeControlPlaneVersion,
                    clusterId: flowRootState.cluster.uuid,
                    clusterName: flowRootState.cluster.name,
                    pools,
                    departments,
                    projects
                };
                saveUpgradeSnapshot(snapshot);
                logger.info(`Saved upgrade baseline snapshot to ${SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH}`);
            });
        });
    });
});
