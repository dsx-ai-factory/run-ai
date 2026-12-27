/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);

export async function getGitBranch(cwd = process.cwd()): Promise<string | null> {
    const { stdout } = await execFileAsync('git', ['branch', '--show-current'], { cwd });
    return stdout.trim() || null;
}
