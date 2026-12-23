/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test as base, type Locator, type Page, type Request, type Response } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import type { NodepoolMinimal } from '../../../../../../../modules/api/apis/clusterApi/generated/model/nodepoolMinimal';

export async function waitForGpuForm(page: Page): Promise<void> {
    const field = page.locator('[aid=gpu-model-select]');
    await expect(page.locator('.runai-default-loader:visible')).toHaveCount(0, { timeout: 60000 });
    await expect(field).toBeVisible({ timeout: 60000 });
    await expect(page.locator('.gpu-model-select .q-spinner')).toBeHidden({ timeout: 60000 });
    await page.evaluate(() => document.fonts.ready.then(() => undefined));
}

const waitForCards = (section: Locator): Promise<void> =>
    expect(section.locator('[aid$="-card"]').first()).toBeVisible({ timeout: 30000 });

export async function selectCard(section: Locator, name?: string): Promise<void> {
    const card = section.locator('[aid="' + (name ?? 'create-new') + '-card"]');
    await waitForCards(section);
    if (name && !(await card.isVisible())) {
        // Large project and template lists are split into carousel pages.
        const search = section.getByRole('searchbox', { name: 'Search' });
        await search.locator('..').click();
        await search.fill(name);
    }
    await expect(card).toBeVisible({ timeout: 30000 });
    const selected = card.locator('.card-content.is-checked');
    if (!(await selected.count())) await card.click();
    await expect(selected).toBeVisible();
}

export async function openTrainingGallery(
    page: Page,
    projectName: string,
    distributed = false
): Promise<void> {
    const templatesLoaded = (kind: 'trainings' | 'distributed'): Promise<Response> =>
        page.waitForResponse(
            (response) =>
                new URL(response.url()).pathname === '/api/v1/workload-templates/' + kind && response.ok()
        );

    await page.goto(new URL('/trainings/new', page.url()).href);
    const projects = page.locator('[aid=project-section]');
    await waitForCards(projects);
    const selected = projects.locator('[aid="' + projectName + '-card"] .card-content.is-checked');
    if (!(await selected.isVisible())) {
        await Promise.all([templatesLoaded('trainings'), selectCard(projects, projectName)]);
    }
    await expect(page.locator('[aid=multi-node-section]')).toBeVisible();
    if (distributed) {
        await Promise.all([
            templatesLoaded('distributed'),
            page.getByRole('radio', { name: /^Distributed/ }).click()
        ]);
    }
}

export const test = base.extend<
    {
        signedInPage: Page;
        openTraining: (distributed?: boolean, templateName?: string) => Promise<void>;
        openInference: (
            distributed?: boolean,
            templateName?: string,
            server?: 'NVIDIA NIM' | 'vLLM'
        ) => Promise<void>;
        withSavedTemplate: (
            projectId: string,
            name: string,
            spec: object,
            verify: () => Promise<void>,
            kind?: 'training' | 'inference'
        ) => Promise<void>;
    },
    { gpuProject: string }
>({
    gpuProject: [
        async ({}, use): Promise<void> => {
            const { flowRootState, orgUnitUtils, objectGenerator } = await import(
                '../../../../../../../modules/helpers'
            );
            const project = await orgUnitUtils.createProject({
                name: objectGenerator.generateShortNameByPrefix('gpu-select'),
                clusterId: flowRootState.cluster.uuid,
                resources: [{ gpu: { deserved: 0 } }]
            });
            try {
                await orgUnitUtils.waitForProjectFromBackendToBeReady(project.name, project.id);
                await use(project.name);
            } finally {
                await orgUnitUtils.deleteProjectAndNamespace(project.id, project.name);
            }
        },
        { scope: 'worker', option: true }
    ],
    signedInPage: [
        async ({ page }, use): Promise<void> => {
            // Load helpers first so CliOidcPage can extend BaseV2Page during module initialization.
            const { flowRootState } = await import('../../../../../../../modules/helpers');
            const { AuthPage } = await import('../../../../../../../modules/ui/runaiV2/pages/AuthPage');
            const user = flowRootState.users.system_administrator;
            await new AuthPage(page).signIn(user.email, user.password);
            await use(page);
        },
        { option: true }
    ],
    withSavedTemplate: [
        async ({ signedInPage: page }, use): Promise<void> => {
            const { flowRootState } = await import('../../../../../../../modules/helpers');
            const headers = {
                authorization: 'Bearer ' + flowRootState.users.system_administrator.accessToken
            };
            await use(async (projectId, name, spec, verify, kind = 'training') => {
                const endpoint = new URL(
                    '/api/v1/workload-templates/' + (kind === 'inference' ? 'inferences' : 'trainings'),
                    page.url()
                );
                const created = await page.request.post(endpoint.href, {
                    headers,
                    data: { meta: { name, scopeType: 'project', scopeId: projectId }, spec }
                });
                await expect(created).toBeOK();
                const { meta } = await created.json();
                const template = endpoint.href + '/' + encodeURIComponent(meta.id);
                try {
                    await verify();
                } finally {
                    await expect(await page.request.delete(template, { headers })).toBeOK();
                }
            });
        },
        { option: true }
    ],
    openInference: async ({ signedInPage: page, gpuProject }, use) => {
        await page.route(
            /\/api\/v1\/workloads\/(?:inferences|distributed-inferences)\/?(?:\?.*)?$/,
            (route) =>
                route.request().method() === 'POST' ? route.abort('blockedbyclient') : route.fallback()
        );
        await use(async (distributed = false, templateName?: string, server?: 'NVIDIA NIM' | 'vLLM') => {
            await page.goto(new URL('/inferences/new', page.url()).href);
            await selectCard(page.locator('[aid=project-section]'), gpuProject);
            if (distributed) {
                await page.getByRole('radio', { name: /^Distributed/ }).click();
            } else {
                await selectCard(page.locator('[aid=template-section]'), templateName);
                const custom = page.getByRole('radio', { name: /^Custom/ });
                if (server) await page.getByRole('radio', { name: server, exact: true }).click();
                else if (!templateName && (await custom.isVisible())) await custom.click();
            }
            await page
                .locator('[aid=workload-name-section] input')
                .fill('gpu-ui-' + randomUUID().slice(0, 12));
            await page.locator('[aid=create-inference-continue-btn]').click();
            if (server) {
                await expect(
                    page.locator(
                        server === 'NVIDIA NIM'
                            ? '[aid=nim-autocomplete-select]'
                            : '[aid=hf-autocomplete-select]'
                    )
                ).toBeVisible();
            } else {
                await waitForGpuForm(page);
            }
        });
    },
    openTraining: async ({ signedInPage: page, gpuProject }, use) => {
        // Exercise the complete form without allocating a GPU on the test cluster.
        await page.route(/\/api\/v1\/workloads\/(?:trainings|distributed)\/?(?:\?.*)?$/, (route) =>
            route.request().method() === 'POST' ? route.abort('blockedbyclient') : route.fallback()
        );
        await use(async (distributed = false, templateName?: string) => {
            await openTrainingGallery(page, gpuProject, distributed);
            await selectCard(page.locator('[aid=template-section-v2]'), templateName);
            if (distributed) {
                await page.locator('[aid=dist-framework-select]').click();
                await page.getByRole('option', { name: 'PyTorch' }).click();
                await page.getByRole('radio', { name: 'Workers only' }).click();
            }
            await page
                .locator('[aid=training-name-section] input')
                .fill('gpu-ui-' + randomUUID().slice(0, 12));
            const quickMenu = page.locator('.quick-submission-button .q-btn-dropdown__arrow-container');
            if (templateName && (await quickMenu.isVisible())) {
                await quickMenu.click();
                await page.locator('[aid=advanced-setup-option]').click();
            } else {
                await page.locator('[aid=create-training-continue-btn]').click();
            }
            await waitForGpuForm(page);
        });
    }
});

export async function captureBlockedWorkloadSubmission(
    page: Page,
    endpoint: string,
    submitButton: Locator
): Promise<Request> {
    const [request] = await Promise.all([
        page.waitForEvent('requestfailed', {
            predicate: (r) =>
                r.method() === 'POST' && new URL(r.url()).pathname.replace(/\/$/, '') === endpoint
        }),
        submitButton.click()
    ]);
    expect(request.failure()?.errorText, `Expected the browser to block POST ${endpoint}`).toMatch(
        /blocked_by_client/i
    );
    return request;
}

export async function setDevices(page: Page, count: number): Promise<void> {
    const input = page.getByRole('spinbutton', { name: 'GPU devices' });
    await input.fill(String(count));
    await input.press('Tab');
}

export async function selectGpuModel(page: Page, model: string): Promise<void> {
    await page.locator('[aid=gpu-model-select]').click();
    await page.getByRole('option', { name: model, exact: true }).click();
}

export async function mockGpuMemoryLimit(page: Page, enabled: boolean): Promise<void> {
    await page.route(/\/api\/v1\/workloads\/settings(?:\?.*)?$/, async (route) => {
        const response = await route.fetch();
        const settings = await response.json();
        settings.gpuOverProvisioning = { ...settings.gpuOverProvisioning, value: { enabled } };
        await route.fulfill({ response, json: settings });
    });
}

export async function mockPoolInventory(
    page: Page,
    pools: (Pick<NodepoolMinimal, 'id' | 'name' | 'gpuTypes' | 'schedulingCapabilities'> & {
        projectGpu?: { deserved: number; allocated: number | null; limit?: number | null };
    })[],
    allowed: string[],
    policy: {
        selected?: string[];
        canEdit?: boolean;
        options?: string[];
        lockedMode?: string;
        preemptibility?: { value: 'preemptible' | 'non-preemptible'; canEdit?: boolean };
    } = {}
): Promise<void> {
    const { selected = allowed, canEdit = true, options = allowed } = policy;
    await page.route('**/api/v1/node-pools/minimal*', (route) => {
        const params = new URL(route.request().url()).searchParams;
        const offset = Number(params.get('offset') ?? 0);
        const limit = Number(params.get('limit') ?? 50);
        const clusterId = params.get('filterBy')?.match(/clusterId==([\w-]+)/)?.[1];
        const nodepools = pools
            .slice(offset, offset + limit)
            .map(({ projectGpu: _projectGpu, ...pool }) => ({ clusterId, ...pool }));
        return route.fulfill({ json: { nodepools, total: pools.length } });
    });
    await page.route(/\/api\/v1\/org-unit\/projects\/\d+(?:\?.*)?$/, async (route) => {
        const response = await route.fetch();
        const project = await response.json();
        const assigned = pools.filter((pool) => allowed.includes(pool.name));
        project.resources = assigned.map(({ id, name, projectGpu }) => ({
            nodePool: { id, name },
            gpu: projectGpu
                ? { deserved: projectGpu.deserved, limit: projectGpu.limit ?? null }
                : { deserved: 0, limit: 0 }
        }));
        if (assigned.some((pool) => pool.projectGpu)) {
            project.status = {
                ...project.status,
                nodePoolQuotaStatuses: assigned.map(({ id, name, projectGpu }) => ({
                    nodePoolId: id,
                    nodePoolName: name,
                    allocated:
                        projectGpu?.allocated === null ? undefined : { gpu: projectGpu?.allocated ?? 0 },
                    allocatedNonPreemptible: { gpu: 0 }
                }))
            };
        }
        await route.fulfill({ response, json: project });
    });
    await page.route('**/api/v1/workloads/unified*', async (route) => {
        const response = await route.fetch();
        const body = await response.json();
        const nodePoolRule = { canEdit, options: options.map((value) => ({ value })) };
        for (const role of ['worker', 'master']) {
            if (body.spec[role]) body.spec[role].nodePools = selected;
            const rolePolicy = body.policyInfo[role];
            if (!rolePolicy) continue;
            rolePolicy.defaults = { ...rolePolicy.defaults, nodePools: selected };
            rolePolicy.rules = { ...rolePolicy.rules, nodePools: nodePoolRule };
        }
        if (policy.preemptibility) {
            const workerPolicy = body.policyInfo.worker;
            const { value, canEdit } = policy.preemptibility;
            body.spec.worker.preemptibility = value;
            workerPolicy.defaults.preemptibility = value;
            if (canEdit === false) {
                workerPolicy.rules.preemptibility = { canEdit, options: [{ value }] };
            }
        }
        if (policy.lockedMode) {
            const workerPolicy = body.policyInfo.worker;
            workerPolicy.defaults.compute = {
                ...workerPolicy.defaults.compute,
                gpuComputeMode: policy.lockedMode
            };
            workerPolicy.rules.compute = {
                ...workerPolicy.rules.compute,
                gpuComputeMode: { canEdit: false, options: [{ value: policy.lockedMode }] }
            };
        }
        await route.fulfill({ response, json: body });
    });
}
