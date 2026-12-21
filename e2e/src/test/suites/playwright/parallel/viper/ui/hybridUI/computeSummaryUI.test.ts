/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { tags } from '../../../../../../../modules/helpers/config/tags';
import {
    captureBlockedWorkloadSubmission,
    mockGpuMemoryLimit,
    mockPoolInventory,
    selectCard,
    selectGpuModel,
    setDevices,
    test,
    waitForGpuForm
} from './gpuSelection.fixture';
import { gpuParityTags, gpuParityViewports } from './gpuSelection.parity';

const pools = ['guaranteed', 'ranked', 'proportional'].map((name, index) => ({
    id: String(101 + index),
    name,
    schedulingCapabilities: {
        quota: name === 'guaranteed',
        ranks: name === 'ranked',
        adjustableWeights: true,
        cpuQuota: false,
        limits: true
    },
    // Nonzero values in the other modes must never add to or erase the guarantee.
    projectGpu: { deserved: index ? 10 : 3, allocated: index ? 0 : 1 },
    gpuTypes: [{ type: 'A100', totalDevices: 8, maxDevicesPerNode: 4, gpuMemoryBytes: 80e9 }]
}));
const names = pools.map((pool) => pool.name);
const image = 'registry.k8s.io/pause:3.10';
const preemptible = { preemptibility: { value: 'preemptible' } } as const;
const lockedPriority = { preemptibility: { value: 'non-preemptible', canEdit: false } } as const;
const gpuMemoryWarning =
    'GPU memory limit exceeds the request. The workload may be preempted. A larger gap raises this risk. For more information, see the Dynamic GPU Memory Fractions guide.';
const noGuaranteeWarning =
    'The project has no guaranteed quota in the selected node pools. The workload may be pending or preempted.';
const overQuotaWarning = (available: number): string =>
    `Requested GPUs exceed the project quota. The workload may be pending or preempted. To stay within quota, enter up to ${available} ${available === 1 ? 'GPU' : 'GPUs'}.`;

for (const viewport of gpuParityViewports) {
    test.describe(
        `Compute summary, tags: ${tags.tool.ui} ${tags.resource.workloads} ${tags.teams.viper} [${viewport.width}×${viewport.height}]`,
        gpuParityTags,
        () => {
            test.use({ viewport, serviceWorkers: 'block' });
            test.afterEach(async ({ page }) => {
                await page.unrouteAll({ behavior: 'wait' });
            });

            async function fillNumber(page: Page, aid: string, value: number): Promise<void> {
                const field = page.locator('[aid="' + aid + '"]');
                await field.fill(String(value));
                await field.press('Tab');
            }

            async function checkSummaryScroll(
                page: Page,
                width: number,
                height: number,
                sticky: boolean
            ): Promise<void> {
                await page.setViewportSize({ width, height });
                const frame = page.locator('.app-main .scroll').first();
                const summary = page.locator('[aid=compute-summary]');
                const panel = page.locator('.summary-panel, .panel-right').filter({ has: summary });
                const header = page.locator('.runai-header');
                await frame.evaluate((el) => el.scrollTo(0, 0));
                await expect.poll(() => frame.evaluate((el) => el.scrollTop)).toBe(0);
                const initialTop = await summary.evaluate((el) => el.getBoundingClientRect().top);
                expect(initialTop).toBeGreaterThanOrEqual(
                    await header.evaluate((el) => el.getBoundingClientRect().bottom)
                );
                for (const container of [panel, summary]) {
                    const overflow = await container.evaluate((el) => el.scrollHeight - el.clientHeight);
                    expect(overflow).toBeLessThanOrEqual(1);
                }

                // Stay away from the footer, where even a sticky panel reaches the end of its container.
                const distance = await frame.evaluate((el) => {
                    const top = Math.min(200, (el.scrollHeight - el.clientHeight) / 2);
                    el.scrollTo(0, top);
                    return el.scrollTop;
                });
                expect(distance).toBeGreaterThan(0);
                await expect
                    .poll(() => summary.evaluate((el) => el.getBoundingClientRect().top))
                    .toBeCloseTo(initialTop - (sticky ? 0 : distance), 0);
            }

            test('changing node pools counts only guaranteed quota and warns without blocking submission', async ({
                page,
                openTraining
            }) => {
                const mixedPools = pools.map((pool) =>
                    pool.name === 'guaranteed'
                        ? pool
                        : { ...pool, projectGpu: { ...pool.projectGpu, allocated: 4 } }
                );
                await mockPoolInventory(page, mixedPools, names, preemptible);
                await openTraining();
                const quota = page.locator('[aid=project-quota]');
                const warning = page.locator('[aid=quota-warning]');
                await setDevices(page, 2);
                await expect(quota).toContainText('3 / 3');
                await expect(page.locator('[aid=quota-breakdown]')).toBeVisible();
                await expect(warning).toBeHidden();
                await page.getByRole('button', { name: 'Remove guaranteed', exact: true }).click();
                await expect(warning).toHaveText(noGuaranteeWarning);
                await expect(page.locator('[aid=quota-breakdown]')).toBeHidden();
                await page.getByRole('button', { name: 'Remove ranked', exact: true }).click();
                await expect(warning).toHaveText(noGuaranteeWarning);
                await page.getByRole('button', { name: 'Add node pool' }).click();
                await page.getByRole('menuitem', { name: 'guaranteed', exact: true }).click();
                await expect(quota).toContainText('3 / 3');
                await setDevices(page, 3);
                await expect(warning).toHaveText(overQuotaWarning(2));
                await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                const submit = page.getByRole('button', { name: /^Create training$/i });
                // Stacked summaries may pin only when they use at most 32% of the viewport.
                await checkSummaryScroll(page, 900, 1800, true);
                await checkSummaryScroll(page, 900, 900, false);
                await page.setViewportSize(viewport);
                await submit.scrollIntoViewIfNeeded();
                await expect(submit).toBeInViewport();
                const request = await captureBlockedWorkloadSubmission(
                    page,
                    '/api/v1/workloads/trainings',
                    submit
                );
                expect(request.postDataJSON().spec.compute.gpuDevicesRequest).toBe(3);
            });

            test('repeated pool priorities retain the first position and count quota once', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names, { selected: [...names, 'guaranteed'] });
                await openTraining();
                await setDevices(page, 2);
                const table = page.getByRole('table', { name: 'Node pool scheduling priority' });
                await expect(table.locator('tbody .pool-name')).toHaveText(names);
                await expect(table.locator('tbody .rank-badge')).toHaveText(['1', '2', '3']);
                await expect(page.locator('[aid=project-quota]')).toContainText('3 / 3');
                await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                const request = await captureBlockedWorkloadSubmission(
                    page,
                    '/api/v1/workloads/trainings',
                    page.getByRole('button', { name: /^Create training$/i })
                );
                expect(request.postDataJSON().spec.nodePools).toEqual(names);
            });

            test('GPU percentage entry keeps a decimal request and accepts whole percentages off the tens grid', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names);
                await openTraining();
                await setDevices(page, 1);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                const request = page.locator('[aid=gpu-request-input]');
                await fillNumber(page, 'gpu-request-input', 25);
                expect(await request.evaluate((field: HTMLInputElement) => field.validity.stepMismatch)).toBe(
                    false
                );
                await request.press('ArrowDown');
                await expect(request).toHaveValue('24');
                await fillNumber(page, 'gpu-request-input', 50.1);
                await expect(request).toHaveValue('50.1');
                await expect(page.locator('[aid=compute-summary-total]')).toHaveText('0.501');
                await expect(page.locator('[aid=project-quota]')).toContainText('1.501 / 3');
                await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                const submission = await captureBlockedWorkloadSubmission(
                    page,
                    '/api/v1/workloads/trainings',
                    page.getByRole('button', { name: /^Create training$/i })
                );
                expect(submission.postDataJSON().spec.compute.gpuPortionRequest).toBe(0.501);
            });

            test('a locked preemptibility policy keeps the standard non-preemptible quota warning', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names, lockedPriority);
                await openTraining();
                await setDevices(page, 3);
                const warning = page.locator('[aid=quota-warning]');
                await expect(warning).toHaveText(
                    'Requested GPUs exceed the project quota. Non-preemptible workloads can\'t use over-quota GPUs and will remain pending. To stay within quota, enter up to 2 GPUs or set the workload as preemptible.'
                );
                await setDevices(page, 2);
                await expect(warning).toBeHidden();
            });

            test('returning to a submission refreshes quota without replacing the request', async ({
                page,
                openTraining
            }) => {
                const changing = structuredClone(pools);
                await mockPoolInventory(page, changing, names, preemptible);
                await openTraining();
                await setDevices(page, 2);
                const quota = page.locator('[aid=project-quota]');
                const warning = page.locator('[aid=quota-warning]');
                await expect(quota).toContainText('3 / 3');
                await expect(warning).toBeHidden();

                changing[0].projectGpu.allocated = 2;
                await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
                await expect(quota).toContainText('4 / 3');
                await expect(warning).toHaveText(overQuotaWarning(1));

                changing[0].projectGpu.allocated = 0;
                await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
                await expect(quota).toContainText('2 / 3');
                await expect(warning).toBeHidden();
                await expect(page.locator('[aid=gpu-devices-input]')).toHaveValue('2');
            });

            test.describe('GPU decimal separator', () => {
                test.use({ locale: 'de-DE' });

                test('preserves comma decimals through typing, blur and submission', async ({
                    page,
                    openTraining
                }) => {
                    await mockPoolInventory(page, pools, names);
                    await mockGpuMemoryLimit(page, true);
                    await openTraining();
                    await setDevices(page, 1);
                    await page.locator('[aid=gpu-fraction-toggle]').click();
                    const request = page.locator('[aid=gpu-request-input]');
                    const limit = page.locator('[aid=gpu-limit-input]');
                    await request.clear();
                    await request.pressSequentially('2,5');
                    await request.press('Tab');
                    await expect(request).toHaveValue('2.5');
                    await limit.clear();
                    await limit.pressSequentially('50,1');
                    await limit.press('Tab');
                    await expect(limit).toHaveValue('50.1');
                    await expect(page.locator('[aid=compute-summary-total]')).toHaveText('0.025');
                    await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                    const submission = await captureBlockedWorkloadSubmission(
                        page,
                        '/api/v1/workloads/trainings',
                        page.getByRole('button', { name: /^Create training$/i })
                    );
                    expect(submission.postDataJSON().spec.compute).toMatchObject({
                        gpuPortionRequest: 0.025,
                        gpuPortionLimit: 0.501
                    });
                });
            });

            test('equivalent fractional GPU requests round consistently at a decimal midpoint', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names);
                await openTraining();
                await setDevices(page, 2);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                const total = page.locator('[aid=compute-summary-total]');
                const quota = page.locator('[aid=project-quota]');
                await fillNumber(page, 'gpu-request-input', 76.875);
                await expect(total).toHaveText('1.538');
                await setDevices(page, 3);
                await fillNumber(page, 'gpu-request-input', 51.25);
                await expect(total).toHaveText('1.538');
                await expect(quota).toContainText('2.538 / 3');
                await fillNumber(page, 'gpu-request-input', 66.65);
                await expect(quota).toContainText('2.9995 / 3');
                await expect(page.locator('[aid=quota-warning]')).toBeHidden();
            });

            test('GPU memory entry accepts single MB and hundredths of GB in requests and limits', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names);
                await mockGpuMemoryLimit(page, true);
                await openTraining();
                await selectGpuModel(page, 'A100');
                await setDevices(page, 1);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                const request = page.locator('[aid=gpu-request-input]');
                const limit = page.locator('[aid=gpu-limit-input]');
                for (const [unit, value, maximum, next] of [
                    ['MB', 20971, 20972, '20972'],
                    ['GB', 20.97, 20.98, '20.98']
                ] as const) {
                    await page.locator('[aid=gpu-type-select]').click();
                    await page.getByRole('option', { name: unit, exact: true }).click();
                    await fillNumber(page, 'gpu-request-input', value);
                    await fillNumber(page, 'gpu-limit-input', maximum);
                    await expect(page.locator('[aid=memory-limit-warning]')).toHaveText(gpuMemoryWarning);
                    for (const input of [request, limit]) {
                        expect(
                            await input.evaluate((field: HTMLInputElement) => field.validity.stepMismatch)
                        ).toBe(false);
                    }
                    await request.press('ArrowUp');
                    await expect(request).toHaveValue(next);
                    await expect(page.locator('[aid=memory-limit-warning]')).toBeHidden();
                }
            });

            test('Any GPU revalidates memory when the largest device leaves the selected pools', async ({
                page,
                openTraining
            }) => {
                const small = {
                    ...pools[0],
                    gpuTypes: [{ ...pools[0].gpuTypes[0], type: 'A40', gpuMemoryBytes: 40e9 }]
                };
                const large = pools[1];
                await mockPoolInventory(page, [small, large], [small.name, large.name]);
                await mockGpuMemoryLimit(page, false);
                await openTraining();
                await expect(page.locator('[aid=gpu-model-select]')).toContainText('Any');
                await setDevices(page, 2);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                const memory = page.locator('[aid=compute-summary] .memory > :last-child');
                await page.locator('[aid=gpu-type-select]').click();
                await page.getByRole('option', { name: 'MB', exact: true }).click();
                await fillNumber(page, 'gpu-request-input', 20000);
                await expect(memory).toHaveText('20 GB (25–50%)');
                const request = page.locator('[aid=gpu-request-input]');
                const error = page.locator('.q-field--error').filter({ has: request });
                await fillNumber(page, 'gpu-request-input', 80001);
                await expect(error).toContainText('Enter a value over 0, up to 80,000');
                await fillNumber(page, 'gpu-request-input', 80000);
                await expect(error).toBeHidden();
                await expect(memory).toHaveText('80 GB (100%)');

                await page.getByRole('button', { name: 'Remove ranked', exact: true }).click();
                await expect(request).toHaveValue('80000');
                await expect(error).toContainText('Enter a value over 0, up to 40,000');
                await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                await page.getByRole('button', { name: /^Create training$/i }).click();
                await expect(request).toBeFocused();
                await fillNumber(page, 'gpu-request-input', 40000);
                await expect(error).toBeHidden();
                await expect(memory).toHaveText('40 GB (100%)');
            });

            test('GPU memory changes update the request independently of limits and sharing mode', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names);
                await mockGpuMemoryLimit(page, true);
                await openTraining();
                const total = page.locator('[aid=compute-summary-total]');
                await selectGpuModel(page, 'A100');
                await setDevices(page, 2);
                await expect(total).toHaveText('2');
                await page.locator('[aid=gpu-fraction-toggle]').click();
                await fillNumber(page, 'gpu-request-input', 25);
                await fillNumber(page, 'gpu-limit-input', 75);
                const memory = page.locator('[aid=compute-summary] .memory > :last-child');
                await expect(memory).toHaveText('20 GB (25%)');
                await expect(total).toHaveText('0.5');
                await expect(page.locator('[aid=memory-limit-warning]')).toHaveText(gpuMemoryWarning);
                await page.getByRole('radio', { name: /SM sharing/ }).click();
                await expect(total).toHaveText('0.5');
                await page.locator('[aid=gpu-type-select]').click();
                await page.getByRole('option', { name: 'GB', exact: true }).click();
                await fillNumber(page, 'gpu-request-input', 40);
                await expect(memory).toHaveText('40 GB (50%)');
                await expect(total).toHaveText('1');
                await fillNumber(page, 'gpu-request-input', 90);
                const error = page
                    .locator('.gpu-memory-section')
                    .getByText('Enter a value over 0, up to 80', {
                        exact: true
                    });
                await expect(error).toBeVisible();
                await expect(total).toHaveText('—');
                await expect(page.locator('[aid=node-pool-warning]')).toHaveCount(0);
                await expect(page.locator('[aid=quota-warning]')).toHaveCount(0);
                await fillNumber(page, 'gpu-request-input', 20);
                await expect(error).toBeHidden();
                await expect(total).toHaveText('0.5');
                await expect(page.locator('[aid=node-pool-warning]')).toHaveCount(0);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                await expect(total).toHaveText('2');
            });

            test('custom inference distinguishes minimum and maximum replicas while retaining the per-replica cost', async ({
                page,
                openInference
            }) => {
                await mockPoolInventory(page, pools, names, {
                    preemptibility: { value: 'non-preemptible' }
                });
                await openInference();
                await setDevices(page, 1);
                await page.locator('[aid=compute-section-auto-scale-btn]').click();
                await fillNumber(page, 'max-rep-input', 4);
                await fillNumber(page, 'min-rep-input', 1);
                const warning = page.locator('[aid=quota-warning]');
                await expect(page.locator('[aid=compute-summary-total]')).toHaveText('1');
                await expect(warning).toHaveText(
                    'Maximum replicas exceed the project GPU quota. Non-preemptible workloads can\'t use over-quota GPUs, so additional replicas will remain pending. To stay within quota, enter up to 2 replicas or set the workload as preemptible.'
                );
                await fillNumber(page, 'min-rep-input', 3);
                await expect(warning).toHaveText(
                    'Minimum replicas exceed the project GPU quota. Non-preemptible workloads can\'t use over-quota GPUs, so the workload will remain pending. To stay within quota, reduce minimum replicas or GPUs per replica (up to 2 GPUs in total) or set the workload as preemptible.'
                );
                await fillNumber(page, 'min-rep-input', 1);
                await fillNumber(page, 'max-rep-input', 2);
                await expect(warning).toBeHidden();
            });

            test('scale-to-zero inference follows the over-quota policy when usage exceeds quota', async ({
                page,
                openInference
            }) => {
                const projectGpu = { deserved: 4, allocated: 5, limit: 5 };
                const pool = { ...pools[0], projectGpu };
                await mockPoolInventory(page, [pool], [pool.name]);
                await openInference();
                await setDevices(page, 1);
                await page.locator('[aid=compute-section-auto-scale-btn]').click();
                await fillNumber(page, 'min-rep-input', 0);
                await fillNumber(page, 'max-rep-input', 1);
                await expect(page.locator('[aid=quota-breakdown]')).toHaveAccessibleName(
                    'Quota 4, In use 5, Min replicas 0, Max replicas 1, Free 0'
                );

                await page.locator('[aid=general-expansion-label]').click();
                const priority = page.locator('[aid=preemptibility-select]');
                const warning = page.locator('[aid=quota-warning]');
                const selectPriority = async (name: string): Promise<void> => {
                    await priority.click();
                    await page.getByRole('option', { name, exact: true }).click();
                    await expect(priority).toContainText(name);
                };
                const refreshLimit = async (limit: number): Promise<void> => {
                    projectGpu.limit = limit;
                    const updated = page.waitForResponse(
                        (response) =>
                            /\/api\/v1\/org-unit\/projects\/\d+$/.test(new URL(response.url()).pathname) &&
                            response.ok()
                    );
                    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
                    await updated;
                };
                const overQuotaAllowed =
                    'Requested GPUs exceed the project quota. Non-preemptible workloads can\'t use over-quota GPUs and will remain pending. Set the workload as preemptible.';
                await selectPriority('Preemptible');
                await expect(warning).toHaveCount(0);
                await selectPriority('Non-preemptible');
                await expect(warning).toHaveText(overQuotaAllowed);

                await refreshLimit(6);
                await expect(warning).toHaveText(overQuotaAllowed);
                await selectPriority('Preemptible');
                await expect(warning).toHaveCount(0);

                await refreshLimit(4);
                await expect(warning).toHaveText(
                    'Requested GPUs exceed the project quota. The workload will remain pending.'
                );
                await selectPriority('Non-preemptible');
                await expect(warning).toHaveText(
                    'Requested GPUs exceed the project quota. Non-preemptible workloads can\'t use over-quota GPUs and will remain pending. To stay within quota, enter up to 0 GPUs.'
                );
            });

            test('the summary stays below the header and clear of keyboard focus on short viewports', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names, preemptible);
                await mockGpuMemoryLimit(page, false);
                await openTraining(true);
                await setDevices(page, 1);
                await fillNumber(page, 'workers-input', 5);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                await fillNumber(page, 'gpu-request-input', 50);
                await expect(page.locator('[aid=quota-warning]')).toHaveText(
                    'Requested GPUs exceed the project quota. The workload will be scheduled only when all its pods fit, and may be pending or preempted. To stay within quota, reduce workers or GPUs per pod (up to 2 GPUs in total).'
                );
                const header = page.locator('.runai-header');
                await expect(header).toBeVisible();
                await checkSummaryScroll(page, 1440, 620, false);
                await checkSummaryScroll(page, 1440, 1280, true);

                const input = page.locator('[aid=gpu-request-input]');
                await input.click();
                // Tab immediately after zooming to exercise the switch to a stacked layout.
                await page.setViewportSize({ width: 720, height: 450 });
                await page.keyboard.press('Tab');
                await expect(input).not.toBeFocused();
                await expect(page.locator(':focus')).toBeInViewport({ ratio: 1 });
                await page.keyboard.press('Shift+Tab');
                await expect(input).toBeFocused();
                await expect(input).toBeInViewport({ ratio: 1 });
                await expect
                    .poll(() => input.evaluate((el) => el.getBoundingClientRect().top))
                    .toBeGreaterThanOrEqual(await header.evaluate((el) => el.getBoundingClientRect().bottom));
                await expect
                    .poll(() =>
                        input.evaluate((el) => {
                            const { x, y, width, height } = el.getBoundingClientRect();
                            return document.elementFromPoint(x + width / 2, y + height / 2) === el;
                        })
                    )
                    .toBe(true);

                // At 200% on a 1280 × 720 display the error and next control can fit together.
                await page.setViewportSize({ width: 640, height: 360 });
                await input.fill('0');
                const message = page
                    .locator('.q-field--error')
                    .filter({ has: input })
                    .getByText('Enter a value over 0, up to 99', { exact: true });
                await expect(message).toBeVisible();
                await page.keyboard.press('Tab');
                await expect(input).not.toBeFocused();
                await expect
                    .poll(() => message.evaluate((el) => el.getBoundingClientRect().top))
                    .toBeGreaterThanOrEqual(await header.evaluate((el) => el.getBoundingClientRect().bottom));
                await expect(message).toBeInViewport({ ratio: 1 });
                await expect(page.locator(':focus')).toBeInViewport({ ratio: 1 });

                // Validation focuses the invalid input from the bottom of the form.
                await page.setViewportSize({ width: 720, height: 450 });
                await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                await page.getByRole('button', { name: 'Continue', exact: true }).click();
                await expect(input).toBeFocused();
                await expect(input).toBeInViewport({ ratio: 1 });
                await expect(message).toBeInViewport({ ratio: 1 });
                await expect
                    .poll(() => input.evaluate((el) => el.getBoundingClientRect().top))
                    .toBeGreaterThanOrEqual(await header.evaluate((el) => el.getBoundingClientRect().bottom));
            });

            test('elastic workers recalculate without losing the fixed worker request', async ({
                page,
                openTraining
            }) => {
                await mockPoolInventory(page, pools, names, preemptible);
                await openTraining(true);
                await setDevices(page, 1);
                await fillNumber(page, 'workers-input', 2);
                const warning = page.locator('[aid=quota-warning]');
                await expect(page.locator('[aid=project-quota]')).toContainText('3 / 3');
                await expect(warning).toBeHidden();
                await page.locator('[aid=worker-elasticity-sub-section]').click();
                await fillNumber(page, 'min-workers-input', 1);
                await fillNumber(page, 'max-workers-input', 4);
                await expect(warning).toHaveText(
                    'Maximum workers exceed the project GPU quota. Additional workers may be pending or preempted. To stay within quota, enter up to 2 workers.'
                );
                await fillNumber(page, 'max-workers-input', 2);
                await expect(warning).toBeHidden();
            });

            test('distributed inference multiplies both roles by replicas and preserves edits on Back', async ({
                page,
                openInference
            }) => {
                await openInference(true);
                await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                await page.locator('[aid=container-port]').fill('8080');
                await setDevices(page, 1);
                const next = page.getByRole('button', { name: 'Continue', exact: true });
                await next.click();
                await fillNumber(page, 'workers-input', 3);
                await setDevices(page, 2);
                const total = page.locator('[aid=compute-summary-total]');
                await expect(total).toHaveText('7');
                await next.click();
                await fillNumber(page, 'replicas-input', 2);
                await expect(total).toHaveText('14');
                await page.getByRole('button', { name: 'Back', exact: true }).click();
                await expect(page.locator('[aid=workers-input]')).toHaveValue('3');
                await expect(total).toHaveText('14');
            });

            test('project-scoped compute resources show hardware cost without workload quota', async ({
                signedInPage: page,
                gpuProject
            }) => {
                await page.goto(new URL('/compute-resources/new', page.url()).href);
                await page.locator('[aid=scope-tree-btn]').click();
                await page.locator('[aid=org-tree-search-input]').fill(gpuProject);
                await page
                    .locator('.q-tree__node-header')
                    .filter({ has: page.getByText(gpuProject, { exact: true }) })
                    .getByRole('checkbox')
                    .click();
                await page.locator('[aid=org-tree-modal-select-btn]').click();
                await waitForGpuForm(page);
                await setDevices(page, 1);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                await fillNumber(page, 'gpu-request-input', 25);
                await expect(page.locator('[aid=compute-summary-total]')).toHaveText('0.25');
                await expect(page.locator('[aid=project-quota]')).toBeHidden();
            });

            test('workspace CPU memory warnings clear when the limit matches the request', async ({
                signedInPage: page,
                gpuProject
            }) => {
                await page.goto(new URL('/workspaces/new', page.url()).href);
                await selectCard(page.locator('[aid=project-section]'), gpuProject);
                await selectCard(page.locator('[aid=template-section-v2]'));
                await page.locator('[aid=ws-name-section] input').fill('quota-' + randomUUID().slice(0, 8));
                await page.locator('[aid=create-workspace-continue-btn]').click();
                await waitForGpuForm(page);
                await page.locator('[aid=cpu-resources-sub-section]').click();
                await fillNumber(page, 'memory-request-input', 1000);
                await fillNumber(page, 'memory-limit-input', 2000);
                await expect(page.locator('[aid=memory-limit-warning]')).toHaveText(
                    'CPU memory limit exceeds the request. The workload may be preempted. A larger gap raises this risk. For more information, see the Requests and limits guide.'
                );
                await fillNumber(page, 'memory-limit-input', 1000);
                await expect(page.locator('[aid=memory-limit-warning]')).toBeHidden();
            });

            test('a known quota without usage does not generate a quota or hard-limit warning', async ({
                page,
                openTraining
            }) => {
                const pool = { ...pools[0], projectGpu: { deserved: 1, allocated: null, limit: 1 } };
                await mockPoolInventory(page, [pool], [pool.name]);
                await openTraining();
                await setDevices(page, 2);
                await expect(page.locator('[aid=compute-summary-total]')).toHaveText('2');
                await expect(page.locator('[aid=project-quota]')).toContainText('— / 1');
                await expect(page.locator('[aid=quota-breakdown]')).toHaveCount(0);
                await expect(page.locator('[aid=quota-warning]')).toHaveCount(0);
            });

            test('a GPU memory estimate spanning the quota displays the range without a warning', async ({
                page,
                openTraining
            }) => {
                const pool = {
                    ...pools[0],
                    projectGpu: { deserved: 0.75, allocated: 0, limit: 0.75 },
                    gpuTypes: [40e9, 80e9].map((gpuMemoryBytes) => ({
                        ...pools[0].gpuTypes[0],
                        gpuMemoryBytes
                    }))
                };
                await mockPoolInventory(page, [pool], [pool.name]);
                await mockGpuMemoryLimit(page, false);
                await openTraining();
                await selectGpuModel(page, 'A100');
                await setDevices(page, 2);
                await page.locator('[aid=gpu-fraction-toggle]').click();
                await page.locator('[aid=gpu-type-select]').click();
                await page.getByRole('option', { name: 'GB', exact: true }).click();
                await fillNumber(page, 'gpu-request-input', 20);
                await expect(page.locator('[aid=compute-summary] .memory > :last-child')).toHaveText(
                    '20 GB (25–50%)'
                );
                await expect(page.locator('[aid=compute-summary-total]')).toHaveText('0.5–1');
                await expect(page.locator('[aid=project-quota]')).toContainText('1 / 0.75');
                await expect(page.locator('[aid=quota-warning]')).toHaveCount(0);
            });

            test('distributed inference keeps the zero-quota warning with a locked priority', async ({
                page,
                openInference
            }) => {
                const pool = { ...pools[0], projectGpu: { deserved: 0, allocated: 0, limit: 0 } };
                await mockPoolInventory(page, [pool], [pool.name], lockedPriority);
                await openInference(true);
                await setDevices(page, 1);
                await expect(page.locator('[aid=project-quota]')).toContainText('1 / 0');
                await expect(page.locator('[aid=quota-warning]')).toHaveText(
                    'The project has no guaranteed quota in the selected node pools. The workload will stay pending. Select node pools with guaranteed quota or set the workload as preemptible.'
                );
                await expect(page.locator('[aid=node-pool-warning]')).toHaveCount(0);
            });
        }
    );
}
