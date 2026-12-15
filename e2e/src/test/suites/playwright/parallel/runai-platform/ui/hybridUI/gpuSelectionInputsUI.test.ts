/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Locator } from '@playwright/test';
import {
    expectFractionalResourceLayout,
    expectHelpActivationKeepsMode,
    expectSharingHelp,
    sharingHelpButton
} from './gpuSelection.assertions';
import { mockGpuMemoryLimit, mockPoolInventory, setDevices } from './gpuSelection.fixture';
import { tags } from '../../../../../../../modules/helpers/config/tags';
import { gpuParityTags, gpuParityViewports, figma, test } from './gpuSelection.parity';

test.use({ ignoreHTTPSErrors: true, serviceWorkers: 'block', screenshot: 'only-on-failure' });

async function box(locator: Locator): Promise<{ x: number; y: number; width: number; height: number }> {
    await expect(locator).toBeVisible();
    const rect = await locator.boundingBox();
    if (!rect) throw new Error('Expected a visible GPU control');
    return rect;
}

async function horizontalGap(left: Locator, right: Locator): Promise<number> {
    const [a, b] = await Promise.all([box(left), box(right)]);
    expect(b.y + b.height).toBeGreaterThan(a.y);
    expect(a.y + a.height).toBeGreaterThan(b.y);
    return b.x - a.x - a.width;
}

for (const viewport of gpuParityViewports) {
    test.describe(
        `Worker GPU inputs, tags: ${tags.tool.ui} ${tags.resource.workloads} ${tags.teamTitle(tags.teams.runaiPlatform)} [${viewport.width}×${viewport.height}]`,
        gpuParityTags,
        () => {
            test.use({ viewport });
            test.afterEach(async ({ page }) => {
                await page.unrouteAll({ behavior: 'wait' });
            });

            test(
                'distributed training uses the Project edit pencil and places Worker elasticity before CPU resources',
                figma('trainingWorker'),
                async ({ page, openTraining }) => {
                    await openTraining(true);
                    const pencil = '[aid=back-btn] .ph-bold.ph-pencil-simple';
                    const project = page.locator('[aid=project-section]').locator(pencil);
                    const architecture = page.locator('[aid=multi-node-section]').locator(pencil);
                    await expect(project).toBeVisible();
                    await expect(architecture).toBeVisible();
                    for (const property of ['font-size', 'color']) {
                        const reference = await project.evaluate(
                            (el, key) => getComputedStyle(el).getPropertyValue(key),
                            property
                        );
                        await expect(architecture).toHaveCSS(property, reference);
                    }
                    const sections = page.locator('.compute-subsection-header [aria-expanded]');
                    await expect(sections.nth(0)).toHaveText('Worker elasticity');
                    await expect(sections.nth(0)).toHaveAttribute('aria-expanded', 'false');
                    await expect(sections.nth(1)).toHaveText('CPU resources');
                }
            );

            test(
                'the GPU field fits the longest model and the CPU fields stay in the worker input column',
                figma('trainingWorker'),
                async ({ page, openTraining }) => {
                    const model = 'NVIDIA-A100-SXM4-80GB';
                    const pool = { id: '101', name: 'mixed', gpuTypes: [{ type: model, totalDevices: 4 }] };
                    await mockPoolInventory(page, [pool], [pool.name]);
                    await openTraining(true);
                    const form = page.locator('[aid=hybrid-compute-resource-section]').first();
                    const field = form.locator('.gpu-model-select');
                    const initialWidth = (await box(field)).width;
                    expect(initialWidth).toBeGreaterThan(120);
                    expect(initialWidth).toBeLessThan(360);
                    await field.click();
                    await page.getByRole('option', { name: model, exact: true }).click();
                    expect((await box(field)).width).toBe(initialWidth);
                    expect(
                        await field
                            .locator('.selected-text')
                            .evaluate((el) => el.scrollWidth <= el.clientWidth)
                    ).toBe(true);

                    const workerCounts = form.locator('.worker-count-section');
                    await expect(workerCounts).toHaveCount(2);
                    for (const section of await workerCounts.all()) {
                        const title = await box(section.locator('.runai-section-title'));
                        const input = await box(section.locator('.q-field__control'));
                        expect(input.y - title.y - title.height).toBeCloseTo(7, 0);
                        expect(input.height).toBe(31);
                    }
                    const segment = form.locator('input[aid=segment-size-input]');
                    await segment.fill('2');
                    await segment.blur();
                    await expect(segment).toHaveValue('2');

                    await form.getByRole('button', { name: 'CPU resources', exact: true }).click();
                    const cpu = form.locator('.cpu-resources-section');
                    expect((await box(cpu)).width).toBe((await box(form.locator('.left-panel'))).width);
                }
            );

            test(
                'activating either training sharing help button preserves the selected radio',
                figma('trainingFraction', 'inferenceResources'),
                async ({ page, openTraining }) => {
                    await openTraining(true);
                    await setDevices(page, 1);
                    await expectHelpActivationKeepsMode(page);
                }
            );

            test(
                'GPU type and device controls use the worker form label, value, icon and spacing styles',
                figma('trainingWorker'),
                async ({ page, openTraining }) => {
                    const pool = {
                        id: '101',
                        name: 'short-model',
                        gpuTypes: [{ type: 'T4', totalDevices: 4 }]
                    };
                    await mockPoolInventory(page, [pool], [pool.name]);
                    await openTraining(true);
                    const form = page.locator('[aid=hybrid-compute-resource-section]').first();
                    const selector = form.locator('.gpu-model-select');
                    const devices = form.locator('.gpu-devices-section .q-field');
                    const toggle = form.locator('[aid=gpu-fraction-toggle]');
                    const help = form.getByRole('button', { name: /Enable GPU fractioning to allocate/ });
                    const value = selector.locator('.selected-text');

                    // V3 Training 27342:234814, worker compute resources in the Any / zero-device state.
                    await expect(value).toHaveText('Any');
                    await expect(devices.getByRole('spinbutton')).toHaveValue('0');
                    for (const [field, label] of [
                        [selector, 'GPU type'],
                        [devices, 'GPU devices']
                    ] as const) {
                        const text = field.locator('.q-field__label');
                        await expect(text).toHaveText(label);
                        await expect(text).toHaveCSS('font-family', /Roboto/);
                        await expect(text).toHaveCSS('font-size', '12px');
                        await expect(text).toHaveCSS('font-weight', '400');
                        await expect(text).toHaveCSS('line-height', '16.8px');
                        await expect(text).toHaveCSS('color', 'rgba(0, 0, 0, 0.6)');
                    }
                    await expect(value).toHaveCSS('font-size', '14px');
                    await expect(value).toHaveCSS('line-height', '21px');
                    await expect(value).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
                    await expect(selector.locator('.q-select__dropdown-icon')).toHaveCSS('font-size', '16px');
                    const modelBox = await box(selector);
                    const deviceBox = await box(devices);
                    expect(modelBox.width).toBe(120);
                    expect(deviceBox.width).toBe(120);
                    expect(deviceBox.x).toBe(modelBox.x);
                    expect(deviceBox.y - modelBox.y).toBe(92);
                    expect(await horizontalGap(devices, toggle)).toBe(26);
                    expect(
                        await horizontalGap(
                            toggle.locator('.q-toggle__inner'),
                            toggle.locator('.q-toggle__label')
                        )
                    ).toBe(10);
                    expect(await horizontalGap(toggle, help)).toBe(16);
                    const track = await box(toggle.locator('.q-toggle__track'));
                    expect(track.x - (await box(toggle.locator('.q-toggle__inner'))).x).toBe(4);
                    await expect(help.locator('.ph-bold.ph-question')).toHaveCSS('font-size', '20px');
                    await expect(toggle).toBeDisabled();
                    await expect(toggle).not.toBeChecked();
                    await expect(form.locator('[aid=gpu-sharing-mode]')).toBeHidden();
                }
            );

            test(
                'fractional memory and GPU sharing controls retain their design spacing in both sharing modes',
                figma('trainingFraction'),
                async ({ page, openTraining }) => {
                    // Exercise the three-field design even on clusters where the optional limit is switched off.
                    await mockGpuMemoryLimit(page, true);
                    await openTraining(true);
                    const form = page.locator('[aid=hybrid-compute-resource-section]').first();
                    const devices = form.getByRole('spinbutton', { name: 'GPU devices' });
                    await devices.fill('1');
                    await devices.press('Tab');
                    const toggle = form.locator('[aid=gpu-fraction-toggle]');
                    await expect(toggle).toBeEnabled();
                    await toggle.click();
                    await expect(toggle).toBeChecked();
                    await expectFractionalResourceLayout(page);
                    const memory = form.locator('.gpu-memory-section');
                    const units = memory
                        .locator('.q-field')
                        .filter({ has: page.locator('[aid=gpu-type-select]') });
                    const request = memory
                        .locator('.q-field')
                        .filter({ has: page.getByRole('spinbutton', { name: 'Request' }) });
                    const limit = memory
                        .locator('.q-field')
                        .filter({ has: page.getByRole('spinbutton', { name: 'Limit' }) });
                    const memoryTitle = memory.getByText('Set the memory fractions for each device');
                    await expect(memoryTitle).toBeVisible();
                    await expect(units).toContainText('% of device');
                    await expect(request.getByRole('spinbutton', { name: 'Request' })).toHaveValue('50');
                    await expect(limit.getByRole('spinbutton', { name: 'Limit' })).toHaveValue('50');

                    // V3 Training 27342:223677, fractional resource inputs and sharing group.
                    for (const field of [units, request, limit]) {
                        expect((await box(field)).width).toBe(120);
                        await expect(field.locator('.q-field__label')).toHaveCSS('font-size', '12px');
                        await expect(field.locator('.q-field__label')).toHaveCSS('line-height', '16.8px');
                    }
                    expect(await horizontalGap(units, request)).toBe(16);
                    const value = await box(units.locator('.selected-value-container'));
                    const caret = await box(units.locator('.q-select__dropdown-icon'));
                    expect(
                        Math.abs(caret.y + caret.height / 2 - (value.y + value.height / 2))
                    ).toBeLessThanOrEqual(1);
                    expect(await horizontalGap(request, limit)).toBe(16);
                    expect(
                        await horizontalGap(
                            toggle.locator('.q-toggle__inner'),
                            toggle.locator('.q-toggle__label')
                        )
                    ).toBe(10);
                    const track = await box(toggle.locator('.q-toggle__track'));
                    expect(track.x).toBe((await box(toggle.locator('.q-toggle__inner'))).x);
                    const devicesBox = await box(form.locator('.gpu-devices-section'));
                    const memoryTitleBox = await box(memoryTitle);
                    expect(memoryTitleBox.y - devicesBox.y - devicesBox.height).toBe(40);
                    expect(
                        (await box(units.locator('.q-field__label'))).y -
                            memoryTitleBox.y -
                            memoryTitleBox.height
                    ).toBe(16);

                    const sharing = form.locator('[aid=gpu-sharing-mode]');
                    const heading = sharing.getByText('Set how workloads share the GPU');
                    const timeSlicing = sharing.getByRole('radio', { name: /Time-slicing/ });
                    const sm = sharing.getByRole('radio', { name: /SM sharing/ });
                    await expect(timeSlicing).toBeChecked();
                    await expect(sm).not.toBeChecked();
                    // The gap starts at the trailing help button of the first option.
                    expect(await horizontalGap(sharingHelpButton(sharing, 'Time-slicing'), sm)).toBe(16);
                    const titleBox = await box(heading);
                    const timeBox = await box(timeSlicing);
                    expect(timeBox.y - titleBox.y - titleBox.height).toBe(16);
                    await expectSharingHelp(page);
                    // Verify that the glyph follows the shared icon foreground even in a different theme.
                    await sharing.evaluate((el) => el.style.setProperty('--icon-default', 'rebeccapurple'));
                    for (const option of ['Time-slicing', 'SM sharing'] as const) {
                        const help = sharingHelpButton(sharing, option);
                        const rect = await box(help);
                        expect([rect.width, rect.height]).toEqual([32, 32]);
                        await expect(help.locator('.ph-bold.ph-question')).toHaveCSS('font-size', '20px');
                        await expect(help.locator('.ph-bold.ph-question')).toHaveCSS(
                            'color',
                            'rgb(102, 51, 153)'
                        );
                    }
                    await sm.click();
                    await expect(sm).toBeChecked();
                    await expect(timeSlicing).not.toBeChecked();
                    await toggle.click();
                    await expect(memory).toBeHidden();
                    await expect(sm).toBeChecked();
                    await devices.fill('0');
                    await devices.press('Tab');
                    await expect(sharing).toBeHidden();
                }
            );
        }
    );
}
