/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { mockPoolInventory } from './gpuSelection.fixture';

const model = 'bigcode/starcoder2-7b';
export const modelWithoutSizing = 'meta/llama-3.1-8b-instruct';
const sizing = '/api/v1/catalog/right-sizing/recommendation';

export async function mockModels(page: Page, { mixedCapacities = false } = {}): Promise<void> {
    const variants = [{ capacity: 80, count: 1 }, ...(mixedCapacities ? [{ capacity: 40, count: 2 }] : [])];
    const pools = variants.map(({ capacity }, index) => ({
        id: String(101 + index),
        name: 'h100-' + capacity,
        gpuTypes: [{ type: 'H100', gpuMemoryBytes: capacity * 1e9, totalDevices: 8, maxDevicesPerNode: 8 }]
    }));
    await mockPoolInventory(
        page,
        pools,
        pools.map((pool) => pool.name)
    );
    await page.route('**/api/v1/workloads/nim/catalog*', (route) =>
        route.fulfill({
            json: {
                resources: [model, modelWithoutSizing].map((resourceId) => ({ resourceId })),
                isStaticData: true
            }
        })
    );
    await page.route('**' + sizing, (route) => {
        const request = route.request().postDataJSON();
        const results = variants.map(({ capacity, count }) => ({
            gpuType: 'H100',
            gpuMemoryCapacityBytes: capacity * 1e9,
            ...(request.image === 'nvcr.io/nim/' + model
                ? {
                      status: 'recommended',
                      recommendation: {
                          allocationType: 'gpu_count',
                          gpuCount: count,
                          gpuMemoryPerDeviceBytes: capacity * 1e9
                      }
                  }
                : { status: 'no_recommendation' })
        }));
        return route.fulfill({ json: { ...request, results } });
    });
}

export async function mockAssets(page: Page): Promise<void> {
    const specs = {
        'cpu-only': { gpuDevicesRequest: 0, cpuCoreRequest: 0.1, cpuMemoryRequest: '100M' },
        'any-type': { gpuDevicesRequest: 2 },
        'half-gpu': { gpuDevicesRequest: 1, gpuRequestType: 'portion', gpuPortionRequest: 0.5 },
        'specific-type': {
            gpuType: 'H100',
            gpuDevicesRequest: 2,
            cpuCoreRequest: 4,
            cpuMemoryRequest: '16G'
        },
        'gpu-memory': {
            gpuType: 'H100',
            gpuDevicesRequest: 1,
            gpuRequestType: 'memory',
            gpuMemoryRequest: '500M'
        }
    };
    const entries = Object.entries(specs).map(([name, spec]) => ({
        meta: { name, kind: 'compute', id: randomUUID() },
        spec,
        compliance: { compliance: true }
    }));
    await page.route(/\/api\/v1\/asset\/compute(?:\?.*)?$/, (route) =>
        route.fulfill({ json: { entries, total: entries.length } })
    );
}

export async function pickModel(page: Page, name = model): Promise<void> {
    await page.locator('.nim-model-selector-input').getByRole('combobox').click();
    const [response] = await Promise.all([
        page.waitForResponse(
            (r) =>
                new URL(r.url()).pathname === sizing &&
                r.request().method() === 'POST' &&
                r.request().postDataJSON().image === 'nvcr.io/nim/' + name
        ),
        page.getByRole('option').filter({ hasText: name }).first().click()
    ]);
    expect(response.status()).toBe(200);
    await expect(page.locator('[aid=hybrid-compute-resource-section]')).toBeVisible();
}

export async function openDrawer(page: Page): Promise<void> {
    await page
        .locator('[aid=hybrid-compute-resource-section]')
        .locator('[aid=load-existing-templates]')
        .click();
    await expect(page.locator('.workload-creation-drawer')).toBeVisible();
}
