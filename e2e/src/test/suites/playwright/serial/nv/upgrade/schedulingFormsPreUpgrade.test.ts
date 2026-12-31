/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { NodepoolPhase } from '../../../../../../modules/api/apis/clusterApi';
import { Department, Project, Units } from '../../../../../../modules/api/apis/orgUnitApi';
import {
    flowRootState,
    infoUtils,
    logger,
    nodePoolUtils,
    objectGenerator,
    orgUnitUtils,
    settings,
    tags
} from '../../../../../../modules/helpers';
import { SchedulingPool } from '../../../../../../modules/helpers/models/orgUnitScheduling';
import { NodePoolResourceValues } from '../../../../../../modules/helpers/utils/OrgUnitUtils';
import { shouldRunTests } from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import {
    runCleanups,
    SchedulingFormResources
} from '../../../../../../modules/helpers/utils/testing/SchedulingFormsTestUtils';
import {
    allocationsByPool,
    LegacyOrgUnitSnapshot,
    LegacyPoolRole,
    LegacyPoolSnapshot,
    LegacySchedulingSettings,
    saveUpgradeSnapshot,
    SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH
} from './schedulingFormsUpgradeCommon';

const poolSpecs: { role: LegacyPoolRole; prefix: string; override?: LegacySchedulingSettings }[] = [
    {
        role: 'finite-cpu-auto-weights',
        prefix: 'upg-fin-cpu',
        override: { cpuQuota: true, adjustableWeights: false }
    },
    {
        role: 'unlimited-limits-custom-weights',
        prefix: 'upg-unlim',
        override: { cpuQuota: false, adjustableWeights: true }
    },
    {
        role: 'zero-quota-non-default-rank',
        prefix: 'upg-z-rank',
        override: { cpuQuota: false, adjustableWeights: false }
    },
    {
        role: 'zero-quota-custom-weights',
        prefix: 'upg-z-wgt',
        override: { cpuQuota: false, adjustableWeights: true }
    },
    { role: 'empty-legacy', prefix: 'upg-empty' }
];

shouldRunTests(settings.isUpgradesTests)(() => {
    test.describe(`Scheduling forms pre-upgrade seed ${tags.runOn.preUpgrade} ${tags.teams.loong} ${tags.resource.nodepools}`, () => {
        function snapshotOrgUnit(
            kind: LegacyOrgUnitSnapshot['kind'],
            unit: Department | Project,
            pool: LegacyPoolSnapshot
        ): LegacyOrgUnitSnapshot {
            return {
                kind,
                id: unit.id,
                name: unit.name,
                poolRole: pool.role,
                poolId: pool.id,
                defaultNodePools: unit.defaultNodePools ?? [],
                allocations: allocationsByPool(unit.resources)
            };
        }

        function legacyPoolValues(
            values: NodePoolResourceValues,
            settings: LegacySchedulingSettings
        ): NodePoolResourceValues {
            const gpu = { ...values.gpu };
            if (!settings.adjustableWeights) delete gpu.overQuotaWeight;
            return {
                gpu,
                rank: values.rank,
                ...(settings.cpuQuota ? { cpu: values.cpu, memory: values.memory } : {})
            };
        }

        test('Seed legacy 3.0 node pools, departments, and projects and capture upgrade baseline', async () => {
            test.setTimeout(240_000);
            const preUpgradeControlPlaneVersion = await infoUtils.getControlPlaneVersion();
            logger.info(`Seeding legacy scheduling data on Control Plane ${preUpgradeControlPlaneVersion}`);
            const labelKey = '0.e2e.run.ai/scheduling-upgrade';
            const resources = new SchedulingFormResources();
            const createdPools: SchedulingPool[] = [];
            const pools = new Map<LegacyPoolRole, LegacyPoolSnapshot>();
            const departments: LegacyOrgUnitSnapshot[] = [];
            const projects: LegacyOrgUnitSnapshot[] = [];

            const { body: nodePoolSettings } = await nodePoolUtils.getNodePoolSettings();
            const tenantSettings = {
                cpuQuota: nodePoolSettings.cpuResourcesQuota?.enabled,
                adjustableWeights: nodePoolSettings.projectManualOverQuota?.enabled
            };
            expect(typeof tenantSettings.cpuQuota, 'Legacy tenant CPU quota setting').toBe('boolean');
            expect(typeof tenantSettings.adjustableWeights, 'Legacy tenant adjustable weights setting').toBe(
                'boolean'
            );

            // The 3.0 release ignores capability fields on create and PATCH. Tenant settings apply to every pool.
            const tenantSettingsOnly = /^v?3\.0(?:\.|$)/.test(preUpgradeControlPlaneVersion);
            if (tenantSettingsOnly) {
                logger.info(`3.0 source uses tenant scheduling settings: ${JSON.stringify(tenantSettings)}`);
            }

            try {
                await test.step('Create legacy pools and verify effective scheduling settings', async () => {
                    for (const spec of poolSpecs) {
                        const name = objectGenerator.generateShortNameByPrefix(spec.prefix, 6);
                        const { body, response } = await nodePoolUtils.createClusterNodePoolWithRequest({
                            name,
                            clusterId: flowRootState.cluster.uuid,
                            labelKey,
                            labelValue: name
                        });
                        expect(response.statusCode).toBe(StatusCodes.CREATED);
                        const scope = { nodePoolId: body.id, nodePoolName: name };
                        createdPools.push(scope);
                        const expected = tenantSettingsOnly
                            ? tenantSettings
                            : spec.override ?? tenantSettings;
                        if (!tenantSettingsOnly) {
                            const updated = await nodePoolUtils.updateCapabilities(scope, {
                                quota: true,
                                ranks: true,
                                ...expected
                            });
                            expect(updated.response.statusCode).toBe(StatusCodes.OK);
                        }

                        const pool = await nodePoolUtils.waitForClusterNodePoolPhase(body.id, [
                            NodepoolPhase.Empty,
                            NodepoolPhase.Ready
                        ]);
                        const persisted = pool.schedulingCapabilities;
                        if (!tenantSettingsOnly) {
                            expect(persisted, `Persisted capability override for ${spec.role}`).toMatchObject(
                                expected
                            );
                        }
                        const effectiveSettings = {
                            cpuQuota: persisted?.cpuQuota ?? tenantSettings.cpuQuota,
                            adjustableWeights:
                                persisted?.adjustableWeights ?? tenantSettings.adjustableWeights
                        };
                        expect(effectiveSettings, `Effective scheduling settings for ${spec.role}`).toEqual(
                            expected
                        );
                        expect(persisted?.quota ?? true).toBe(true);
                        expect(persisted?.ranks ?? true).toBe(true);
                        pools.set(spec.role, {
                            role: spec.role,
                            id: pool.id,
                            name: pool.name,
                            labelKey: pool.labelKey,
                            labelValue: pool.labelValue,
                            description: pool.description ?? '',
                            effectiveSettings
                        });
                    }
                });

                const createLegacyPair = async (
                    role: LegacyPoolRole,
                    deptValues: NodePoolResourceValues,
                    projValues: NodePoolResourceValues,
                    priorities: LegacyPoolSnapshot[] = []
                ): Promise<void> => {
                    const pool = pools.get(role);
                    const scope = { nodePoolId: pool.id, nodePoolName: pool.name };
                    const allocationPools = priorities.length ? priorities : [pool];
                    const selectedPools = priorities.map(({ name }) => name);
                    const { body: department, response } = await orgUnitUtils.createDepartmentApi({
                        name: resources.newName('departments', `upg-dept-${role.slice(0, 6)}`),
                        clusterId: flowRootState.cluster.uuid,
                        resources: allocationPools.map(({ id }) =>
                            orgUnitUtils.buildNodePoolResources(
                                { nodePoolId: id },
                                {
                                    gpu: { deserved: id === pool.id ? deptValues.gpu.deserved : 0 }
                                }
                            )
                        )
                    });
                    expect(response.statusCode).toBe(StatusCodes.CREATED);
                    const departmentPatch = await orgUnitUtils.patchPoolResources(
                        { kind: 'department', id: department.id, name: department.name },
                        scope,
                        legacyPoolValues(deptValues, pool.effectiveSettings)
                    );
                    expect(departmentPatch.response.statusCode).toBe(StatusCodes.OK);

                    const project = await orgUnitUtils.createProject({
                        name: resources.newName('projects', `upg-proj-${role.slice(0, 6)}`),
                        parentId: department.id,
                        clusterId: department.clusterId,
                        defaultNodePools: selectedPools.length ? selectedPools : undefined,
                        resources: allocationPools.map(({ id }) =>
                            orgUnitUtils.buildNodePoolResources({ nodePoolId: id })
                        )
                    });
                    const projectPatch = await orgUnitUtils.patchPoolResources(
                        { kind: 'project', id: project.id, name: project.name },
                        scope,
                        legacyPoolValues(projValues, pool.effectiveSettings)
                    );
                    expect(projectPatch.response.statusCode).toBe(StatusCodes.OK);

                    const [savedDepartment, savedProject] = await Promise.all([
                        orgUnitUtils.getDepartment(department.id),
                        orgUnitUtils.getProject(project.id)
                    ]);
                    if (selectedPools.length) {
                        expect(selectedPools).toEqual([...selectedPools].sort().reverse());
                        expect(savedProject.defaultNodePools).toEqual(selectedPools);
                    }
                    for (const [saved, requested] of [
                        [savedDepartment, deptValues],
                        [savedProject, projValues]
                    ] as const) {
                        const allocation = allocationsByPool(saved.resources)[pool.id];
                        const expected = legacyPoolValues(requested, pool.effectiveSettings);
                        expect(allocation).toMatchObject({
                            gpu: expected.gpu,
                            rank: expected.rank,
                            ...(expected.cpu && { cpu: expected.cpu }),
                            ...(expected.memory && { memory: expected.memory })
                        });
                    }
                    departments.push(snapshotOrgUnit('department', savedDepartment, pool));
                    projects.push(snapshotOrgUnit('project', savedProject, pool));
                };

                await test.step('Seed legacy allocations and a Project with non-alphabetical pool priority', async () => {
                    await createLegacyPair(
                        'finite-cpu-auto-weights',
                        {
                            gpu: { deserved: 4, limit: 6 },
                            rank: 'Medium',
                            cpu: { deserved: 1000 },
                            memory: { deserved: 1024, units: Units.Mib }
                        },
                        {
                            gpu: { deserved: 2, limit: 4 },
                            rank: 'Medium',
                            cpu: { deserved: 500 },
                            memory: { deserved: 512, units: Units.Mib }
                        },
                        [pools.get('unlimited-limits-custom-weights'), pools.get('finite-cpu-auto-weights')]
                    );
                    await createLegacyPair(
                        'unlimited-limits-custom-weights',
                        { gpu: { deserved: 3, limit: -1, overQuotaWeight: 5 }, rank: 'Medium' },
                        { gpu: { deserved: 1, limit: -1, overQuotaWeight: 3 }, rank: 'Medium' }
                    );
                    await createLegacyPair(
                        'zero-quota-non-default-rank',
                        { gpu: { deserved: 0, limit: -1 }, rank: 'High' },
                        { gpu: { deserved: 0, limit: -1 }, rank: 'High' }
                    );
                    await createLegacyPair(
                        'zero-quota-custom-weights',
                        { gpu: { deserved: 0, limit: -1, overQuotaWeight: 7 }, rank: 'Medium' },
                        { gpu: { deserved: 0, limit: -1, overQuotaWeight: 4 }, rank: 'Medium' }
                    );
                });

                saveUpgradeSnapshot({
                    schemaVersion: 2,
                    createdAt: new Date().toISOString(),
                    preUpgradeControlPlaneVersion,
                    clusterId: flowRootState.cluster.uuid,
                    clusterName: flowRootState.cluster.name,
                    pools: [...pools.values()],
                    departments,
                    projects
                });
                logger.info(`Saved upgrade baseline snapshot to ${SCHEDULING_FORMS_UPGRADE_SNAPSHOT_PATH}`);
            } catch (error) {
                const cleanupErrors = await runCleanups([
                    (): Promise<void> => resources.cleanup(),
                    ...createdPools.map(
                        ({ nodePoolId, nodePoolName }) =>
                            async (): Promise<void> =>
                                nodePoolUtils.deleteNodePoolByIdWithWait(nodePoolId, nodePoolName)
                    )
                ]);
                if (cleanupErrors.length)
                    logger.error(`Legacy seed cleanup failed: ${cleanupErrors.join(', ')}`);
                throw error;
            }
        });
    });
});
