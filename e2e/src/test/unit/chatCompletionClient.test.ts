/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { tags } from '../../modules/helpers/config/tags';
import {
    buildChatCompletionPayloads,
    parseChatCompletionResponses
} from '../../modules/helpers/utils/chatCompletionClient';

function responseLine(usage: unknown): string {
    return `RESPONSE ${JSON.stringify({ id: 'x', usage })}`;
}

const goodUsage = { prompt_tokens: 12, completion_tokens: 5, prompt_tokens_details: { cached_tokens: 4 } };

test.describe(`Chat completion client, tags: ${tags.teams.viper}`, () => {
    test.describe('buildChatCompletionPayloads', () => {
        test('builds one single-choice body per prompt', () => {
            const payloads = buildChatCompletionPayloads(
                'm',
                ['a "quoted" prompt\nwith a newline', 'second'],
                50
            );

            expect(payloads).toHaveLength(2);
            const first = JSON.parse(Buffer.from(payloads[0], 'base64').toString());
            expect(first).toEqual({
                model: 'm',
                messages: [{ role: 'user', content: 'a "quoted" prompt\nwith a newline' }],
                max_tokens: 50,
                n: 1
            });
        });
    });

    test.describe('parseChatCompletionResponses', () => {
        test('reads usage from the RESPONSE lines in order, ignoring other log lines', () => {
            const logs = [
                'some curl noise',
                responseLine(goodUsage),
                responseLine({ ...goodUsage, prompt_tokens: 20 }),
                ''
            ].join('\n');

            expect(parseChatCompletionResponses(logs, 2)).toEqual([
                { promptTokens: 12, completionTokens: 5, cachedTokens: 4 },
                { promptTokens: 20, completionTokens: 5, cachedTokens: 4 }
            ]);
        });

        test('requires exactly one response per prompt', () => {
            expect(() => parseChatCompletionResponses(responseLine(goodUsage), 2)).toThrow(
                'expected 2 responses in the client job logs, found 1'
            );
            expect(() =>
                parseChatCompletionResponses([responseLine(goodUsage), responseLine(goodUsage)].join('\n'), 1)
            ).toThrow('expected 1 responses in the client job logs, found 2');
        });

        test('rejects missing usage', () => {
            expect(() => parseChatCompletionResponses(responseLine(undefined), 1)).toThrow(
                'response 0 has no usage prompt_tokens'
            );
        });

        test('names the vLLM flag when cached_tokens is missing or null', () => {
            const withoutDetails = { prompt_tokens: 1, completion_tokens: 1 };
            expect(() => parseChatCompletionResponses(responseLine(withoutDetails), 1)).toThrow(
                '--enable-prompt-tokens-details'
            );
            expect(() =>
                parseChatCompletionResponses(
                    responseLine({ ...withoutDetails, prompt_tokens_details: { cached_tokens: null } }),
                    1
                )
            ).toThrow('--enable-prompt-tokens-details');
        });

        test('rejects negative, fractional and non-numeric counts', () => {
            for (const bad of [-1, 1.5, '7', true]) {
                expect(() =>
                    parseChatCompletionResponses(responseLine({ ...goodUsage, completion_tokens: bad }), 1)
                ).toThrow('expected a nonnegative integer');
            }
        });

        test('does not echo the response body in errors', () => {
            const logs = 'RESPONSE {"usage": "Bearer secret-token"';
            expect(() => parseChatCompletionResponses(logs, 1)).toThrow('response 0 is not valid JSON');
            expect(() => parseChatCompletionResponses(logs, 1)).not.toThrow(/secret-token/);
        });

        test('does not echo an invalid usage value in errors', () => {
            const logs = responseLine({ ...goodUsage, completion_tokens: 'Bearer secret-token' });
            expect(() => parseChatCompletionResponses(logs, 1)).toThrow(
                'response 0 reports an invalid usage'
            );
            expect(() => parseChatCompletionResponses(logs, 1)).not.toThrow(/secret-token/);
        });
    });
});
