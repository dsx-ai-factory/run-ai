/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { includeIgnoreFile } from '@eslint/compat';
import { FlatCompat } from '@eslint/eslintrc';
import js from '@eslint/js';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const { ignorePatterns, ...legacyConfig } = JSON.parse(
    readFileSync(new URL('.eslintrc.json', import.meta.url), 'utf8')
);
const compat = new FlatCompat({
    baseDirectory: import.meta.dirname,
    recommendedConfig: {
        rules: {
            ...js.configs.recommended.rules,
            // Keep the existing lint policy while updating the lint engine.
            'no-constant-binary-expression': 'off',
            'no-empty-static-block': 'off',
            'no-new-native-nonconstructor': 'off',
            'no-unassigned-vars': 'off',
            'no-unused-private-class-members': 'off',
            'no-useless-assignment': 'off',
            'preserve-caught-error': 'off',
            'no-constant-condition': ['error', { checkLoops: 'all' }],
            'no-shadow-restricted-names': ['error', { reportGlobalThis: false }],
            'no-extra-semi': 'error',
            'no-inner-declarations': ['error', 'functions', { blockScopedFunctions: 'disallow' }],
            'no-mixed-spaces-and-tabs': 'error',
            'no-new-symbol': 'error'
        }
    }
});

export default [
    includeIgnoreFile(fileURLToPath(new URL('.eslintignore', import.meta.url))),
    { ignores: ignorePatterns },
    ...compat.config(legacyConfig).map((config) => ({ ...config, files: ['**/*.ts'] }))
];
