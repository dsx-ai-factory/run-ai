/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { cleanTestTitle, parseTeamTags, tags } from '../../modules/helpers/config/tags';

test.describe('E2E team ownership', () => {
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

    test('distinguishes cohorts and services from ownership', () => {
        const title = 'check @legacy-sphinx @workloads @infra-extra';
        expect(parseTeamTags(title)).toEqual({ team: undefined, tags: ['legacy-sphinx', 'workloads', 'infra-extra'] });
        expect(parseTeamTags(title, ['infra', 'phoenix']).team).toBe('infra');
        expect(cleanTestTitle('check @runai-platform @viper')).toBe('check');
    });
});
