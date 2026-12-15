/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { randomUUID } from 'node:crypto';
import { expect } from '@playwright/test';
import { tags } from '../../../../../../../modules/helpers/config/tags';
import {
    captureBlockedWorkloadSubmission,
    mockPoolInventory,
    openTrainingGallery,
    selectCard,
    selectGpuModel,
    setDevices,
    waitForGpuForm
} from './gpuSelection.fixture';
import { figma, gpuParityTags, gpuParityViewports, test } from './gpuSelection.parity';

const configurations = [
    { framework: 'PyTorch', role: 'Workers only' },
    { framework: 'PyTorch', role: 'Workers & master' },
    { framework: 'TensorFlow', role: 'Workers only' },
    { framework: 'TensorFlow', role: 'Workers & master' },
    { framework: 'XG Boost', role: 'Workers & master' },
    { framework: 'MPI', role: 'Workers & master' },
    { framework: 'JAX', role: 'Workers only' }
] as const;

for (const viewport of gpuParityViewports) {
    test.describe(
        `GPU selection across distributed Training frameworks, tags: ${tags.tool.ui} ${tags.resource.workloads} ${tags.teamTitle(tags.teams.runaiPlatform)} [${viewport.width}×${viewport.height}]`,
        gpuParityTags,
        () => {
            test.use({ viewport, serviceWorkers: 'block' });
            for (const { framework, role } of configurations) {
                test(
                    `${framework} / ${role} submits only the GPU settings chosen for each role`,
                    figma('trainingWorker'),
                    async ({ signedInPage: page, gpuProject }, info) => {
                        const pool = {
                            id: '101',
                            name: 'training-roles',
                            gpuTypes: [
                                { type: 'A100', totalDevices: 4 },
                                { type: 'H100', totalDevices: 4 }
                            ]
                        };
                        await mockPoolInventory(page, [pool], [pool.name]);
                        const endpoint = '/api/v1/workloads/distributed';
                        await page.route(
                            (url) => url.pathname === endpoint,
                            (route) =>
                                route.request().method() === 'POST'
                                    ? route.abort('blockedbyclient')
                                    : route.fallback()
                        );

                        await openTrainingGallery(page, gpuProject, true);
                        await selectCard(page.locator('[aid=template-section-v2]'));
                        await page.locator('[aid=dist-framework-select]').click();
                        const option = page.getByRole('option', { name: framework, exact: true });
                        await expect(option).toBeVisible();
                        test.skip(
                            (await option.getAttribute('aria-disabled')) === 'true',
                            framework + ' operator is unavailable'
                        );
                        await option.click();
                        if (framework === 'PyTorch' || framework === 'TensorFlow') {
                            await page.getByRole('radio', { name: role, exact: true }).click();
                        } else {
                            await expect(
                                page.getByRole('radio', { name: 'Workers only', exact: true })
                            ).toHaveCount(0);
                        }
                        await page
                            .locator('[aid=training-name-section] input')
                            .fill('gpu-role-' + randomUUID().slice(0, 8));
                        await page.locator('[aid=create-training-continue-btn]').click();
                        await waitForGpuForm(page);

                        const image = 'registry.k8s.io/pause:3.10';
                        await page.getByRole('textbox', { name: 'Image URL' }).fill(image);
                        await selectGpuModel(page, 'A100');
                        await setDevices(page, 1);
                        await page.getByRole('radio', { name: /SM sharing/ }).click();
                        await page.getByRole('button', { name: 'Continue', exact: true }).click();
                        if (role === 'Workers & master') {
                            const master = page.locator('.distributed-hybrid-master');
                            await expect(master).toBeVisible();
                            await master.getByRole('textbox', { name: 'Image URL' }).fill(image);
                            if (framework === 'MPI') {
                                await expect(master.locator('[aid=gpu-model-select]')).toHaveCount(0);
                                await expect(master.locator('[aid=gpu-sharing-mode]')).toHaveCount(0);
                                await expect(
                                    master.getByRole('spinbutton', { name: 'GPU devices' })
                                ).toHaveCount(0);
                            } else {
                                await waitForGpuForm(page);
                                await selectGpuModel(page, 'H100');
                                await setDevices(page, 2);
                                await page.getByRole('radio', { name: /Time-slicing/ }).click();
                            }
                            await master.getByRole('button', { name: 'Continue', exact: true }).click();
                        }
                        await expect(page.locator('.distributed-hybrid-setup')).toBeVisible();
                        await page.getByRole('button', { name: 'Back', exact: true }).click();
                        await expect(
                            page.locator(
                                role === 'Workers & master'
                                    ? '.distributed-hybrid-master'
                                    : '.distributed-hybrid-worker'
                            )
                        ).toBeVisible();
                        await page.getByRole('button', { name: 'Continue', exact: true }).click();
                        const request = await captureBlockedWorkloadSubmission(
                            page,
                            endpoint,
                            page.getByRole('button', { name: /^Create training$/i })
                        );
                        const { spec, masterSpec } = request.postDataJSON();
                        expect(spec.gpuType).toBe('A100');
                        expect(spec.compute).toMatchObject({
                            gpuDevicesRequest: 1,
                            gpuComputeMode: 'sm-sharing'
                        });
                        if (role === 'Workers only') {
                            expect(masterSpec).toBeUndefined();
                        } else if (framework === 'MPI') {
                            expect(masterSpec.gpuType).toBeUndefined();
                            expect(masterSpec.compute?.gpuDevicesRequest).toBeUndefined();
                            expect(masterSpec.compute?.gpuComputeMode).toBeUndefined();
                        } else {
                            expect(masterSpec.gpuType).toBe('H100');
                            expect(masterSpec.compute.gpuDevicesRequest).toBe(2);
                            expect(masterSpec.compute.gpuComputeMode ?? 'time-slicing').toBe('time-slicing');
                        }
                        await info.attach('Training GPU fields', {
                            contentType: 'application/json',
                            body: JSON.stringify({
                                framework,
                                role,
                                viewport,
                                worker: { gpuType: spec.gpuType, compute: spec.compute },
                                master: masterSpec && {
                                    gpuType: masterSpec.gpuType,
                                    compute: masterSpec.compute
                                }
                            })
                        });
                    }
                );
            }
        }
    );
}
