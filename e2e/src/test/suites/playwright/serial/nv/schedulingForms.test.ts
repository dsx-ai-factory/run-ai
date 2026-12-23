/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, Locator, Page, test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import {
    Action,
    ResourceType,
    Role,
    ScopeType
} from '../../../../../modules/api/apis/authorizationApi/generated/model/models';
import { UserPostResponse } from '../../../../../modules/api/apis/identityManagerApi/generated/model/models';
import { PlacementStrategy } from '../../../../../modules/api/apis/backendClusterApi';
import { MetricsType } from '../../../../../modules/api/apis/clusterApi';
import { Department, FairShareSimulationResponse, Project, Units } from '../../../../../modules/api/apis/orgUnitApi';
import {
    authorizationUtils,
    config,
    flowRootState,
    networkTopologiesUtils,
    nodePoolUtils,
    objectGenerator,
    orgUnitUtils,
    tags
} from '../../../../../modules/helpers';
import { PROPERTY_TO_ROLE_MAPPING } from '../../../../../modules/helpers/config/roleMapping';
import { SchedulingPool } from '../../../../../modules/helpers/models/orgUnitScheduling';
import {
    createOrgUnitThroughForm,
    createSchedulingWizardPool,
    entityRow,
    expectAdministratorGrant,
    mockSchedulingGpuCapacity,
    NODE_POOLS_API,
    NodePoolDiscoveryFixture,
    openNewDepartment,
    openNewProject,
    ORG_UNIT_API,
    rejectSchedulingWrites,
    SchedulingFormResources,
    SchedulingFormsPermissions,
    waitForPost,
    withSchedulingFormUser,
    wizardBootstrapGrants
} from '../../../../../modules/helpers/utils/testing/SchedulingFormsTestUtils';
import { AuthPage } from '../../../../../modules/ui/runaiV2/pages/AuthPage';
import { BrowserEngine } from '../../../../../modules/ui/runaiV2/pages/BrowserEngine';
import { NodePoolPage } from '../../../../../modules/ui/runaiV2/pages/NodePoolPage';
import { OrgUnitsForm } from '../../../../../modules/ui/runaiV2/pages/OrgUnitsForm';

test.use({ testIdAttribute: 'aid' });

test.describe(`V3 scheduling forms, tags: ${tags.teams.loong} ${tags.tool.ui} ${tags.resource.nodepools}`, () => {
    let browser: BrowserEngine;
    let page: Page;
    let resources: SchedulingFormResources;

    test.beforeEach('Sign in as system administrator', async () => {
        resources = new SchedulingFormResources();
        browser = new BrowserEngine();
        page = await browser.start();
        const admin = flowRootState.users.system_administrator;
        await new AuthPage(page).signIn(admin.email, admin.password);
    });

    test.afterEach('Archive the browser and delete the test resources', async ({}, testInfo) => {
        try {
            if (browser?.currentPage) {
                await browser.stopAndArchive(testInfo, 'scheduling-forms');
            }
        } finally {
            await resources.cleanup();
        }
    });

    test('TP 01: Create a Department from the first wizard step', async () => {
        const continueName = resources.newName('departments', 'dept-continue');
        const closeName = resources.newName('departments', 'dept-close');

        await test.step('Create and continue to GPU allocation', async () => {
            await openNewDepartment(page, continueName);
            await expect(page.getByTestId('wizard-step-item-gpu-quota')).toBeDisabled();
            await expect(page.getByTestId('wizard-step-item-projects')).toBeDisabled();
            await expect(page.getByTestId('wizard-step-item-scope-name')).toHaveAttribute(
                'aria-current',
                'step'
            );
            const created = await createOrgUnitThroughForm<Department>(page, 'departments', () =>
                page.getByTestId('wizard-primary-btn').click()
            );
            await expect(page.getByTestId('wizard-step-item-gpu-quota')).toHaveAttribute(
                'aria-current',
                'step'
            );
            await expect(page.getByTestId('wizard-step-item-projects')).toBeEnabled();
            expect(created).toMatchObject({ name: continueName, clusterId: flowRootState.cluster.uuid });
        });

        await test.step('Create and close to the Departments list', async () => {
            const departmentPage = await openNewDepartment(page, closeName);
            const created = await createOrgUnitThroughForm<Department>(page, 'departments', () =>
                departmentPage.clickSaveDepartment()
            );
            expect(created).toMatchObject({ name: closeName, clusterId: flowRootState.cluster.uuid });
            await expect(page).toHaveURL((url) => url.pathname === '/departments');
            await expect(entityRow(page, continueName)).toBeVisible();
            await expect(entityRow(page, closeName)).toBeVisible();
        });
    });

    test.describe('Project creation from the Project and Department forms', () => {
        let fixtures: SchedulingFormResources;
        let department: Department;

        test.beforeAll('Create the parent Department through the API', async () => {
            fixtures = new SchedulingFormResources();
            const pool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                flowRootState.users.system_administrator.accessToken
            );
            department = await fixtures.createDepartment(pool.id);
        });

        test.afterAll('Delete the parent Department', async () => {
            await fixtures.cleanup();
        });

        test('TP 02: Create a Project from the first wizard step', async () => {
            const continueName = resources.newName('projects', 'project-continue');
            const closeName = resources.newName('projects', 'project-close');

            await test.step('Create and continue to the GPU step', async () => {
                await openNewProject(page, department, continueName);
                await expect(page.getByTestId('wizard-step-item-gpu-quota')).toBeDisabled();
                const created = await createOrgUnitThroughForm<Project>(page, 'projects', () =>
                    page.getByTestId('wizard-primary-btn').click()
                );
                await expect(page.getByTestId('wizard-step-item-gpu-quota')).toHaveAttribute(
                    'aria-current',
                    'step'
                );
                expect(created).toMatchObject({ name: continueName, parentId: department.id });
            });

            await test.step('Dismiss and confirm the warning for creating without allocations', async () => {
                const projectPage = await openNewProject(page, department, closeName);
                const form = new OrgUnitsForm(page);
                await projectPage.clickOnCreateAndCloseFromWizard();
                await form.clickModalContinueEditingBtn();
                await expect(page.locator(projectPage.projectNameInput)).toHaveValue(closeName);
                await projectPage.clickOnCreateAndCloseFromWizard();
                const created = await createOrgUnitThroughForm<Project>(page, 'projects', () =>
                    projectPage.clickOnWarningCreateAndClose()
                );
                expect(created).toMatchObject({ name: closeName, parentId: department.id });
                await expect(page).toHaveURL((url) => url.pathname === '/projects');
                await expect(entityRow(page, continueName)).toBeVisible();
                await expect(entityRow(page, closeName)).toBeVisible();
            });
        });

        test('TP 14: Create a Project from the Department Projects step', async () => {
            const name = resources.newName('projects', 'project-inline');
            await new OrgUnitsForm(page).openEditStep('departments', department, 'projects');
            const rows = page.locator('tr').filter({ has: page.locator('td.department-name') });
            await expect(rows).toHaveCount(0);
            await page.getByTestId('new-project').click();
            await page.getByRole('dialog').getByRole('textbox', { name: 'Name', exact: true }).fill(name);
            const created = await createOrgUnitThroughForm<Project>(page, 'projects', () =>
                page.getByTestId('create-project').click()
            );
            expect(created).toMatchObject({ name, parentId: department.id });
            await expect(entityRow(page, name)).toBeVisible();
            await expect(rows).toHaveCount(1);
            expect(await orgUnitUtils.getProject(created.id)).toMatchObject({ parentId: department.id });
        });
    });

    test.describe('Guaranteed quota pool Scheduling', () => {
        let fixtures: SchedulingFormResources;
        let department: Department;
        let poolId: string;
        let poolName: string;

        test.beforeAll('Prepare a zero-quota Department on the Guaranteed quota pool', async () => {
            fixtures = new SchedulingFormResources();
            const pool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                flowRootState.users.system_administrator.accessToken
            );
            expect(
                pool.schedulingCapabilities?.quota,
                'The default pool must be in Guaranteed quota mode'
            ).toBe(true);
            poolId = pool.id;
            poolName = pool.name;
            department = await fixtures.createDepartment(poolId);
        });

        test.afterAll('Delete the Scheduling Department fixture', async () => {
            await fixtures.cleanup();
        });

        test('TP 05: Create a Department from Node Pool Scheduling', async () => {
            const name = resources.newName('departments', 'dept-inline');
            await new NodePoolPage(page).openSchedulingStep(poolName);
            await page.getByTestId('new-department').click();
            await page.getByRole('dialog').getByRole('textbox', { name: 'Name', exact: true }).fill(name);
            const created = await createOrgUnitThroughForm<Department>(page, 'departments', () =>
                page.getByTestId('create-department').click()
            );
            await expect(entityRow(page, name)).toBeVisible();
            expect(await orgUnitUtils.getDepartment(created.id)).toMatchObject({
                name,
                clusterId: flowRootState.cluster.uuid
            });
        });

        test('TP 07: Preview Guaranteed quota GPU demand without saving allocations', async () => {
            const writes = await rejectSchedulingWrites(page);
            const saved = (await orgUnitUtils.getDepartment(department.id)).resources;
            await new NodePoolPage(page).openSchedulingStep(poolName);
            const capacity = Number(await page.locator('.capacity-number').innerText());
            expect(capacity, 'A GPU-backed pool is required for the simulation').toBeGreaterThan(0);
            const path = ORG_UNIT_API + '/node-pools/' + poolId + '/fair-share-simulation';
            const toggle = page.getByTestId('simulate-demand');
            const [initial] = await Promise.all([waitForPost(page, path), toggle.click()]);
            expect(initial.status()).toBe(StatusCodes.OK);

            const slider = page.getByRole('slider', { name: 'Simulated GPU demand for ' + department.name });
            await expect(slider).toHaveValue(String(Math.floor(capacity / 2)));
            const [updated] = await Promise.all([
                waitForPost(page, path),
                slider.evaluate((element: HTMLInputElement) => {
                    element.value = '0';
                    element.dispatchEvent(new Event('input', { bubbles: true }));
                    element.dispatchEvent(new Event('change', { bubbles: true }));
                })
            ]);
            expect(updated.status()).toBe(StatusCodes.OK);
            await expect(slider).toHaveValue('0');

            const previous: FairShareSimulationResponse = await initial.json();
            const current: FairShareSimulationResponse = await updated.json();
            expect(previous.orgUnits.find((row) => row.id === department.id)?.demand.gpu).toBeGreaterThan(0);
            expect(current.orgUnits.find((row) => row.id === department.id)?.demand.gpu).toBe(0);
            expect(current.orgUnits.reduce((total, row) => total + row.fairShare.gpu, 0)).toBeLessThanOrEqual(
                capacity + 0.001
            );
            for (const row of current.orgUnits) {
                expect(row.unmet.gpu).toBeCloseTo(row.demand.gpu - row.fairShare.gpu);
            }
            await toggle.click();
            await expect(slider).toBeHidden();
            expect((await orgUnitUtils.getDepartment(department.id)).resources).toEqual(saved);
            expect(writes).toEqual([]);
        });

        test('TP 11: Reset and discard a Node Pool Scheduling draft', async () => {
            const writes = await rejectSchedulingWrites(page);
            const saved = (await orgUnitUtils.getDepartment(department.id)).resources;
            const nodePools = new NodePoolPage(page);
            await nodePools.openSchedulingStep(poolName);
            const row = entityRow(page, department.name);
            const scheduling = page.getByTestId('wizard-step-item-scheduling');
            const topology = page.getByTestId('wizard-step-item-topology');
            const quota = (value: number): Locator =>
                row.getByRole('button', {
                    name: 'Guaranteed GPUs for ' + department.name + ': ' + value,
                    exact: true
                });

            await test.step('Reset the Scheduling row', async () => {
                await nodePools.editGuaranteedGpuDraft(department.name, 1);
                await expect(quota(1)).toBeVisible();
                await page.getByTestId('reset-scheduling').click();
                await expect(quota(0)).toBeVisible();
            });

            await test.step('Dismiss the unsaved changes dialog, then discard and leave', async () => {
                await nodePools.editGuaranteedGpuDraft(department.name, 1);
                await topology.click();
                await expect(page.getByTestId('unsaved-changes-save')).toBeVisible();
                await page
                    .locator('.unsaved-changes-dialog')
                    .getByRole('button', { name: 'Close dialog' })
                    .click();
                await expect(scheduling).toHaveAttribute('aria-current', 'step');
                await expect(quota(1)).toBeVisible();
                await topology.click();
                await page.getByTestId('unsaved-changes-discard').click();
                await expect(topology).toHaveAttribute('aria-current', 'step');
                await scheduling.click();
                await expect(quota(0)).toBeVisible();
            });

            expect((await orgUnitUtils.getDepartment(department.id)).resources).toEqual(saved);
            expect(writes).toEqual([]);
        });
    });

    test.describe('Scheduling forms with isolated resource fixtures', () => {
        const pools: SchedulingPool[] = [];
        const topologyIds: string[] = [];

        test.afterAll('Delete temporary pools and network topologies', async () => {
            await nodePoolUtils.cleanupSchedulingPools(pools);
            for (const id of topologyIds) {
                await networkTopologiesUtils.deleteNetworkTopologyViaApi(id);
            }
            expect(pools, 'Temporary Scheduling Forms node pools could not be deleted').toEqual([]);
        });

        test('TP 06: Save Department and Project CPU and memory for the selected pool', async () => {
            const clusterPools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();
            const enabled = clusterPools.find(
                (pool) => pool.schedulingCapabilities?.cpuQuota && pool.status?.nodes?.length
            );
            expect(
                enabled,
                'A CPU quota-enabled pool with nodes and available CPU and memory is required'
            ).toBeDefined();
            const disabled =
                clusterPools.find((pool) => pool.schedulingCapabilities?.cpuQuota === false) ??
                (await createSchedulingWizardPool(pools));
            const department = await resources.createDepartment(enabled.id);
            const project = await resources.createProject(department, enabled.id);
            const initialProjectQuota = await orgUnitUtils.patchPoolResources(
                { kind: 'project', id: project.id, name: project.name },
                { nodePoolId: enabled.id, nodePoolName: enabled.name },
                { cpu: { deserved: 0 }, memory: { deserved: 0, units: Units.Mib } }
            );
            expect(initialProjectQuota.response.statusCode).toBe(StatusCodes.OK);
            const form = new OrgUnitsForm(page);
            const enabledPool = page.getByTestId(`node-pools-priority-list-select-${enabled.name}`);
            const disabledPool = page.getByTestId(`node-pools-priority-list-select-${disabled.name}`);
            const cpuInput = page.getByLabel('CPUs (Cores)');
            const memoryInput = page.getByLabel('CPU memory');
            const allocations = [
                {
                    kind: 'departments',
                    entity: department,
                    get: (): Promise<Department> => orgUnitUtils.getDepartment(department.id),
                    cpu: 18,
                    memory: 36864
                },
                {
                    kind: 'projects',
                    entity: project,
                    get: (): Promise<Project> => orgUnitUtils.getProject(project.id),
                    cpu: 5,
                    memory: 10240
                }
            ] as const;

            for (const { kind, entity, get, cpu, memory } of allocations) {
                await test.step(`Save and reopen CPU allocation for ${entity.name}`, async () => {
                    const before = (await get()).resources.find((entry) => entry.nodePool.id === disabled.id);
                    await form.openEditStep(kind, entity, 'cpu-quota');
                    await expect(enabledPool, `The ${kind} CPU step should show per-pool selection`).toBeVisible();
                    await enabledPool.click();
                    await expect(disabledPool).toBeDisabled();
                    await expect(disabledPool).toHaveAccessibleDescription(/To enable CPU quota/);
                    await disabledPool.press('Enter');
                    await expect(enabledPool).toHaveAttribute('aria-current', 'true');

                    await form.fillCpusInput(cpu);
                    await form.fillCpuMemoryInput(memory);
                    const [saved] = await Promise.all([
                        waitForPost(page, `${ORG_UNIT_API}/${kind}/node-pool-resources/batch-patch`),
                        page.getByTestId('save-cpu-allocation').click()
                    ]);
                    expect(saved.ok()).toBe(true);
                    expect(saved.request().postDataJSON()).toMatchObject({
                        patchRequests: [{ orgUnitId: entity.id, nodePoolId: enabled.id }]
                    });
                    await expect
                        .poll(async () =>
                            (await get()).resources.find((entry) => entry.nodePool.id === enabled.id)
                        )
                        .toMatchObject({
                            nodePool: { id: enabled.id },
                            cpu: { deserved: cpu * 1000 },
                            memory: { deserved: memory, units: Units.Mib }
                        });

                    await form.openEditStep(kind, entity, 'cpu-quota');
                    await enabledPool.click();
                    await expect(cpuInput).toHaveValue(String(cpu));
                    await expect(memoryInput).toHaveValue(String(memory));
                    const after = (await get()).resources.find((entry) => entry.nodePool.id === disabled.id);
                    expect(after?.cpu).toEqual(before?.cpu);
                    expect(after?.memory).toEqual(before?.memory);
                });
            }
        });

        test('TP 09: Validate Department Max GPU allocation in Node Pool Scheduling', async () => {
            const pool = await createSchedulingWizardPool(pools, true);
            const department = await resources.createDepartment(pool.id, 3);
            await orgUnitUtils.patchPoolResources(
                { kind: 'department', id: department.id, name: department.name },
                { nodePoolId: pool.id, nodePoolName: pool.name },
                { gpu: { deserved: 3, limit: 5 } }
            );
            const readGpu = async (): Promise<{ deserved: number; limit: number } | undefined> => {
                const { resources: rows } = await orgUnitUtils.getDepartment(department.id);
                const gpu = rows.find((entry) => entry.nodePool.id === pool.id)?.gpu;
                return gpu && { deserved: gpu.deserved, limit: gpu.limit ?? -1 };
            };
            expect(await readGpu()).toMatchObject({ deserved: 3, limit: 5 });

            const nodePools = new NodePoolPage(page);
            const row = entityRow(page, department.name);
            const limitField = 'Max GPU allocation';
            await nodePools.openSchedulingStep(pool.name);
            const editor = await nodePools.openDepartmentGpuEditor(department.name, limitField);
            const amount = editor.getByRole('spinbutton', { name: limitField, exact: true });
            const apply = editor.getByRole('button', { name: /^apply$/i });

            await test.step('Reject a maximum below the guarantee when Apply is clicked', async () => {
                await expect(amount).toHaveValue('5');
                await amount.fill('2');
                await expect.soft(apply).toBeEnabled();
                if (await apply.isEnabled()) await apply.click();
                await expect(editor).toBeVisible();
                await expect(editor.getByText(/max GPU allocation is below its quota/)).toBeVisible();
                await expect(amount).toHaveValue('2');
                expect(await readGpu()).toMatchObject({ deserved: 3, limit: 5 });
                await amount.press('Escape');
                await expect(editor).toBeHidden();
            });

            for (const { input, limit, label } of [
                { input: '0', limit: 0, label: '0' },
                { input: '', limit: -1, label: 'Unlimited' }
            ]) {
                await test.step(`Save and reopen a maximum of ${label}`, async () => {
                    if (limit === 0) await nodePools.editGuaranteedGpuDraft(department.name, 0);
                    await nodePools.openDepartmentGpuEditor(department.name, limitField);
                    await amount.fill(input);
                    await apply.click();
                    await expect(editor).toBeHidden();
                    await page.getByTestId('scheduling-save-close').click();
                    await expect(page).toHaveURL((url) => url.pathname === '/node-pools');
                    await expect.poll(readGpu).toMatchObject({ deserved: 0, limit });

                    await nodePools.openSchedulingStep(pool.name);
                    await nodePools.openDepartmentGpuEditor(department.name, limitField);
                    await expect(amount).toHaveValue(input);
                    await amount.press('Escape');
                    await expect(
                        row.getByRole('button', {
                            name: `Guaranteed GPUs for ${department.name}: 0`,
                            exact: true
                        })
                    ).toBeVisible();
                    await expect(
                        row.getByRole('button', {
                            name: `${limitField} for ${department.name}: ${label}`,
                            exact: true
                        })
                    ).toBeVisible();
                });
            }
        });

        test('TP 16: Disable GPU simulation with missing metrics, zero GPUs, or no eligible rows', async () => {
            const defaultPool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                flowRootState.users.system_administrator.accessToken
            );
            const missingMetrics = await createSchedulingWizardPool(pools);
            const measuredZero = await createSchedulingWizardPool(pools);
            const department = await resources.createDepartment(defaultPool.id);
            const nodePools = new NodePoolPage(page);
            const toggle = page.getByTestId('simulate-demand');
            const requests: string[] = [];
            page.on('request', (request) => {
                const path = new URL(request.url()).pathname;
                if (path.endsWith('/fair-share-simulation')) requests.push(path);
            });

            for (const { pool, capacity, label } of [
                { pool: missingMetrics, capacity: undefined, label: 'Empty' },
                { pool: measuredZero, capacity: 0, label: '0 GPUs' }
            ]) {
                await test.step(`Disable simulation when capacity shows ${label}`, async () => {
                    const responses = await mockSchedulingGpuCapacity(page, pool, capacity);
                    await nodePools.openSchedulingStep(pool.name);
                    const expectedMeasurements =
                        capacity === undefined
                            ? []
                            : [{ type: MetricsType.TotalGpu, values: [{ value: String(capacity) }] }];
                    await expect.poll(() => responses.at(-1)?.measurements).toMatchObject(expectedMeasurements);
                    await expect(entityRow(page, department.name)).toBeVisible();
                    await expect(page.getByTestId('pool-gpu-capacity')).toHaveText(label);
                    await expect(toggle).toBeDisabled();
                    await expect(
                        page.getByRole('group', { name: 'Simulate workload demand' })
                    ).toHaveAccessibleDescription(/no GPUs were found/);
                    await toggle.press('Space');
                    await expect(toggle).toHaveAttribute('aria-checked', 'false');
                });
            }

            await test.step('Disable simulation for a Department with no Projects on a GPU-backed pool', async () => {
                await new OrgUnitsForm(page).openEditStep('departments', department, 'projects');
                await page.getByTestId(`node-pools-priority-list-select-${defaultPool.name}`).click();
                await expect(page.getByTestId('projects-gpu-capacity')).toHaveText(/(?:\/|^)[1-9]\d*\s*GPUs/);
                await expect(page.getByText('No projects yet', { exact: true })).toBeVisible();
                await expect(toggle).toBeDisabled();
                await toggle.press('Space');
                await expect(toggle).toHaveAttribute('aria-checked', 'false');
            });
            expect(requests).toEqual([]);
        });

        test('TP 21: Persist Node Pool advanced scheduling, topology, and placement settings', async () => {
            await page.setViewportSize({ width: 1600, height: 900 });
            const pool = await createSchedulingWizardPool(pools);
            const topologyName = objectGenerator.generateShortNameByPrefix('wizard-topology', 8);
            const topology = await networkTopologiesUtils.createNetworkTopologyViaApi({
                name: topologyName,
                clusterId: pool.clusterId,
                levels: ['topology.kubernetes.io/zone']
            });
            expect(topology.response.statusCode).toBe(StatusCodes.CREATED);
            topologyIds.push(topology.body.id);

            const nodePools = new NodePoolPage(page);
            const description = page.getByRole('textbox', { name: 'Description', exact: true });
            const updatedDescription = `Updated settings for ${pool.name}`;
            const timings = page.getByRole('complementary', { name: 'Advanced settings' });
            const fairshare = page.getByTestId('time-fairshare-toggle');
            const window = timings.locator('.historical-window');
            const runtime = timings.locator('.runtime-section');
            const identity = {
                Cluster: pool.clusterName || flowRootState.cluster.name,
                Name: pool.name,
                Key: pool.labelKey,
                Value: pool.labelValue
            };

            await test.step('Check the locked identity fields and update the description', async () => {
                await nodePools.openWizardEditStep(pool.name, 'Description', 'identity');
                for (const [label, value] of Object.entries(identity)) {
                    const field = page.getByRole('textbox', { name: label, exact: true });
                    await expect(field).toBeDisabled();
                    await expect(field).toHaveValue(value);
                }
                await description.fill(updatedDescription);
                await page.getByTestId('identity-save-continue').click();
                await expect(page.getByTestId('wizard-step-item-scheduling')).toHaveAttribute(
                    'aria-current',
                    'step'
                );
            });

            await test.step('Set the historical window and minimum guaranteed runtime', async () => {
                await page.getByTestId('advanced-settings').click();
                await expect(fairshare).toBeVisible();
                if ((await fairshare.getAttribute('aria-checked')) === 'false') await fairshare.click();
                for (const [section, values] of [
                    [window, { Days: '0', Hours: '1', Minutes: '0' }],
                    [runtime, { Days: '0', Hours: '0', Minutes: '5', Seconds: '0' }]
                ] as const) {
                    for (const [unit, value] of Object.entries(values)) {
                        await section.getByRole('spinbutton', { name: unit, exact: true }).fill(value);
                    }
                }
                await page.getByTestId('scheduling-save-continue').click();
                await expect(page.getByTestId('wizard-step-item-topology')).toHaveAttribute(
                    'aria-current',
                    'step'
                );
            });

            const topologySummary = page.locator('.summary-topology');
            await test.step('Select and save the network topology and node placement', async () => {
                await nodePools.attachTopology(topologyName);
                await nodePools.openPlacementSection();
                await nodePools.fillGpuPlacementRadio(PlacementStrategy.GpuEnum.Spread);
                await nodePools.fillCpuPlacementRadio(PlacementStrategy.CpuEnum.Spread);
                await nodePools.submitNodePoolForm();
            });

            await test.step('Reopen the wizard and verify the UI and API', async () => {
                await nodePools.openWizardEditStep(pool.name, 'Description', 'identity');
                await expect(description).toHaveValue(updatedDescription);
                const { body: saved } = await nodePoolUtils.getNodePoolById(pool.id);
                expect(saved).toMatchObject({
                    clusterId: pool.clusterId,
                    name: pool.name,
                    labelKey: pool.labelKey,
                    labelValue: pool.labelValue,
                    description: updatedDescription,
                    networkTopologyId: topology.body.id,
                    schedulingConfiguration: {
                        timeBasedFairShare: { enabled: true, windowDuration: '1h' },
                        minGuaranteedRuntime: '5m',
                        gpuPodsPlacementStrategy: { node: 'spread' },
                        cpuPodsPlacementStrategy: { node: 'spread' }
                    }
                });
                await expect(
                    page.locator('.summary-mode').getByText('Guaranteed quota', { exact: true })
                ).toBeVisible();
                await expect(topologySummary.getByText(topologyName, { exact: true })).toBeVisible();
                for (const label of ['GPU node placement strategy', 'CPU node placement strategy']) {
                    const value = topologySummary
                        .getByText(label, { exact: true })
                        .locator('..')
                        .locator('dd');
                    await expect(value).toHaveText('Spread');
                }
                await page.getByTestId('wizard-step-item-scheduling').click();
                await page.getByTestId('advanced-settings').click();
                await expect(fairshare).toHaveAttribute('aria-checked', 'true');
                await expect(window.getByRole('spinbutton', { name: 'Hours', exact: true })).toHaveValue('1');
                await expect(runtime.getByRole('spinbutton', { name: 'Minutes', exact: true })).toHaveValue(
                    '5'
                );
                await page.getByTestId('wizard-step-item-topology').click();
                await nodePools.openPlacementSection();
                for (const kind of ['gpu', 'cpu']) {
                    const placement = page.getByTestId(`topology-${kind}-node-placement`);
                    await expect(placement.getByRole('radio', { name: 'Spread' })).toBeChecked();
                }
            });
        });
    });

    test.describe('Scheduling wizard permissions', () => {
        let permissions: SchedulingFormsPermissions;
        let fixtures: SchedulingFormResources;
        let poolId: string;
        let department: Department;
        let otherDepartment: Department;
        let poolRole: Role;
        let departmentViewer: Role;
        let bootstrapRole: Role;
        let clusterReader: UserPostResponse;
        let departmentReader: UserPostResponse;
        let poolOnlyReader: UserPostResponse;

        test.beforeAll('Set up temporary Department, Project and reader roles', async () => {
            permissions = new SchedulingFormsPermissions();
            fixtures = new SchedulingFormResources();
            const pool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                flowRootState.users.system_administrator.accessToken
            );
            expect(pool.schedulingCapabilities?.quota, 'A Guaranteed quota pool is required').toBe(true);
            poolId = pool.id;
            department = await fixtures.createDepartment(poolId);
            otherDepartment = await fixtures.createDepartment(poolId);

            poolRole = await permissions.createRole('wizard-pool-reader', [
                { resourceType: ResourceType.Cluster, actions: [Action.Read] },
                { resourceType: ResourceType.ClustersMinimal, actions: [Action.Read] },
                { resourceType: ResourceType.NodepoolsMinimal, actions: [Action.Read] },
                // The Scheduling route requires Node Pool update access. Department updates remain out of scope.
                { resourceType: ResourceType.Nodepools, actions: [Action.Read, Action.Update] }
            ]);
            const roles = await authorizationUtils.getRoles();
            departmentViewer = roles.find((role) => role.name === PROPERTY_TO_ROLE_MAPPING.department_viewer);
            expect(departmentViewer, 'Expected the built-in Department viewer role').toBeDefined();
            // Wizard startup reads tenant settings and minimal metadata even for scoped users.
            bootstrapRole = await permissions.createRole('wizard-bootstrap-reader', wizardBootstrapGrants);
            clusterReader = await permissions.createUser('wizard-cluster-reader');
            departmentReader = await permissions.createUser('wizard-department-reader');
            poolOnlyReader = await permissions.createUser('wizard-pool-only');
            for (const user of [clusterReader, departmentReader, poolOnlyReader]) {
                await permissions.grant(user, poolRole, ScopeType.Cluster, flowRootState.cluster.uuid);
                await permissions.grant(
                    user,
                    bootstrapRole,
                    ScopeType.Tenant,
                    String(flowRootState.cluster.tenantId)
                );
            }
            await permissions.grant(clusterReader, departmentViewer, ScopeType.Cluster, flowRootState.cluster.uuid);
            await permissions.grant(departmentReader, departmentViewer, ScopeType.Department, department.id);
        });

        test.afterAll('Remove temporary permissions and their fixtures', async () => {
            try {
                await permissions.cleanup();
            } finally {
                await fixtures.cleanup();
            }
        });

        test('TP 08: Open Department and out-of-scope Project allocations in view-only mode', async () => {
            const project = await resources.createProject(department, poolId);
            const otherProject = await resources.createProject(otherDepartment, poolId);
            const role = await permissions.createRole('wizard-project-editor', [
                { resourceType: ResourceType.Project, actions: [Action.Read, Action.Update] }
            ]);
            const reviewer = await permissions.createUser('wizard-project-reviewer');
            await permissions.grant(reviewer, poolRole, ScopeType.Cluster, flowRootState.cluster.uuid);
            await permissions.grant(
                reviewer,
                bootstrapRole,
                ScopeType.Tenant,
                String(flowRootState.cluster.tenantId)
            );
            await permissions.grant(reviewer, departmentViewer, ScopeType.Department, department.id);
            // Allow the Project wizard route, but never grant Update access to the Project under review.
            await permissions.grant(reviewer, role, ScopeType.Project, otherProject.id);

            await withSchedulingFormUser(
                page,
                reviewer,
                async (reader) => {
                    const writes = await rejectSchedulingWrites(reader);
                    const form = new OrgUnitsForm(reader);
                    await form.openEditStep('departments', department, 'gpu-quota');
                    await expect(reader.getByTestId('view-only-section-badge').first()).toBeVisible();
                    await expect(reader.getByRole('button', { name: /^Save/i })).toBeHidden();

                    await form.openEditStep('projects', project, 'gpu-quota');
                    await expect(reader.getByTestId('page-title')).toContainText('Review project');
                    const current = entityRow(reader, project.name);
                    await expect(current.getByText('Current', { exact: true })).toBeVisible();
                    await expect(
                        current.getByRole('button', { name: /^Guaranteed GPUs for / })
                    ).toBeDisabled();
                    await expect(reader.getByRole('button', { name: /^Save/i })).toBeHidden();
                    await reader.getByTestId('wizard-primary-btn').click();
                    await expect(
                        reader.locator('[aid^="wizard-step-item-"][aria-current="step"]')
                    ).toHaveAttribute('aria-label', /^(CPU allocation|Scheduling rules)$/);
                    await expect(reader.getByTestId('wizard-step-item-gpu-quota')).not.toHaveAttribute(
                        'aria-current',
                        'step'
                    );
                    expect(writes).toEqual([]);
                },
                [
                    { resource: ResourceType.Department, action: Action.Read },
                    { resource: ResourceType.Project, action: Action.Update }
                ]
            );
        });

        test('TP 17: Verify Department read permissions in Node Pool Scheduling', async () => {
            const url = new URL('/node-pools/edit/' + encodeURIComponent(poolId), config.tenantUrl);
            url.searchParams.set('stepName', 'scheduling');
            for (const scenario of [
                { user: clusterReader, description: 'Cluster Department read', own: true, other: true },
                { user: departmentReader, description: 'Scoped Department read', own: true, other: false },
                { user: poolOnlyReader, description: 'No Department read', own: false, other: false }
            ]) {
                await test.step(scenario.description, async () => {
                    await withSchedulingFormUser(
                        page,
                        scenario.user,
                        async (reader) => {
                            const writes = await rejectSchedulingWrites(reader);
                            await reader.goto(url.href);
                            await expect(reader.getByTestId('scheduling-continue')).toBeVisible();
                            await expect(entityRow(reader, department.name)).toHaveCount(
                                Number(scenario.own)
                            );
                            await expect(entityRow(reader, otherDepartment.name)).toHaveCount(
                                Number(scenario.other)
                            );
                            await expect(
                                reader.getByText(/missing permissions to view departments/i)
                            ).toHaveCount(Number(!scenario.own));
                            for (const name of [
                                scenario.own && department.name,
                                scenario.other && otherDepartment.name
                            ].filter(Boolean)) {
                                await expect(
                                    entityRow(reader, String(name)).getByRole('button', {
                                        name: /^Guaranteed GPUs for /
                                    })
                                ).toBeDisabled();
                            }
                            if (scenario.other) {
                                const [preview] = await Promise.all([
                                    waitForPost(reader, `${ORG_UNIT_API}/node-pools/${poolId}/fair-share-simulation`),
                                    reader.getByTestId('simulate-demand').click()
                                ]);
                                expect(preview.status()).toBe(StatusCodes.OK);
                            }
                            await expect(
                                reader.getByTestId('advanced-settings').and(reader.locator(':enabled'))
                            ).toBeHidden();

                            await reader.getByTestId('scheduling-continue').click();
                            await expect(reader.getByTestId('wizard-step-item-topology')).toHaveAttribute(
                                'aria-current',
                                'step'
                            );
                            expect(writes).toEqual([]);
                        },
                        [
                            { resource: ResourceType.Nodepools, action: Action.Update },
                            ...(scenario.own
                                ? [{ resource: ResourceType.Department, action: Action.Read }]
                                : [])
                        ]
                    );
                });
            }
        });

        test('TP 17: Close Node Pool Scheduling as a read-only user', async () => {
            const url = new URL('/node-pools/edit/' + encodeURIComponent(poolId), config.tenantUrl);
            url.searchParams.set('stepName', 'scheduling');
            for (const user of [clusterReader, departmentReader, poolOnlyReader]) {
                await withSchedulingFormUser(
                    page,
                    user,
                    async (reader) => {
                        const writes = await rejectSchedulingWrites(reader);
                        await reader.goto(url.href);
                        await reader.getByTestId('scheduling-close').click();
                        await expect(reader).toHaveURL(
                            (destination) => destination.pathname === '/node-pools'
                        );
                        expect(writes).toEqual([]);
                    },
                    [{ resource: ResourceType.Nodepools, action: Action.Update }]
                );
            }
        });

        test('TP 18: Hide Department and Project create actions from a scoped reader', async () => {
            await test.step('Hide or disable create actions for the scoped reader', async () => {
                await withSchedulingFormUser(
                    page,
                    departmentReader,
                    async (reader) => {
                        const writes = await rejectSchedulingWrites(reader);
                        for (const kind of ['departments', 'projects']) {
                            await reader.goto(new URL('/' + kind, config.tenantUrl).href);
                            await expect(reader.getByTestId('page-title')).toBeVisible();
                            await expect(
                                reader.getByTestId('primary-cta-btn').and(reader.locator(':enabled'))
                            ).toBeHidden();
                        }
                        const scheduling = new URL(
                            '/node-pools/edit/' + encodeURIComponent(poolId),
                            config.tenantUrl
                        );
                        scheduling.searchParams.set('stepName', 'scheduling');
                        await reader.goto(scheduling.href);
                        await expect(reader.getByTestId('scheduling-continue')).toBeVisible();
                        await expect(
                            reader.getByTestId('new-department').and(reader.locator(':enabled'))
                        ).toBeHidden();
                        await new OrgUnitsForm(reader).openEditStep('departments', department, 'projects');
                        await expect(
                            reader.getByTestId('new-project').and(reader.locator(':enabled'))
                        ).toBeHidden();
                        expect(writes).toEqual([]);
                    },
                    [
                        { resource: ResourceType.Department, action: Action.Read },
                        { resource: ResourceType.Project, action: Action.Read }
                    ]
                );
            });
        });

        test('TP 18: Grant Department administrator access during creation', async () => {
            const departmentAdmin = await permissions.createUser('wizard-new-department-admin');
            await permissions.grant(
                departmentAdmin,
                bootstrapRole,
                ScopeType.Tenant,
                String(flowRootState.cluster.tenantId)
            );

            const departmentName = resources.newName('departments', 'dept-admin-grant');
            await openNewDepartment(page, departmentName);
            await new OrgUnitsForm(page).selectAdministrator(departmentAdmin.username, 'Department administrator');
            const createdDepartment = await createOrgUnitThroughForm<Department>(page, 'departments', () =>
                page.getByTestId('wizard-primary-btn').click()
            );
            await expectAdministratorGrant(
                page,
                departmentAdmin,
                ScopeType.Department,
                createdDepartment.id,
                'Department administrator'
            );

            await withSchedulingFormUser(
                page,
                departmentAdmin,
                async (admin) => {
                    await new OrgUnitsForm(admin).openEditStep('departments', createdDepartment, 'scope-name');
                    await expect(admin.getByRole('textbox', { name: 'Name', exact: true })).toHaveValue(
                        createdDepartment.name
                    );
                    // The built-in Department administrator has Department read and scoped Project create access.
                    const projectDraft = resources.newName('projects', 'scoped-project-draft');
                    await openNewProject(admin, createdDepartment, projectDraft);
                    await expect(admin.getByTestId('wizard-primary-btn')).toBeEnabled();
                },
                [
                    { resource: ResourceType.Department, action: Action.Read },
                    { resource: ResourceType.Project, action: Action.Create }
                ]
            );
        });

        test('TP 18: Grant Project administrator access during creation', async () => {
            const projectAdmin = await permissions.createUser('wizard-new-project-admin');
            await permissions.grant(
                projectAdmin,
                bootstrapRole,
                ScopeType.Tenant,
                String(flowRootState.cluster.tenantId)
            );

            const projectName = resources.newName('projects', 'project-admin-grant');
            await openNewProject(page, department, projectName);
            await new OrgUnitsForm(page).selectAdministrator(projectAdmin.username, 'Project administrator');
            const createdProject = await createOrgUnitThroughForm<Project>(page, 'projects', () =>
                page.getByTestId('wizard-primary-btn').click()
            );
            await expectAdministratorGrant(
                page,
                projectAdmin,
                ScopeType.Project,
                createdProject.id,
                'Project administrator'
            );

            await withSchedulingFormUser(
                page,
                projectAdmin,
                async (admin) => {
                    // The built-in Project administrator can view the scoped Project and manage its workloads.
                    await admin.goto(new URL('/projects', config.tenantUrl).href);
                    await expect(entityRow(admin, createdProject.name)).toBeVisible();
                },
                [{ resource: ResourceType.Project, action: Action.Read }]
            );
        });
    });

    test.describe('Node Pool creation and discovery', () => {
        let discovery: NodePoolDiscoveryFixture;
        let nodePools: NodePoolPage;

        test.beforeEach(async () => {
            discovery = new NodePoolDiscoveryFixture();
            nodePools = new NodePoolPage(page);
            await discovery.mockSelectorOptions(page);
            await nodePools.navigateToNodePools();
        });

        test.afterEach('Delete the discovery fixture pool', async () => {
            await discovery.cleanup();
        });

        test('TP 13: Block a duplicate Node Pool name before submitting', async () => {
            const pool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                flowRootState.users.system_administrator.accessToken
            );
            const writes = await rejectSchedulingWrites(page);
            await nodePools.openCreateNodePoolForm(
                { name: pool.name, labelKey: discovery.key, labelValue: discovery.name },
                flowRootState.cluster.name
            );
            await expect(page.getByTestId('wizard-step-item-scheduling')).toBeDisabled();
            await page.locator(nodePools.createNodePoolContinueBtn).click();
            await expect(page.getByText(/name already exists/i)).toBeVisible();
            expect(writes).toEqual([]);
        });

        test('TP 13: Continue once when Node Pool discovery reaches its timeout', async () => {
            await nodePools.openCreateNodePoolForm(
                { name: discovery.name, labelKey: discovery.key, labelValue: discovery.name },
                flowRootState.cluster.name
            );
            const result = await discovery.holdDiscovery(page);
            const [created] = await Promise.all([
                waitForPost(page, NODE_POOLS_API),
                page.locator(nodePools.createNodePoolContinueBtn).click()
            ]);
            expect(created.status()).toBe(StatusCodes.CREATED);
            const started = Date.now();
            await expect.poll(() => result.polls.length).toBeGreaterThan(0);
            const scheduling = page.getByTestId('wizard-step-item-scheduling');
            await expect(scheduling).not.toHaveAttribute('aria-current', 'step');
            await expect(scheduling).toHaveAttribute('aria-current', 'step', { timeout: 45_000 });
            expect(Date.now() - started).toBeGreaterThanOrEqual(29_000);
            await expect(page.getByRole('button', { name: 'Retry', exact: true })).toBeHidden();
            await expect(page.getByText(/no nodes were discovered/i)).toBeHidden();
            expect(result.created).toHaveLength(1);
            expect(await discovery.savedPools()).toHaveLength(1);
        });
    });
});
