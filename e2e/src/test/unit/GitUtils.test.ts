/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { getGitBranch } from '../../modules/helpers/utils/GitUtils';

test.describe('Git branch lookup', () => {
    let directory: string;
    let repository: string;

    test.beforeEach(async () => {
        directory = await fs.mkdtemp(path.join(os.tmpdir(), 'git-branch-test-'));
        repository = path.join(directory, 'repository with spaces');
        execFileSync('git', ['init', '--initial-branch=fixture/main', repository]);
    });

    test.afterEach(async () => {
        await fs.rm(directory, { recursive: true, force: true });
    });

    test('finds the branch from a nested directory', async () => {
        const nested = path.join(repository, 'nested');
        await fs.mkdir(nested);
        expect(await getGitBranch(nested)).toBe('fixture/main');
    });

    test('supports a gitfile instead of a .git directory', async () => {
        const linked = path.join(directory, 'linked');
        await fs.mkdir(linked);
        await fs.writeFile(path.join(linked, '.git'), `gitdir: ${path.join(repository, '.git')}\n`);
        expect(await getGitBranch(linked)).toBe('fixture/main');
    });

    test('returns null for a detached HEAD so the caller can use GITHUB_HEAD_REF', async () => {
        await fs.writeFile(path.join(repository, '.git', 'HEAD'), `${'1'.repeat(40)}\n`);
        expect(await getGitBranch(repository)).toBeNull();
    });
});
