/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Page } from '@playwright/test';
import type { Workload } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/workload';
import { Phase } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { Source } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/source';
import type { TrainingSpecSpec } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/trainingSpecSpec';
import type { NodepoolMinimal } from '../../../../../../../modules/api/apis/clusterApi/generated/model/nodepoolMinimal';
import type { Project } from '../../../../../../../modules/api/apis/orgUnitApi/generated/model/project';
import { randomUUID } from 'node:crypto';
import { expectPolicyTooltip, expectWholeDeviceSmSubmission } from './gpuSelection.assertions';
import {
    captureBlockedWorkloadSubmission,
    mockPoolInventory,
    selectGpuModel,
    setDevices
} from './gpuSelection.fixture';
import { gpuParityTags, gpuParityViewports, figma, test } from './gpuSelection.parity';
import { tags } from '../../../../../../../modules/helpers/config/tags';

test.use({ ignoreHTTPSErrors: true, serviceWorkers: 'block', screenshot: 'only-on-failure' });

for (const viewport of gpuParityViewports) {
    test.describe(
        `GPU selection in training submission, tags: ${tags.tool.ui} ${tags.resource.workloads} ${tags.teams.viper} [${viewport.width}×${viewport.height}]`,
        gpuParityTags,
        () => {
            test.use({ viewport });
            test.afterEach(async ({ page }) => {
                // Project and inventory reads can still be in flight when the form closes.
                await page.unrouteAll({ behavior: 'wait' });
            });

            async function mockSingleGpuPool(page: Page): Promise<string> {
                const model = 'NVIDIA-A100-SXM4-80GB';
                const pool = {
                    id: '101',
                    name: 'gpu-test-a100',
                    gpuTypes: [{ type: model, totalDevices: 4 }]
                };
                await mockPoolInventory(page, [pool], [pool.name]);
                return model;
            }

            async function previewSpec(
                page: Page,
                distributed = false
            ): Promise<TrainingSpecSpec & { gpuType?: string }> {
                await page.getByRole('textbox', { name: 'Image URL' }).fill('registry.k8s.io/pause:3.10');
                if (distributed) await page.getByRole('button', { name: 'Continue', exact: true }).click();
                const endpoint = distributed
                    ? '/api/v1/workloads/distributed'
                    : '/api/v1/workloads/trainings';
                const request = await captureBlockedWorkloadSubmission(
                    page,
                    endpoint,
                    page.getByRole('button', { name: /^Create training$/i })
                );
                return request.postDataJSON().spec;
            }

            test(
                'GPU choices and filtered priorities match the real project and cluster inventory',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }, info) => {
                    const [response, policyResponse] = await Promise.all([
                        page.waitForResponse(
                            (r) =>
                                r.ok() &&
                                new URL(r.url()).pathname === '/api/v1/node-pools/minimal' &&
                                new URL(r.url()).searchParams.has('filterBy')
                        ),
                        page.waitForResponse(
                            (r) => r.ok() && new URL(r.url()).pathname === '/api/v1/workloads/unified'
                        ),
                        openTraining()
                    ]);
                    const form = new URL(page.url());
                    const projectId = form.searchParams.get('projectId');
                    expect(projectId).toBeTruthy();
                    const authorization = await response.request().headerValue('authorization');
                    const headers = authorization ? { authorization } : {};
                    const projectResponse = await page.request.get(
                        new URL('/api/v1/org-unit/projects/' + projectId, form).href,
                        { headers }
                    );
                    expect(projectResponse.ok()).toBeTruthy();
                    const project: Project = await projectResponse.json();
                    const ids = new Set((project.resources ?? []).map((r) => String(r.nodePool?.id)));
                    const inventory = new URL(response.url());
                    inventory.searchParams.set('limit', '100');
                    const projectPools: NodepoolMinimal[] = [];
                    for (let offset = 0; ; offset += 100) {
                        inventory.searchParams.set('offset', String(offset));
                        const batch = await page.request.get(inventory.href, { headers });
                        expect(batch.ok()).toBeTruthy();
                        const { nodepools }: { nodepools: NodepoolMinimal[] } = await batch.json();
                        projectPools.push(...nodepools.filter((pool) => ids.has(String(pool.id))));
                        if (nodepools.length < 100) break;
                    }
                    const models = [
                        ...new Set(projectPools.flatMap((p) => (p.gpuTypes ?? []).map((g) => g.type)))
                    ].sort();
                    const unified = await policyResponse.json();
                    const policy = unified.policyInfo?.worker;
                    const priorities: string[] =
                        (policy?.rules?.nodePools?.canEdit === false
                            ? policy.defaults?.nodePools
                            : undefined) ??
                        unified.spec.worker.nodePools ??
                        [];
                    const rows = page
                        .getByRole('table', { name: 'Node pool scheduling priority' })
                        .locator('tbody tr td:nth-child(2)');
                    await expect(rows).toHaveText(priorities);
                    await page.locator('[aid=gpu-model-select]').click();
                    await expect(page.getByRole('option')).toHaveText(['Any', ...models]);
                    const model = models.find((m) => /A100.*80GB/i.test(m)) ?? models[0];
                    let expectedPriorities = priorities;
                    if (model) {
                        await page.getByRole('option', { name: model, exact: true }).click();
                        const matches = new Set(
                            projectPools
                                .filter((p) => p.gpuTypes?.some((g) => g.type === model))
                                .map((p) => p.name)
                        );
                        if (policy?.rules?.nodePools?.canEdit !== false) {
                            const projectNames = new Set(projectPools.map((pool) => pool.name));
                            const allowed: string[] = (policy?.rules?.nodePools?.options ?? [])
                                .map((option: { value: string }) => option.value)
                                .filter((name: string) => projectNames.has(name));
                            const defaults: string[] = policy?.defaults?.nodePools ?? allowed;
                            expectedPriorities = [
                                ...new Set([
                                    ...defaults.filter((name) => allowed.includes(name)),
                                    ...allowed.filter((name) => matches.has(name))
                                ])
                            ];
                        }
                        await expect(rows).toHaveText(expectedPriorities.filter((name) => matches.has(name)));
                        await setDevices(page, 1);
                    } else {
                        await page.keyboard.press('Escape');
                    }
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBe(model);
                    expect(spec.nodePools ?? []).toEqual(expectedPriorities);
                    await info.attach('Live project inventory', {
                        contentType: 'application/json',
                        body: JSON.stringify({
                            project: project.name,
                            models,
                            selected: model ?? 'Any',
                            priorities,
                            visiblePools: await rows.allTextContents()
                        })
                    });
                }
            );

            test(
                'CPU-only training starts at Any and sends no GPU preference',
                figma('trainingWorker'),
                async ({ page, openTraining }) => {
                    await openTraining();
                    await expect(page.getByRole('spinbutton', { name: 'GPU devices' })).toHaveValue('0');
                    await expect(page.locator('[aid=gpu-model-select]')).toContainText('Any');
                    await expect(page.locator('[aid=gpu-sharing-mode]')).toBeHidden();
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBeUndefined();
                    expect(spec.compute?.gpuComputeMode).toBeUndefined();
                }
            );

            test(
                'worker GPU labels and priority badges use the design system styles',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    await mockSingleGpuPool(page);
                    await openTraining(true);
                    const form = page.locator('[aid=hybrid-compute-resource-section]').first();
                    const field = form.locator('.gpu-model-select');
                    const label = field.locator('.q-field__label');
                    await expect(label).toHaveText('GPU type');
                    await expect(label).toHaveCSS('font-size', '12px');
                    await expect(label).toHaveCSS('color', 'rgba(0, 0, 0, 0.6)');
                    await expect(field.locator('.q-select__dropdown-icon')).toHaveCSS('font-size', '16px');
                    const badge = form.getByRole('table').locator('.rank-badge').first();
                    await expect(badge).toHaveCSS('height', '18px');
                    await expect(badge).toHaveCSS('font-family', /Roboto/);
                    await expect(badge).toHaveCSS('font-size', '10px');
                    await expect(badge).toHaveCSS('font-weight', '700');
                    await expect(badge).toHaveCSS('color', 'rgb(147, 147, 152)');
                    const reset = form.getByRole('button', { name: /Reset to policy/ });
                    await expect(reset).toHaveCSS('line-height', '20px');
                    await expect(reset.locator('.q-icon')).toHaveCSS('margin-right', '10px');
                    await expect(reset).toHaveCSS('color', 'rgba(0, 0, 0, 0.54)');
                    await reset.hover();
                    const resetLabel = reset.locator('.q-btn__content span');
                    await expect(resetLabel).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
                    await expect(resetLabel).toHaveCSS('font-family', /Roboto/);
                    await expect(resetLabel).toHaveCSS('font-size', '14px');
                    await expect(resetLabel).toHaveCSS('font-weight', '500');
                    await expect(resetLabel).toHaveCSS('text-align', 'center');
                    await expect(reset).toHaveCSS('background-color', 'rgb(238, 238, 238)');
                    await expect(reset.locator('.q-icon')).toHaveCSS('color', 'rgb(112, 112, 112)');
                }
            );

            test(
                'returning an exact model to Any clears the GPU type and retains the time-slicing default',
                figma('trainingFraction'),
                async ({ page, openTraining }) => {
                    const model = await mockSingleGpuPool(page);
                    await openTraining();
                    await selectGpuModel(page, model);
                    await setDevices(page, 1);
                    await expect(page.getByRole('radio', { name: /Time-slicing/ })).toBeChecked();
                    await page.locator('[aid=gpu-model-select]').click();
                    await page.getByRole('option', { name: 'Any', exact: true }).click();
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBeUndefined();
                    expect(spec.compute.gpuDevicesRequest).toBe(1);
                    expect(spec.compute.gpuComputeMode ?? 'time-slicing').toBe('time-slicing');
                }
            );

            test(
                'turning GPU fractioning off preserves the exact GPU and SM sharing in the distributed worker request',
                figma('trainingWorker', 'trainingFraction'),
                async ({ page, openTraining }) => {
                    await expectWholeDeviceSmSubmission(
                        page,
                        () => openTraining(true),
                        () => previewSpec(page, true)
                    );
                }
            );

            test(
                'an exact GPU, SM sharing and fractional memory survive form submission',
                figma('trainingFraction'),
                async ({ page, openTraining }) => {
                    const model = await mockSingleGpuPool(page);
                    await openTraining();
                    await selectGpuModel(page, model);
                    await setDevices(page, 1);
                    await page.locator('[aid=gpu-fraction-toggle]').click();
                    await page.getByRole('spinbutton', { name: 'Request', exact: true }).fill('50');
                    await page.getByRole('radio', { name: /SM sharing/ }).click();
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBe(model);
                    expect(spec.compute).toMatchObject({
                        gpuRequestType: 'portion',
                        gpuComputeMode: 'sm-sharing',
                        gpuDevicesRequest: 1,
                        gpuPortionRequest: 0.5
                    });
                }
            );

            test(
                'copying a distributed workload restores its worker GPU type, fractional memory and pool order',
                figma('trainingWorker', 'trainingFraction', 'poolBehavior'),
                async ({ page, openTraining, gpuProject }) => {
                    const gpuType = 'A100 80GB';
                    const pools = [
                        { id: '101', name: 'h100-fallback', gpuTypes: [{ type: 'H100', totalDevices: 4 }] },
                        { id: '102', name: 'a100-east', gpuTypes: [{ type: gpuType, totalDevices: 8 }] },
                        {
                            id: '103',
                            name: 'a100-west',
                            gpuTypes: [
                                { type: 'A10', totalDevices: 2 },
                                { type: gpuType, totalDevices: 1 }
                            ]
                        }
                    ];
                    await mockPoolInventory(
                        page,
                        pools,
                        pools.map((pool) => pool.name)
                    );
                    // Use the selected project's actual worker policy for the saved workload fixture.
                    const [initial] = await Promise.all([
                        page.waitForResponse(
                            (response) =>
                                new URL(response.url()).pathname === '/api/v1/workloads/unified' &&
                                response.ok()
                        ),
                        openTraining(true)
                    ]);
                    const baseline = await initial.json();
                    const formUrl = new URL(page.url());
                    const savedOrder = ['a100-west', 'a100-east'];
                    const source = {
                        id: randomUUID(),
                        name: 'completed-training',
                        type: 'Distributed',
                        distributedFramework: 'PyTorch',
                        source: Source.ControlPlane,
                        phase: Phase.Completed,
                        fullySaasWorkload: true,
                        clusterId: formUrl.searchParams.get('clusterId')!,
                        projectId: formUrl.searchParams.get('projectId')!,
                        projectName: gpuProject,
                        namespace: 'runai-' + gpuProject,
                        createdAt: new Date(),
                        conditions: [],
                        environments: [],
                        requestedNodePools: savedOrder
                    } satisfies Partial<Workload>;
                    await page.route(/\/api\/v1\/workloads(?:\?.*)?$/, (route) =>
                        route.fulfill({ json: { workloads: [source], total: 1 } })
                    );
                    await page.route(/\/api\/v1\/workloads\/count(?:\?.*)?$/, (route) =>
                        route.fulfill({ json: { count: 1 } })
                    );
                    await page.route('**/api/v1/workloads/unified*', (route) => {
                        const request = route.request().postDataJSON();
                        if (request?.workloadId !== source.id) return route.fallback();
                        expect(request).toMatchObject({
                            clusterId: source.clusterId,
                            projectId: source.projectId,
                            workloadType: source.type
                        });
                        const worker = baseline.spec.worker;
                        return route.fulfill({
                            json: {
                                ...baseline,
                                meta: {
                                    ...baseline.meta,
                                    name: source.name,
                                    projectId: source.projectId,
                                    clusterId: source.clusterId
                                },
                                spec: {
                                    worker: {
                                        ...worker,
                                        distributedFramework: 'PyTorch',
                                        numWorkers: 2,
                                        gpuType,
                                        nodePools: savedOrder,
                                        compute: {
                                            ...worker.compute,
                                            gpuDevicesRequest: 1,
                                            gpuRequestType: 'portion',
                                            gpuPortionRequest: 0.5,
                                            gpuComputeMode: 'sm-sharing'
                                        }
                                    }
                                }
                            }
                        });
                    });

                    await page.goto(new URL('/workloads', formUrl).href);
                    await page
                        .getByRole('checkbox', { name: 'Select row ' + source.name, exact: true })
                        .check();
                    await page.locator('[aid=copy-workload-btn]').click();
                    await expect(page).toHaveURL(
                        (url) =>
                            url.pathname === '/trainings/new/hybrid/distributed' &&
                            url.searchParams.get('fromCopyId') === source.id,
                        { timeout: 60000 }
                    );
                    const area = page.locator('[aid=hybrid-compute-resource-section]').first();
                    await expect(area.locator('.gpu-model-select .selected-text')).toHaveText(gpuType, {
                        timeout: 60000
                    });
                    await expect(area.getByRole('spinbutton', { name: 'GPU devices' })).toHaveValue('1');
                    await expect(area.getByRole('spinbutton', { name: 'Request', exact: true })).toHaveValue(
                        '50'
                    );
                    await expect(area.getByRole('radio', { name: /SM sharing/ })).toBeChecked();
                    const rows = area
                        .getByRole('table', { name: 'Node pool scheduling priority' })
                        .locator('tbody tr');
                    await expect(rows.locator('.pool-name')).toHaveText(savedOrder);
                    await expect(rows.first().locator('.model-badge')).toHaveText([gpuType, 'A10']);
                    await selectGpuModel(page, 'Any');
                    await expect(rows.locator('.pool-name')).toHaveText(pools.map((pool) => pool.name));
                }
            );

            test(
                'a saved project template restores its GPU model, sharing mode and memory fraction in a new training',
                figma('trainingFraction'),
                async ({ page, openTraining, withSavedTemplate }) => {
                    const model = await mockSingleGpuPool(page);
                    await openTraining();
                    const projectId = new URL(page.url()).searchParams.get('projectId');
                    expect(projectId).toBeTruthy();
                    const name = 'gpu-template-' + randomUUID().slice(0, 12);
                    const compute = {
                        gpuRequestType: 'portion',
                        gpuComputeMode: 'sm-sharing',
                        gpuDevicesRequest: 1,
                        gpuPortionRequest: 0.5
                    };
                    await withSavedTemplate(
                        projectId!,
                        name,
                        { image: 'registry.k8s.io/pause:3.10', gpuType: model, compute },
                        async () => {
                            await openTraining(false, name);
                            await expect(page.locator('.gpu-model-select')).toContainText(model);
                            await expect(page.getByRole('spinbutton', { name: 'GPU devices' })).toHaveValue(
                                '1'
                            );
                            await expect(page.getByRole('radio', { name: /SM sharing/ })).toBeChecked();
                            await expect(
                                page.getByRole('spinbutton', { name: 'Request', exact: true })
                            ).toHaveValue('50');
                            const spec = await previewSpec(page);
                            expect(spec.gpuType).toBe(model);
                            expect(spec.compute).toMatchObject(compute);
                        }
                    );
                }
            );

            test(
                'removing the last GPU clears SM sharing from the submitted compute request',
                figma('trainingFraction'),
                async ({ page, openTraining }) => {
                    await openTraining();
                    await setDevices(page, 1);
                    await page.getByRole('radio', { name: /SM sharing/ }).click();
                    await setDevices(page, 0);
                    await expect(page.locator('[aid=gpu-sharing-mode]')).toBeHidden();
                    expect((await previewSpec(page)).compute?.gpuComputeMode).toBeUndefined();
                }
            );

            test(
                'the node-pool table matches the Figma rows, status colors, and chip spacing',
                figma(
                    'trainingWorker',
                    'poolBehavior',
                    'poolModelsTooltip',
                    'poolNameTooltip',
                    'poolRemoveTooltip'
                ),
                async ({ page, openTraining }) => {
                    const statuses = [
                        { phase: 'Ready', label: 'Ready', color: 'rgb(76, 175, 80)' },
                        { phase: 'Empty', label: 'Empty', color: 'rgba(0, 0, 0, 0.87)' },
                        {
                            phase: 'MissingPrerequisites',
                            label: 'Missing prerequisites',
                            color: 'rgb(255, 152, 0)'
                        },
                        { phase: 'Unschedulable', label: 'Unschedulable', color: 'rgb(244, 67, 54)' }
                    ];
                    const pools = statuses.map(({ phase }, i) => ({
                        id: String(101 + i),
                        name: 'gpu-pool-' + (i + 1),
                        phase,
                        gpuTypes: ['A100', 'H100', 'L40S', 'T4'].map((type) => ({ type, totalDevices: 2 }))
                    }));
                    const available = [...pools, { id: '105', name: 'cpu-only' }];
                    await mockPoolInventory(
                        page,
                        available,
                        available.map((pool) => pool.name),
                        {
                            selected: pools.map((pool) => pool.name)
                        }
                    );
                    await openTraining();

                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    await expect(table.getByRole('columnheader')).toHaveText([
                        'Priority',
                        'Pool name',
                        'GPU type',
                        'Device',
                        'Status',
                        ''
                    ]);
                    const gpuHeader = table.getByRole('columnheader', { name: 'GPU type' });
                    await expect(gpuHeader).toHaveCSS('font-size', '12px');
                    await expect(gpuHeader).toHaveCSS('font-weight', '500');
                    const rows = table.locator('tbody tr');
                    await expect(rows.locator('.rank-badge')).toHaveText(['1', '2', '3', '4']);
                    const tableImage = await table.screenshot({ scale: 'css' });
                    const dividerPixels = await page.evaluate(async (encoded) => {
                        const bytes = Uint8Array.from(atob(encoded), (value) => value.charCodeAt(0));
                        const image = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
                        const canvas = document.createElement('canvas');
                        canvas.width = 1;
                        canvas.height = image.height;
                        const context = canvas.getContext('2d')!;
                        // The first 55px contain priorities. The dividers begin at the Pool name column.
                        context.drawImage(image, -55, 0);
                        const pixels = context.getImageData(0, 0, 1, canvas.height).data;
                        const lines: number[] = [];
                        for (let y = 0; y < canvas.height; y++) {
                            const pixel = pixels.subarray(y * 4, y * 4 + 3);
                            if (pixel.every((value) => value === 224)) lines.push(y);
                        }
                        return lines;
                    }, tableImage.toString('base64'));
                    expect(dividerPixels).toEqual([49, 99, 149, 199, 249]);
                    for (const { label, color } of statuses) {
                        const status = table.getByRole('cell', { name: label, exact: true });
                        await expect(status).toHaveCSS('height', '50px');
                        await expect(status).toHaveCSS('color', color);
                        await expect(status).toHaveCSS('border-bottom', '1px solid rgb(224, 224, 224)');
                    }

                    const firstRow = rows.first();
                    const chips = firstRow.locator('.model-badge');
                    await expect(chips).toHaveText(['A100', 'H100']);
                    await expect(chips.first()).toHaveCSS('height', '17px');
                    await expect(chips.first()).toHaveCSS('border-radius', '3px');
                    await expect(chips.first()).toHaveCSS('background-color', 'rgb(241, 243, 244)');
                    await expect(chips.first()).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
                    const chipGap = await chips.evaluateAll(
                        ([first, second]) =>
                            second.getBoundingClientRect().left - first.getBoundingClientRect().right
                    );
                    expect(chipGap).toBe(5);
                    const more = firstRow.getByRole('button', { name: /Show all GPU types/ });
                    await expect(more).toHaveText('+2 more');
                    await expect(more).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
                    const add = page.getByRole('button', { name: 'Add node pool' });
                    await expect(add).toBeEnabled();
                    await expect(add).toHaveCSS('color', 'rgb(101, 168, 0)');
                    await expect(add.locator('.q-icon')).toHaveCSS('color', 'rgb(101, 168, 0)');
                    await expect(add.locator('.q-icon')).toHaveCSS('font-size', '20px');
                    await add.hover();
                    await expect(add.locator('.q-focus-helper')).toHaveCSS('opacity', '0.15');
                    await expect(add).toHaveCSS('height', '38px');
                    await expect(add).toHaveCSS('padding-inline-start', '10px');
                    await expect(add).toHaveCSS('padding-inline-end', '10px');
                    await expect(add.locator('.btn-container')).toHaveCSS('gap', '10px');

                    const remove = firstRow.getByRole('button', { name: 'Remove gpu-pool-1' });
                    await remove.hover();
                    const hint = page.getByRole('tooltip', { name: 'Remove', exact: true });
                    await expect(hint).toBeVisible();
                    await expect(hint).toHaveCSS('padding', '10px');
                    await expect(hint).toHaveCSS('border-radius', '3px');
                    await expect(hint).toHaveCSS('font-size', '12px');
                    await expect(hint).toHaveCSS('line-height', '18px');
                    // The Remove hint opens to the right, keeping the neighbouring status and rows readable.
                    const buttonRight = await remove.evaluate(
                        (button) => button.getBoundingClientRect().right
                    );
                    await expect
                        .poll(() => hint.evaluate((tooltip) => tooltip.getBoundingClientRect().left))
                        .toBeGreaterThanOrEqual(buttonRight - 1);
                }
            );

            test(
                'only project models appear and node-pool priority can be reordered, removed, added and reset',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const allowed = ['mixed', 'hopper'];
                    const pools = [
                        {
                            id: '101',
                            name: 'mixed',
                            phase: 'Ready',
                            gpuTypes: [
                                { type: 'A100', totalDevices: 2 },
                                { type: 'L40S', totalDevices: 3 },
                                { type: 'T4', totalDevices: 1 }
                            ]
                        },
                        {
                            id: '102',
                            name: 'hopper',
                            phase: 'Empty',
                            gpuTypes: [{ type: 'H100', totalDevices: 4 }]
                        },
                        {
                            id: '103',
                            name: 'outside-project',
                            phase: 'Ready',
                            gpuTypes: [{ type: 'B200', totalDevices: 8 }]
                        }
                    ];
                    await mockPoolInventory(page, pools, allowed);
                    await openTraining();
                    await page.locator('[aid=gpu-model-select]').click();
                    await expect(page.getByRole('option')).toHaveText(['Any', 'A100', 'H100', 'L40S', 'T4']);
                    await page.keyboard.press('Escape');

                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const rows = table.locator('tbody tr');
                    await expect(rows).toHaveCount(2);
                    await expect(rows.nth(0).getByRole('cell', { name: '6', exact: true })).toBeVisible();
                    await expect(rows.nth(0)).toContainText('Ready');
                    await expect(rows.nth(1)).toContainText('Empty');

                    // Changing the theme catches local overrides that match its default values.
                    await page.evaluate(() => {
                        document.documentElement.style.setProperty('--icon-default', 'rebeccapurple');
                        document.documentElement.style.setProperty('--b-border-radius-radius-xs', '8px');
                    });
                    await expect(
                        table.getByRole('button', { name: 'Remove mixed' }).locator('.q-icon')
                    ).toHaveCSS('color', 'rgb(102, 51, 153)');
                    await expect(rows.first().locator('.model-badge').first()).toHaveCSS(
                        'border-radius',
                        '8px'
                    );

                    await table.getByRole('button', { name: /Show all GPU types for mixed/ }).press('Enter');
                    await expect(page.getByRole('tooltip').getByRole('listitem')).toHaveText([
                        'A100',
                        'L40S',
                        'T4'
                    ]);
                    await page.keyboard.press('Escape');

                    await table.getByRole('button', { name: /Reorder hopper/ }).press('ArrowUp');
                    await expect(rows.first()).toContainText('hopper');
                    await table.getByRole('button', { name: 'Remove mixed' }).click();
                    await expect(rows).toHaveCount(1);
                    await page.getByRole('button').filter({ hasText: 'NODE POOL' }).click();
                    await page.getByText('mixed', { exact: true }).click();
                    await expect(rows.last()).toContainText('mixed');
                    await page.getByRole('button', { name: /Reset to policy/ }).click();
                    await expect(rows.first()).toContainText('mixed');
                    expect((await previewSpec(page)).nodePools).toEqual(allowed);
                }
            );

            test(
                'selecting a GPU model filters priorities and highlights matching chips without editing the submission',
                figma(
                    'trainingWorker',
                    'poolBehavior',
                    'poolModelsTooltip',
                    'poolNameTooltip',
                    'poolRemoveTooltip'
                ),
                async ({ page, openTraining }) => {
                    const longName = 'gpu-pool-mixed-production-west-training';
                    const pools = [
                        { id: '101', name: 'h100-only', gpuTypes: [{ type: 'H100', totalDevices: 2 }] },
                        {
                            id: '102',
                            name: longName,
                            gpuTypes: [
                                { type: 'A100', totalDevices: 2 },
                                { type: 'H100', totalDevices: 2 },
                                { type: 'L40S', totalDevices: 1 }
                            ]
                        },
                        { id: '103', name: 'cpu-only' },
                        { id: '104', name: 'l40s-only', gpuTypes: [{ type: 'L40S', totalDevices: 4 }] }
                    ];
                    const names = pools.map((pool) => pool.name);
                    await mockPoolInventory(page, pools, names);
                    await openTraining();
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const rows = table.locator('tbody tr');
                    const poolNames = rows.locator('td:nth-child(2)');
                    await expect(poolNames).toHaveText(names);

                    await selectGpuModel(page, 'L40S');
                    await expect(poolNames).toHaveText([longName, 'l40s-only']);
                    // GPU filtering preserves the priorities in the full submitted list.
                    await expect(rows.locator('.rank-badge')).toHaveText(['2', '4']);
                    const chips = rows.first().locator('.model-badge');
                    await expect(chips).toHaveText(['L40S', 'A100']);
                    await expect(chips.first()).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
                    await expect(chips.nth(1)).toHaveCSS('color', 'rgba(0, 0, 0, 0.4)');
                    const allTypes = rows.first().getByRole('button', { name: /Show all GPU types/ });
                    await expect(allTypes).toBeEnabled();
                    await expect(allTypes).toHaveCSS('color', 'rgba(0, 0, 0, 0.4)');
                    await allTypes.hover();
                    const tooltip = page.getByRole('tooltip');
                    const tooltipModels = tooltip.getByRole('listitem');
                    await expect(tooltipModels).toHaveText(['L40S', 'A100', 'H100']);
                    await expect(tooltip).toHaveCSS('background-color', 'rgb(255, 255, 255)');
                    await expect(tooltip).toHaveCSS('padding', '10px');
                    await expect(tooltip).toHaveCSS('border-radius', '3px');
                    await expect(tooltip).toHaveCSS('max-width', '300px');
                    await expect(tooltipModels.first()).toHaveCSS('font-size', '12px');
                    await expect(tooltipModels.first()).toHaveCSS('line-height', '18px');
                    await expect(tooltipModels.first()).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
                    await expect(tooltipModels.nth(1)).toHaveCSS('color', 'rgba(0, 0, 0, 0.4)');
                    await page.keyboard.press('Escape');
                    await expect(tooltip).toBeHidden();

                    const shortName = rows.last().getByRole('button', { name: 'l40s-only', exact: true });
                    await shortName.hover();
                    await expect(tooltip).toBeHidden();
                    const name = rows.first().getByRole('button', { name: longName, exact: true });
                    await name.hover();
                    await expect(tooltip).toHaveText(longName);
                    await expect(tooltip).toHaveCSS('font-size', '12px');
                    await expect(tooltip).toHaveCSS('line-height', '16.8px');
                    await shortName.hover();
                    await expect(tooltip).toBeHidden();
                    await name.focus();
                    await expect(tooltip).toHaveText(longName);
                    await name.press('Escape');
                    await expect(tooltip).toBeHidden();

                    await selectGpuModel(page, 'Any');
                    await expect(poolNames).toHaveText(names);
                    await selectGpuModel(page, 'H100');
                    await expect(poolNames).toHaveText(['h100-only', longName]);
                    await setDevices(page, 1);
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBe('H100');
                    expect(spec.nodePools).toEqual(names);
                }
            );

            test(
                'switching GPU types restores removed matching pools in default order and clears manual additions',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const pools = [
                        { id: '101', name: 'hidden-first', gpuTypes: [{ type: 'L40S', totalDevices: 2 }] },
                        { id: '102', name: 'a100-east', gpuTypes: [{ type: 'A100', totalDevices: 8 }] },
                        { id: '103', name: 'hidden-middle', gpuTypes: [{ type: 'H100', totalDevices: 4 }] },
                        { id: '104', name: 'a100-west', gpuTypes: [{ type: 'A100', totalDevices: 2 }] },
                        { id: '105', name: 'cpu-unselected' }
                    ];
                    const names = pools.map((pool) => pool.name);
                    await mockPoolInventory(page, pools, names, { selected: names.slice(0, 4) });
                    await openTraining();
                    await selectGpuModel(page, 'A100');

                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const poolNames = table.locator('tbody tr td:nth-child(2)');
                    await expect(poolNames).toHaveText(['a100-east', 'a100-west']);
                    await table.getByRole('button', { name: /Reorder a100-west/ }).press('ArrowUp');
                    await expect(poolNames).toHaveText(['a100-west', 'a100-east']);
                    const add = page.getByRole('button', { name: 'Add node pool' });
                    const menu = page.getByRole('menu');
                    await add.click();
                    await expect(menu.getByRole('menuitem', { name: 'hidden-first' })).toBeEnabled();
                    await menu.getByRole('menuitem', { name: 'hidden-first' }).click();
                    // Revealed pools keep their original slots. New pools are appended.
                    await expect(poolNames).toHaveText(['hidden-first', 'a100-west', 'a100-east']);

                    await add.click();
                    await expect(menu.getByRole('menuitem', { name: 'hidden-first' })).toHaveCount(0);
                    await menu.getByRole('menuitem', { name: 'cpu-unselected' }).click();
                    await expect(poolNames).toHaveText([
                        'hidden-first',
                        'a100-west',
                        'a100-east',
                        'cpu-unselected'
                    ]);
                    await table.getByRole('button', { name: 'Remove a100-east', exact: true }).click();
                    await expect(poolNames).toHaveText(['hidden-first', 'a100-west', 'cpu-unselected']);
                    await selectGpuModel(page, 'H100');
                    await expect(poolNames).toHaveText(['hidden-middle']);
                    await selectGpuModel(page, 'A100');
                    await expect(poolNames).toHaveText(['a100-east', 'a100-west']);
                    await setDevices(page, 1);
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBe('A100');
                    expect(spec.nodePools).toEqual(names.slice(0, 4));
                }
            );

            test(
                'selecting a model includes permitted matches outside policy defaults and reset restores those defaults',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const pools = [
                        { id: '101', name: 'h100-only', gpuTypes: [{ type: 'H100', totalDevices: 8 }] },
                        { id: '102', name: 'cpu-only' },
                        { id: '103', name: 'a100-only', gpuTypes: [{ type: 'A100', totalDevices: 4 }] },
                        {
                            id: '104',
                            name: 'policy-only-outside-project',
                            gpuTypes: [{ type: 'A100', totalDevices: 4 }]
                        }
                    ];
                    const defaults = ['h100-only', 'cpu-only'];
                    const projectPools = ['h100-only', 'cpu-only', 'a100-only'];
                    await mockPoolInventory(page, pools, projectPools, {
                        selected: defaults,
                        options: [...projectPools, 'policy-only-outside-project']
                    });
                    await openTraining();
                    await selectGpuModel(page, 'A100');
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const names = table.locator('tbody tr td:nth-child(2)');
                    await expect(names).toHaveText(['a100-only']);
                    const add = page.getByRole('button', { name: 'Add node pool' });
                    await add.click();
                    await expect(
                        page.getByRole('menuitem', { name: 'policy-only-outside-project' })
                    ).toHaveCount(0);
                    await page.getByRole('menuitem', { name: 'cpu-only' }).click();
                    await expect(names).toHaveText(['cpu-only', 'a100-only']);
                    await add.click();
                    await page.getByRole('menuitem', { name: 'h100-only' }).click();
                    await expect(names).toHaveText(['h100-only', 'cpu-only', 'a100-only']);
                    await expect(add).toBeDisabled();
                    await table.getByRole('button', { name: 'Remove h100-only', exact: true }).click();
                    await expect(add).toBeEnabled();

                    await page.getByRole('button', { name: /Reset to policy/ }).click();
                    await expect(names).toHaveCount(0);
                    await setDevices(page, 1);
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBe('A100');
                    expect(spec.nodePools).toEqual(defaults);
                }
            );

            test(
                'an explicitly added nonmatching worker pool survives distributed wizard navigation',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const pools = [
                        { id: '101', name: 'a100-primary', gpuTypes: [{ type: 'A100', totalDevices: 8 }] },
                        { id: '102', name: 'h100-fallback', gpuTypes: [{ type: 'H100', totalDevices: 4 }] }
                    ];
                    const names = pools.map((pool) => pool.name);
                    await mockPoolInventory(page, pools, names);
                    await openTraining(true);
                    await selectGpuModel(page, 'A100');
                    const rows = page
                        .getByRole('table', { name: 'Node pool scheduling priority' })
                        .locator('tbody tr td:nth-child(2)');
                    await expect(rows).toHaveText(['a100-primary']);
                    await page.getByRole('button', { name: 'Add node pool' }).click();
                    await page.getByRole('menuitem', { name: 'h100-fallback' }).click();
                    await expect(rows).toHaveText(names);
                    await page.getByRole('textbox', { name: 'Image URL' }).fill('registry.k8s.io/pause:3.10');
                    await page.getByRole('button', { name: 'Continue', exact: true }).click();
                    await page.getByRole('button', { name: 'Back', exact: true }).click();
                    await expect(page.locator('[aid=gpu-model-select]')).toContainText('A100');
                    await expect(rows).toHaveText(names);
                    await expect(page.getByRole('button', { name: 'Add node pool' })).toBeDisabled();
                }
            );

            test(
                'a locked node-pool policy preserves its submitted order when filtered by GPU model',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const pools = [
                        { id: '101', name: 'a100-west', gpuTypes: [{ type: 'A100', totalDevices: 4 }] },
                        { id: '102', name: 'h100-east', gpuTypes: [{ type: 'H100', totalDevices: 8 }] },
                        { id: '103', name: 'h100-west', gpuTypes: [{ type: 'H100', totalDevices: 4 }] }
                    ];
                    const names = pools.map((pool) => pool.name);
                    await mockPoolInventory(page, pools, names, { canEdit: false });
                    await openTraining();
                    await selectGpuModel(page, 'H100');
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    await expect(table.locator('tbody tr td:nth-child(2)')).toHaveText([
                        'h100-east',
                        'h100-west'
                    ]);
                    await expect(table.getByRole('button', { name: /Reorder|Remove/ })).toHaveCount(0);
                    await expect(page.getByRole('button', { name: /Reset to policy/ })).toBeDisabled();
                    await expectPolicyTooltip(page, page.getByRole('button', { name: 'Add node pool' }));
                    await setDevices(page, 1);
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBe('H100');
                    expect(spec.nodePools).toEqual(names);
                }
            );

            test(
                'quick drops keep the pool names in the released priority slots and allow the first Create click',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const names = ['east', 'west', 'north', 'south'];
                    const pools = names.map((name, index) => ({
                        id: String(index + 1),
                        name,
                        gpuTypes: [{ type: 'A100', totalDevices: 1 }]
                    }));
                    await mockPoolInventory(page, pools, names);
                    await openTraining();
                    await selectGpuModel(page, 'A100');
                    await setDevices(page, 1);
                    await page.getByRole('textbox', { name: 'Image URL' }).fill('registry.k8s.io/pause:3.10');
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const rows = table.locator('tbody tr');
                    await expect(rows.locator('.pool-name')).toHaveText(names);
                    await table.scrollIntoViewIfNeeded();
                    const tableClicks = await table.evaluateHandle((element) => {
                        const clicks: string[] = [];
                        element.addEventListener('click', (event) => {
                            clicks.push((event.target as Element).tagName);
                        });
                        return clicks;
                    });

                    for (const [from, to, expected] of [
                        [0, 3, ['west', 'north', 'south', 'east']],
                        [2, 0, ['south', 'west', 'north', 'east']]
                    ] as const) {
                        const grip = rows.nth(from).getByRole('button', { name: /Reorder/ });
                        const targetRow = rows.nth(to);
                        await targetRow.scrollIntoViewIfNeeded();
                        await grip.hover();
                        const handle = await grip.boundingBox();
                        const target = await targetRow.boundingBox();
                        if (!handle || !target) throw new Error('The drag handle and target must be visible');
                        const x = handle.x + handle.width / 2;
                        const y = handle.y + handle.height / 2;
                        await page.mouse.move(x, y);
                        await page.mouse.down();
                        await page.mouse.move(x, y + Math.sign(to - from) * 8, { steps: 4 });
                        const preview = page.locator('body > .pool-drag-preview');
                        await expect(preview).toBeVisible();
                        const landing = await table
                            .locator('.pool-row-placeholder')
                            .evaluateHandle((row) => ({
                                frames: new Promise<number[]>((resolve) => {
                                    document.addEventListener(
                                        'mouseup',
                                        () => {
                                            const positions: number[] = [];
                                            function sample(): void {
                                                positions.push(row.getBoundingClientRect().top);
                                                if (positions.length >= 12) resolve(positions);
                                                else requestAnimationFrame(sample);
                                            }
                                            requestAnimationFrame(sample);
                                        },
                                        { once: true, capture: true }
                                    );
                                })
                            }));
                        await page.mouse.move(x, target.y + target.height / 2);
                        await page.mouse.up();
                        const positions = await landing.evaluate((sample) => sample.frames);
                        await landing.dispose();
                        expect(Math.max(...positions.map((y) => Math.abs(y - target.y)))).toBeLessThanOrEqual(
                            1
                        );
                        await expect(preview).toHaveCount(0);
                        await expect(rows.locator('.pool-name')).toHaveText([...expected]);
                    }
                    expect(await tableClicks.jsonValue()).toEqual([]);
                    await tableClicks.dispose();
                    const request = await captureBlockedWorkloadSubmission(
                        page,
                        '/api/v1/workloads/trainings',
                        page.getByRole('button', { name: /^Create training$/i })
                    );
                    expect(request.postDataJSON().spec.nodePools).toEqual(['south', 'west', 'north', 'east']);
                }
            );

            test(
                'the form scrolls through 100 filtered pools and preserves their priorities',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const rareModel = 'NVIDIA-H200';
                    const poolCount = 100;
                    const projectPools = Array.from({ length: poolCount }, (_, i) => ({
                        id: String(1001 + i),
                        name: 'gpu-pool-production-training-' + String(i + 1).padStart(3, '0'),
                        phase: 'Ready',
                        gpuTypes: [
                            { type: 'NVIDIA-A100-SXM4-80GB', totalDevices: 8 },
                            { type: 'NVIDIA-L40S', totalDevices: 4 },
                            ...(i === poolCount - 1 ? [{ type: rareModel, totalDevices: 2 }] : [])
                        ]
                    }));
                    const otherPools = Array.from({ length: 401 }, (_, i) => ({
                        id: String(i + 1),
                        name: 'outside-project-' + i,
                        gpuTypes: [{ type: 'outside-project-model', totalDevices: 1 }]
                    }));
                    const names = projectPools.map((pool) => pool.name);
                    const lastName = names[poolCount - 1];
                    await mockPoolInventory(page, [...otherPools, ...projectPools], names);
                    await openTraining();

                    const selector = page.locator('[aid=gpu-model-select]');
                    await selector.click();
                    await expect(page.getByRole('option')).toHaveText([
                        'Any',
                        'NVIDIA-A100-SXM4-80GB',
                        rareModel,
                        'NVIDIA-L40S'
                    ]);
                    await page.getByRole('option', { name: rareModel, exact: true }).click();
                    await setDevices(page, 1);

                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const rows = table.locator('tbody tr');
                    const lastPool = table.locator('[aid="pool-row-' + lastName + '"]');
                    await expect(rows).toHaveCount(1);
                    await expect(lastPool.locator('.rank-badge')).toHaveText(String(poolCount));
                    await expect(lastPool.getByRole('button', { name: /Remove/ })).toHaveCount(0);
                    await selectGpuModel(page, 'NVIDIA-A100-SXM4-80GB');
                    await expect(rows).toHaveCount(poolCount);
                    await expect(lastPool.locator('.rank-badge')).toHaveText(String(poolCount));
                    const region = page.getByRole('region', { name: 'Node pool priorities' });
                    await rows.first().scrollIntoViewIfNeeded();
                    await expect(lastPool).not.toBeInViewport();
                    expect(await region.evaluate((el) => el.scrollHeight - el.clientHeight)).toBe(0);
                    await rows.first().getByRole('cell').first().hover();
                    const initialTop = await region.evaluate((el) => el.getBoundingClientRect().top);
                    await page.mouse.wheel(0, 1000);
                    await expect
                        .poll(() => region.evaluate((el) => el.getBoundingClientRect().top))
                        .toBeLessThan(initialTop);
                    await lastPool.scrollIntoViewIfNeeded();
                    await expect(lastPool).toBeInViewport();
                    await expect(rows.first()).not.toBeInViewport();
                    await expect(table.getByRole('columnheader', { name: 'Pool name' })).not.toBeInViewport();
                    expect(await region.evaluate((el) => el.getBoundingClientRect().top)).toBeLessThan(
                        initialTop
                    );
                    expect(await region.evaluate((el) => el.scrollTop)).toBe(0);
                    await expect(lastPool.getByRole('cell', { name: '14', exact: true })).toBeVisible();
                    await expect(lastPool.getByText(lastName, { exact: true })).toBeVisible();
                    await lastPool.getByRole('button', { name: /Show all GPU types/ }).click();
                    await expect(page.getByRole('tooltip').getByRole('listitem')).toHaveText([
                        'A100 SXM4 80GB',
                        'H200',
                        'L40S'
                    ]);
                    await page.keyboard.press('Escape');

                    const grip = lastPool.getByRole('button', { name: /Reorder/ });
                    await grip.focus();
                    await expect(grip).toBeFocused();
                    await page.keyboard.press('ArrowUp');
                    await expect(lastPool.locator('.rank-badge')).toHaveText(String(poolCount - 1));
                    await grip.hover();
                    const initialRank = await lastPool.locator('.rank-badge').boundingBox();
                    const initialAction = await lastPool.getByRole('cell').last().boundingBox();
                    const target = await rows.nth(poolCount - 3).boundingBox();
                    if (!target || !initialRank)
                        throw new Error('The dragged pool and target must be visible');
                    await page.mouse.down();
                    await page.mouse.move(target.x + 75, target.y + 8, { steps: 10 });
                    const ranks = region.locator('.drag-priorities .rank-badge');
                    await expect(ranks).toHaveCount(poolCount);
                    const fixedRank = await ranks.nth(poolCount - 2).boundingBox();
                    expect(fixedRank?.x).toBeCloseTo(initialRank.x, 0);
                    expect(Math.abs(fixedRank!.y - initialRank.y)).toBeLessThanOrEqual(1);
                    await expect(lastPool.locator('.rank-badge')).toHaveCSS('opacity', '0');
                    // The table row marks the empty slot while the floating row follows the pointer.
                    await expect(lastPool).toHaveClass(/pool-row-placeholder/);
                    const dividerAbove = table.locator(
                        'tbody tr:has(+ .pool-row-placeholder) td:nth-child(2)'
                    );
                    await expect(dividerAbove).toHaveCSS('border-bottom-color', 'rgba(0, 0, 0, 0)');
                    const cells = lastPool.locator('td');
                    await expect(cells.nth(1)).toHaveCSS('visibility', 'hidden');
                    const outline = await cells
                        .nth(1)
                        .evaluate((cell) => getComputedStyle(cell, '::before').backgroundImage);
                    expect(outline).toContain('repeating-linear-gradient');
                    await expect(cells.first()).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
                    for (const cell of (await cells.all()).slice(1)) {
                        await expect(cell).toHaveCSS('background-color', 'rgb(255, 255, 255)');
                    }
                    const surface = await lastPool.evaluate((row) => {
                        const style = getComputedStyle(row.querySelectorAll('td')[1], '::after');
                        return {
                            start: parseFloat(style.left),
                            rankWidth: row.querySelector('td')!.getBoundingClientRect().width,
                            shadow: style.boxShadow,
                            borderWidth: style.borderTopWidth
                        };
                    });
                    expect(surface.start).toBeCloseTo(surface.rankWidth, 0);
                    expect(await cells.last().evaluate((el) => el.getBoundingClientRect().x)).toBeCloseTo(
                        initialAction!.x,
                        0
                    );
                    expect(surface.borderWidth).toBe('1px');
                    expect(surface.shadow).not.toBe('none');
                    await page.mouse.up();
                    await expect(ranks).toHaveCount(0);
                    await expect(lastPool.locator('.rank-badge')).toHaveText(String(poolCount - 2));
                    await expect(cells.nth(1)).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');
                    await table.getByRole('button', { name: 'Remove ' + names[0], exact: true }).click();
                    await expect(rows).toHaveCount(poolCount - 1);
                    await page.getByRole('button').filter({ hasText: 'NODE POOL' }).click();
                    await page.locator('.q-menu').getByText(names[0], { exact: true }).click();
                    await expect(rows.last()).toContainText(names[0]);

                    const spec = await previewSpec(page);
                    expect(spec.nodePools).toEqual([
                        ...names.slice(1, -3),
                        lastName,
                        ...names.slice(-3, -1),
                        names[0]
                    ]);
                    expect(spec.gpuType).toBe('NVIDIA-A100-SXM4-80GB');
                }
            );

            test(
                'the last of 50 available pools can be added and reset to the project policy',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const pools = Array.from({ length: 50 }, (_, i) => ({
                        id: String(1001 + i),
                        name: 'gpu-batch-' + String(i + 1).padStart(2, '0')
                    }));
                    const names = pools.map((pool) => pool.name);
                    await mockPoolInventory(page, pools, names, { selected: [names[0]] });
                    await openTraining();

                    const rows = page
                        .getByRole('table', { name: 'Node pool scheduling priority' })
                        .locator('tbody tr');
                    await expect(rows).toHaveCount(1);
                    await page.getByRole('button', { name: 'Add node pool' }).click();
                    const menu = page.getByRole('menu');
                    await expect(menu.getByRole('menuitem')).toHaveCount(49);
                    const lastOption = menu.getByRole('menuitem', { name: names[49], exact: true });
                    await lastOption.scrollIntoViewIfNeeded();
                    await expect(lastOption).toBeInViewport();
                    await lastOption.click();
                    await expect(rows).toHaveCount(2);
                    await expect(rows.last()).toContainText(names[49]);

                    await page.getByRole('button', { name: /Reset to policy/ }).click();
                    await expect(rows).toHaveCount(1);
                    expect((await previewSpec(page)).nodePools).toEqual([names[0]]);
                }
            );

            test(
                'a project with no reported GPU models keeps Any available',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const outside = {
                        id: '101',
                        name: 'another-project',
                        gpuTypes: [{ type: 'A100', totalDevices: 8 }]
                    };
                    await mockPoolInventory(page, [outside], []);
                    await openTraining();
                    await page.locator('[aid=gpu-model-select]').click();
                    await expect(page.getByRole('option')).toHaveText(['Any']);
                    await page.keyboard.press('Escape');
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    await expect(table.locator('tbody tr')).toHaveCount(0);
                    await expect(
                        page.getByRole('button', { name: 'Add node pool', disabled: false })
                    ).toHaveCount(0);
                    const spec = await previewSpec(page);
                    expect(spec.gpuType).toBeUndefined();
                    expect(spec.nodePools ?? []).toEqual([]);
                }
            );

            for (const mode of ['time-slicing', 'sm-sharing']) {
                test(
                    `policy-enforced ${mode} is selected, explained, and submitted`,
                    figma('trainingFraction'),
                    async ({ page, openTraining }) => {
                        await page.route('**/api/v1/workloads/unified*', async (route) => {
                            const response = await route.fetch();
                            const body = await response.json();
                            const worker = body.policyInfo.worker;
                            worker.defaults.compute = { ...worker.defaults.compute, gpuComputeMode: mode };
                            worker.rules.compute = {
                                ...worker.rules.compute,
                                gpuComputeMode: { canEdit: false, options: [{ value: mode }] }
                            };
                            await route.fulfill({ response, json: body });
                        });
                        await openTraining();
                        await setDevices(page, 1);
                        const locked = page.getByRole('radio', {
                            name: mode === 'sm-sharing' ? /SM sharing/ : /Time-slicing/
                        });
                        await expect(locked).toBeChecked();
                        await expect(locked).toBeDisabled();
                        await expect(
                            page.getByRole('radio', {
                                name: mode === 'sm-sharing' ? /Time-slicing/ : /SM sharing/
                            })
                        ).toBeDisabled();
                        await expect(page.locator('.gpu-sharing-mode').getByRole('note')).toHaveCount(0);
                        await expectPolicyTooltip(page, locked);
                        expect((await previewSpec(page)).compute.gpuComputeMode).toBe(mode);
                    }
                );
            }

            test(
                'workers retry a failed inventory request and show the recovered GPU models',
                figma('trainingWorker', 'poolBehavior'),
                async ({ page, openTraining }) => {
                    const model = await mockSingleGpuPool(page);
                    let failed = false;
                    await page.route('**/api/v1/node-pools/minimal*', async (route) => {
                        if (!failed && new URL(page.url()).pathname.endsWith('/hybrid/distributed')) {
                            failed = true;
                            await route.fulfill({ status: 503, json: {} });
                        } else await route.fallback();
                    });
                    await openTraining(true);
                    await expect(page.getByText('GPU types could not be loaded.')).toBeVisible();
                    await page.getByRole('button', { name: 'Retry' }).click();
                    await expect(page.getByText('GPU types could not be loaded.')).toBeHidden();
                    await selectGpuModel(page, model);
                    await expect(
                        page
                            .getByRole('table', { name: 'Node pool scheduling priority' })
                            .getByRole('row')
                            .nth(1)
                    ).toBeVisible();
                }
            );
        }
    );
}
