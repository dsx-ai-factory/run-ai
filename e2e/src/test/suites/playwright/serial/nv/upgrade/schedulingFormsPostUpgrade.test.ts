/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, Page, test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { Nodepool } from '../../../../../../modules/api/apis/clusterApi';
import { Department, Project } from '../../../../../../modules/api/apis/orgUnitApi';
import {
    config,
    flowRootState,
    infoUtils,
    logger,
    nodePoolUtils,
    orgUnitUtils,
    settings,
    tags,
    Utils
} from '../../../../../../modules/helpers';
import {
    shouldRunTests,
    supportedFrom,
    SupportedVersions
} from '../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import {
    entityRow,
    NODE_POOLS_API,
    NodePoolDiscoveryFixture,
    rejectSchedulingWrites,
    runCleanups,
    SchedulingFormResources,
    schedulingModeCapabilities,
    waitForPost
} from '../../../../../../modules/helpers/utils/testing/SchedulingFormsTestUtils';
import { AuthPage } from '../../../../../../modules/ui/runaiV2/pages/AuthPage';
import { BrowserEngine } from '../../../../../../modules/ui/runaiV2/pages/BrowserEngine';
import { NodePoolPage } from '../../../../../../modules/ui/runaiV2/pages/NodePoolPage';
import { GPU_ALLOCATION_STEP, OrgUnitsForm } from '../../../../../../modules/ui/runaiV2/pages/OrgUnitsForm';
import {
    allocationsByPool,
    LegacyOrgUnitSnapshot,
    LegacyPoolRole,
    LegacyPoolSnapshot,
    loadUpgradeSnapshot,
    SchedulingFormsUpgradeSnapshot
} from './schedulingFormsUpgradeCommon';

test.use({ testIdAttribute: 'aid' });

shouldRunTests(settings.isUpgradesTests)(() => {
    supportedFrom(SupportedVersions.V3_1)(() => {
        test.describe(`Scheduling forms post-upgrade validation ${tags.runOn.postUpgrade} ${tags.teams.loong} ${tags.tool.ui} ${tags.resource.nodepools}`, () => {
            let browser: BrowserEngine;
            let page: Page;
            let snapshot: SchedulingFormsUpgradeSnapshot;

            test.beforeAll(async () => {
                const saved = loadUpgradeSnapshot();
                expect(saved.clusterId, 'Upgrade snapshot belongs to the connected cluster').toBe(
                    flowRootState.cluster.uuid
                );
                snapshot = saved;
                const postVersion = await infoUtils.getControlPlaneVersion();
                logger.info(
                    `Running post-upgrade verification (pre=${snapshot.preUpgradeControlPlaneVersion} -> post=${postVersion})`
                );
            });

            test.beforeEach('Sign in as system administrator', async () => {
                browser = new BrowserEngine();
                page = await browser.start();
                const admin = flowRootState.users.system_administrator;
                await new AuthPage(page).signIn(admin.email, admin.password);
            });

            test.afterEach('Archive browser recording', async ({}, testInfo) => {
                if (browser?.currentPage) {
                    await browser.stopAndArchive(testInfo, 'scheduling-forms-post-upgrade');
                }
            });

            function legacyPool(role: LegacyPoolRole): LegacyPoolSnapshot {
                const pool = snapshot.pools.find((entry) => entry.role === role);
                expect(pool, `Snapshot pool ${role}`).toBeDefined();
                return pool;
            }

            function legacyPair(role: LegacyPoolRole): [LegacyOrgUnitSnapshot, LegacyOrgUnitSnapshot] {
                const department = snapshot.departments.find((entry) => entry.poolRole === role);
                const project = snapshot.projects.find((entry) => entry.poolRole === role);
                expect(department, `Snapshot department for ${role}`).toBeDefined();
                expect(project, `Snapshot project for ${role}`).toBeDefined();
                return [department, project];
            }

            function editKind(unit: LegacyOrgUnitSnapshot): 'departments' | 'projects' {
                return unit.kind === 'department' ? 'departments' : 'projects';
            }

            async function readUnit(unit: LegacyOrgUnitSnapshot): Promise<Department | Project> {
                return unit.kind === 'department'
                    ? orgUnitUtils.getDepartment(unit.id)
                    : orgUnitUtils.getProject(unit.id);
            }

            async function openGpuAllocation(
                form: OrgUnitsForm,
                unit: LegacyOrgUnitSnapshot,
                poolName: string
            ): Promise<void> {
                await form.openEditStep(
                    editKind(unit),
                    { id: unit.id, clusterId: snapshot.clusterId },
                    GPU_ALLOCATION_STEP
                );
                await form.selectSchedulingPool(poolName);
            }

            async function expectGpuAllocation(
                unit: { name: string },
                field: 'Guaranteed GPUs' | 'Max GPU allocation',
                value: number | 'Unlimited'
            ): Promise<void> {
                await expect(
                    entityRow(page, unit.name).getByRole('button', {
                        name: `${field} for ${unit.name}: ${value}`,
                        exact: true
                    })
                ).toBeVisible();
            }

            async function expectProjectPriority(project: LegacyOrgUnitSnapshot): Promise<void> {
                expect((await orgUnitUtils.getProject(project.id)).defaultNodePools ?? []).toEqual(
                    project.defaultNodePools
                );
                for (const [index, name] of project.defaultNodePools.entries()) {
                    await expect(page.getByTestId(`node-pools-priority-list-item-number-${name}`)).toHaveText(
                        String(index + 1)
                    );
                }
            }

            test('Verify legacy node pool scheduling capabilities are preserved on upgrade (T6736354)', async () => {
                test.setTimeout(240_000);
                const nodePools = new NodePoolPage(page);
                const form = new OrgUnitsForm(page);

                for (const pool of snapshot.pools) {
                    await test.step(`Verify legacy pool ${pool.name} stays Guaranteed quota`, async () => {
                        const { body } = await nodePoolUtils.getNodePoolById(pool.id);
                        expect(body.schedulingCapabilities).toMatchObject({
                            quota: true,
                            ranks: true,
                            limits: true,
                            ...pool.effectiveSettings
                        });

                        await nodePools.openSchedulingStep(pool.name);
                        await expect(nodePools.schedulingMode('guaranteed')).toBeChecked();
                        await expect(nodePools.schedulingMode('proportional')).toBeDisabled();
                        await expect(nodePools.schedulingMode('ranked')).toBeDisabled();

                        const advanced = await nodePools.openAdvancedSchedulingSettings();
                        await expect(advanced.getByTestId('max-allocation-toggle')).toBeChecked();
                        await expect(advanced.getByTestId('cpu-quota-toggle')).toBeChecked({
                            checked: pool.effectiveSettings.cpuQuota
                        });
                        await expect(
                            advanced.getByRole('radio', {
                                name: pool.effectiveSettings.adjustableWeights ? /^Custom\b/ : /^Automatic\b/
                            })
                        ).toBeChecked();
                        await page.getByTestId('scheduling-close').click();
                    });
                }

                await test.step('Compare allocations by pool ID and saved priority with the pre-upgrade baseline', async () => {
                    for (const unit of [...snapshot.departments, ...snapshot.projects]) {
                        const live = await readUnit(unit);
                        expect(allocationsByPool(live.resources), unit.name).toEqual(unit.allocations);
                        expect(live.defaultNodePools ?? [], unit.name).toEqual(unit.defaultNodePools);
                    }
                });

                await test.step('Reopen legacy Department and Project forms and verify GPU values and priority', async () => {
                    const { name } = legacyPool('finite-cpu-auto-weights');
                    const [department, project] = legacyPair('finite-cpu-auto-weights');
                    for (const unit of [department, project]) {
                        const gpu = unit.allocations[unit.poolId].gpu;
                        await openGpuAllocation(form, unit, name);
                        await expectGpuAllocation(unit, 'Guaranteed GPUs', gpu.deserved);
                        await expectGpuAllocation(
                            unit,
                            'Max GPU allocation',
                            gpu.limit === -1 ? 'Unlimited' : gpu.limit
                        );
                    }
                    await expectProjectPriority(project);
                });

                await test.step('Create a new pool on the upgraded cluster and verify the Proportional default', async () => {
                    const fixture = new NodePoolDiscoveryFixture();
                    try {
                        await fixture.mockSelectorOptions(page);
                        await page.goto(new URL('/node-pools', config.tenantUrl).href);
                        await page.locator(nodePools.addNewNodePoolBtn).waitFor({ state: 'visible' });
                        await nodePools.openCreateNodePoolForm(
                            {
                                name: fixture.name,
                                labelKey: fixture.key,
                                labelValue: fixture.name
                            },
                            snapshot.clusterName
                        );
                        const [created] = await Promise.all([
                            waitForPost(page, NODE_POOLS_API),
                            page.locator(nodePools.createNodePoolCloseBtn).click()
                        ]);
                        expect(created.status()).toBe(StatusCodes.CREATED);
                        const pool: Nodepool = await created.json();
                        await expect(page).toHaveURL((url) => url.pathname === '/node-pools');
                        const { body } = await nodePoolUtils.getNodePoolById(pool.id);
                        expect(body.schedulingCapabilities).toMatchObject({
                            ...schedulingModeCapabilities.proportional
                        });
                        await nodePools.openSchedulingStep(pool.name);
                        await expect(nodePools.schedulingMode('proportional')).toBeChecked();
                    } finally {
                        try {
                            await page.unrouteAll({ behavior: 'ignoreErrors' });
                        } finally {
                            await fixture.cleanup();
                        }
                    }
                });
            });

            test('Verify legacy values are preserved and editable after upgrade (T6736355)', async () => {
                test.setTimeout(360_000);
                const nodePools = new NodePoolPage(page);
                const form = new OrgUnitsForm(page);
                const finitePool = legacyPool('finite-cpu-auto-weights');
                const [department, project] = legacyPair('finite-cpu-auto-weights');
                const { body: originalPool } = await nodePoolUtils.getNodePoolById(finitePool.id);

                async function saveGpuValue(
                    unit: LegacyOrgUnitSnapshot,
                    poolName: string,
                    field: 'Guaranteed GPUs' | 'Max GPU allocation',
                    value: number | 'Unlimited'
                ): Promise<void> {
                    const key = field === 'Guaranteed GPUs' ? 'deserved' : 'limit';
                    await openGpuAllocation(form, unit, poolName);
                    await form.editGpuAllocation(unit.name, field, value === 'Unlimited' ? '' : value);
                    expect((await form.savePoolGpuAllocation(editKind(unit))).ok()).toBe(true);
                    await expect
                        .poll(
                            async () =>
                                allocationsByPool((await readUnit(unit)).resources)[unit.poolId].gpu[key]
                        )
                        .toBe(value === 'Unlimited' ? -1 : value);
                    await openGpuAllocation(form, unit, poolName);
                    await expectGpuAllocation(unit, field, value);
                }

                await test.step('Leave unchanged Node Pool, Department, and Project forms without sending writes', async () => {
                    const writes = await rejectSchedulingWrites(page);
                    try {
                        await nodePools.openSchedulingStep(finitePool.name);
                        await expect(nodePools.schedulingMode('guaranteed')).toBeChecked();
                        await expect(entityRow(page, department.name)).toBeVisible();
                        await page.getByTestId('scheduling-close').click();
                        await expect(page).toHaveURL((url) => url.pathname === '/node-pools');

                        for (const unit of [department, project]) {
                            await openGpuAllocation(form, unit, finitePool.name);
                            const save = page.getByTestId(
                                unit.kind === 'department' ? 'save-gpu-allocation' : 'save-projects'
                            );
                            if (await save.isEnabled()) {
                                await save.click();
                            } else {
                                await page.getByTestId('wizard-close-btn').click();
                            }
                        }
                        expect(writes).toEqual([]);
                    } finally {
                        await page.unrouteAll({ behavior: 'ignoreErrors' });
                    }

                    expect(
                        (await nodePoolUtils.getNodePoolById(finitePool.id)).body.schedulingCapabilities
                    ).toEqual(originalPool.schedulingCapabilities);
                    for (const unit of [department, project]) {
                        const live = await readUnit(unit);
                        expect(allocationsByPool(live.resources)).toEqual(unit.allocations);
                        expect(live.defaultNodePools ?? []).toEqual(unit.defaultNodePools);
                    }
                });

                await test.step('Edit and restore legacy Node Pool Description', async () => {
                    const previous = originalPool.description ?? '';
                    const description = page.getByRole('textbox', { name: 'Description', exact: true });
                    const updated = `Post-upgrade description for ${finitePool.name}`;
                    for (const [before, after] of [
                        [previous, updated],
                        [updated, previous]
                    ]) {
                        await nodePools.openWizardEditStep(finitePool.name, 'Description', 'identity');
                        await expect(description).toHaveValue(before);
                        await description.fill(after);
                        await page.getByTestId('identity-save-continue').click();
                        await expect(page.getByTestId('wizard-step-item-scheduling')).toHaveAttribute(
                            'aria-current',
                            'step'
                        );
                        await expect
                            .poll(
                                async () =>
                                    (await nodePoolUtils.getNodePoolById(finitePool.id)).body.description ??
                                    ''
                            )
                            .toBe(after);
                    }
                });

                await test.step('Edit and restore legacy GPU allocations and verify Project priority after reopening', async () => {
                    for (const unit of [department, project]) {
                        const previous = unit.allocations[unit.poolId].gpu.deserved;
                        await saveGpuValue(unit, finitePool.name, 'Guaranteed GPUs', previous + 1);
                        if (unit.kind === 'project') await expectProjectPriority(unit);
                        await saveGpuValue(unit, finitePool.name, 'Guaranteed GPUs', previous);
                    }
                });

                await test.step('Set the first finite Department and Project GPU limits, then restore Unlimited', async () => {
                    const pool = legacyPool('unlimited-limits-custom-weights');
                    const [unlimitedDept, unlimitedProj] = legacyPair(pool.role);
                    for (const unit of [unlimitedDept, unlimitedProj]) {
                        await openGpuAllocation(form, unit, pool.name);
                        await expectGpuAllocation(unit, 'Max GPU allocation', 'Unlimited');
                    }
                    try {
                        await saveGpuValue(unlimitedDept, pool.name, 'Max GPU allocation', 5);
                        await saveGpuValue(unlimitedProj, pool.name, 'Max GPU allocation', 4);
                    } finally {
                        const errors = await runCleanups(
                            [unlimitedProj, unlimitedDept].map((unit) => async (): Promise<void> => {
                                if (
                                    allocationsByPool((await readUnit(unit)).resources)[pool.id].gpu.limit !==
                                    -1
                                ) {
                                    await saveGpuValue(unit, pool.name, 'Max GPU allocation', 'Unlimited');
                                }
                            })
                        );
                        expect(errors, 'Restore legacy Unlimited limits').toEqual([]);
                    }
                });

                await test.step('Save the first positive quota and a rank change for a legacy zero-quota Department', async () => {
                    const pool = legacyPool('zero-quota-non-default-rank');
                    const [zeroQuota] = legacyPair(pool.role);
                    const before = zeroQuota.allocations[pool.id];
                    await nodePools.openSchedulingStep(pool.name);
                    await nodePools.expandSchedulingRanks();
                    await expectGpuAllocation(zeroQuota, 'Guaranteed GPUs', 0);
                    await nodePools.editGuaranteedGpuDraft(zeroQuota.name, 1);
                    await nodePools.moveDepartmentsToRank([zeroQuota.name], 'Low');
                    await nodePools.saveSchedulingAndClose();
                    await expect
                        .poll(async () => allocationsByPool((await readUnit(zeroQuota)).resources)[pool.id])
                        .toMatchObject({ gpu: { deserved: 1 }, rank: 'Low' });
                    await nodePools.openSchedulingStep(pool.name);
                    await nodePools.expandSchedulingRanks();
                    await expectGpuAllocation(zeroQuota, 'Guaranteed GPUs', 1);
                    await nodePools.editGuaranteedGpuDraft(zeroQuota.name, before.gpu.deserved);
                    await nodePools.moveDepartmentsToRank([zeroQuota.name], before.rank);
                    await nodePools.saveSchedulingAndClose();
                    await expect
                        .poll(async () => allocationsByPool((await readUnit(zeroQuota)).resources)[pool.id])
                        .toMatchObject({ gpu: { deserved: before.gpu.deserved }, rank: before.rank });
                });

                await test.step('Save the first allocation on the legacy pool created without allocations', async () => {
                    const pool = legacyPool('empty-legacy');
                    const [departments, projects] = await Promise.all([
                        orgUnitUtils.getDepartments(undefined, { allPages: true }),
                        orgUnitUtils.getProjectsByClusterId(snapshot.clusterId, undefined, { allPages: true })
                    ]);
                    const existing = [...departments, ...projects].flatMap(({ resources }) =>
                        (resources ?? []).filter(
                            ({ nodePool, gpu }) => nodePool.id === pool.id && gpu?.deserved
                        )
                    );
                    expect(existing).toEqual([]);

                    const fixtures = new SchedulingFormResources();
                    try {
                        const created = await fixtures.createDepartment(pool.id);
                        await nodePools.openSchedulingStep(pool.name);
                        await expect(nodePools.schedulingMode('guaranteed')).toBeChecked();
                        await nodePools.expandSchedulingRanks();
                        await nodePools.editGuaranteedGpuDraft(created.name, 1);
                        await nodePools.saveSchedulingAndClose();
                        await expect
                            .poll(
                                async () =>
                                    allocationsByPool(
                                        (await orgUnitUtils.getDepartment(created.id)).resources
                                    )[pool.id]?.gpu.deserved
                            )
                            .toBe(1);
                        await nodePools.openSchedulingStep(pool.name);
                        await nodePools.expandSchedulingRanks();
                        await expectGpuAllocation(created, 'Guaranteed GPUs', 1);
                    } finally {
                        await fixtures.cleanup();
                    }
                });
            });
        });

        test.describe(`Scheduling forms post-upgrade cleanup ${tags.runOn.postUpgrade} ${tags.teams.loong} ${tags.tool.ui} ${tags.resource.nodepools}`, () => {
            test('Clean up seeded upgrade resources', async () => {
                if (process.env.KEEP_UPGRADE_RESOURCES === 'true') return;
                const snapshot = loadUpgradeSnapshot();
                expect(snapshot.clusterId, 'Upgrade snapshot belongs to the connected cluster').toBe(
                    flowRootState.cluster.uuid
                );
                const errors = await runCleanups([
                    ...snapshot.projects.map(
                        (project) => (): Promise<void> =>
                            orgUnitUtils.cleanupSchedulingProject({
                                kind: 'project',
                                id: project.id,
                                name: project.name,
                                namespace: Utils.namespaceFromProjectName(project.name)
                            })
                    ),
                    ...snapshot.departments.map(
                        (department) => (): Promise<void> =>
                            orgUnitUtils.cleanupSchedulingDepartment({
                                kind: 'department',
                                id: department.id,
                                name: department.name
                            })
                    ),
                    ...snapshot.pools.map(
                        (pool) => (): Promise<void> =>
                            nodePoolUtils.deleteNodePoolByIdWithWait(pool.id, pool.name)
                    )
                ]);
                expect(errors, 'Post-upgrade resource cleanup failed').toEqual([]);
            });
        });
    });
});
