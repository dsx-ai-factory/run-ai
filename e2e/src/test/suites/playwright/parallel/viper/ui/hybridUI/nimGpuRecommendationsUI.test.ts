/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Page, type Locator } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { tags } from '../../../../../../../modules/helpers/config/tags';
import { selectCard, selectGpuModel, setDevices, test } from './gpuSelection.fixture';
import {
    mockModels,
    mockAssets,
    pickModel,
    openDrawer,
    modelWithoutSizing
} from './nimGpuRecommendations.fixture';

const compute = (page: Page): Locator => page.locator('[aid=hybrid-compute-resource-section]');
const hint = (page: Page): Locator => compute(page).locator('[aid=gpu-recommendations-hint]');
const drawer = (page: Page): Locator => page.locator('.workload-creation-drawer');
const suggestions = (page: Page): Locator => drawer(page).locator('.workload-drawer-item--recommendation');
const devices = (page: Page): Locator => compute(page).getByRole('spinbutton', { name: 'GPU devices' });
const gpuType = (page: Page): Locator => compute(page).locator('[aid=gpu-model-select] .selected-text');
const priorities = (page: Page): Locator =>
    compute(page).getByRole('table', { name: 'Node pool scheduling priority' }).locator('tbody .pool-name');

test.use({ serviceWorkers: 'block', screenshot: 'only-on-failure' });

test.describe(
    `NIM compute recommendations, tags: ${tags.tool.ui} ${tags.resource.workloads} ${tags.teams.viper}`,
    { tag: [tags.services.frontend, tags.runOn.parallelCI] },
    () => {
        test.afterEach(async ({ page }) => {
            await page.unrouteAll({ behavior: 'wait' });
        });

        test('apply, reset and clear a recommendation without losing the previous request', async ({
            page,
            openInference
        }) => {
            await mockModels(page);
            await openInference(false, undefined, 'NVIDIA NIM');
            await pickModel(page);
            await expect(hint(page)).toBeVisible();
            await setDevices(page, 3);
            await openDrawer(page);
            await expect(suggestions(page)).toHaveCount(1);
            await expect(suggestions(page).locator('.recommendation-badge')).toHaveText('Recommended');
            await expect(suggestions(page).locator('.item-description')).toHaveText('1 H100 GPU');
            await suggestions(page).click();
            await expect(drawer(page)).toBeHidden();
            await expect(gpuType(page)).toHaveText('H100');
            await expect(devices(page)).toHaveValue('1');
            await setDevices(page, 2);
            await compute(page).locator('[aid=reset-btn]').click();
            await expect(devices(page)).toHaveValue('1');
            await compute(page).locator('[aid=clear-btn]').click();
            await expect(devices(page)).toHaveValue('3');
            await expect(gpuType(page)).toHaveText('Any');
            await expect(compute(page).locator('[aid=reset-btn]')).toBeHidden();
        });

        test('a new inference shows the hint again for the same model without refreshing', async ({
            page,
            openInference,
            gpuProject
        }) => {
            await mockModels(page);
            await openInference(false, undefined, 'NVIDIA NIM');
            await pickModel(page);
            await expect(hint(page)).toBeVisible();
            await openDrawer(page);
            await expect(suggestions(page)).toBeVisible();
            await drawer(page).getByRole('button', { name: 'Close', exact: true }).click();
            await expect(hint(page)).toBeHidden();

            // A page reload would also reset the hint and hide a regression in its lifetime.
            const origin = await page.evaluate(() => performance.timeOrigin);
            await page.locator('[aid=cancel-btn]').last().click();
            await page.locator('[aid=leave-page-modal-cancel-btn]').click();
            await page
                .getByRole('button', { name: /^new workload$/i })
                .first()
                .click();
            await page.locator('[aid=Inference-btn]').click();
            await selectCard(page.locator('[aid=project-section]'), gpuProject);
            await selectCard(page.locator('[aid=template-section]'));
            await page.getByRole('radio', { name: 'NVIDIA NIM', exact: true }).click();
            await page.locator('[aid=workload-name-section] input').fill('nim-' + randomUUID().slice(0, 12));
            await page.locator('[aid=create-inference-continue-btn]').click();
            await pickModel(page);
            await expect(hint(page)).toBeVisible();
            expect(await page.evaluate(() => performance.timeOrigin)).toBe(origin);
        });

        test('saved assets summarize whole, fractional and typed GPUs, CPU and memory', async ({
            page,
            openInference
        }) => {
            await mockModels(page);
            await mockAssets(page);
            await openInference(false, undefined, 'NVIDIA NIM');
            await pickModel(page);
            await openDrawer(page);
            await expect(suggestions(page)).toHaveCount(1);
            const expected = {
                'cpu-only': '0.1 cores, 100 MB',
                'any-type': '2 GPUs',
                'half-gpu': '1 GPU 50% per device',
                'specific-type': '2 H100 GPUs, 4 cores, 16 GB',
                'gpu-memory': '1 H100 GPU 500 MB per device'
            };
            for (const [name, summary] of Object.entries(expected)) {
                const item = drawer(page)
                    .locator('.workload-drawer-item')
                    .filter({ has: page.getByText(name, { exact: true }) });
                await expect(item.locator('.item-description')).toHaveText(summary);
                await expect(item.locator('.recommendation-badge')).toHaveCount(0);
            }
        });

        test('zero devices is valid for Any and rejected for a specific GPU type', async ({
            page,
            openInference
        }) => {
            await mockModels(page);
            await openInference(false, undefined, 'NVIDIA NIM');
            await pickModel(page);
            await setDevices(page, 0);
            const error = compute(page).getByText('Enter a value above 0', { exact: true });
            const toggle = compute(page).locator('[aid=gpu-fraction-toggle]');
            await expect(gpuType(page)).toHaveText('Any');
            await expect(error).toBeHidden();
            await selectGpuModel(page, 'H100');
            await expect(error).toBeVisible();
            await expect(toggle).toBeDisabled();
            await selectGpuModel(page, 'Any');
            await expect(error).toBeHidden();
            await expect(devices(page)).toHaveValue('0');
            await selectGpuModel(page, 'H100');
            await setDevices(page, 1);
            await expect(error).toBeHidden();
            await expect(toggle).toBeEnabled();
        });

        test('same GPU type with different capacities keeps the device count and pool for each choice', async ({
            page,
            openInference
        }) => {
            await mockModels(page, { mixedCapacities: true });
            await openInference(false, undefined, 'NVIDIA NIM');
            await pickModel(page);
            for (const [capacity, count] of [
                [40, 2],
                [80, 1]
            ]) {
                await openDrawer(page);
                await expect(suggestions(page)).toHaveCount(2);
                await suggestions(page)
                    .getByText('H100 (' + capacity + ' GB) - Min resources', { exact: true })
                    .click();
                await expect(drawer(page)).toBeHidden();
                await expect(devices(page)).toHaveValue(String(count));
                await expect(gpuType(page)).toHaveText('H100');
                await expect(priorities(page)).toHaveText(['h100-' + capacity]);
            }
        });

        test('changing to a model without a recommendation removes stale rows and keeps saved assets usable', async ({
            page,
            openInference
        }) => {
            await mockModels(page);
            await openInference(false, undefined, 'NVIDIA NIM');
            await pickModel(page);
            await expect(hint(page)).toBeVisible();
            await page
                .locator('.nim-model-selector')
                .getByRole('button', { name: 'Clear', exact: true })
                .click();
            await pickModel(page, modelWithoutSizing);
            await expect(hint(page)).toBeHidden();
            await setDevices(page, 2);
            await openDrawer(page);
            const asset = drawer(page).getByText('cpu-only', { exact: true });
            await expect(asset).toBeVisible();
            await expect(suggestions(page)).toHaveCount(0);
            await asset.click();
            await expect(drawer(page)).toBeHidden();
            await expect(compute(page).locator('[aid=selected-name]')).toHaveText('cpu-only');
            await expect(devices(page)).toHaveValue('0');
            await expect(gpuType(page)).toHaveText('Any');
        });
    }
);
