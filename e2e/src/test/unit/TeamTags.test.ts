/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { cleanTestTitle, parseAllureTeam, parseTeamTags, tags } from '../../modules/helpers/config/tags';

test.describe('E2E team ownership', () => {
    test('preserves original team selectors', () => {
        expect(tags.teams.viper).toBe('@viper');
        expect(tags.teams.phoenix).toBe('@phoenix');
        expect(parseAllureTeam({ labels: [{ name: 'tag', value: 'viper,' }] }).team).toBe('runai-platform');
    });

    for (const [team, legacy] of [[tags.teams.runaiPlatform, '@viper'], [tags.teams.infra, '@phoenix']]) {
        test(`${team} keeps a separate legacy selector`, () => {
            expect(tags.teamTags(team)).toEqual([team, legacy]);
            expect(tags.teamTitle(team)).toBe(`${team} ${legacy}`);
            expect(parseTeamTags(tags.teamTitle(team))).toEqual({ team: team.slice(1), tags: [] });
        });
    }

    for (const [tag, team] of [
        ['viper', 'runai-platform'],
        ['suricata', 'runai-platform'],
        ['runai-platform', 'runai-platform'],
        ['phoenix', 'infra'],
        ['griffin', 'infra'],
        ['sphinx', 'infra'],
        ['infra', 'infra'],
        ['pegasus', 'pegasus'],
        ['loong', 'loong'],
        ['scheduler', 'scheduler']
    ]) {
        test(`resolves ${tag} from Allure labels and describe titles`, () => {
            expect(parseTeamTags('', [tag]).team).toBe(team);
            expect(parseTeamTags('', [`@${tag}`]).team).toBe(team);
            expect(parseTeamTags(`suite tags:@${tag}`).team).toBe(team);
        });
    }

    test('retains Playwright tags declared only in metadata', () => {
        expect(parseTeamTags('submit', ['@viper', '@workloads', '@basic-ci,'])).toEqual({
            team: 'runai-platform',
            tags: ['workloads', 'basic-ci']
        });
    });

    test('merges Allure metadata and title tags without duplicates or team aliases', () => {
        const labels = [
            { name: 'tag', value: 'phoenix,' },
            { name: 'tag', value: 'workloads' },
            { name: 'tag', value: '@workloads,' },
            { name: 'tag', value: 'api,' },
            { name: 'subSuite', value: 'check @infra @api @legacy-sphinx' }
        ];
        expect(parseAllureTeam({ labels })).toEqual({
            team: 'infra',
            tags: ['workloads', 'api', 'legacy-sphinx']
        });
    });

    test('reads historical Mocha results without labels', () => {
        expect(parseAllureTeam({ fullName: 'submit @suricata @api' })).toEqual({
            team: 'runai-platform', tags: ['api']
        });
    });

    test('deduplicates mixed ownership tags across Playwright results and reports', () => {
        const labels = [
            { name: 'tag', value: 'phoenix' },
            { name: 'tag', value: 'infra' },
            { name: 'subSuite', value: 'tenant @infra @phoenix @legacy-sphinx' },
            { name: 'titlePath', value: 'tenant @infra @phoenix @legacy-sphinx > check' }
        ];
        expect(parseAllureTeam({ labels })).toEqual({ team: 'infra', tags: ['legacy-sphinx'] });
        expect(parseAllureTeam({ labels: labels.slice(2) }).team).toBe('infra');
    });

    test('distinguishes cohorts and services from ownership', () => {
        const title = 'check @legacy-sphinx @workloads @infra-extra';
        expect(parseTeamTags(title)).toEqual({ team: undefined, tags: ['legacy-sphinx', 'workloads', 'infra-extra'] });
        expect(parseTeamTags(title, ['infra', 'phoenix']).team).toBe('infra');
        expect(cleanTestTitle('check @runai-platform @viper')).toBe('check');
    });
});
