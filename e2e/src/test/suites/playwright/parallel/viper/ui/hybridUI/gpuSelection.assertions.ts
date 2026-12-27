/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Locator, type Page } from '@playwright/test';
import type { WorkspaceSpecSpecAllOfCompute } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/workspaceSpecSpecAllOfCompute';
import { mockGpuMemoryLimit, mockPoolInventory, selectGpuModel, setDevices } from './gpuSelection.fixture';

export async function expectPolicyTooltip(page: Page, control: Locator): Promise<void> {
    const message = /^This can't be modified based on the policy your administrator set\.$/;
    await expect(control).toBeDisabled();
    // Disabled controls delegate pointer events to their tooltip wrapper.
    await control.hover({ force: true });
    await expect(page.getByRole('tooltip', { name: message })).toBeVisible();
    await page.mouse.move(0, 0);
    await expect(page.getByRole('tooltip', { name: message })).toBeHidden();
}

async function expectUnderline(field: Locator, labelToRule: number, focused = false): Promise<void> {
    await expect
        .poll(() =>
            field.evaluate((el, active) => {
                const control = el.querySelector('.q-field__control')!;
                const label = el.querySelector('.q-field__label')!;
                const style = getComputedStyle(control, active ? '::after' : '::before');
                return {
                    bottom: Math.round(
                        control.getBoundingClientRect().bottom -
                            parseFloat(style.bottom) -
                            label.getBoundingClientRect().top
                    ),
                    color: active ? style.backgroundColor : style.borderBottomColor,
                    width: active ? style.height : style.borderBottomWidth
                };
            }, focused)
        )
        .toEqual({
            bottom: labelToRule,
            color: focused ? 'rgb(101, 168, 0)' : 'rgb(189, 189, 189)',
            width: focused ? '2px' : '1px'
        });
}

export async function expectFractionalResourceLayout(page: Page): Promise<void> {
    const form = page.locator('[aid=hybrid-compute-resource-section]').first();
    const memory = form.locator('.gpu-memory-section');
    const modelLabel = form.locator('.gpu-model-select .q-field__label');
    const units = memory
        .locator('.q-field')
        .filter({ has: page.getByRole('combobox', { name: 'GPU memory' }) });
    const request = memory
        .locator('.q-field')
        .filter({ has: page.getByRole('spinbutton', { name: 'Request', exact: true }) });
    const memoryTitle = memory.getByText('Set the memory fractions for each device', { exact: true });
    const sharingTitle = form.getByText('Set how workloads share the GPU', { exact: true });
    const toggle = form.locator('[aid=gpu-fraction-toggle]');
    await expect(sharingTitle).toBeVisible();
    await expect(units).toHaveCSS('width', '120px');
    await expect(request).toHaveCSS('width', '120px');
    const origin = await modelLabel.evaluate((el) => el.getBoundingClientRect().top);
    for (const [element, expectedTop, label] of [
        [memoryTitle, 207, 'memory title'],
        [units.locator('.q-field__label'), 244, 'GPU memory label'],
        [request.locator('.q-field__label'), 244, 'Request label'],
        [sharingTitle, 361, 'sharing title']
    ] as const) {
        const top = (await element.evaluate((el) => el.getBoundingClientRect().top)) - origin;
        expect(
            Math.abs(top - expectedTop),
            `${label} starts ${top}px below the GPU type label; expected ${expectedTop}px`
        ).toBeLessThanOrEqual(1);
    }
    const unitsLeft = await units.evaluate((el) => el.getBoundingClientRect().left);
    const requestLeft = await request.evaluate((el) => el.getBoundingClientRect().left);
    expect(requestLeft - unitsLeft).toBe(136);
    const toggleInnerRight = await toggle
        .locator('.q-toggle__inner')
        .evaluate((el) => el.getBoundingClientRect().right);
    const toggleLabelLeft = await toggle
        .locator('.q-toggle__label')
        .evaluate((el) => el.getBoundingClientRect().left);
    expect(toggleLabelLeft - toggleInnerRight).toBe(10);
    await page.mouse.move(0, 0);
    await expect(units.locator('.selected-value-container')).toHaveCSS('line-height', '19.5px');
    await expect(request.getByRole('spinbutton')).toHaveCSS('line-height', '21px');
    await expectUnderline(form.locator('.gpu-model-select'), 51);
    await expectUnderline(form.locator('.gpu-devices-section .q-field'), 51);
    await expectUnderline(units, 51);
    await expectUnderline(request, 53);
    const limit = memory
        .locator('.q-field')
        .filter({ has: page.getByRole('spinbutton', { name: 'Limit', exact: true }) });
    if (await limit.isVisible()) await expectUnderline(limit, 53);
    await units.click();
    await expect(page.getByRole('option', { name: '% of device', exact: true })).toBeVisible();
    await expectUnderline(units, 51, true);
    await expect(units.locator('.q-field__label')).toHaveCSS('color', 'rgb(101, 168, 0)');
    await page.keyboard.press('Escape');
}

export function sharingHelpButton(group: Locator, mode: 'Time-slicing' | 'SM sharing'): Locator {
    const name =
        mode === 'Time-slicing'
            ? /^More information(?: about Time-slicing$|: Workloads take turns using the GPU\.)/
            : /^More information(?: about SM sharing$|: Workloads run (?:on|concurrently))/;
    return group.getByRole('button', { name });
}

export async function expectSharingHelp(page: Page): Promise<void> {
    const sharing = page.locator('[aid=gpu-sharing-mode]');
    const time = sharing.getByRole('radio', { name: /Time-slicing/ });
    await expect(time).toBeChecked();
    const tooltipWidth = 300;
    const viewport = page.viewportSize()!;
    // Inference 26688:476173. Prefer the edge that opens away from the neighboring option.
    for (const [name, edge, description] of [
        [
            'Time-slicing',
            'right',
            'Workloads take turns using the GPU. Strong isolation, but switching between workloads adds overhead and latency.'
        ],
        [
            'SM sharing',
            'left',
            'Workloads run on the GPU’s streaming multiprocessors (SMs) at the same time. Lower latency, but weaker isolation.'
        ]
    ] as const) {
        const radio = sharing.getByRole('radio', { name });
        const label = radio.getByText(name, { exact: true });
        await expect(label).toHaveCSS('font-family', /Roboto/);
        await expect(label).toHaveCSS('font-size', '14px');
        await expect(label).toHaveCSS('font-weight', '400');
        await expect(label).toHaveCSS('line-height', '21px');
        await expect(label).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
        const help = sharingHelpButton(sharing, name);
        await help.evaluate((el) => el.scrollIntoView({ block: 'center' }));
        await expect(help).toHaveCSS('width', '32px');
        await expect(help).toHaveCSS('height', '32px');
        await expect(help.locator('.ph-bold.ph-question')).toHaveCSS('font-size', '20px');
        const tooltip = page.getByRole('tooltip', { name: description, exact: true });
        await help.hover();
        await expect(tooltip).toBeVisible();
        await expect(tooltip).toHaveCSS('width', `${tooltipWidth}px`);
        await expect(tooltip).toHaveCSS('padding', '10px');
        await expect(tooltip).toHaveCSS('border-radius', '3px');
        await expect(tooltip).toHaveCSS('box-shadow', 'rgba(0, 0, 0, 0.15) -1px 0px 7px 0px');
        await expect(tooltip).toHaveCSS('color', 'rgba(0, 0, 0, 0.87)');
        await expect(tooltip).toHaveCSS('background-color', 'rgb(255, 255, 255)');
        await expect(tooltip).toHaveCSS('font-family', /Roboto/);
        await expect(tooltip).toHaveCSS('font-size', '12px');
        await expect(tooltip).toHaveCSS('line-height', '16.8px');
        const bounds = await help.evaluate((el) => {
            const { left, right, bottom } = el.getBoundingClientRect();
            return { left, right, bottom };
        });
        // Quasar flips horizontally if the preferred placement would clip the tooltip.
        const fits =
            edge === 'right' ? bounds.right >= tooltipWidth : bounds.left + tooltipWidth <= viewport.width;
        const opposite = edge === 'right' ? 'left' : 'right';
        const alignedEdge = fits ? edge : opposite;
        await expect
            .poll(() => tooltip.evaluate((el) => el.getBoundingClientRect().top))
            .toBeCloseTo(bounds.bottom + 5, 0);
        await expect
            .poll(() => tooltip.evaluate((el, side) => el.getBoundingClientRect()[side], alignedEdge))
            .toBeCloseTo(bounds[alignedEdge], 0);
        const popup = await tooltip.evaluate((el) => el.getBoundingClientRect().toJSON());
        expect(popup.left).toBeGreaterThanOrEqual(0);
        expect(popup.top).toBeGreaterThanOrEqual(0);
        expect(popup.right).toBeLessThanOrEqual(viewport.width);
        expect(popup.bottom).toBeLessThanOrEqual(viewport.height);
        await page.keyboard.press('Escape');
        await expect(tooltip).toBeHidden();
        await page.mouse.move(0, 0);
        await radio.focus();
        await page.keyboard.press('Tab');
        await expect(help).toBeFocused();
        await expect(tooltip).toBeVisible();
        await help.press('Escape');
        await expect(tooltip).toBeHidden();
        await expect(time).toBeChecked();
    }
}

export async function expectHelpActivationKeepsMode(page: Page): Promise<void> {
    const sharing = page.locator('[aid=gpu-sharing-mode]');
    for (const [selectedName, otherName] of [
        ['Time-slicing', 'SM sharing'],
        ['SM sharing', 'Time-slicing']
    ] as const) {
        const selected = sharing.getByRole('radio', { name: selectedName });
        const other = sharing.getByRole('radio', { name: otherName });
        await selected.press('Space');
        const help = sharingHelpButton(sharing, otherName);
        for (const action of ['click', 'Enter', 'Space']) {
            if (action === 'click') await help.click();
            else await help.press(action);
            await expect(selected).toBeChecked();
            await expect(other).not.toBeChecked();
        }
        await help.press('Escape');
    }
}

export async function expectWholeDeviceSmSubmission(
    page: Page,
    openForm: () => Promise<void>,
    submit: () => Promise<{ gpuType?: string; compute?: WorkspaceSpecSpecAllOfCompute | null }>
): Promise<void> {
    const gpuType = 'NVIDIA-A100-SXM4-80GB';
    const pool = { id: '101', name: 'a100-pool', gpuTypes: [{ type: gpuType, totalDevices: 8 }] };
    await mockPoolInventory(page, [pool], [pool.name]);
    await mockGpuMemoryLimit(page, true);
    await openForm();
    await selectGpuModel(page, gpuType);
    await setDevices(page, 1);
    const section = page.locator('[aid=hybrid-compute-resource-section]').first();
    const fraction = section.locator('[aid=gpu-fraction-toggle]');
    await fraction.click();
    await expect(fraction).toBeChecked();
    const memory = section.locator('.gpu-memory-section');
    const units = memory.getByRole('combobox', { name: 'GPU memory' });
    const request = memory.getByRole('spinbutton', { name: 'Request', exact: true });
    const limit = memory.getByRole('spinbutton', { name: 'Limit', exact: true });
    await units.click();
    await page.getByRole('option', { name: 'MB', exact: true }).click();
    await request.fill('512');
    await limit.fill('1024');
    await units.click();
    await page.getByRole('option', { name: '% of device', exact: true }).click();
    await request.fill('25');
    await limit.fill('75');
    const sm = section.getByRole('radio', { name: /SM sharing/ });
    await sm.click();
    await expect(request).toHaveValue('25');
    await expect(limit).toHaveValue('75');
    await expect(sm).toBeChecked();
    await fraction.click();
    await expect(fraction).not.toBeChecked();
    await expect(memory).toBeHidden();
    await expect(section.getByRole('spinbutton', { name: 'GPU devices' })).toHaveValue('1');
    await expect(section.locator('.gpu-model-select .selected-text')).toHaveText(gpuType);
    await expect(sm).toBeChecked();

    const spec = await submit();
    expect(spec.gpuType).toBe(gpuType);
    expect(spec.compute).toMatchObject({ gpuDevicesRequest: 1, gpuComputeMode: 'sm-sharing' });
    const compute = spec.compute!;
    expect(compute.gpuRequestType ?? null).toBeNull();
    expect(compute.gpuMemoryRequest ?? null).toBeNull();
    expect(compute.gpuMemoryLimit ?? null).toBeNull();
    // An absent fraction or a full portion of 1 represents a whole device.
    for (const field of [
        'gpuPortionRequest',
        'gpuPortionLimit',
        'gpuMemoryPortionRequest',
        'gpuMemoryPortionLimit'
    ] as const) {
        expect(
            compute[field] ?? 1,
            `${field} must be absent or full when GPU fractioning is turned off`
        ).toBe(1);
    }
}
