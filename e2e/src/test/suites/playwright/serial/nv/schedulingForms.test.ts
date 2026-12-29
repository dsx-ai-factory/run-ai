/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, Locator, Page, Response, test } from '@playwright/test';
import { StatusCodes } from 'http-status-codes';
import { clusterApi } from '../../../../../modules/api';
import {
    Action,
    ResourceType,
    Role,
    ScopeType
} from '../../../../../modules/api/apis/authorizationApi/generated/model/models';
import { UserPostResponse } from '../../../../../modules/api/apis/identityManagerApi/generated/model/models';
import { PlacementStrategy } from '../../../../../modules/api/apis/backendClusterApi';
import {
    MetricsResponse,
    MetricsType,
    Nodepool,
    NodepoolPhase,
    SchedulingCapabilities
} from '../../../../../modules/api/apis/clusterApi';
import {
    Department,
    FairShareSimulationResponse,
    Project,
    Resources,
    Units
} from '../../../../../modules/api/apis/orgUnitApi';
import { Phase } from '../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { Preemptibility } from '../../../../../modules/api/apis/workloadsApi/generated/model/preemptibility';
import { Training } from '../../../../../modules/api/apis/workloadsApi/generated/model/training';
import { kubeCli } from '../../../../../modules/cli';
import {
    apiUtils,
    authorizationUtils,
    config,
    flowRootState,
    logger,
    networkTopologiesUtils,
    nodePoolUtils,
    objectGenerator,
    orgUnitUtils,
    tags,
    Utils,
    waitUtils,
    workloadsCrudUtils,
    workloadsUtilsV2
} from '../../../../../modules/helpers';
import { PROPERTY_TO_ROLE_MAPPING } from '../../../../../modules/helpers/config/roleMapping';
import { SchedulingPool } from '../../../../../modules/helpers/models/orgUnitScheduling';
import { supportedFrom, SupportedVersions } from '../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import {
    createOrgUnitThroughForm,
    NODE_POOLS_API,
    openNewDepartment,
    openNewProject,
    ORG_UNIT_API,
    rejectSchedulingWrites,
    runCleanups,
    SchedulingFormResources,
    SchedulingFormsPermissions,
    waitForPost,
    withSchedulingFormUser,
    wizardBootstrapGrants
} from '../../../../../modules/helpers/utils/testing/SchedulingFormsTestUtils';
import { WorkloadType } from '../../../../../modules/helpers/utils/WorkloadsCrudUtils';
import { AuthPage } from '../../../../../modules/ui/runaiV2/pages/AuthPage';
import { BrowserEngine } from '../../../../../modules/ui/runaiV2/pages/BrowserEngine';
import { NodePoolPage, SchedulingMode } from '../../../../../modules/ui/runaiV2/pages/NodePoolPage';
import { OrgUnitsForm } from '../../../../../modules/ui/runaiV2/pages/OrgUnitsForm';

const schedulingModeCapabilities: Record<SchedulingMode, SchedulingCapabilities> = {
    proportional: { quota: false, cpuQuota: false, limits: false, ranks: false, adjustableWeights: true },
    ranked: { quota: false, cpuQuota: false, limits: false, ranks: true, adjustableWeights: true },
    guaranteed: { quota: true, cpuQuota: false, limits: false, ranks: true, adjustableWeights: false }
};

class NodePoolDiscoveryFixture {
    readonly name = objectGenerator.generateShortNameByPrefix('wizard-discovery', 8);

    readonly key = `0.e2e.run.ai/${this.name}`;

    private readonly submissions: Promise<unknown>[] = [];

    private labeledNode?: string;

    async labelMatchingGpuNode(): Promise<void> {
        const defaultPool = await nodePoolUtils.getDefaultNodePoolFromCluster(
            flowRootState.users.system_administrator.accessToken
        );
        const { items } = await kubeCli.getNodes('nvidia.com/gpu.count');
        const node = items.find(
            (candidate) =>
                defaultPool.status?.nodes?.includes(candidate.metadata.name) &&
                Number(candidate.status.allocatable?.['nvidia.com/gpu']) > 0 &&
                !candidate.spec.unschedulable &&
                candidate.status.conditions?.some(({ type, status }) => type === 'Ready' && status === 'True')
        );
        expect(node, 'A Ready GPU worker on the default pool is required for discovery').toBeDefined();
        this.labeledNode = node.metadata.name;
        await kubeCli.labelNode(this.labeledNode, this.key, this.name);
        expect(await kubeCli.getNodeLabels(this.labeledNode)).toHaveProperty([this.key], this.name);
        logger.info(`Labeled GPU node ${this.labeledNode} with ${this.key}=${this.name}`);
    }

    async createReadySchedulingPool(capabilities: SchedulingCapabilities): Promise<Nodepool> {
        await this.labelMatchingGpuNode();
        const created = await nodePoolUtils.createSchedulingPool(capabilities, this.key, [], this.name);
        expect(created.statusCode).toBe(StatusCodes.CREATED);
        const pool = await nodePoolUtils.waitForClusterNodePoolPhase(
            created.nodePoolId,
            [NodepoolPhase.Ready],
            90
        );
        expect(pool.phase).toBe(NodepoolPhase.Ready);
        expect(pool.schedulingCapabilities).toMatchObject({ ...capabilities });
        expect(pool.status.nodes).toEqual([this.labeledNode]);
        logger.info(`Created Ready scheduling pool ${pool.name} (${pool.id}) on node ${this.labeledNode}`);
        return pool;
    }

    async mockSelectorOptions(page: Page): Promise<void> {
        const clusterId = encodeURIComponent(flowRootState.cluster.uuid);
        // Expose an unused selector in the UI without modifying Kubernetes node labels.
        await page.route(`**/api/v1/clusters/${clusterId}/nodes/labels/keys*`, (route) =>
            route.fulfill({ json: [this.key] })
        );
        await page.route(`**/api/v1/clusters/${clusterId}/nodes/labels/values*`, (route) =>
            route.fulfill({ json: [this.name] })
        );
    }

    async holdDiscovery(page: Page): Promise<{ created: Nodepool[]; polls: string[] }> {
        const created: Nodepool[] = [];
        const polls: string[] = [];
        await page.route(`**${NODE_POOLS_API}`, async (route) => {
            if (route.request().method() !== 'POST' || route.request().postDataJSON().name !== this.name) {
                await route.continue();
                return;
            }
            const submission = route.fetch({ timeout: 15000 });
            this.submissions.push(submission);
            const response = await submission;
            if (response.status() !== StatusCodes.CREATED) {
                await route.fulfill({ response });
                return;
            }
            const pool: Nodepool = await response.json();
            const undiscovered = {
                ...pool,
                phase: NodepoolPhase.Creating,
                gpuTypes: [],
                status: { ...pool.status, nodes: [] }
            };
            created.push(pool);
            if (created.length === 1) {
                const path = `${NODE_POOLS_API}/${encodeURIComponent(pool.id)}`;
                await page.route(`**${path}`, async (discovery) => {
                    if (discovery.request().method() !== 'GET') {
                        await discovery.continue();
                        return;
                    }
                    polls.push(pool.id);
                    await discovery.fulfill({ json: undiscovered });
                });
            }
            await route.fulfill({ response, json: undiscovered });
        });
        return { created, polls };
    }

    async savedPools(): Promise<Nodepool[]> {
        const pools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate(undefined, undefined, [
            `name==${this.name}`
        ]);
        return pools.filter((pool) => pool.name === this.name && pool.labelKey === this.key);
    }

    async cleanup(): Promise<void> {
        try {
            await Promise.allSettled(this.submissions);
            for (const pool of await this.savedPools()) {
                expect(pool.isDefault).toBe(false);
                if (pool.phase !== NodepoolPhase.Deleting) {
                    await clusterApi.nodepoolsApi.deleteNodepool(pool.id);
                    logger.info(`Deleted discovery pool ${pool.name} (${pool.id})`);
                }
            }
            await expect.poll(() => this.savedPools(), { timeout: 60_000 }).toEqual([]);
        } finally {
            if (this.labeledNode && (await kubeCli.getNodeLabels(this.labeledNode))[this.key] === this.name) {
                await kubeCli.unLabelNode(this.labeledNode, this.key);
                expect(await kubeCli.getNodeLabels(this.labeledNode)).not.toHaveProperty([this.key]);
                logger.info(`Removed label ${this.key} from node ${this.labeledNode}`);
            }
        }
    }
}

test.use({ testIdAttribute: 'aid' });

test.describe(`V3 scheduling forms, tags: ${tags.teams.loong} ${tags.tool.ui} ${tags.resource.nodepools}`, () => {
    supportedFrom(SupportedVersions.V3_1)(function () {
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

        async function createSchedulingModePool(
            pools: SchedulingPool[],
            mode: SchedulingMode,
            overrides: Partial<SchedulingCapabilities> = {}
        ): Promise<Nodepool> {
            const capabilities = { ...schedulingModeCapabilities[mode], ...overrides };
            const created = await nodePoolUtils.createSchedulingPool(
                capabilities,
                '0.e2e.run.ai/scheduling-forms',
                pools
            );
            expect(created.statusCode).toBe(StatusCodes.CREATED);
            const pool = await nodePoolUtils.waitForClusterNodePoolPhase(created.nodePoolId, [
                NodepoolPhase.Empty
            ]);
            expect(pool.schedulingCapabilities).toMatchObject(capabilities);
            logger.info(`Created ${mode} scheduling pool ${pool.name} (${pool.id})`);
            return pool;
        }

        async function createSchedulingWizardPool(
            pools: SchedulingPool[],
            limits = false
        ): Promise<Nodepool> {
            return createSchedulingModePool(pools, 'guaranteed', { limits });
        }

        async function mockSchedulingGpuCapacity(
            page: Page,
            pool: Nodepool,
            gpus?: number
        ): Promise<MetricsResponse[]> {
            const inventoryPath = `${NODE_POOLS_API}/${encodeURIComponent(pool.id)}`;
            const metricsPath = `/api/v1/clusters/${encodeURIComponent(pool.clusterId)}/nodepools/${encodeURIComponent(pool.name)}/metrics`;

            await page.route(
                (url) => url.pathname === inventoryPath,
                async (route) => {
                    if (route.request().method() !== 'GET') {
                        await route.fallback();
                        return;
                    }
                    const response = await route.fetch();
                    expect(response.ok()).toBe(true);
                    const inventory: Nodepool = await response.json();
                    await route.fulfill({
                        response,
                        json: {
                            ...inventory,
                            phase: NodepoolPhase.Ready,
                            status: undefined,
                            gpuTypes: undefined
                        }
                    });
                }
            );

            const metrics: MetricsResponse = {
                measurements:
                    gpus === undefined
                        ? []
                        : [
                              {
                                  type: String(MetricsType.TotalGpu),
                                  values: [{ timestamp: new Date(), value: String(gpus) }]
                              }
                          ]
            };
            const responses: MetricsResponse[] = [];
            await page.route(
                (url) => url.pathname === metricsPath,
                async (route) => {
                    await route.fulfill({ json: metrics });
                    responses.push(metrics);
                }
            );
            return responses;
        }

        function entityRow(page: Page, name: string): Locator {
            return page.getByRole('row').filter({ has: page.getByText(name, { exact: true }) });
        }

        async function expectAdministratorGrant(
            page: Page,
            user: UserPostResponse,
            scope: ScopeType,
            id: string,
            role: string
        ): Promise<void> {
            await page.locator(new OrgUnitsForm(page).accessRulesStepDiv).click();
            await expect(
                page.locator('.access-rules-step').getByText(`Subject: ${user.username}`, { exact: true })
            ).toBeVisible();
            const roles = await authorizationUtils.getRoles();
            const expectedRole = roles.find((candidate) => candidate.name === role);
            expect(expectedRole).toBeDefined();
            await expect
                .poll(() => authorizationUtils.getAccessRulesByUserName(user.username))
                .toEqual(
                    expect.arrayContaining([
                        expect.objectContaining({ roleId: expectedRole.id, scopeType: scope, scopeId: id })
                    ])
                );
        }

        test('Create a Department from the first wizard step (T6736333)', async () => {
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

        test.describe('Department and Project flows on the default Node Pool', () => {
            let fixtures: SchedulingFormResources;
            let department: Department;
            let pool: Nodepool;

            test.beforeAll('Create a zero-quota Department on the default Node Pool', async () => {
                fixtures = new SchedulingFormResources();
                pool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                    flowRootState.users.system_administrator.accessToken
                );
                department = await fixtures.createDepartment(pool.id);
            });

            test.afterAll('Delete the shared Department fixture', async () => {
                await fixtures.cleanup();
            });

            async function openGuaranteedQuotaScheduling(nodePools: NodePoolPage): Promise<void> {
                expect(
                    pool.schedulingCapabilities?.quota,
                    'The default pool must be in Guaranteed quota mode'
                ).toBe(true);
                await nodePools.openSchedulingStep(pool.name);
            }

            test('Create a Project from the first wizard step (T6736334)', async () => {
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

            test('Create a Project from the Department Projects step (T6736346)', async () => {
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

            test('Create a Department from Node Pool Scheduling (T6736337)', async () => {
                const name = resources.newName('departments', 'dept-inline');
                await openGuaranteedQuotaScheduling(new NodePoolPage(page));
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

            test('Reset and discard a Node Pool Scheduling draft (T6736343)', async () => {
                const writes = await rejectSchedulingWrites(page);
                const saved = (await orgUnitUtils.getDepartment(department.id)).resources;
                const nodePools = new NodePoolPage(page);
                await openGuaranteedQuotaScheduling(nodePools);
                const row = entityRow(page, department.name);
                const scheduling = page.getByTestId('wizard-step-item-scheduling');
                const topology = page.getByTestId('wizard-step-item-topology');
                const quota = (value: number): Locator =>
                    row.getByRole('button', {
                        name: `Guaranteed GPUs for ${department.name}: ${value}`,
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

        test.describe('Department and Project allocations across three scheduling modes', () => {
            const pools: SchedulingPool[] = [];
            let fixtures: SchedulingFormResources;
            let department: Department;
            let sibling: Project;
            let guaranteed: Nodepool;
            let ranked: Nodepool;
            let proportional: Nodepool;

            test.beforeAll('Prepare three modes and an existing Department and Project', async () => {
                fixtures = new SchedulingFormResources();
                const capabilities = [
                    { ...schedulingModeCapabilities.guaranteed, limits: true },
                    { ...schedulingModeCapabilities.ranked, limits: true },
                    { ...schedulingModeCapabilities.proportional }
                ];
                const created = await nodePoolUtils.createSchedulingPools(
                    capabilities,
                    '0.e2e.run.ai/scheduling-forms',
                    pools
                );
                [guaranteed, ranked, proportional] = await Promise.all(
                    created.map(({ nodePoolId }) =>
                        nodePoolUtils.waitForClusterNodePoolPhase(nodePoolId, [NodepoolPhase.Empty], 90)
                    )
                );
                for (const [index, pool] of [guaranteed, ranked, proportional].entries()) {
                    expect(pool.schedulingCapabilities).toMatchObject(capabilities[index]);
                }
                department = await fixtures.createDepartment(guaranteed.id, 6);
                sibling = await fixtures.createProject(department, guaranteed.id);
            });

            test.afterAll('Remove the mixed-mode test resources', async () => {
                try {
                    await fixtures?.cleanup();
                } finally {
                    await nodePoolUtils.cleanupSchedulingPools(pools);
                    expect(pools).toEqual([]);
                }
            });

            for (const { kind, templateId } of [
                { kind: 'departments', templateId: 'T6736335' },
                { kind: 'projects', templateId: 'T6736336' }
            ] as const) {
                const isDepartment = kind === 'departments';

                test(`Save and reopen ${kind} GPU allocations across scheduling modes (${templateId})`, async () => {
                    const name = resources.newName(kind, 'mixed-mode');
                    if (isDepartment) await openNewDepartment(page, name);
                    else await openNewProject(page, department, name);
                    const entity = await createOrgUnitThroughForm<Department | Project>(page, kind, () =>
                        page.getByTestId('wizard-primary-btn').click()
                    );
                    const form = new OrgUnitsForm(page);
                    const read = (): Promise<Department | Project> =>
                        isDepartment
                            ? orgUnitUtils.getDepartment(entity.id)
                            : orgUnitUtils.getProject(entity.id);
                    const readControl = (): Promise<Department | Project> =>
                        isDepartment
                            ? orgUnitUtils.getDepartment(department.id)
                            : orgUnitUtils.getProject(sibling.id);
                    const controlAllocations = (await readControl()).resources;
                    const variants = [
                        { pool: guaranteed, field: 'Guaranteed GPUs', key: 'deserved', values: [2, 3] },
                        { pool: ranked, field: 'Weight within rank', key: 'overQuotaWeight', values: [3, 5] },
                        { pool: proportional, field: 'Weight', key: 'overQuotaWeight', values: [4, 6] }
                    ] as const;

                    for (const round of [0, 1] as const) {
                        await form.openEditStep(kind, entity, 'gpu-quota');
                        for (const { pool, field, key, values } of variants) {
                            await test.step(`Save ${field} on ${pool.name}`, async () => {
                                const value = values[round];
                                await form.selectSchedulingPool(pool.name);
                                const row = entityRow(page, entity.name);
                                await expect(row.getByText('Current', { exact: true })).toBeVisible();
                                if (!isDepartment) {
                                    await expect(entityRow(page, sibling.name)).toBeVisible();
                                    await expect(page.getByTestId('new-project')).toBeHidden();
                                }
                                const guaranteedGpu = row.getByRole('button', {
                                    name: `Guaranteed GPUs for ${name}:`
                                });
                                const maxGpu = row.getByRole('button', {
                                    name: `Max GPU allocation for ${name}:`
                                });
                                if (pool.id === guaranteed.id) {
                                    await expect(guaranteedGpu).toBeVisible();
                                    await expect(
                                        row.getByRole('button', { name: `Weight within rank for ${name}:` })
                                    ).toBeDisabled();
                                } else {
                                    await expect(guaranteedGpu).toBeHidden();
                                }
                                if (pool.id === proportional.id) await expect(maxGpu).toBeHidden();
                                else await expect(maxGpu).toBeVisible();

                                await form.editGpuAllocation(name, field, value);
                                if (pool.id === guaranteed.id) {
                                    await form.editGpuAllocation(
                                        name,
                                        'Max GPU allocation',
                                        round === 0 ? 7 : 8
                                    );
                                }
                                const saved = await form.savePoolGpuAllocation(kind);
                                expect(saved.ok()).toBe(true);
                                const { patchRequests } = saved.request().postDataJSON();
                                expect(patchRequests).toHaveLength(1);
                                expect(patchRequests[0]).toMatchObject({
                                    orgUnitId: entity.id,
                                    nodePoolId: pool.id
                                });
                                if (pool.id !== guaranteed.id) {
                                    expect(patchRequests[0].resources.gpu).not.toHaveProperty('deserved');
                                }
                                if (pool.id === proportional.id) {
                                    expect(patchRequests[0]).not.toHaveProperty('rank');
                                    expect(patchRequests[0].resources.gpu).not.toHaveProperty('limit');
                                }
                                if (pool.id === guaranteed.id) {
                                    expect(patchRequests[0].resources.gpu.limit).toBe(round === 0 ? 7 : 8);
                                }
                                await expect
                                    .poll(async () => {
                                        const state = (await read()).resources.find(
                                            ({ nodePool }) => nodePool.id === pool.id
                                        );
                                        return state?.gpu?.[key];
                                    })
                                    .toBe(value);
                            });
                        }
                    }
                    await form.openEditStep(kind, entity, 'gpu-quota');
                    for (const { pool, field, key, values } of variants) {
                        await form.selectSchedulingPool(pool.name);
                        await entityRow(page, entity.name)
                            .getByRole('button', { name: `${field} for ${name}:` })
                            .click();
                        const editor = page.getByRole('dialog', { name: field, exact: true });
                        const input = editor.getByRole('spinbutton', { name: field, exact: true });
                        await expect(input).toHaveValue(String(values[1]));
                        await input.press('Escape');
                        await expect(editor).toBeHidden();
                        expect(
                            (await read()).resources.find(({ nodePool }) => nodePool.id === pool.id)?.gpu?.[
                                key
                            ]
                        ).toBe(values[1]);
                    }
                    expect((await readControl()).resources).toEqual(controlAllocations);
                });
            }

            test('Preview GPU allocations by scheduling mode (T6736339)', async () => {
                test.setTimeout(240_000);
                const nodePools = new NodePoolPage(page);

                await test.step('Preview Guaranteed quota GPU demand on the default pool without saving allocations', async () => {
                    const defaultPool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                        flowRootState.users.system_administrator.accessToken
                    );
                    expect(
                        defaultPool.schedulingCapabilities?.quota,
                        'The default pool must be in Guaranteed quota mode'
                    ).toBe(true);
                    const writes = await rejectSchedulingWrites(page);
                    try {
                        const saved = (await orgUnitUtils.getDepartment(department.id)).resources;
                        await nodePools.openSchedulingStep(defaultPool.name);
                        const capacity = Number(await page.locator('.capacity-number').innerText());
                        expect(capacity, 'A GPU-backed pool is required for the simulation').toBeGreaterThan(
                            0
                        );
                        const path = `${ORG_UNIT_API}/node-pools/${defaultPool.id}/fair-share-simulation`;
                        const toggle = page.getByTestId('simulate-demand');
                        const [initial] = await Promise.all([waitForPost(page, path), toggle.click()]);
                        expect(initial.status()).toBe(StatusCodes.OK);

                        const slider = page.getByRole('slider', {
                            name: `Simulated GPU demand for ${department.name}`
                        });
                        await expect(slider).toHaveValue(String(Math.floor(capacity / 2)));
                        const [updated] = await Promise.all([
                            waitForPost(page, path),
                            nodePools.setSimulatedGpuDemand(slider, 0)
                        ]);
                        expect(updated.status()).toBe(StatusCodes.OK);

                        const previous: FairShareSimulationResponse = await initial.json();
                        const current: FairShareSimulationResponse = await updated.json();
                        expect(
                            previous.orgUnits.find((row) => row.id === department.id)?.demand.gpu
                        ).toBeGreaterThan(0);
                        expect(current.orgUnits.find((row) => row.id === department.id)?.demand.gpu).toBe(0);
                        expect(
                            current.orgUnits.reduce((total, row) => total + row.fairShare.gpu, 0)
                        ).toBeLessThanOrEqual(capacity + 0.001);
                        for (const row of current.orgUnits) {
                            expect(row.unmet.gpu).toBeCloseTo(row.demand.gpu - row.fairShare.gpu);
                        }
                        await toggle.click();
                        await expect(slider).toBeHidden();
                        expect((await orgUnitUtils.getDepartment(department.id)).resources).toEqual(saved);
                        expect(writes).toEqual([]);
                    } finally {
                        await page.unrouteAll({ behavior: 'ignoreErrors' });
                    }
                });

                for (const scenario of [
                    { mode: 'guaranteed', title: 'Guaranteed quota', demand: 6, allocations: [5, 3] },
                    { mode: 'ranked', title: 'Ranked', demand: 6, allocations: [2, 6] },
                    { mode: 'proportional', title: 'Proportional', demand: 8, allocations: [6, 2] }
                ] as const) {
                    await test.step(`Preview draft ${scenario.title} GPU allocations`, async () => {
                        const pool = { guaranteed, ranked, proportional }[scenario.mode];
                        const stepResources = new SchedulingFormResources();
                        try {
                            const first = await stepResources.createDepartment(pool.id);
                            const second = await stepResources.createDepartment(pool.id);
                            const testDepartments = [first, second];
                            const scope = { nodePoolId: pool.id, nodePoolName: pool.name };

                            if (scenario.mode === 'ranked') {
                                for (const [dept, rank] of [
                                    [first, 'High'],
                                    [second, 'Low']
                                ] as const) {
                                    await orgUnitUtils.patchPoolResources(
                                        { kind: 'department', id: dept.id, name: dept.name },
                                        scope,
                                        { rank }
                                    );
                                }
                            } else if (scenario.mode === 'proportional') {
                                await nodePoolUtils.updateCapabilities(scope, { limits: true });
                            }

                            const before = await Promise.all(
                                testDepartments.map(({ id }) => orgUnitUtils.getDepartment(id))
                            );
                            const writes = await rejectSchedulingWrites(page);

                            await mockSchedulingGpuCapacity(page, pool, 8);
                            await nodePools.openSchedulingStep(pool.name);
                            await expect(nodePools.schedulingMode(scenario.mode)).toBeChecked();
                            if (scenario.mode === 'ranked') {
                                await expect(page.getByTestId('rank-High')).toBeVisible();
                                await expect(page.getByTestId('rank-Low')).toBeVisible();
                            }
                            const path = `${ORG_UNIT_API}/node-pools/${pool.id}/fair-share-simulation`;
                            const results: FairShareSimulationResponse[] = [];
                            const onResponse = async (response: Response): Promise<void> => {
                                if (
                                    response.ok() &&
                                    response.request().method() === 'POST' &&
                                    new URL(response.url()).pathname === path
                                ) {
                                    const result: FairShareSimulationResponse = await response.json();
                                    results.push(result);
                                }
                            };
                            page.on('response', onResponse);
                            try {
                                const toggle = page.getByTestId('simulate-demand');
                                await toggle.click();
                                await expect(toggle).toHaveAttribute('aria-checked', 'true');
                                await nodePools.expandSchedulingRanks();
                                const sliders = testDepartments.map(({ name }) =>
                                    page.getByRole('slider', {
                                        name: `Simulated GPU demand for ${name}`,
                                        exact: true
                                    })
                                );
                                for (const slider of sliders) await expect(slider).toHaveValue('4');
                                const others = page.getByRole('slider', {
                                    name: /^Simulated GPU demand for /
                                });
                                for (const slider of await others.all()) {
                                    const label = await slider.getAttribute('aria-label');
                                    if (
                                        testDepartments.some(
                                            ({ name }) => label === `Simulated GPU demand for ${name}`
                                        )
                                    )
                                        continue;
                                    await nodePools.setSimulatedGpuDemand(slider, 0);
                                }
                                if (scenario.mode === 'guaranteed') {
                                    await nodePools.editGuaranteedGpuDraft(first.name, 5);
                                    await nodePools.editGuaranteedGpuDraft(second.name, 3);
                                } else if (scenario.mode === 'ranked') {
                                    await nodePools.moveDepartmentsToRank([second.name], 'Highest');
                                    await expect(page.getByTestId('rank-Highest')).toBeVisible();
                                    await nodePools.expandSchedulingRanks();
                                } else {
                                    for (const [index, dept] of testDepartments.entries()) {
                                        await nodePools.editDepartmentGpuDraft(
                                            dept.name,
                                            'Weight',
                                            index === 0 ? 3 : 1
                                        );
                                    }
                                }
                                for (const slider of sliders)
                                    await nodePools.setSimulatedGpuDemand(slider, scenario.demand);

                                await expect
                                    .poll(() => {
                                        const result = results.at(-1);
                                        return testDepartments.map(
                                            ({ id }) =>
                                                result?.orgUnits.find((row) => row.id === id)?.fairShare.gpu
                                        );
                                    })
                                    .toEqual([...scenario.allocations]);
                                const result = results.at(-1);
                                expect(
                                    result.orgUnits.reduce((sum, row) => sum + row.fairShare.gpu, 0)
                                ).toBeLessThanOrEqual(8);
                                for (const row of result.orgUnits)
                                    expect(row.unmet.gpu).toBeCloseTo(row.demand.gpu - row.fairShare.gpu);
                                for (const [index, { name }] of testDepartments.entries()) {
                                    const allocated = scenario.allocations[index];
                                    await expect(
                                        entityRow(page, name).getByRole('img', {
                                            name: `Allocated ${allocated}, unmet ${scenario.demand - allocated}`,
                                            exact: true
                                        })
                                    ).toBeVisible();
                                }
                                if (scenario.mode === 'proportional') {
                                    await nodePools.editDepartmentGpuDraft(
                                        first.name,
                                        'Max GPU allocation',
                                        4
                                    );
                                    for (const { name } of testDepartments) {
                                        await expect(
                                            entityRow(page, name).getByRole('img', {
                                                name: 'Allocated 4, unmet 4',
                                                exact: true
                                            })
                                        ).toBeVisible();
                                    }
                                }
                                await page.getByTestId('reset-scheduling').click();
                            } finally {
                                page.off('response', onResponse);
                            }

                            for (const { id, resources: savedResources } of before)
                                expect((await orgUnitUtils.getDepartment(id)).resources).toEqual(
                                    savedResources
                                );
                            expect(writes).toEqual([]);
                        } finally {
                            await page.unrouteAll({ behavior: 'ignoreErrors' });
                            await stepResources.cleanup();
                        }
                    });
                }
            });
        });

        test.describe('Scheduling configuration and allocation validation', () => {
            const pools: SchedulingPool[] = [];
            const topologyIds: string[] = [];
            const workers: NodePoolDiscoveryFixture[] = [];

            test.afterEach('Delete org units before releasing temporary pools and topologies', async () => {
                const errors = await runCleanups([
                    (): Promise<void> => resources.cleanup(),
                    ...workers.map((worker) => async (): Promise<void> => {
                        await worker.cleanup();
                        workers.splice(workers.indexOf(worker), 1);
                    }),
                    (): Promise<void> => nodePoolUtils.cleanupSchedulingPools(pools),
                    ...topologyIds.map((id) => async (): Promise<void> => {
                        await networkTopologiesUtils.deleteNetworkTopologyViaApi(id);
                        topologyIds.splice(topologyIds.indexOf(id), 1);
                    })
                ]);
                expect(
                    {
                        workers: workers.map(({ name }) => name),
                        pools: pools.map(({ nodePoolName }) => nodePoolName),
                        topologies: topologyIds,
                        errors
                    },
                    'Temporary Scheduling Forms fixtures could not be deleted'
                ).toEqual({ workers: [], pools: [], topologies: [], errors: [] });
            });

            async function restoreQuotaPolicy(enabled: boolean): Promise<void> {
                if (enabled) await apiUtils.enableLimitOverQuotaSubscription();
                else await apiUtils.disableLimitOverQuotaSubscription();
                await expect.poll(() => apiUtils.isLimitOverQuotaSubscriptionEnabled()).toBe(enabled);
            }

            test('Preserve the allocation draft while switching modes (T6736359)', async () => {
                const ranked = await createSchedulingModePool(pools, 'ranked', { limits: true });
                const department = await resources.createDepartment(ranked.id);
                const nodePools = new NodePoolPage(page);
                const before = (await orgUnitUtils.getDepartment(department.id)).resources;
                const writes = await rejectSchedulingWrites(page);
                await nodePools.openSchedulingStep(ranked.name);
                await nodePools.editDepartmentGpuDraft(department.name, 'Weight within rank', 3);
                await nodePools.editDepartmentGpuDraft(department.name, 'Max GPU allocation', 7);

                await nodePools.selectSchedulingMode('proportional');
                await nodePools.selectSchedulingMode('ranked');
                const reopenedWeight = await nodePools.openDepartmentGpuEditor(
                    department.name,
                    'Weight within rank'
                );
                await expect(reopenedWeight.getByRole('spinbutton')).toHaveValue('3');
                await reopenedWeight.getByRole('spinbutton').press('Escape');
                await nodePools.selectSchedulingMode('guaranteed');
                await nodePools.editGuaranteedGpuDraft(department.name, 2);
                await nodePools.selectSchedulingMode('proportional');
                await nodePools.editDepartmentGpuDraft(department.name, 'Weight', 5);
                await nodePools.selectSchedulingMode('guaranteed');
                const quota = await nodePools.openDepartmentGpuEditor(department.name, 'Guaranteed GPUs');
                await expect(quota.getByRole('spinbutton')).toHaveValue('2');
                await quota.getByRole('spinbutton').press('Escape');
                await nodePools.selectSchedulingMode('ranked');
                const reopenedMax = await nodePools.openDepartmentGpuEditor(
                    department.name,
                    'Max GPU allocation'
                );
                await expect(reopenedMax.getByRole('spinbutton')).toHaveValue('7');
                await reopenedMax.getByRole('spinbutton').press('Escape');
                await nodePools.selectSchedulingMode('proportional');
                const reopenedProportionalWeight = await nodePools.openDepartmentGpuEditor(
                    department.name,
                    'Weight'
                );
                await expect(reopenedProportionalWeight.getByRole('spinbutton')).toHaveValue('5');
                await reopenedProportionalWeight.getByRole('spinbutton').press('Escape');
                await page.getByTestId('wizard-step-item-topology').click();
                await page.getByTestId('unsaved-changes-discard').click();
                await nodePools.openSchedulingStep(ranked.name);
                await expect(nodePools.schedulingMode('ranked')).toBeChecked();
                expect((await orgUnitUtils.getDepartment(department.id)).resources).toEqual(before);
                expect(writes).toEqual([]);
            });

            test('Verify which Node Pool scheduling mode changes can be saved (T6736352)', async () => {
                test.setTimeout(180_000);
                const nodePools = new NodePoolPage(page);

                for (const kind of ['department', 'project'] as const) {
                    await test.step(`Block Ranked to Proportional with a non-default ${kind} rank`, async () => {
                        const ranked = await createSchedulingModePool(pools, 'ranked', { limits: true });
                        const department = await resources.createDepartment(ranked.id);
                        const unit =
                            kind === 'department'
                                ? department
                                : await resources.createProject(department, ranked.id);
                        const scope = { nodePoolId: ranked.id, nodePoolName: ranked.name };
                        const { response } = await orgUnitUtils.patchPoolResources(
                            { kind, id: unit.id, name: unit.name },
                            scope,
                            { rank: 'High' }
                        );
                        expect(response.statusCode).toBe(StatusCodes.OK);

                        await nodePools.openSchedulingStep(ranked.name);
                        await nodePools.selectSchedulingMode('proportional');
                        const [save] = await Promise.all([
                            page.waitForResponse((response) => {
                                const request = response.request();
                                return (
                                    ['PATCH', 'PUT'].includes(request.method()) &&
                                    new URL(response.url()).pathname === `${NODE_POOLS_API}/${ranked.id}`
                                );
                            }),
                            page.getByTestId('scheduling-save-close').click()
                        ]);
                        expect(save.ok()).toBe(false);
                        expect(await save.text()).toMatch(/non.default rank|turn off ranks|disable ranks/i);
                        await expect(
                            page.getByText('Update scheduling settings failed', { exact: true })
                        ).toBeVisible();
                        expect(
                            (await nodePoolUtils.getNodePoolById(ranked.id)).body.schedulingCapabilities
                        ).toMatchObject({
                            quota: false,
                            ranks: true
                        });
                        const savedUnit =
                            kind === 'department'
                                ? await orgUnitUtils.getDepartment(unit.id)
                                : await orgUnitUtils.getProject(unit.id);
                        expect(
                            savedUnit.resources.find(({ nodePool }) => nodePool.id === ranked.id)?.rank
                        ).toBe('High');
                    });
                }

                const ranked = await createSchedulingModePool(pools, 'ranked', { limits: true });
                const proportional = await createSchedulingModePool(pools, 'proportional');
                const read = async (id: string): Promise<SchedulingCapabilities> =>
                    (await nodePoolUtils.getNodePoolById(id)).body.schedulingCapabilities;
                const saveMode = async (pool: Nodepool, mode: SchedulingMode): Promise<void> => {
                    await nodePools.openSchedulingStep(pool.name);
                    await nodePools.selectSchedulingMode(mode);
                    if (mode === 'guaranteed') {
                        await expect(
                            nodePools
                                .schedulingMode('guaranteed')
                                .getByText(/^Mode can't be changed after saving$/)
                        ).toBeVisible();
                    }
                    await nodePools.saveSchedulingAndClose();
                    await expect
                        .poll(() => read(pool.id))
                        .toMatchObject({
                            quota: schedulingModeCapabilities[mode].quota,
                            ranks: schedulingModeCapabilities[mode].ranks
                        });
                    await nodePools.openSchedulingStep(pool.name);
                    await expect(nodePools.schedulingMode(mode)).toBeChecked();
                };

                await test.step('Switch Proportional to Ranked and Ranked to Proportional', async () => {
                    await saveMode(proportional, 'ranked');
                    await saveMode(ranked, 'proportional');
                });
                for (const pool of [proportional, ranked]) {
                    await test.step(`Lock the saved Guaranteed quota mode on ${pool.name}`, async () => {
                        await saveMode(pool, 'guaranteed');
                        await expect(nodePools.schedulingMode('proportional')).toBeDisabled();
                        await expect(nodePools.schedulingMode('ranked')).toBeDisabled();
                    });
                }
            });

            test('Verify allocation reset confirmation when disabling CPU quota or Max GPU allocation (T6736342)', async () => {
                test.setTimeout(180_000);
                for (const setting of [
                    {
                        aid: 'cpu-quota-toggle',
                        label: 'Disable CPU Quota?',
                        capability: 'cpuQuota',
                        name: 'CPU quota'
                    },
                    {
                        aid: 'max-allocation-toggle',
                        label: 'Disable Max GPU Allocation?',
                        capability: 'limits',
                        name: 'Max GPU allocation'
                    }
                ] as const) {
                    await test.step(`Confirm or cancel the ${setting.name} reset on a Guaranteed quota pool`, async () => {
                        const pool = await createSchedulingModePool(pools, 'guaranteed', {
                            cpuQuota: true,
                            limits: true
                        });
                        const scope = { nodePoolId: pool.id, nodePoolName: pool.name };
                        const department = await resources.createDepartment(pool.id, 4);
                        const project = await resources.createProject(department, pool.id);
                        const read = async (): Promise<Array<Resources | undefined>> => {
                            const units = await Promise.all([
                                orgUnitUtils.getDepartment(department.id),
                                orgUnitUtils.getProject(project.id)
                            ]);
                            return units.map(({ resources }) =>
                                resources.find(({ nodePool }) => nodePool.id === pool.id)
                            );
                        };
                        const values = {
                            gpu: { deserved: 2, limit: 5 },
                            cpu: { deserved: 1000 },
                            memory: { deserved: 1024, units: Units.Mib }
                        };
                        expect(
                            (
                                await orgUnitUtils.patchPoolResources(
                                    { kind: 'department', id: department.id, name: department.name },
                                    scope,
                                    values
                                )
                            ).response.statusCode
                        ).toBe(StatusCodes.OK);
                        expect(
                            (
                                await orgUnitUtils.patchPoolResources(
                                    { kind: 'project', id: project.id, name: project.name },
                                    scope,
                                    values
                                )
                            ).response.statusCode
                        ).toBe(StatusCodes.OK);
                        const baseline = await read();
                        const nodePools = new NodePoolPage(page);

                        await nodePools.openSchedulingStep(pool.name);
                        const advanced = await nodePools.openAdvancedSchedulingSettings();
                        const switchControl = advanced.getByTestId(setting.aid);
                        const dialog = page.getByRole('dialog', { name: setting.label });
                        await switchControl.click();
                        await expect(dialog).toBeVisible();
                        await dialog.getByTestId('keep-setting-enabled').click();
                        await expect(dialog).toBeHidden();
                        expect(await read()).toEqual(baseline);
                        expect(
                            (await nodePoolUtils.getNodePoolById(pool.id)).body.schedulingCapabilities[
                                setting.capability
                            ]
                        ).toBe(true);

                        await switchControl.click();
                        await dialog.getByTestId('confirm-disable-setting').click();
                        await nodePools.saveSchedulingAndClose();
                        await expect
                            .poll(
                                async () =>
                                    (await nodePoolUtils.getNodePoolById(pool.id)).body
                                        .schedulingCapabilities[setting.capability]
                            )
                            .toBe(false);
                        if (setting.capability === 'cpuQuota') {
                            await expect
                                .poll(async () =>
                                    (await read()).map((row) => [
                                        row?.cpu?.deserved ?? -1,
                                        row?.memory?.deserved ?? -1
                                    ])
                                )
                                .toEqual([
                                    [-1, -1],
                                    [-1, -1]
                                ]);
                            expect((await read()).map((row) => row?.gpu?.limit)).toEqual(
                                baseline.map((row) => row?.gpu?.limit)
                            );
                        } else {
                            await expect
                                .poll(async () => (await read()).map((row) => row?.gpu?.limit ?? -1))
                                .toEqual([-1, -1]);
                            expect((await read()).map((row) => row?.gpu?.deserved)).toEqual(
                                baseline.map((row) => row?.gpu?.deserved)
                            );
                        }
                    });
                }
            });

            test('Initialize Custom weights from Guaranteed GPU quota (T6736351)', async () => {
                const pool = await createSchedulingModePool(pools, 'guaranteed');
                const scope = { nodePoolId: pool.id, nodePoolName: pool.name };
                const quotas = [2, 6];
                const departments = await Promise.all(
                    quotas.map((quota) => resources.createDepartment(pool.id, quota))
                );
                for (const [index, department] of departments.entries()) {
                    const { response } = await orgUnitUtils.patchPoolResources(
                        { kind: 'department', id: department.id, name: department.name },
                        scope,
                        { rank: 'High', gpu: { deserved: quotas[index] } }
                    );
                    expect(response.statusCode).toBe(StatusCodes.OK);
                }
                const nodePools = new NodePoolPage(page);
                await nodePools.openSchedulingStep(pool.name);
                const high = page.getByTestId('rank-High');
                if ((await high.getAttribute('aria-expanded')) === 'false') await high.click();
                const weights = departments.map((department) =>
                    entityRow(page, department.name).getByRole('button', {
                        name: `Weight within rank for ${department.name}:`
                    })
                );
                await expect(weights[0]).toBeDisabled();
                await expect(weights[1]).toBeDisabled();
                await expect(weights[0]).toHaveText('25%');
                await expect(weights[1]).toHaveText('75%');
                const advanced = await nodePools.openAdvancedSchedulingSettings();
                await advanced.getByTestId('radio-option-Custom').click();
                await expect(weights[0]).toHaveText('25%');
                await expect(weights[1]).toHaveText('75%');
                await expect(weights[0]).toBeEnabled();
                await nodePools.saveSchedulingAndClose();
                const readWeights = async (): Promise<Array<number | undefined>> => {
                    const saved = await Promise.all(
                        departments.map(({ id }) => orgUnitUtils.getDepartment(id))
                    );
                    return saved.map(
                        ({ resources }) =>
                            resources.find(({ nodePool }) => nodePool.id === pool.id)?.gpu?.overQuotaWeight
                    );
                };
                await expect.poll(readWeights).toEqual([2, 6]);
                await nodePools.openSchedulingStep(pool.name);
                await expect(high).toBeVisible();
                await nodePools.expandSchedulingRanks();
                await nodePools.editDepartmentGpuDraft(departments[0].name, 'Weight within rank', 4);
                await nodePools.saveSchedulingAndClose();
                await expect.poll(readWeights).toEqual([4, 6]);

                await nodePools.openSchedulingStep(pool.name);
                await (await nodePools.openAdvancedSchedulingSettings())
                    .getByTestId('radio-option-Automatic')
                    .click();
                await nodePools.saveSchedulingAndClose();
                await expect
                    .poll(
                        async () =>
                            (await nodePoolUtils.getNodePoolById(pool.id)).body.schedulingCapabilities
                                .adjustableWeights
                    )
                    .toBe(false);
            });

            test('Hide CPU allocation when the cluster has no CPU quota-enabled pools (T6736347)', async () => {
                const existing = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();
                expect(
                    existing.filter(({ schedulingCapabilities }) => schedulingCapabilities?.cpuQuota)
                ).toEqual([]);
                const pool = await createSchedulingModePool(pools, 'guaranteed', { cpuQuota: true });
                const department = await resources.createDepartment(pool.id);
                const project = await resources.createProject(department, pool.id);
                const form = new OrgUnitsForm(page);
                const cpuStep = page.getByTestId('wizard-step-item-cpu-quota');
                const verifyForms = async (visible: boolean): Promise<void> => {
                    for (const { kind, entity } of [
                        { kind: 'departments', entity: department },
                        { kind: 'projects', entity: project }
                    ] as const) {
                        await form.openEditStep(kind, entity, 'gpu-quota');
                        if (visible) await expect(cpuStep).toBeVisible();
                        else await expect(cpuStep).toBeHidden();
                    }
                };

                await verifyForms(true);
                await nodePoolUtils.updateCapabilities(
                    { nodePoolId: pool.id, nodePoolName: pool.name },
                    { cpuQuota: false }
                );
                await expect
                    .poll(async () => {
                        const current = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();
                        return current.every(
                            ({ schedulingCapabilities }) => schedulingCapabilities?.cpuQuota === false
                        );
                    })
                    .toBe(true);
                await verifyForms(false);
                await nodePoolUtils.updateCapabilities(
                    { nodePoolId: pool.id, nodePoolName: pool.name },
                    { cpuQuota: true }
                );
                await verifyForms(true);
            });

            test('Validate Project CPU and memory on the selected pool (T6736344)', async () => {
                const first = await createSchedulingModePool(pools, 'guaranteed', { cpuQuota: true });
                const second = await createSchedulingModePool(pools, 'guaranteed', { cpuQuota: true });
                const department = await resources.createDepartment(first.id);
                const project = await resources.createProject(department, first.id);
                const departmentScope = {
                    kind: 'department',
                    id: department.id,
                    name: department.name
                } as const;
                const projectScope = { kind: 'project', id: project.id, name: project.name } as const;
                const firstPool = { nodePoolId: first.id, nodePoolName: first.name };
                const secondPool = { nodePoolId: second.id, nodePoolName: second.name };
                await orgUnitUtils.patchPoolResources(departmentScope, firstPool, {
                    cpu: { deserved: 16000 },
                    memory: { deserved: 32, units: Units.Gb }
                });
                await orgUnitUtils.patchPoolResources(departmentScope, secondPool, {
                    cpu: { deserved: 24000 },
                    memory: { deserved: 48, units: Units.Gb }
                });
                await orgUnitUtils.patchPoolResources(projectScope, secondPool, {
                    cpu: { deserved: 8000 },
                    memory: { deserved: 16, units: Units.Gb }
                });

                // Use a deterministic reported usage fixture while retaining real policy and save requests.
                await page.route(`**${ORG_UNIT_API}/projects/${project.id}`, async (route) => {
                    if (route.request().method() !== 'GET') {
                        await route.fallback();
                        return;
                    }
                    const response = await route.fetch();
                    if (!response.ok()) {
                        await route.fulfill({ response });
                        return;
                    }
                    const body: Project = await response.json();
                    const others = (body.status?.nodePoolQuotaStatuses ?? []).filter(
                        ({ nodePoolName }) => nodePoolName !== first.name
                    );
                    await route.fulfill({
                        response,
                        json: {
                            ...body,
                            status: {
                                ...body.status,
                                nodePoolQuotaStatuses: [
                                    ...others,
                                    {
                                        nodePoolId: first.id,
                                        nodePoolName: first.name,
                                        allocatedNonPreemptible: { cpu: 2000, memory: 4000 }
                                    }
                                ]
                            }
                        }
                    });
                });

                const form = new OrgUnitsForm(page);
                const cpu = page.getByLabel('CPUs (Cores)');
                const memory = page.getByLabel('CPU memory');
                const save = page.getByTestId('save-cpu-allocation');
                const read = async (id: string): Promise<Resources | undefined> =>
                    (await orgUnitUtils.getProject(project.id)).resources.find(
                        ({ nodePool }) => nodePool.id === id
                    );
                const openFirst = async (): Promise<void> => {
                    await form.openEditStep('projects', project, 'cpu-quota');
                    await form.selectSchedulingPool(first.name);
                };
                const baselinePolicy = await apiUtils.isLimitOverQuotaSubscriptionEnabled();
                const secondBaseline = await read(second.id);

                try {
                    await apiUtils.disableLimitOverQuotaSubscription();
                    await openFirst();
                    await expect(cpu).toHaveAttribute('placeholder', 'Unlimited');
                    await expect(memory).toHaveAttribute('placeholder', 'Unlimited');
                    await expect(cpu).toHaveValue('');
                    await expect(memory).toHaveValue('');
                    await form.selectCpuMemoryUnit('GB');
                    await form.fillCpusInput(6);
                    await form.fillCpuMemoryInput(12);
                    expect((await form.savePoolCpuAllocation('projects')).ok()).toBe(true);
                    await expect
                        .poll(() => read(first.id))
                        .toMatchObject({
                            cpu: { deserved: 6000 },
                            memory: { deserved: 12, units: Units.Gb }
                        });
                    await openFirst();
                    await form.selectCpuMemoryUnit('MB');
                    await expect(memory).toHaveValue('12000');
                    expect((await form.savePoolCpuAllocation('projects')).ok()).toBe(true);
                    await expect
                        .poll(() => read(first.id))
                        .toMatchObject({ memory: { deserved: 12000, units: Units.Mb } });

                    await apiUtils.enableLimitOverQuotaSubscription();
                    await openFirst();
                    await cpu.fill('17');
                    await expect(save).toBeDisabled();
                    await cpu.fill('1');
                    await expect(save).toBeDisabled();
                    await cpu.fill('6');
                    await memory.fill('33000');
                    await expect(save).toBeDisabled();
                    await memory.fill('2000');
                    await expect(save).toBeDisabled();
                    await memory.fill('12000');
                    await expect(save).toBeEnabled();
                    await form.selectSchedulingPool(second.name);
                    await cpu.fill('17');
                    await expect(save).toBeEnabled();
                    await cpu.fill('8');
                    await form.selectSchedulingPool(first.name);

                    await apiUtils.disableLimitOverQuotaSubscription();
                    await openFirst();
                    await cpu.fill('17');
                    expect((await form.savePoolCpuAllocation('projects')).ok()).toBe(true);
                    await expect.poll(() => read(first.id)).toMatchObject({ cpu: { deserved: 17000 } });
                    await form.clearCpusInput();
                    await form.clearCpuMemoryInput();
                    expect((await form.savePoolCpuAllocation('projects')).ok()).toBe(true);
                    await expect
                        .poll(() => read(first.id))
                        .toMatchObject({ cpu: { deserved: -1 }, memory: { deserved: -1 } });
                    await openFirst();
                    await expect(cpu).toHaveValue('');
                    await expect(memory).toHaveValue('');
                    expect(await read(second.id)).toEqual(secondBaseline);
                } finally {
                    try {
                        const { response } = await orgUnitUtils.patchPoolResources(projectScope, firstPool, {
                            cpu: { deserved: 4000 },
                            memory: { deserved: 8, units: Units.Gb }
                        });
                        expect(response.statusCode).toBe(StatusCodes.OK);
                        await expect
                            .poll(() => read(first.id))
                            .toMatchObject({
                                cpu: { deserved: 4000 },
                                memory: { deserved: 8, units: Units.Gb }
                            });
                    } finally {
                        await restoreQuotaPolicy(baselinePolicy);
                    }
                }
            });

            test('Filter Ranked Departments and move the selected rows (T6736360)', async () => {
                const pool = await createSchedulingModePool(pools, 'ranked');
                const scope = { nodePoolId: pool.id, nodePoolName: pool.name };
                const departments = await Promise.all([
                    resources.createDepartment(pool.id),
                    resources.createDepartment(pool.id),
                    resources.createDepartment(pool.id)
                ]);
                const [first, second, control] = departments;
                for (const { id, name } of departments) {
                    const { response } = await orgUnitUtils.patchPoolResources(
                        { kind: 'department', id, name },
                        scope,
                        { rank: id === control.id ? 'High' : 'Low' }
                    );
                    expect(response.statusCode).toBe(StatusCodes.OK);
                }
                const nodePools = new NodePoolPage(page);
                await nodePools.openSchedulingStep(pool.name);
                const low = page.getByTestId('rank-Low');
                const high = page.getByTestId('rank-High');
                await expect(low).toBeVisible();
                await nodePools.searchByName(`missing-${first.name}`);
                await expect(
                    page.getByText('No departments match your filters', { exact: true })
                ).toBeVisible();
                await page.getByRole('button', { name: 'Clear search', exact: true }).click();
                await expect(high).toBeVisible();
                await nodePools.expandSchedulingRanks();
                await expect(entityRow(page, control.name)).toBeVisible();

                await page.getByRole('button', { name: 'Add filter', exact: true }).click();
                await page.getByRole('menuitem', { name: 'Department', exact: true }).click();
                await page.getByRole('textbox', { name: 'Department', exact: true }).fill(first.name);
                await page.getByRole('button', { name: /^apply$/i }).click();
                await expect(high).toBeHidden();
                await expect(low).toBeVisible();
                await nodePools.expandSchedulingRanks();
                await expect(entityRow(page, first.name)).toBeVisible();
                await expect(entityRow(page, second.name)).toBeHidden();

                await nodePools.openSchedulingStep(pool.name);
                await page.getByRole('button', { name: 'Add filter', exact: true }).click();
                await page.getByRole('menuitem', { name: 'Rank', exact: true }).click();
                await page
                    .getByRole('group', { name: 'Rank', exact: true })
                    .getByRole('checkbox', { name: 'Low', exact: true })
                    .click();
                await page.getByRole('button', { name: /^apply$/i }).click();
                await expect(high).toBeHidden();
                await expect(low).toBeVisible();
                await nodePools.expandSchedulingRanks();
                await expect(entityRow(page, first.name)).toBeVisible();
                await expect(entityRow(page, second.name)).toBeVisible();
                await expect(entityRow(page, control.name)).toBeHidden();

                await nodePools.openSchedulingStep(pool.name);
                if ((await low.getAttribute('aria-expanded')) === 'false') await low.click();
                await nodePools.moveDepartmentsToRank([first.name, second.name], 'High');
                await nodePools.saveSchedulingAndClose();
                await nodePools.openSchedulingStep(pool.name);
                if ((await high.getAttribute('aria-expanded')) === 'false') await high.click();
                for (const { id, name } of departments) {
                    await expect(entityRow(page, name)).toBeVisible();
                    const saved = (await orgUnitUtils.getDepartment(id)).resources.find(
                        ({ nodePool }) => nodePool.id === pool.id
                    );
                    expect(saved?.rank).toBe('High');
                }
            });

            test('Validate pool capacity and child Project quota when saving a Department (T6736361)', async () => {
                const pool = await createSchedulingModePool(pools, 'guaranteed');
                const department = await resources.createDepartment(pool.id, 4);
                const other = await resources.createDepartment(pool.id, 3);
                const project = await resources.createProject(department, pool.id);
                const scope = { nodePoolId: pool.id, nodePoolName: pool.name };
                const { response } = await orgUnitUtils.patchPoolResources(
                    { kind: 'project', id: project.id, name: project.name },
                    scope,
                    { gpu: { deserved: 3 } }
                );
                expect(response.statusCode).toBe(StatusCodes.OK);
                await mockSchedulingGpuCapacity(page, pool, 8);
                const nodePools = new NodePoolPage(page);
                const readQuota = async ({ id }: Department): Promise<number | undefined> => {
                    const { resources } = await orgUnitUtils.getDepartment(id);
                    return resources.find(({ nodePool }) => nodePool.id === pool.id)?.gpu?.deserved;
                };
                const baselinePolicy = await apiUtils.isLimitOverQuotaSubscriptionEnabled();

                try {
                    if (baselinePolicy) await apiUtils.disableLimitOverQuotaSubscription();
                    const existing = await orgUnitUtils.getDepartments(undefined, { allPages: true });
                    for (const { id, name } of existing) {
                        if (id === department.id || id === other.id) continue;
                        const { response: quotaUpdate } = await orgUnitUtils.patchPoolResources(
                            { kind: 'department', id, name },
                            scope,
                            { gpu: { deserved: 0 } }
                        );
                        expect(quotaUpdate.statusCode).toBe(StatusCodes.OK);
                    }
                    await nodePools.openSchedulingStep(pool.name);
                    await nodePools.editGuaranteedGpuDraft(other.name, 5);
                    await expect(
                        page.getByText(/total assigned quota exceeds the node pool's total by 1/i)
                    ).toBeVisible();
                    await nodePools.saveSchedulingAndClose();
                    await expect.poll(() => readQuota(other)).toBe(5);
                    await orgUnitUtils.patchPoolResources(
                        { kind: 'department', id: other.id, name: other.name },
                        scope,
                        { gpu: { deserved: 3 } }
                    );

                    await apiUtils.enableLimitOverQuotaSubscription();
                    await nodePools.openSchedulingStep(pool.name);
                    const editor = await nodePools.openDepartmentGpuEditor(
                        department.name,
                        'Guaranteed GPUs'
                    );
                    await editor.getByRole('spinbutton').fill('2');
                    await editor.getByRole('button', { name: /^apply$/i }).click();
                    await expect(
                        editor.getByText(/less than the quota assigned to its subordinate projects/i)
                    ).toBeVisible();
                    expect(await readQuota(department)).toBe(4);

                    await apiUtils.disableLimitOverQuotaSubscription();
                    await nodePools.openSchedulingStep(pool.name);
                    const warningEditor = await nodePools.openDepartmentGpuEditor(
                        department.name,
                        'Guaranteed GPUs'
                    );
                    await warningEditor.getByRole('spinbutton').fill('2');
                    await expect(warningEditor.getByRole('status')).toContainText(
                        /less than the quota assigned to its subordinate projects/i
                    );
                    await warningEditor.getByRole('button', { name: /^apply$/i }).click();
                    await expect(warningEditor).toBeHidden();
                    await nodePools.saveSchedulingAndClose();
                    await nodePools.openSchedulingStep(pool.name);
                    await expect(
                        entityRow(page, department.name).getByRole('button', {
                            name: `Guaranteed GPUs for ${department.name}: 2`,
                            exact: true
                        })
                    ).toBeVisible();
                    expect(await readQuota(department)).toBe(2);
                } finally {
                    // Restore the allocations before re-enabling validation of child quotas.
                    try {
                        const { response } = await orgUnitUtils.patchPoolResources(
                            { kind: 'department', id: department.id, name: department.name },
                            scope,
                            { gpu: { deserved: 4 } }
                        );
                        expect(response.statusCode).toBe(StatusCodes.OK);
                        await expect.poll(() => readQuota(department)).toBe(4);
                    } finally {
                        await restoreQuotaPolicy(baselinePolicy);
                    }
                }
            });

            test('Save Department and Project CPU and memory for the selected pool (T6736338)', async () => {
                const clusterPools = await nodePoolUtils.getAllNodePoolsByClusterAndValidate();
                const worker = new NodePoolDiscoveryFixture();
                workers.push(worker);
                const enabled = await worker.createReadySchedulingPool({
                    ...schedulingModeCapabilities.guaranteed,
                    cpuQuota: true
                });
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
                        cpu: 6,
                        memory: 12288
                    },
                    {
                        kind: 'projects',
                        entity: project,
                        get: (): Promise<Project> => orgUnitUtils.getProject(project.id),
                        cpu: 2,
                        memory: 4096
                    }
                ] as const;

                for (const { kind, entity, get, cpu, memory } of allocations) {
                    await test.step(`Save and reopen CPU allocation for ${entity.name}`, async () => {
                        const before = (await get()).resources.find(
                            (entry) => entry.nodePool.id === disabled.id
                        );
                        await form.openEditStep(kind, entity, 'cpu-quota');
                        await expect(
                            enabledPool,
                            `The ${kind} CPU step should show per-pool selection`
                        ).toBeVisible();
                        await enabledPool.click();
                        await expect(disabledPool).toBeDisabled();
                        await expect(disabledPool).toHaveAccessibleDescription(/To enable CPU quota/);
                        await disabledPool.press('Enter');
                        await expect(enabledPool).toHaveAttribute('aria-current', 'true');

                        await form.fillCpusInput(cpu);
                        await form.fillCpuMemoryInput(memory);
                        const saved = await form.savePoolCpuAllocation(kind);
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
                        const after = (await get()).resources.find(
                            (entry) => entry.nodePool.id === disabled.id
                        );
                        expect(after?.cpu).toEqual(before?.cpu);
                        expect(after?.memory).toEqual(before?.memory);
                    });
                }
            });

            test('Validate Department Max GPU allocation in Node Pool Scheduling (T6736341)', async () => {
                test.setTimeout(180_000);
                const nodePools = new NodePoolPage(page);
                const limitField = 'Max GPU allocation';

                await test.step('Keep Apply enabled when Max GPU allocation is below the guarantee', async () => {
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

                    await nodePools.openSchedulingStep(pool.name);
                    const editor = await nodePools.openDepartmentGpuEditor(department.name, limitField);
                    const amount = editor.getByRole('spinbutton', { name: limitField, exact: true });
                    const apply = editor.getByRole('button', { name: /^apply$/i });

                    await expect(amount).toHaveValue('5');
                    await amount.fill('2');
                    await expect(apply).toBeEnabled();
                    await apply.click();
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
                    await test.step(`Save and reopen Department Max GPU allocation of ${label}`, async () => {
                        const pool = await createSchedulingWizardPool(pools, true);
                        const department = await resources.createDepartment(pool.id);
                        const { response } = await orgUnitUtils.patchPoolResources(
                            { kind: 'department', id: department.id, name: department.name },
                            { nodePoolId: pool.id, nodePoolName: pool.name },
                            { gpu: { deserved: 0, limit: 5 } }
                        );
                        expect(response.statusCode).toBe(StatusCodes.OK);
                        const readGpu = async (): Promise<
                            { deserved: number; limit: number } | undefined
                        > => {
                            const { resources: rows } = await orgUnitUtils.getDepartment(department.id);
                            const gpu = rows.find((entry) => entry.nodePool.id === pool.id)?.gpu;
                            return gpu && { deserved: gpu.deserved, limit: gpu.limit ?? -1 };
                        };

                        const row = entityRow(page, department.name);
                        await nodePools.openSchedulingStep(pool.name);
                        await nodePools.editDepartmentGpuDraft(department.name, limitField, input);
                        await nodePools.saveSchedulingAndClose();
                        await expect.poll(readGpu).toMatchObject({ deserved: 0, limit });

                        await nodePools.openSchedulingStep(pool.name);
                        const reopened = await nodePools.openDepartmentGpuEditor(department.name, limitField);
                        const amount = reopened.getByRole('spinbutton', { name: limitField, exact: true });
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

            function trackSimulationRequests(): string[] {
                const requests: string[] = [];
                page.on('request', (request) => {
                    const path = new URL(request.url()).pathname;
                    if (path.endsWith('/fair-share-simulation')) requests.push(path);
                });

                return requests;
            }

            test('Verify GPU simulation is unavailable with no GPUs or no eligible rows (T6736348)', async () => {
                test.setTimeout(180_000);
                const nodePools = new NodePoolPage(page);
                const toggle = page.getByTestId('simulate-demand');
                const requests = trackSimulationRequests();

                await test.step('Disable GPU simulation when the Node Pool has no discovered nodes', async () => {
                    const pool = await createSchedulingWizardPool(pools);
                    await nodePools.openSchedulingStep(pool.name);
                    await expect(page.getByTestId('pool-gpu-capacity')).toHaveText('Empty');
                    await expect(toggle).toBeDisabled();
                    expect(requests).toEqual([]);
                });

                for (const { capacity, label, state } of [
                    { capacity: undefined, label: 'Unknown', state: 'missing GPU metrics' },
                    { capacity: 0, label: '0 GPUs', state: 'measured zero GPUs' }
                ]) {
                    await test.step(`Disable GPU simulation with ${state}`, async () => {
                        const pool = await createSchedulingWizardPool(pools);
                        const department = await resources.createDepartment(pool.id);
                        const responses = await mockSchedulingGpuCapacity(page, pool, capacity);
                        try {
                            await nodePools.openSchedulingStep(pool.name);
                            await expect
                                .poll(() => responses.at(-1)?.measurements)
                                .toHaveLength(capacity === undefined ? 0 : 1);
                            if (capacity !== undefined) {
                                expect(responses.at(-1)?.measurements).toMatchObject([
                                    { type: MetricsType.TotalGpu, values: [{ value: String(capacity) }] }
                                ]);
                            }
                            await expect(entityRow(page, department.name)).toBeVisible();
                            await expect(page.getByTestId('pool-gpu-capacity')).toHaveText(label);
                            await expect(
                                page.getByRole('group', { name: 'Simulate workload demand' })
                            ).toHaveAccessibleDescription(/no GPUs were found/);
                            await expect(toggle).toBeDisabled();
                            await toggle.press('Space');
                            await expect(toggle).toHaveAttribute('aria-checked', 'false');
                            expect(requests).toEqual([]);
                        } finally {
                            await page.unrouteAll({ behavior: 'ignoreErrors' });
                        }
                    });
                }

                await test.step('Disable GPU simulation for a Department with no Projects', async () => {
                    const defaultPool = await nodePoolUtils.getDefaultNodePoolFromCluster(
                        flowRootState.users.system_administrator.accessToken
                    );
                    const department = await resources.createDepartment(defaultPool.id);
                    const form = new OrgUnitsForm(page);
                    const capacity = page.getByTestId('projects-gpu-capacity');
                    await form.openEditStep('departments', department, 'projects');
                    await expect(capacity).toBeVisible();
                    if (await page.getByTestId('node-pools-priority-list').isVisible()) {
                        await form.selectSchedulingPool(defaultPool.name);
                    }
                    await expect(page.getByTestId(`department-projects-${defaultPool.name}`)).toBeVisible();
                    await expect(capacity).toHaveText(/(?:\/|^)[1-9]\d*\s*GPUs/);
                    await expect(page.getByText('No projects yet', { exact: true })).toBeVisible();
                    await expect(toggle).toBeDisabled();
                    await toggle.press('Space');
                    await expect(toggle).toHaveAttribute('aria-checked', 'false');
                    expect(requests).toEqual([]);
                });
            });

            test('Persist Node Pool advanced scheduling, topology, and placement settings (T6736353)', async () => {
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
                    await expect(window.getByRole('spinbutton', { name: 'Hours', exact: true })).toHaveValue(
                        '1'
                    );
                    await expect(
                        runtime.getByRole('spinbutton', { name: 'Minutes', exact: true })
                    ).toHaveValue('5');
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
                departmentViewer = roles.find(
                    (role) => role.name === PROPERTY_TO_ROLE_MAPPING.department_viewer
                );
                expect(departmentViewer, 'Expected the built-in Department viewer role').toBeDefined();
                // Wizard startup reads tenant settings and minimal metadata even for scoped users.
                bootstrapRole = await permissions.createRole(
                    'wizard-bootstrap-reader',
                    wizardBootstrapGrants
                );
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
                await permissions.grant(
                    clusterReader,
                    departmentViewer,
                    ScopeType.Cluster,
                    flowRootState.cluster.uuid
                );
                await permissions.grant(
                    departmentReader,
                    departmentViewer,
                    ScopeType.Department,
                    department.id
                );
            });

            test.afterAll('Remove temporary permissions and their fixtures', async () => {
                try {
                    await permissions.cleanup();
                } finally {
                    await fixtures.cleanup();
                }
            });

            test('Require cluster-wide updates for Scheduling settings', async () => {
                const pools: SchedulingPool[] = [];
                try {
                    const pool = await createSchedulingModePool(pools, 'guaranteed', {
                        cpuQuota: true,
                        limits: true
                    });
                    const user = await permissions.createUser('wizard-scoped-editor');
                    const editor = (await authorizationUtils.getRoles()).find(
                        ({ name }) => name === PROPERTY_TO_ROLE_MAPPING.editor
                    );
                    expect(editor).toBeDefined();
                    await permissions.grant(user, poolRole, ScopeType.Cluster, flowRootState.cluster.uuid);
                    await permissions.grant(
                        user,
                        bootstrapRole,
                        ScopeType.Tenant,
                        String(flowRootState.cluster.tenantId)
                    );
                    await permissions.grant(user, editor, ScopeType.Department, department.id);

                    await withSchedulingFormUser(
                        page,
                        user,
                        async (scopedPage) => {
                            const writes = await rejectSchedulingWrites(scopedPage);
                            const nodePools = new NodePoolPage(scopedPage);
                            await nodePools.openSchedulingStep(pool.name);
                            const advanced = await nodePools.openAdvancedSchedulingSettings();
                            await expect(advanced.getByTestId('cpu-quota-toggle')).toBeDisabled();
                            await expect(advanced.getByTestId('max-allocation-toggle')).toBeDisabled();
                            const custom = advanced.getByRole('radio').filter({
                                has: scopedPage.getByTestId('radio-option-Custom')
                            });
                            if (await custom.isEnabled()) {
                                await custom.click();
                                await expect(
                                    scopedPage.getByText(
                                        /requires update permission for all departments and projects/i
                                    )
                                ).toBeVisible();
                                await expect(scopedPage.getByTestId('scheduling-save-close')).toBeDisabled();
                            } else {
                                await expect(custom).toBeDisabled();
                            }
                            expect(writes).toEqual([]);
                        },
                        [{ resource: ResourceType.Department, action: Action.Update }]
                    );
                    expect(
                        (await nodePoolUtils.getNodePoolById(pool.id)).body.schedulingCapabilities
                    ).toMatchObject({
                        adjustableWeights: false,
                        cpuQuota: true,
                        limits: true
                    });
                } finally {
                    await nodePoolUtils.cleanupSchedulingPools(pools);
                    expect(pools).toEqual([]);
                }
            });

            test('Open Department and out-of-scope Project allocations in view-only mode (T6736340)', async () => {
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

            test('Verify Department permissions in Node Pool Scheduling (T6736349)', async () => {
                test.setTimeout(180_000);
                for (const scenario of [
                    { role: 'clusterReader', scope: 'cluster Department read', own: true, other: true },
                    { role: 'departmentReader', scope: 'scoped Department read', own: true, other: false },
                    { role: 'poolOnlyReader', scope: 'no Department read', own: false, other: false }
                ] as const) {
                    const user = { clusterReader, departmentReader, poolOnlyReader }[scenario.role];
                    const url = new URL(`/node-pools/edit/${encodeURIComponent(poolId)}`, config.tenantUrl);
                    url.searchParams.set('stepName', 'scheduling');

                    await test.step(`Verify and close Node Pool Scheduling with ${scenario.scope}`, async () => {
                        await withSchedulingFormUser(
                            page,
                            user,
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
                                        waitForPost(
                                            reader,
                                            `${ORG_UNIT_API}/node-pools/${poolId}/fair-share-simulation`
                                        ),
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

                                await reader.goto(url.href);
                                await reader.getByTestId('scheduling-close').click();
                                await expect(reader).toHaveURL(
                                    (destination) => destination.pathname === '/node-pools'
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

            test('Verify create permissions and administrator access for new Departments and Projects (T6736350)', async () => {
                test.setTimeout(180_000);

                await test.step('Hide or disable create actions for the scoped reader', async () => {
                    await withSchedulingFormUser(
                        page,
                        departmentReader,
                        async (reader) => {
                            const writes = await rejectSchedulingWrites(reader);
                            for (const kind of ['departments', 'projects']) {
                                await reader.goto(new URL(`/${kind}`, config.tenantUrl).href);
                                await expect(reader.getByTestId('page-title')).toBeVisible();
                                await expect(
                                    reader.getByTestId('primary-cta-btn').and(reader.locator(':enabled'))
                                ).toBeHidden();
                            }
                            const scheduling = new URL(
                                `/node-pools/edit/${encodeURIComponent(poolId)}`,
                                config.tenantUrl
                            );
                            scheduling.searchParams.set('stepName', 'scheduling');
                            await reader.goto(scheduling.href);
                            await expect(reader.getByTestId('scheduling-continue')).toBeVisible();
                            await expect(
                                reader.getByTestId('new-department').and(reader.locator(':enabled'))
                            ).toBeHidden();
                            await new OrgUnitsForm(reader).openEditStep(
                                'departments',
                                department,
                                'projects'
                            );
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

                await test.step('Grant Department administrator access during creation', async () => {
                    const departmentAdmin = await permissions.createUser('wizard-new-department-admin');
                    await permissions.grant(
                        departmentAdmin,
                        bootstrapRole,
                        ScopeType.Tenant,
                        String(flowRootState.cluster.tenantId)
                    );

                    const departmentName = resources.newName('departments', 'dept-admin-grant');
                    await openNewDepartment(page, departmentName);
                    await new OrgUnitsForm(page).selectAdministrator(
                        departmentAdmin.username,
                        'Department administrator'
                    );
                    const createdDepartment = await createOrgUnitThroughForm<Department>(
                        page,
                        'departments',
                        () => page.getByTestId('wizard-primary-btn').click()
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
                            await new OrgUnitsForm(admin).openEditStep(
                                'departments',
                                createdDepartment,
                                'scope-name'
                            );
                            await expect(
                                admin.getByRole('textbox', { name: 'Name', exact: true })
                            ).toHaveValue(createdDepartment.name);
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

                await test.step('Grant Project administrator access during creation', async () => {
                    const projectAdmin = await permissions.createUser('wizard-new-project-admin');
                    await permissions.grant(
                        projectAdmin,
                        bootstrapRole,
                        ScopeType.Tenant,
                        String(flowRootState.cluster.tenantId)
                    );

                    const projectName = resources.newName('projects', 'project-admin-grant');
                    await openNewProject(page, department, projectName);
                    await new OrgUnitsForm(page).selectAdministrator(
                        projectAdmin.username,
                        'Project administrator'
                    );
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
        });

        test.describe('Node Pool creation and discovery', () => {
            test('Verify Node Pool creation, discovery, and default scheduling mode (T6736345)', async () => {
                test.setTimeout(300_000);
                const nodePools = new NodePoolPage(page);

                const withDiscoveryFixture = async (
                    run: (discovery: NodePoolDiscoveryFixture) => Promise<void>
                ): Promise<void> => {
                    const discovery = new NodePoolDiscoveryFixture();
                    try {
                        await discovery.mockSelectorOptions(page);
                        await nodePools.navigateToNodePools();
                        await run(discovery);
                    } finally {
                        await page.unrouteAll({ behavior: 'ignoreErrors' });
                        await discovery.cleanup();
                    }
                };

                await test.step('Block a duplicate Node Pool name before submitting', async () => {
                    await withDiscoveryFixture(async (discovery) => {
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
                });

                for (const action of ['continue', 'close'] as const) {
                    await test.step(`Create Node Pool & ${action} defaults to Proportional`, async () => {
                        await withDiscoveryFixture(async (discovery) => {
                            await discovery.labelMatchingGpuNode();
                            await nodePools.openCreateNodePoolForm(
                                { name: discovery.name, labelKey: discovery.key, labelValue: discovery.name },
                                flowRootState.cluster.name
                            );
                            const submit =
                                action === 'continue'
                                    ? nodePools.createNodePoolContinueBtn
                                    : nodePools.createNodePoolCloseBtn;
                            const writes: string[] = [];
                            const onRequest = (request: {
                                method: () => string;
                                url: () => string;
                                postDataJSON: () => { name: string };
                            }): void => {
                                if (
                                    request.method() === 'POST' &&
                                    new URL(request.url()).pathname === NODE_POOLS_API
                                ) {
                                    writes.push(request.postDataJSON().name);
                                }
                            };
                            page.on('request', onRequest);
                            try {
                                const [created] = await Promise.all([
                                    waitForPost(page, NODE_POOLS_API),
                                    page.locator(submit).click()
                                ]);
                                expect(created.status()).toBe(StatusCodes.CREATED);
                                const pool: Nodepool = await created.json();
                                if (action === 'continue') {
                                    await expect(
                                        page.getByTestId('wizard-step-item-scheduling')
                                    ).toHaveAttribute('aria-current', 'step', { timeout: 35_000 });
                                    await expect(
                                        page.getByRole('button', { name: 'Retry', exact: true })
                                    ).toBeHidden();
                                } else {
                                    await expect(page).toHaveURL((url) => url.pathname === '/node-pools');
                                }
                                const saved = await nodePoolUtils.waitForClusterNodePoolPhase(pool.id, [
                                    NodepoolPhase.Ready
                                ]);
                                expect(saved.schedulingCapabilities).toMatchObject({
                                    ...schedulingModeCapabilities.proportional
                                });
                                if (action === 'close') await nodePools.openSchedulingStep(pool.name);
                                await expect(nodePools.schedulingMode('proportional')).toBeChecked();
                                expect(writes).toEqual([discovery.name]);
                                expect(await discovery.savedPools()).toHaveLength(1);
                            } finally {
                                page.off('request', onRequest);
                            }
                        });
                    });
                }

                await test.step('Continue once when Node Pool discovery reaches its timeout', async () => {
                    await withDiscoveryFixture(async (discovery) => {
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
        });
    });
});

test.describe(`Workload scheduling on a dedicated Node Pool, tags: ${tags.teams.loong} ${tags.tool.api} ${tags.resource.nodepools}`, () => {
    supportedFrom(SupportedVersions.V3_1)(function () {
        let fixture: NodePoolDiscoveryFixture;
        let workloadResources: SchedulingFormResources;
        let trainings: Training[];

        test.beforeEach('Reserve the workload fixtures', () => {
            fixture = new NodePoolDiscoveryFixture();
            workloadResources = new SchedulingFormResources();
            trainings = [];
        });

        test.afterEach('Delete workloads and org units before releasing the pool', async () => {
            const errors = await runCleanups([
                async (): Promise<void> => {
                    const deleted = await Promise.allSettled(
                        trainings.map(({ workloadId }) => workloadsCrudUtils.deleteTraining(workloadId))
                    );
                    expect(deleted.filter(({ status }) => status === 'rejected')).toEqual([]);
                },
                (): Promise<void> => workloadResources.cleanup(),
                (): Promise<void> => fixture.cleanup()
            ]);
            expect(errors, 'Workload scheduling cleanup failed').toEqual([]);
        });

        async function createPool(
            mode: SchedulingMode
        ): Promise<{ pool: Nodepool; capacity: number; node: string }> {
            let pool = await fixture.createReadySchedulingPool(schedulingModeCapabilities[mode]);
            let capacity = 0;
            await expect
                .poll(
                    async () => {
                        pool = (await nodePoolUtils.getNodePoolById(pool.id)).body;
                        capacity = (pool.gpuTypes ?? []).reduce((sum, type) => sum + type.totalDevices, 0);
                        return capacity;
                    },
                    { message: 'The dedicated pool needs at least four schedulable GPUs', timeout: 45000 }
                )
                .toBeGreaterThanOrEqual(4);
            return { pool, capacity, node: pool.status.nodes[0] };
        }

        async function createWorkloadProject(department: Department, pool: Nodepool): Promise<Project> {
            const project = await workloadResources.createProject(department, pool.id);
            await waitUtils.waitForNamespaceToExist(
                project.status?.namespace || Utils.namespaceFromProjectName(project.name)
            );
            return project;
        }

        async function submit(
            project: Project,
            pool: Nodepool,
            gpus: number,
            preemptibility: Preemptibility,
            name: string
        ): Promise<Training> {
            const { body, response } = await workloadsCrudUtils.createTraining(
                name,
                true,
                project.clusterId,
                project.id,
                {
                    image: config.quickStartImage.ubuntu,
                    command: 'sleep 1200',
                    nodePools: [pool.name],
                    compute: { gpuDevicesRequest: gpus, cpuCoreRequest: 0.1 },
                    preemptibility,
                    priorityClass: 'medium'
                }
            );
            trainings.push(body);
            expect(response.statusCode).toBe(StatusCodes.ACCEPTED);
            logger.info(
                `Submitted ${preemptibility} training ${body.name} (${body.workloadId}) requesting ${gpus} GPUs on pool ${pool.name}`
            );
            return body;
        }

        async function waitForPhase(training: Training, phase: Phase): Promise<void> {
            await workloadsCrudUtils.waitForWorkloadPhase(
                training.workloadId,
                phase,
                WorkloadType.TRAINING,
                Phase.Failed,
                90
            );
            logger.info(`Training ${training.name} reached phase ${phase}`);
        }

        async function expectPlacement(project: Project, training: Training, node: string): Promise<void> {
            const namespace = (await orgUnitUtils.getProject(project.id)).status.namespace;
            await expect
                .poll(async () => {
                    const pods = await kubeCli.listPodsOfJob(namespace, training.name);
                    return pods
                        .filter(({ status }) => status.phase === 'Running')
                        .map(({ spec }) => spec.nodeName);
                })
                .toEqual([node]);
        }

        async function verifyNonPreemptibleWorkloads(project: Project, pool: Nodepool): Promise<void> {
            const gpu = await submit(project, pool, 1, Preemptibility.NonPreemptible, 'mode-nonpreempt-gpu');
            const cpu = await submit(project, pool, 0, Preemptibility.NonPreemptible, 'mode-nonpreempt-cpu');
            await waitForPhase(cpu, Phase.Running);
            await waitForPhase(gpu, Phase.Pending);
        }

        test('Divide a Proportional pool between competing GPU workloads (T6736356)', async () => {
            test.setTimeout(300_000);
            const { pool, capacity, node } = await createPool('proportional');
            expect(capacity % 4, 'The worker capacity must support an exact 3:1 division').toBe(0);
            const parent = await workloadResources.createDepartment(pool.id);
            const projects = await Promise.all([
                createWorkloadProject(parent, pool),
                createWorkloadProject(parent, pool)
            ]);
            const scope = { nodePoolId: pool.id, nodePoolName: pool.name };
            for (const [index, project] of projects.entries()) {
                const { response } = await orgUnitUtils.patchPoolResources(
                    { kind: 'project', id: project.id, name: project.name },
                    scope,
                    { gpu: { overQuotaWeight: index === 0 ? 3 : 1 } }
                );
                expect(response.statusCode).toBe(StatusCodes.OK);
            }
            await test.step('Check non-preemptible GPU and CPU-only workloads', () =>
                verifyNonPreemptibleWorkloads(projects[0], pool));
            const competing: Training[][] = [[], []];
            for (let i = 0; i < capacity; i++) {
                for (const [index, project] of projects.entries()) {
                    competing[index].push(
                        await submit(project, pool, 1, Preemptibility.Preemptible, 'proportional-gpu')
                    );
                }
            }
            await expect
                .poll(
                    async () => {
                        const phases = await Promise.all(
                            competing.map((group) =>
                                Promise.all(
                                    group.map(
                                        async ({ workloadId }) =>
                                            (await workloadsCrudUtils.getTraining(workloadId)).body
                                                .actualPhase
                                    )
                                )
                            )
                        );
                        return phases.map((group) => group.filter((phase) => phase === Phase.Running).length);
                    },
                    { timeout: 90_000 }
                )
                .toEqual([(capacity * 3) / 4, capacity / 4]);
            for (const [index, project] of projects.entries()) {
                const group = competing[index];
                const running = await Promise.all(
                    group.map(({ workloadId }) => workloadsCrudUtils.getTraining(workloadId))
                );
                for (const { body } of running.filter(({ body }) => body.actualPhase === Phase.Running)) {
                    await expectPlacement(project, body, node);
                }
            }
        });

        test('Reclaim GPUs for a High-rank Project on a full Ranked pool (T6736357)', async () => {
            test.setTimeout(300_000);
            const { pool, capacity, node } = await createPool('ranked');
            const parent = await workloadResources.createDepartment(pool.id);
            const [low, high] = await Promise.all([
                createWorkloadProject(parent, pool),
                createWorkloadProject(parent, pool)
            ]);
            for (const [project, rank] of [
                [low, 'Low'],
                [high, 'High']
            ] as const) {
                const { response } = await orgUnitUtils.patchPoolResources(
                    { kind: 'project', id: project.id, name: project.name },
                    { nodePoolId: pool.id, nodePoolName: pool.name },
                    { rank }
                );
                expect(response.statusCode).toBe(StatusCodes.OK);
            }
            await test.step('Check non-preemptible GPU and CPU-only workloads', () =>
                verifyNonPreemptibleWorkloads(low, pool));
            const occupying: Training[] = [];
            for (let i = 0; i < capacity; i++) {
                occupying.push(await submit(low, pool, 1, Preemptibility.Preemptible, 'ranked-low'));
            }
            await Promise.all(occupying.map((training) => waitForPhase(training, Phase.Running)));
            const contender = await submit(high, pool, 1, Preemptibility.Preemptible, 'ranked-high');
            await waitForPhase(contender, Phase.Running);
            await expectPlacement(high, contender, node);
            await expect
                .poll(
                    async () => {
                        const actual = await Promise.all(
                            occupying.map(({ workloadId }) => workloadsCrudUtils.getTraining(workloadId))
                        );
                        return actual.filter(({ body }) => body.actualPhase === Phase.Running).length;
                    },
                    { timeout: 60_000 }
                )
                .toBe(capacity - 1);
            await expect
                .poll(
                    async () => {
                        const events = await Promise.all(
                            occupying.map(({ workloadId }) => workloadsUtilsV2.getWorkloadEvents(workloadId))
                        );
                        return events.some(({ body }) =>
                            body.events?.some(({ reason, message }) =>
                                /preempt|reclaim/i.test(`${reason} ${message}`)
                            )
                        );
                    },
                    { timeout: 60_000 }
                )
                .toBe(true);
        });

        test('Start a pending workload when Guaranteed GPUs become available (T6736358)', async () => {
            test.setTimeout(240_000);
            const { pool, node } = await createPool('guaranteed');
            const parent = await workloadResources.createDepartment(pool.id, 3);
            const project = await createWorkloadProject(parent, pool);
            const { response } = await orgUnitUtils.patchPoolResources(
                { kind: 'project', id: project.id, name: project.name },
                { nodePoolId: pool.id, nodePoolName: pool.name },
                { gpu: { deserved: 2 } }
            );
            expect(response.statusCode).toBe(StatusCodes.OK);
            const occupying = await submit(
                project,
                pool,
                2,
                Preemptibility.NonPreemptible,
                'guarantee-running'
            );
            await waitForPhase(occupying, Phase.Running);
            await expectPlacement(project, occupying, node);
            const waiting = await submit(
                project,
                pool,
                1,
                Preemptibility.NonPreemptible,
                'guarantee-pending'
            );
            await waitForPhase(waiting, Phase.Pending);
            const namespace = (await orgUnitUtils.getProject(project.id)).status.namespace;
            await expect
                .poll(
                    async () => {
                        const { items } = await kubeCli.CoreV1Api.listNamespacedEvent({ namespace });
                        return items.some(
                            ({ involvedObject, message }) =>
                                involvedObject.name?.includes(waiting.name) &&
                                message?.includes('NonPreemptibleOverQuota')
                        );
                    },
                    { timeout: 45_000 }
                )
                .toBe(true);
            expect((await workloadsCrudUtils.getTraining(occupying.workloadId)).body.actualPhase).toBe(
                Phase.Running
            );
            expect((await workloadsCrudUtils.getTraining(waiting.workloadId)).body.actualPhase).toBe(
                Phase.Pending
            );
            await workloadsCrudUtils.suspendTraining(occupying.workloadId);
            await waitForPhase(waiting, Phase.Running);
            await expectPlacement(project, waiting, node);
        });

        test('Preview demand without changing a running workload', async ({}, testInfo) => {
            test.setTimeout(240_000);
            const { pool, node } = await createPool('guaranteed');
            const department = await workloadResources.createDepartment(pool.id, 3);
            const project = await createWorkloadProject(department, pool);
            await orgUnitUtils.patchPoolResources(
                { kind: 'project', id: project.id, name: project.name },
                { nodePoolId: pool.id, nodePoolName: pool.name },
                { gpu: { deserved: 2 } }
            );
            const active = await submit(
                project,
                pool,
                1,
                Preemptibility.NonPreemptible,
                'simulation-running'
            );
            await waitForPhase(active, Phase.Running);
            await expectPlacement(project, active, node);
            const namespace = (await orgUnitUtils.getProject(project.id)).status.namespace;
            const podState = async (): Promise<{ uid: string; node: string; restarts: number[] }> => {
                const pods = await kubeCli.listPodsOfJob(namespace, active.name);
                const pod = pods.find(({ status }) => status.phase === 'Running');
                expect(pod?.metadata.uid).toBeDefined();
                return {
                    uid: pod.metadata.uid,
                    node: pod.spec.nodeName,
                    restarts: (pod.status.containerStatuses ?? []).map(({ restartCount }) => restartCount)
                };
            };
            const initial = await podState();
            const savedDepartment = (await orgUnitUtils.getDepartment(department.id)).resources;
            const savedProject = (await orgUnitUtils.getProject(project.id)).resources;
            const browser = new BrowserEngine();
            try {
                const page = await browser.start();
                const admin = flowRootState.users.system_administrator;
                await new AuthPage(page).signIn(admin.email, admin.password);
                const writes = await rejectSchedulingWrites(page);
                const nodePools = new NodePoolPage(page);
                const form = new OrgUnitsForm(page);
                const simulationPath = `${ORG_UNIT_API}/node-pools/${pool.id}/fair-share-simulation`;
                await nodePools.openSchedulingStep(pool.name);
                for (const surface of ['node-pool', 'department-projects', 'project-gpu'] as const) {
                    await test.step(`Preview new demand on ${surface}`, async () => {
                        if (surface === 'department-projects') {
                            await form.openEditStep('departments', department, 'projects');
                            await form.selectSchedulingPool(pool.name);
                        } else if (surface === 'project-gpu') {
                            await form.openEditStep('projects', project, 'gpu-quota');
                            await form.selectSchedulingPool(pool.name);
                        }
                        const entity = surface === 'node-pool' ? department : project;
                        const toggle = page.getByTestId('simulate-demand');
                        const [baseline] = await Promise.all([
                            waitForPost(page, simulationPath),
                            toggle.click()
                        ]);
                        expect(baseline.ok()).toBe(true);
                        const demand = page.getByRole('slider', {
                            name: `Simulated GPU demand for ${entity.name}`
                        });
                        const [changed] = await Promise.all([
                            waitForPost(page, simulationPath),
                            nodePools.setSimulatedGpuDemand(demand, 3)
                        ]);
                        expect(changed.ok()).toBe(true);
                        expect(await podState()).toEqual(initial);
                        await toggle.click();
                        await expect(demand).toBeHidden();
                    });
                }
                expect((await orgUnitUtils.getDepartment(department.id)).resources).toEqual(savedDepartment);
                expect((await orgUnitUtils.getProject(project.id)).resources).toEqual(savedProject);
                expect((await workloadsCrudUtils.getTraining(active.workloadId)).body.actualPhase).toBe(
                    Phase.Running
                );
                expect(await podState()).toEqual(initial);
                expect(writes).toEqual([]);
            } finally {
                if (browser.currentPage)
                    await browser.stopAndArchive(testInfo, 'scheduling-simulation-workload');
            }
        });
    });
});
