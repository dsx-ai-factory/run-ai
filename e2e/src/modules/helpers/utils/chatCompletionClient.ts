/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

/** Token usage vLLM reports in one chat completion response. */
export interface ChatCompletionUsage {
    promptTokens: number;
    completionTokens: number;
    cachedTokens: number;
}

/**
 * Sends the payloads one after another, so that a later request can reuse the prefix cache of an earlier one.
 * The URL and the base64 encoded payloads arrive as arguments, which keeps prompts out of the shell.
 */
export const SEQUENTIAL_CHAT_COMPLETIONS_SCRIPT = `set -euo pipefail
url=$1
shift

for payload in "$@"; do
    status=0
    response=$(printf '%s' "$payload" | base64 -d |
        curl -sS --fail-with-body --connect-timeout 5 --max-time 20 \\
            -H 'Content-Type: application/json' --data-binary @- "$url" |
        tr -d '\\r\\n') || status=$?
    if [ "$status" -ne 0 ]; then
        printf 'REQUEST FAILED with exit code %s: %s\\n' "$status" "$response" >&2
        exit "$status"
    fi
    printf 'RESPONSE %s\\n' "$response"
done
`;

/** Builds one single-choice request body per prompt, base64 encoded. */
export function buildChatCompletionPayloads(model: string, prompts: string[], maxTokens: number): string[] {
    return prompts.map((prompt) =>
        Buffer.from(
            JSON.stringify({
                model,
                messages: [{ role: 'user', content: prompt }],
                max_tokens: maxTokens,
                n: 1
            })
        ).toString('base64')
    );
}

function readCount(value: unknown, field: string, index: number, hint = ''): number {
    if (value === undefined || value === null) {
        throw new Error(`response ${index} has no usage ${field}${hint}`);
    }
    if (typeof value !== 'number' || !Number.isInteger(value) || value < 0) {
        // The value is left out on purpose: it comes from the server response and must not reach the logs.
        throw new Error(
            `response ${index} reports an invalid usage ${field}, expected a nonnegative integer`
        );
    }
    return value;
}

/**
 * Reads the usage of each response from the client job logs. The logs must hold exactly one `RESPONSE ` line
 * per prompt, in the order the prompts were sent. Errors name the response index only, never the response body.
 */
export function parseChatCompletionResponses(logs: string, expectedCount: number): ChatCompletionUsage[] {
    const lines = logs.split('\n').filter((line) => line.startsWith('RESPONSE '));
    if (lines.length !== expectedCount) {
        throw new Error(`expected ${expectedCount} responses in the client job logs, found ${lines.length}`);
    }
    return lines.map((line, index) => {
        let usage: Record<string, unknown> | undefined;
        try {
            usage = JSON.parse(line.slice('RESPONSE '.length)).usage;
        } catch {
            throw new Error(`response ${index} is not valid JSON`);
        }
        const details = usage?.prompt_tokens_details as Record<string, unknown> | null | undefined;
        return {
            promptTokens: readCount(usage?.prompt_tokens, 'prompt_tokens', index),
            completionTokens: readCount(usage?.completion_tokens, 'completion_tokens', index),
            cachedTokens: readCount(
                details?.cached_tokens,
                'cached_tokens',
                index,
                '; start vLLM with --enable-prompt-tokens-details so that it reports it'
            )
        };
    });
}
