/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { tags } from '../../../../../../../modules/helpers/config/tags';
import { readFileSync } from 'node:fs';
import { test as base } from './gpuSelection.fixture';

type Frame = keyof typeof import('./gpuSelection.design.json').frames;
type DesignManifest = {
    frames: Record<Frame, { nodeId: string; name?: string; source?: string }>;
    sources?: Record<string, object>;
};
const reference =
    process.env.GPU_PARITY_DESIGN_MANIFEST ?? new URL('./gpuSelection.design.json', import.meta.url);
const design: DesignManifest = JSON.parse(readFileSync(reference, 'utf8'));

export function figma(...frames: Frame[]): { annotation: { type: string; description: Frame }[] } {
    return { annotation: frames.map((frame) => ({ type: 'figma', description: frame })) };
}

export const test = base.extend<{ gpuParityEvidence: void }>({
    gpuParityEvidence: [
        async ({ page }, use, info): Promise<void> => {
            // The initial entry script identifies the deployed frontend even if navigation fails later.
            let bundle: string | undefined;
            page.on('response', (response) => {
                const path = new URL(response.url()).pathname;
                if (!bundle && /\/assets\/index-[^/]+\.js$/.test(path)) bundle = path;
            });
            await use();
            if (info.status === info.expectedStatus) return;

            const entry = await page
                .locator('script[type="module"][src*="/assets/index-"]')
                .first()
                .getAttribute('src', { timeout: 1000 })
                .catch(() => null);
            const frames = info.annotations
                .filter((item) => item.type === 'figma')
                .map((item) => {
                    const frame = design.frames[item.description as Frame];
                    if (!frame) return item.description;
                    return {
                        key: item.description,
                        ...frame,
                        source: frame.source && design.sources?.[frame.source]
                    };
                });
            await info.attach('GPU parity failure', {
                contentType: 'application/json',
                body: Buffer.from(
                    JSON.stringify(
                        {
                            case: info.title,
                            route: new URL(page.url()).pathname,
                            viewport: page.viewportSize(),
                            build: entry ?? bundle ?? 'Frontend entry script was not observed',
                            frames,
                            errors: info.errors.map((error) => error.message ?? error.value)
                        },
                        null,
                        2
                    )
                )
            });
        },
        { auto: true }
    ]
});

export const gpuParityViewports = [
    { width: 1440, height: 1040 },
    { width: 1280, height: 720 }
];
export const gpuParityTags = { tag: [tags.services.frontend, tags.runOn.parallelCI] };
