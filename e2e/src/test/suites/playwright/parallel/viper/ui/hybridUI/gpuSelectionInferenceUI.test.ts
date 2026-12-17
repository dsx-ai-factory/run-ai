/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import type { InferenceSpecSpec } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/inferenceSpecSpec';
import { tags } from '../../../../../../../modules/helpers/config/tags';
import {
    expectFractionalResourceLayout,
    expectHelpActivationKeepsMode,
    expectSharingHelp,
    expectPolicyTooltip,
    expectWholeDeviceSmSubmission
} from './gpuSelection.assertions';
import {
    captureBlockedWorkloadSubmission,
    mockGpuMemoryLimit,
    mockPoolInventory,
    selectGpuModel,
    setDevices,
    waitForGpuForm
} from './gpuSelection.fixture';
import { gpuParityTags, gpuParityViewports, figma, test } from './gpuSelection.parity';

test.use({ ignoreHTTPSErrors: true, serviceWorkers: 'block', screenshot: 'only-on-failure' });

const pools = [
    { id: '101', name: 'a100-east', gpuTypes: [{ type: 'A100', totalDevices: 8 }] },
    { id: '102', name: 'h100-west', gpuTypes: [{ type: 'H100', totalDevices: 8 }] },
    { id: '103', name: 'a100-west', gpuTypes: [{ type: 'A100', totalDevices: 4 }] },
    { id: '104', name: 'cpu-only' }
];
const poolNames = pools.map((pool) => pool.name);

async function fillInferenceEnvironment(page: Page): Promise<void> {
    await page.getByRole('textbox', { name: 'Image URL' }).fill('registry.k8s.io/pause:3.10');
    await page.locator('[aid=container-port]').fill('8080');
}

async function submittedSpec(page: Page): Promise<InferenceSpecSpec & { gpuType?: string }> {
    await fillInferenceEnvironment(page);
    const request = await captureBlockedWorkloadSubmission(
        page,
        '/api/v1/workloads/inferences',
        page.getByRole('button', { name: /^Create inference$/i })
    );
    return request.postDataJSON().spec;
}

for (const viewport of gpuParityViewports) {
    test.describe(
        `GPU selection in inference submission, tags: ${tags.tool.ui} ${tags.resource.workloads} ${tags.teams.viper} [${viewport.width}×${viewport.height}]`,
        gpuParityTags,
        () => {
            test.use({ viewport });
            test.afterEach(async ({ page }) => {
                await page.unrouteAll({ behavior: 'wait' });
            });

            for (const server of ['NVIDIA NIM', 'vLLM'] as const) {
                test(
                    server + ' shows compute and model store only while a model is selected',
                    figma(server === 'NVIDIA NIM' ? 'nimModel' : 'vllmModel'),
                    async ({ page, openInference }) => {
                        const modelName = 'meta/llama-3.1-8b-instruct';
                        if (server === 'vLLM') {
                            await page.route('**/api/v1/huggingface/catalog*', (route) =>
                                route.fulfill({
                                    json: { resources: [{ id: modelName, gated: false }] }
                                })
                            );
                            await page.route('**/api/v2/huggingface-model/info-request', (route) =>
                                route.fulfill({
                                    json: { modelName, gated: false }
                                })
                            );
                        } else {
                            await page.route('**/api/v1/workloads/nim/catalog*', (route) =>
                                route.fulfill({
                                    json: { resources: [{ resourceId: modelName }], isStaticData: true }
                                })
                            );
                        }
                        await openInference(false, undefined, server);
                        const model = page.locator(
                            server === 'NVIDIA NIM' ? '.nim-model-selector-input' : '.hf-model-selector-input'
                        );
                        const compute = page.locator('[aid=hybrid-compute-resource-section]');
                        const store = page.locator('[aid=hybrid-data-source-section]');
                        await expect(compute).toHaveCount(0);
                        await expect(store).toHaveCount(0);
                        const input = model.getByRole('combobox');
                        await input.click();
                        await page.getByRole('option').filter({ hasText: modelName }).first().click();
                        await expect(compute).toBeVisible();
                        await expect(store).toBeVisible();
                        await setDevices(page, 2);
                        await expect(page.locator('[aid=compute-summary-total]')).toHaveText('2');
                        await model.locator('.q-field__focusable-action').click();
                        await expect(compute).toHaveCount(0);
                        await expect(store).toHaveCount(0);
                    }
                );
            }

            test(
                'only truncated GPU badges reveal the full model name on hover',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    const longModel = 'NVIDIA-H100-80GB-HBM3-PCIe-Data-Center-Accelerator';
                    await mockPoolInventory(
                        page,
                        [
                            {
                                id: '101',
                                name: 'mixed',
                                gpuTypes: [
                                    { type: longModel, totalDevices: 4 },
                                    { type: 'T4', totalDevices: 2 }
                                ]
                            },
                            { id: '102', name: 't4-only', gpuTypes: [{ type: 'T4', totalDevices: 2 }] }
                        ],
                        ['mixed', 't4-only']
                    );
                    await openInference();
                    const badges = page.locator('[aid=pool-row-mixed] .model-badge');
                    const name = 'H100 80GB HBM3 PCIe Data Center Accelerator';
                    const truncated = badges.filter({ hasText: name });
                    expect(await truncated.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
                    await truncated.hover();
                    await expect(page.getByRole('tooltip')).toHaveText(name);
                    const fits = page.locator('[aid=pool-row-t4-only] .model-badge');
                    expect(await fits.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
                    await fits.hover();
                    await expect(page.getByRole('tooltip')).toHaveCount(0);
                }
            );

            test(
                'activating either inference sharing help button preserves the selected radio',
                figma('inferenceResources'),
                async ({ page, openInference }) => {
                    await openInference();
                    await setDevices(page, 1);
                    await expectHelpActivationKeepsMode(page);
                }
            );

            test(
                'Any restores all priorities and omits the GPU preference from the inference request',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    await mockPoolInventory(page, pools, poolNames);
                    await openInference();
                    await expect(page.locator('.gpu-model-select')).toContainText('Any');
                    await expect(page.getByRole('spinbutton', { name: 'GPU devices' })).toHaveValue('0');
                    await expect(page.locator('[aid=gpu-sharing-mode]')).toBeHidden();
                    const names = page
                        .getByRole('table', { name: 'Node pool scheduling priority' })
                        .locator('tbody tr td:nth-child(2)');
                    const model = page.getByRole('combobox', { name: 'GPU type' });
                    await model.press('ArrowDown');
                    await expect(page.getByRole('option')).toHaveText(['Any', 'A100', 'H100']);
                    await model.press('Home');
                    await model.press('ArrowDown');
                    await model.press('Enter');
                    await expect(page.locator('.gpu-model-select')).toContainText('A100');
                    await expect(names).toHaveText(['a100-east', 'a100-west']);
                    await selectGpuModel(page, 'Any');
                    await expect(names).toHaveText(poolNames);
                    const spec = await submittedSpec(page);
                    expect(spec.gpuType).toBeUndefined();
                    expect(spec.compute?.gpuComputeMode).toBeUndefined();
                    expect(spec.nodePools).toEqual(poolNames);
                }
            );

            test(
                'a saved project inference template restores its GPU model, sharing mode and memory fraction',
                figma('inferenceResources'),
                async ({ page, openInference, withSavedTemplate }) => {
                    await mockPoolInventory(page, pools, poolNames);
                    await openInference();
                    const projectId = new URL(page.url()).searchParams.get('projectId');
                    expect(projectId).toBeTruthy();
                    const name = 'gpu-template-' + randomUUID().slice(0, 12);
                    // A saved preference can outlive the project's inventory.
                    const gpuType = 'NVIDIA-V100-SXM2-16GB';
                    const compute = {
                        gpuRequestType: 'portion',
                        gpuComputeMode: 'sm-sharing',
                        gpuDevicesRequest: 1,
                        gpuPortionRequest: 0.25
                    };
                    await withSavedTemplate(
                        projectId!,
                        name,
                        {
                            image: 'registry.k8s.io/pause:3.10',
                            servingPort: { container: 8080, protocol: 'http' },
                            gpuType,
                            compute
                        },
                        async () => {
                            await openInference(false, name);
                            const field = page.locator('[aid=gpu-model-select]');
                            await expect(field).toContainText(gpuType);
                            await field.click();
                            await expect(
                                page.getByRole('option', { name: gpuType, exact: true })
                            ).toBeDisabled();
                            await page.keyboard.press('Escape');
                            await expect(page.getByRole('spinbutton', { name: 'GPU devices' })).toHaveValue(
                                '1'
                            );
                            await expect(page.getByRole('radio', { name: /SM sharing/ })).toBeChecked();
                            await expect(
                                page.getByRole('spinbutton', { name: 'Request', exact: true })
                            ).toHaveValue('25');
                            const spec = await submittedSpec(page);
                            expect(spec.gpuType).toBe(gpuType);
                            expect(spec.compute).toMatchObject(compute);
                        },
                        'inference'
                    );
                }
            );

            test(
                'turning GPU fractioning off preserves the exact GPU and SM sharing in the Custom inference request',
                figma('inferenceResources'),
                async ({ page, openInference }) => {
                    await expectWholeDeviceSmSubmission(
                        page,
                        () => openInference(),
                        () => submittedSpec(page)
                    );
                }
            );

            for (const enabled of [true, false]) {
                test(
                    `fractional inference serializes its exact GPU and sharing mode ${enabled ? 'with' : 'without'} a memory limit`,
                    figma('inferenceResources'),
                    async ({ page, openInference }) => {
                        await mockGpuMemoryLimit(page, enabled);
                        await mockPoolInventory(page, pools, poolNames);
                        await openInference();
                        await selectGpuModel(page, 'H100');
                        await setDevices(page, 1);
                        const fraction = page.locator('[aid=gpu-fraction-toggle]');
                        await fraction.click();
                        await expectFractionalResourceLayout(page);
                        const memory = page.locator('.gpu-memory-section');
                        const request = memory.getByRole('spinbutton', { name: 'Request', exact: true });
                        const limit = memory.getByRole('spinbutton', { name: 'Limit', exact: true });
                        if (enabled) {
                            const units = memory.getByRole('combobox', { name: 'GPU memory' });
                            await units.click();
                            await expect(page.getByRole('option')).toHaveText(['% of device', 'MB', 'GB']);
                            await page.getByRole('option', { name: 'MB', exact: true }).click();
                            await expect(request).toHaveValue('500');
                            await units.click();
                            await page.getByRole('option', { name: 'GB', exact: true }).click();
                            await expect(request).toHaveValue('1');
                            await units.click();
                            await page.getByRole('option', { name: '% of device', exact: true }).click();
                        } else {
                            await request.press('ArrowUp');
                            await expect(request).toHaveValue('51');
                            await request.press('ArrowDown');
                            await expect(request).toHaveValue('50');
                        }
                        await request.fill('25');
                        if (enabled) await limit.fill('75');
                        else await expect(limit).toBeHidden();
                        const mode = page.getByRole('radio', { name: /SM sharing/ });
                        await mode.press('Space');
                        await expect(mode).toBeChecked();
                        const spec = await submittedSpec(page);
                        expect(spec.gpuType).toBe('H100');
                        expect(spec.compute).toMatchObject({
                            gpuDevicesRequest: 1,
                            gpuComputeMode: 'sm-sharing',
                            gpuRequestType: 'portion',
                            gpuPortionRequest: 0.25
                        });
                        if (enabled) expect(spec.compute?.gpuPortionLimit).toBe(0.75);
                        else expect(spec.compute?.gpuPortionLimit).toBeUndefined();
                    }
                );
            }

            test(
                'sharing help supports hover, keyboard focus and Escape without changing inference mode',
                figma('inferenceResources'),
                async ({ page, openInference }) => {
                    await openInference();
                    await setDevices(page, 1);
                    const sharing = page.locator('[aid=gpu-sharing-mode]');
                    await expectSharingHelp(page);
                    const sm = sharing.getByRole('radio', { name: /SM sharing/ });
                    await sm.press('Space');
                    await expect(sm).toBeChecked();
                    const fraction = page.locator('[aid=gpu-fraction-toggle]');
                    await fraction.click();
                    await fraction.click();
                    await expect(page.locator('.gpu-memory-section')).toBeHidden();
                    await expect(sm).toBeChecked();
                    await setDevices(page, 0);
                    await expect(sharing).toBeHidden();
                    expect((await submittedSpec(page)).compute?.gpuComputeMode).toBeUndefined();
                }
            );

            test(
                '50 inference pools return to policy order on a GPU type change',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    const manyPools = Array.from({ length: 50 }, (_, i) => ({
                        id: String(101 + i),
                        name: 'pool-' + String(i + 1).padStart(2, '0'),
                        gpuTypes: [{ type: i === 49 ? 'H100' : 'A100', totalDevices: 4 }]
                    }));
                    const all = manyPools.map((pool) => pool.name);
                    await mockPoolInventory(page, manyPools, all);
                    await openInference();
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const rows = table.locator('tbody tr td:nth-child(2)');
                    await expect(rows).toHaveText(all);
                    await selectGpuModel(page, 'H100');
                    await expect(rows).toHaveText(['pool-50']);
                    const add = page.getByRole('button', { name: 'Add node pool' });
                    await add.click();
                    const menu = page.getByRole('menu');
                    await expect(menu.getByRole('menuitem')).toHaveCount(49);
                    await menu.getByRole('menuitem', { name: 'pool-01', exact: true }).click();
                    await expect(rows).toHaveText(['pool-01', 'pool-50']);
                    await page.getByRole('button', { name: /Reset to policy/ }).click();
                    await expect(rows).toHaveText(['pool-50']);
                    await selectGpuModel(page, 'Any');
                    await expect(rows).toHaveText(all);
                    await table.getByRole('button', { name: /^Reorder pool-02 / }).press('ArrowUp');
                    await selectGpuModel(page, 'H100');
                    await expect(rows).toHaveText(['pool-50']);
                    await setDevices(page, 1);
                    const spec = await submittedSpec(page);
                    expect(spec.gpuType).toBe('H100');
                    expect(spec.nodePools).toEqual(all);
                }
            );

            test(
                'a matching inference pool outside the defaults supports a fallback and protects the last visible pool',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    const defaults = ['a100-east', 'cpu-only'];
                    await mockPoolInventory(page, pools, poolNames, { selected: defaults });
                    await openInference();
                    await selectGpuModel(page, 'H100');
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const names = table.locator('tbody tr td:nth-child(2)');
                    const add = page.getByRole('button', { name: 'Add node pool' });
                    await expect(names).toHaveText(['h100-west']);
                    await add.click();
                    await page.getByRole('menuitem', { name: 'cpu-only', exact: true }).click();
                    await expect(names).toHaveText(['cpu-only', 'h100-west']);
                    await table.getByRole('button', { name: 'Remove h100-west', exact: true }).click();
                    await expect(names).toHaveText(['cpu-only']);
                    await expect(table.getByRole('button', { name: /^Remove / })).toHaveCount(0);
                    await add.click();
                    await page.getByRole('menuitem', { name: 'h100-west', exact: true }).click();
                    await expect(names).toHaveText(['cpu-only', 'h100-west']);
                    await expect(table.locator('tbody tr td:first-child')).toHaveText(['2', '3']);
                    await page.getByRole('button', { name: /Reset to policy/ }).click();
                    await expect(names).toHaveCount(0);
                    await expect(add).toBeEnabled();
                    await setDevices(page, 1);
                    const spec = await submittedSpec(page);
                    expect(spec.gpuType).toBe('H100');
                    expect(spec.nodePools).toEqual(defaults);
                }
            );

            test(
                'locked inference mode and priority policies still apply when the selected GPU filters the table',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    await mockPoolInventory(page, pools, poolNames, {
                        canEdit: false,
                        lockedMode: 'sm-sharing'
                    });
                    await openInference();
                    await selectGpuModel(page, 'A100');
                    await setDevices(page, 1);
                    const selected = page.getByRole('radio', { name: /SM sharing/ });
                    await expect(selected).toBeChecked();
                    await expect(selected).toBeDisabled();
                    await expect(page.getByRole('radio', { name: /Time-slicing/ })).toBeDisabled();
                    await expect(page.locator('.gpu-sharing-mode').getByRole('note')).toHaveCount(0);
                    await expectPolicyTooltip(page, selected);
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    await expect(table.locator('tbody tr td:nth-child(2)')).toHaveText([
                        'a100-east',
                        'a100-west'
                    ]);
                    await expect(table.getByRole('button', { name: /Reorder|Remove/ })).toHaveCount(0);
                    await expectPolicyTooltip(page, page.getByRole('button', { name: 'Add node pool' }));
                    const spec = await submittedSpec(page);
                    expect(spec.compute?.gpuComputeMode).toBe('sm-sharing');
                    expect(spec.nodePools).toEqual(poolNames);
                }
            );

            test(
                'an inference inventory failure can be retried without losing the form',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    await mockPoolInventory(page, pools, poolNames);
                    let failOnce = true;
                    await page.route('**/api/v1/node-pools/minimal*', async (route) => {
                        if (failOnce && new URL(page.url()).pathname === '/inferences/new/hybrid') {
                            failOnce = false;
                            await route.fulfill({ status: 503, json: {} });
                        } else await route.fallback();
                    });
                    await openInference();
                    const inventoryError = page.getByText(/^GPU types couldn't be loaded\./);
                    await expect(inventoryError).toBeVisible();
                    const retry = page.locator('[aid=retry-gpu-types]');
                    await expect(retry).toHaveAccessibleName('Retry');
                    await retry.click();
                    await expect(inventoryError).toBeHidden();
                    await selectGpuModel(page, 'H100');
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    await expect(table.locator('tbody tr td:nth-child(2)')).toHaveText(['h100-west']);
                }
            );

            test(
                'distributed inference preserves the leader’s explicitly added fallback when returning from Workers',
                figma('inferenceResources', 'poolBehavior'),
                async ({ page, openInference }) => {
                    // Only the worker pool has quota. The combined request fits, but the leader cannot use that pool.
                    const rolePools = pools.map((pool) => {
                        const quota = pool.name === 'h100-west' ? 4 : 0;
                        return {
                            ...pool,
                            schedulingCapabilities: {
                                quota: true,
                                limits: true,
                                ranks: false,
                                adjustableWeights: false,
                                cpuQuota: false
                            },
                            projectGpu: { deserved: quota, allocated: 0, limit: quota }
                        };
                    });
                    await mockPoolInventory(page, rolePools, poolNames);
                    await openInference(true);
                    const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                    const rows = table.locator('tbody tr td:nth-child(2)');
                    await selectGpuModel(page, 'A100');
                    await setDevices(page, 1);
                    const matches = ['a100-east', 'a100-west'];
                    await expect(rows).toHaveText(matches);
                    const add = page.getByRole('button', { name: 'Add node pool' });
                    await add.click();
                    await page.getByRole('menuitem', { name: 'h100-west' }).click();
                    const withFallback = ['a100-east', 'h100-west', 'a100-west'];
                    await expect(rows).toHaveText(withFallback);
                    await fillInferenceEnvironment(page);
                    await page.getByRole('button', { name: 'Continue', exact: true }).click();
                    await expect(
                        page.getByText('Set the resources for each worker', { exact: true })
                    ).toBeVisible();
                    await waitForGpuForm(page);
                    // The workers receive the leader's scheduling priorities, and can choose a different GPU type.
                    await expect(add).toBeDisabled();
                    await expect(table.getByRole('button', { name: /Remove|Reorder/ })).toHaveCount(0);
                    await selectGpuModel(page, 'H100');
                    await setDevices(page, 1);
                    await expect(rows).toHaveText(['h100-west']);
                    await page.locator('[aid=workers-input]').fill('1');
                    const summary = page.locator('[aid=compute-summary]');
                    await expect(summary).toContainText('A100');
                    await expect(summary).toContainText('H100');
                    await expect(summary.locator('[aid=project-quota]')).toContainText('2 / 4');
                    await expect(summary.locator('[aid=quota-warning]')).toHaveCount(0);
                    await expect(summary.locator('[aid=node-pool-warning]')).toHaveCount(0);
                    await page.getByRole('button', { name: 'Back', exact: true }).click();
                    await expect(
                        page.getByText('Set the resources for the leader', { exact: true })
                    ).toBeVisible();
                    await waitForGpuForm(page);
                    await expect(page.locator('.gpu-model-select')).toContainText('A100');
                    await expect(rows).toHaveText(withFallback);
                    await add.click();
                    await expect(page.getByRole('menuitem')).toHaveText(['cpu-only']);
                    await page.keyboard.press('Escape');
                    await page.getByRole('button', { name: /Reset to policy/ }).click();
                    await expect(rows).toHaveText(matches);
                    await selectGpuModel(page, 'Any');
                    await expect(rows).toHaveText(poolNames);
                }
            );
        }
    );
}
