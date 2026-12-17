/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { open } from 'node:fs/promises';
import { pipeline } from 'node:stream/promises';
import { createGunzip } from 'node:zlib';
import { extract } from 'tar-stream';

export interface TarEntry {
    path: string;
    size: number;
}

export async function getTarEntries(tarFilePath: string): Promise<TarEntry[]> {
    const entries: TarEntry[] = [];

    const archive = extract();
    archive.on('entry', (header, stream, next) => {
        entries.push({ path: header.name, size: header.size ?? 0 });
        stream.on('error', (error) => archive.destroy(error));
        stream.on('end', next);
        stream.resume();
    });

    const file = await open(tarFilePath, 'r');
    try {
        const signature = Buffer.alloc(2);
        await file.read(signature, 0, signature.length, 0);
        const input = file.createReadStream({ start: 0 });
        if (signature[0] === 0x1f && signature[1] === 0x8b) {
            await pipeline(input, createGunzip(), archive);
        } else {
            await pipeline(input, archive);
        }
    } finally {
        await file.close();
    }

    return entries;
}
