/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, Page, test } from '@playwright/test';
import {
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
    rejectSchedulingWrites,
    runCleanups
} from '../../../../../../modules/helpers/utils/testing/SchedulingFormsTestUtils';
import { AuthPage } from '../../../../../../modules/ui/runaiV2/pages/AuthPage';
import { BrowserEngine } from '../../../../../../modules/ui/runaiV2/pages/BrowserEngine';
import { NodePoolPage } from '../../../../../../modules/ui/runaiV2/pages/NodePoolPage';
import { OrgUnitsForm } from '../../../../../../modules/ui/runaiV2/pages/OrgUnitsForm';
import { loadUpgradeSnapshot, SchedulingFormsUpgradeSnapshot } from './schedulingFormsUpgradeCommon';

test.use({ testIdAttribute: 'aid' });

shouldRunTests(settings.isUpgradesTests)(() => {
    supportedFrom(SupportedVersions.V3_1)(() => {
        test.describe(`Scheduling forms post-upgrade validation ${tags.runOn.postUpgrade} ${tags.teams.loong} ${tags.tool.ui} ${tags.resource.nodepools}`, () => {
            let browser: BrowserEngine;
            let page: Page;
            let snapshot: SchedulingFormsUpgradeSnapshot;

            test.beforeAll(async () => {
                snapshot = loadUpgradeSnapshot();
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
                if (browser.currentPage) {
                    await browser.stopAndArchive(testInfo, 'scheduling-forms-post-upgrade');
                }
            });

            test.afterAll('Clean up seeded upgrade resources', async () => {
                if (!snapshot || process.env.KEEP_UPGRADE_RESOURCES === 'true') return;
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

            test('Verify legacy node pool scheduling capabilities are preserved on upgrade (T6736354)', async () => {
                test.setTimeout(240_000);
                const nodePools = new NodePoolPage(page);
                const form = new OrgUnitsForm(page);

                for (const poolSnap of snapshot.pools) {
                    await test.step(`Verify legacy pool ${poolSnap.name} [${poolSnap.role}] stays Guaranteed quota`, async () => {
                        const livePool = (await nodePoolUtils.getNodePoolById(poolSnap.id)).body;
                        const caps = livePool.schedulingCapabilities;
                        expect(caps.quota).toBe(true);
                        expect(caps.ranks).toBe(true);
                        expect(caps.limits).toBe(true);
                        if (poolSnap.capabilities.cpuQuota !== undefined) {
                            expect(caps.cpuQuota).toBe(poolSnap.capabilities.cpuQuota);
                        }
                        if (poolSnap.capabilities.adjustableWeights !== undefined) {
                            expect(caps.adjustableWeights).toBe(poolSnap.capabilities.adjustableWeights);
                        }

                        await nodePools.openSchedulingStep(poolSnap.name);
                        await expect(nodePools.schedulingMode('guaranteed')).toBeChecked();
                        await expect(nodePools.schedulingMode('proportional')).toBeDisabled();
                        await expect(nodePools.schedulingMode('ranked')).toBeDisabled();

                        const advanced = await nodePools.openAdvancedSchedulingSettings();
                        await expect(advanced.getByTestId('max-allocation-toggle')).toBeChecked();
                        if (caps.cpuQuota) {
                            await expect(advanced.getByTestId('cpu-quota-toggle')).toBeChecked();
                        } else {
                            await expect(advanced.getByTestId('cpu-quota-toggle')).not.toBeChecked();
                        }
                        await page.getByTestId('scheduling-close').click();
                    });
                }

                await test.step('Compare Department and Project allocations, ranks, weights, limits, and pool order with baseline', async () => {
                    for (const deptSnap of snapshot.departments) {
                        const liveDept = await orgUnitUtils.getDepartment(deptSnap.id);
                        expect(liveDept.resources.map((entry) => entry.nodePool.id)).toEqual(
                            deptSnap.poolOrder
                        );
                        const liveRes = liveDept.resources.find(
                            (entry) => entry.nodePool.id === deptSnap.poolId
                        );
                        expect(liveRes?.gpu?.deserved).toBe(deptSnap.poolResources?.gpu?.deserved);
                        expect(liveRes?.gpu?.limit ?? -1).toBe(deptSnap.poolResources?.gpu?.limit ?? -1);
                        expect(liveRes?.rank).toBe(deptSnap.poolResources?.rank);
                        if (deptSnap.poolResources?.gpu?.overQuotaWeight !== undefined) {
                            expect(liveRes?.gpu?.overQuotaWeight).toBe(
                                deptSnap.poolResources.gpu.overQuotaWeight
                            );
                        }
                        if (deptSnap.poolResources?.cpu?.deserved !== undefined) {
                            expect(liveRes?.cpu?.deserved).toBe(deptSnap.poolResources.cpu.deserved);
                        }
                        if (deptSnap.poolResources?.memory?.deserved !== undefined) {
                            expect(liveRes?.memory?.deserved).toBe(deptSnap.poolResources.memory.deserved);
                        }
                    }

                    for (const projSnap of snapshot.projects) {
                        const liveProj = await orgUnitUtils.getProject(projSnap.id);
                        expect(liveProj.resources.map((entry) => entry.nodePool.id)).toEqual(
                            projSnap.poolOrder
                        );
                        const liveRes = liveProj.resources.find(
                            (entry) => entry.nodePool.id === projSnap.poolId
                        );
                        expect(liveRes?.gpu?.deserved).toBe(projSnap.poolResources?.gpu?.deserved);
                        expect(liveRes?.gpu?.limit ?? -1).toBe(projSnap.poolResources?.gpu?.limit ?? -1);
                        expect(liveRes?.rank).toBe(projSnap.poolResources?.rank);
                        if (projSnap.poolResources?.gpu?.overQuotaWeight !== undefined) {
                            expect(liveRes?.gpu?.overQuotaWeight).toBe(
                                projSnap.poolResources.gpu.overQuotaWeight
                            );
                        }
                        if (projSnap.poolResources?.cpu?.deserved !== undefined) {
                            expect(liveRes?.cpu?.deserved).toBe(projSnap.poolResources.cpu.deserved);
                        }
                        if (projSnap.poolResources?.memory?.deserved !== undefined) {
                            expect(liveRes?.memory?.deserved).toBe(projSnap.poolResources.memory.deserved);
                        }
                    }
                });

                await test.step('Verify legacy Department and Project GPU allocation in V3 UI forms', async () => {
                    const poolSnap = snapshot.pools.find((p) => p.role === 'finite-cpu-auto-weights');
                    const deptSnap = snapshot.departments.find(
                        (d) => d.poolRole === 'finite-cpu-auto-weights'
                    );
                    const projSnap = snapshot.projects.find((p) => p.poolRole === 'finite-cpu-auto-weights');
                    expect(poolSnap && deptSnap && projSnap).toBeTruthy();

                    const deptTarget = { id: deptSnap.id, clusterId: snapshot.clusterId };
                    const projTarget = { id: projSnap.id, clusterId: snapshot.clusterId };

                    await form.openEditStep('departments', deptTarget, 'gpu-allocation');
                    await form.selectSchedulingPool(poolSnap.name);
                    await expect(
                        entityRow(page, deptSnap.name).getByRole('button', {
                            name: `Guaranteed GPUs for ${deptSnap.name}: ${deptSnap.poolResources?.gpu?.deserved ?? 0}`,
                            exact: true
                        })
                    ).toBeVisible();
                    await expect(
                        entityRow(page, deptSnap.name).getByRole('button', {
                            name: `Max GPU allocation for ${deptSnap.name}: ${deptSnap.poolResources?.gpu?.limit ?? 'Unlimited'}`,
                            exact: true
                        })
                    ).toBeVisible();

                    await form.openEditStep('projects', projTarget, 'gpu-allocation');
                    await form.selectSchedulingPool(poolSnap.name);
                    await expect(
                        entityRow(page, projSnap.name).getByRole('button', {
                            name: `Guaranteed GPUs for ${projSnap.name}: ${projSnap.poolResources?.gpu?.deserved ?? 0}`,
                            exact: true
                        })
                    ).toBeVisible();
                    await expect(
                        entityRow(page, projSnap.name).getByRole('button', {
                            name: `Max GPU allocation for ${projSnap.name}: ${projSnap.poolResources?.gpu?.limit ?? 'Unlimited'}`,
                            exact: true
                        })
                    ).toBeVisible();
                });
            });

            test('Verify legacy values are preserved and editable after upgrade (T6736355)', async () => {
                test.setTimeout(240_000);
                const nodePools = new NodePoolPage(page);
                const form = new OrgUnitsForm(page);

                const poolSnap = snapshot.pools.find((p) => p.role === 'finite-cpu-auto-weights');
                const deptSnap = snapshot.departments.find((d) => d.poolRole === 'finite-cpu-auto-weights');
                const projSnap = snapshot.projects.find((p) => p.poolRole === 'finite-cpu-auto-weights');
                expect(poolSnap && deptSnap && projSnap).toBeTruthy();

                const deptTarget = { id: deptSnap.id, clusterId: snapshot.clusterId };
                const projTarget = { id: projSnap.id, clusterId: snapshot.clusterId };
                const origPool = (await nodePoolUtils.getNodePoolById(poolSnap.id)).body;
                const origDept = await orgUnitUtils.getDepartment(deptSnap.id);
                const origProj = await orgUnitUtils.getProject(projSnap.id);

                await test.step('Leave unchanged Node Pool, Department, and Project forms without sending writes', async () => {
                    const writes = await rejectSchedulingWrites(page);
                    try {
                        await nodePools.openSchedulingStep(poolSnap.name);
                        await expect(nodePools.schedulingMode('guaranteed')).toBeChecked();
                        await expect(entityRow(page, deptSnap.name)).toBeVisible();
                        await page.getByTestId('scheduling-close').click();
                        await expect(page).toHaveURL((url) => url.pathname === '/node-pools');

                        await form.openEditStep('departments', deptTarget, 'gpu-allocation');
                        await form.selectSchedulingPool(poolSnap.name);
                        const deptSave = page.getByTestId('save-gpu-allocation');
                        if (await deptSave.isEnabled()) {
                            await deptSave.click();
                        } else {
                            await page.getByTestId('wizard-close-btn').click();
                        }

                        await form.openEditStep('projects', projTarget, 'gpu-allocation');
                        await form.selectSchedulingPool(poolSnap.name);
                        const projSave = page.getByTestId('save-projects');
                        if (await projSave.isEnabled()) {
                            await projSave.click();
                        } else {
                            await page.getByTestId('wizard-close-btn').click();
                        }

                        expect(writes).toEqual([]);
                    } finally {
                        await page.unrouteAll({ behavior: 'ignoreErrors' });
                    }

                    expect(
                        (await nodePoolUtils.getNodePoolById(poolSnap.id)).body.schedulingCapabilities
                    ).toEqual(origPool.schedulingCapabilities);
                    expect((await orgUnitUtils.getDepartment(deptSnap.id)).resources).toEqual(
                        origDept.resources
                    );
                    expect((await orgUnitUtils.getProject(projSnap.id)).resources).toEqual(
                        origProj.resources
                    );
                });

                await test.step('Edit and restore legacy Node Pool Description through V3 wizard', async () => {
                    const originalDescription = origPool.description ?? '';
                    const updatedDescription = `Post-upgrade description for ${poolSnap.name}`;
                    const descriptionInput = page.getByRole('textbox', { name: 'Description', exact: true });

                    await nodePools.openWizardEditStep(poolSnap.name, 'Description', 'identity');
                    await descriptionInput.fill(updatedDescription);
                    await page.getByTestId('identity-save-continue').click();
                    await expect(page.getByTestId('wizard-step-item-scheduling')).toHaveAttribute(
                        'aria-current',
                        'step'
                    );

                    await expect
                        .poll(async () => (await nodePoolUtils.getNodePoolById(poolSnap.id)).body.description)
                        .toBe(updatedDescription);

                    await nodePools.openWizardEditStep(poolSnap.name, 'Description', 'identity');
                    await expect(descriptionInput).toHaveValue(updatedDescription);
                    await descriptionInput.fill(originalDescription);
                    await page.getByTestId('identity-save-continue').click();
                    await expect
                        .poll(
                            async () =>
                                (await nodePoolUtils.getNodePoolById(poolSnap.id)).body.description ?? ''
                        )
                        .toBe(originalDescription);
                });

                await test.step('Edit and restore legacy Department GPU allocation through V3 form', async () => {
                    const origGpu = deptSnap.poolResources?.gpu?.deserved ?? 4;
                    const updatedGpu = origGpu + 1;

                    await form.openEditStep('departments', deptTarget, 'gpu-allocation');
                    await form.selectSchedulingPool(poolSnap.name);
                    await form.editGpuAllocation(deptSnap.name, 'Guaranteed GPUs', updatedGpu);
                    await form.savePoolGpuAllocation('departments');

                    await expect
                        .poll(
                            async () =>
                                (await orgUnitUtils.getDepartment(deptSnap.id)).resources.find(
                                    (entry) => entry.nodePool.id === poolSnap.id
                                )?.gpu?.deserved
                        )
                        .toBe(updatedGpu);

                    await form.openEditStep('departments', deptTarget, 'gpu-allocation');
                    await form.selectSchedulingPool(poolSnap.name);
                    await expect(
                        entityRow(page, deptSnap.name).getByRole('button', {
                            name: `Guaranteed GPUs for ${deptSnap.name}: ${updatedGpu}`,
                            exact: true
                        })
                    ).toBeVisible();
                    await form.editGpuAllocation(deptSnap.name, 'Guaranteed GPUs', origGpu);
                    await form.savePoolGpuAllocation('departments');
                    await expect
                        .poll(
                            async () =>
                                (await orgUnitUtils.getDepartment(deptSnap.id)).resources.find(
                                    (entry) => entry.nodePool.id === poolSnap.id
                                )?.gpu?.deserved
                        )
                        .toBe(origGpu);
                });

                await test.step('Edit and restore legacy Project GPU allocation through V3 form', async () => {
                    const origGpu = projSnap.poolResources?.gpu?.deserved ?? 2;
                    const updatedGpu = origGpu + 1;

                    await form.openEditStep('projects', projTarget, 'gpu-allocation');
                    await form.selectSchedulingPool(poolSnap.name);
                    await form.editGpuAllocation(projSnap.name, 'Guaranteed GPUs', updatedGpu);
                    await form.savePoolGpuAllocation('projects');

                    await expect
                        .poll(
                            async () =>
                                (await orgUnitUtils.getProject(projSnap.id)).resources.find(
                                    (entry) => entry.nodePool.id === poolSnap.id
                                )?.gpu?.deserved
                        )
                        .toBe(updatedGpu);

                    await form.openEditStep('projects', projTarget, 'gpu-allocation');
                    await form.selectSchedulingPool(poolSnap.name);
                    await expect(
                        entityRow(page, projSnap.name).getByRole('button', {
                            name: `Guaranteed GPUs for ${projSnap.name}: ${updatedGpu}`,
                            exact: true
                        })
                    ).toBeVisible();
                    await form.editGpuAllocation(projSnap.name, 'Guaranteed GPUs', origGpu);
                    await form.savePoolGpuAllocation('projects');
                    await expect
                        .poll(
                            async () =>
                                (await orgUnitUtils.getProject(projSnap.id)).resources.find(
                                    (entry) => entry.nodePool.id === poolSnap.id
                                )?.gpu?.deserved
                        )
                        .toBe(origGpu);
                });
            });
        });
    });
});
