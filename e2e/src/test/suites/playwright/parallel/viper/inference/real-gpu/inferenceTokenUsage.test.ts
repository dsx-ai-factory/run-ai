/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect } from 'chai';
import {
    flowRootState,
    inferenceUtils,
    logger,
    metricUtils,
    objectGenerator,
    orgUnitUtils,
    tags,
    UtilsError,
    waitUtils,
    workloadsCrudUtils,
    workloadsUtilsV2
} from '../../../../../../../modules/helpers';
import { kubeCli } from '../../../../../../../modules/cli';
import { Project } from '../../../../../../../modules/api/apis/orgUnitApi';
import { isKnativeInstalled } from '../../../../../../../modules/helpers/utils/IsInstalledUtils';
import {
    shouldRunTests,
    supportedFrom,
    SupportedVersions
} from '../../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import { test } from '@playwright/test';
import { Phase } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { WorkloadMetricType } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/workloadMetricType';
import { ChatCompletionUsage } from '../../../../../../../modules/helpers/utils/chatCompletionClient';

interface TokenTotals {
    prompt: number;
    generation: number;
    cached: number;
}

interface TimeWindow {
    start: Date;
    end: Date;
}

interface ServingPod {
    uid: string;
    restarts: number;
}

// Same validated vLLM release as inferenceRealGpu.test.ts. Cached token counts need vLLM 0.16.0 or later.
const VLLM_IMAGE =
    'vllm/vllm-openai:v0.29.0@sha256:c2914767605584b6d8f45686b82de173ecc99e781897aa3d0a66dacd72c51ae1';
const VLLM_MODEL = 'Qwen/Qwen2.5-0.5B-Instruct';

// Prometheus scrapes vLLM and evaluates the recording rules every 30s by default, so the API can lag
// vLLM by up to two intervals.
const COLLECTION_INTERVAL_SECONDS = 30;
const IDLE_POLL_TIMEOUT_SECONDS = 5 * 60;
const POST_TRAFFIC_WAIT_SECONDS = 4 * COLLECTION_INTERVAL_SECONDS;
// Both range checks below need a long period, so a fast idle step must not shorten it.
const MIN_PERIOD_SECONDS = 200;
const API_POLL_TIMEOUT_SECONDS = 180;
const API_POLL_DELAY_SECONDS = 10;
// The API takes increase() over the period, which extrapolates the growth measured between the first
// and last sample inside it out to the period edges. With a flat counter at both edges that can only
// raise the result, by at most about two collection intervals' worth of the period.
const EDGE_INTERVALS = 2.2;

// Two cold prompts that share nothing, then three that reuse the second one's prefix. Each prefix is
// about 600 tokens, so the cold prompts are about the same size and about 60% of all prompt tokens
// are served from the cache. Only the openings differ, so the cold prompts share no long prefix (they can still
// share a short chat-template prefix, which only adds a few cached tokens).
const COLD_PREFIX_A = Array.from(
    { length: 40 },
    (_, i) => `Paragraph ${i}: the quick brown fox jumps over the lazy dog near the quiet river bank.`
).join(' ');
const COLD_PREFIX_B = Array.from(
    { length: 40 },
    (_, i) => `Chapter ${i}: seven sailors counted the silver lanterns along the harbor wall at dawn.`
).join(' ');
const PROMPTS = [
    `${COLD_PREFIX_A}\n\nSummarize the text above in one sentence.`,
    `${COLD_PREFIX_B}\n\nSummarize the text above in one sentence.`,
    `${COLD_PREFIX_B}\n\nHow many chapters does the text above have?`,
    `${COLD_PREFIX_B}\n\nWhat are the sailors counting in the text above?`,
    `${COLD_PREFIX_B}\n\nQuote the first words of the text above.`
];
const FIRST_CACHE_HIT_CANDIDATE = 2;

shouldRunTests(process.env.GPU_TYPE === 'real')(function () {
    test.describe(`real-gpu inference workload vllm token usage tests: ${tags.resource.inferenceWorkload} ${tags.resource.metrics} ${tags.tool.api} ${tags.teams.viper}`, function () {
        supportedFrom(SupportedVersions.V3_1)(function () {
            let project: Project;
            let workloadId: string;
            let workloadName: string;

            test.beforeAll(async function () {
                if (!(await isKnativeInstalled())) {
                    logger.warn('knative is not installed on the cluster, skipping test');
                    test.skip();
                }

                project = await orgUnitUtils.createProjectAndValidate({
                    name: objectGenerator.generateShortNameByPrefix('proj'),
                    clusterId: flowRootState.cluster.uuid,
                    resources: [{ gpu: { deserved: 1, limit: 1 } }]
                });
            });

            test.beforeEach(function () {
                workloadName = objectGenerator.generateNameByPrefix('wl');
                workloadsCrudUtils.accessToken = flowRootState.users.system_administrator.accessToken;
            });

            test.afterAll(async function () {
                if (project === undefined) {
                    return;
                }

                try {
                    await orgUnitUtils.deleteProjectAndNamespace(project.id, project.name);
                } catch (error) {
                    logger.error(
                        `Failed to delete project ${project.name} namespace ${project.status.namespace}; error: ${error}`
                    );
                }
            });

            test.afterEach(async function () {
                if (project === undefined) {
                    return;
                }

                try {
                    await workloadsUtilsV2.deleteWorkloadsByProjectId(project.id.toString(), 120);
                } catch (error) {
                    logger.error(
                        `Failed to delete workloads of project ${project.status.namespace}; error: ${error}`
                    );
                }
            });

            function sumUsage(usages: ChatCompletionUsage[]): TokenTotals {
                return {
                    prompt: usages.reduce((sum, usage) => sum + usage.promptTokens, 0),
                    generation: usages.reduce((sum, usage) => sum + usage.completionTokens, 0),
                    cached: usages.reduce((sum, usage) => sum + usage.cachedTokens, 0)
                };
            }

            function httpStatusOf(error: unknown): number | undefined {
                const candidate = error as { statusCode?: number; response?: { statusCode?: number } };
                return candidate?.statusCode ?? candidate?.response?.statusCode;
            }

            // The API client's error message holds the whole request, including the bearer token, so errors are
            // reported by operation and HTTP status only.
            async function fetchApiTotals(start: Date, end: Date): Promise<Partial<TokenTotals>> {
                let response: Awaited<ReturnType<typeof metricUtils.getWorkloadMetrics>>;
                try {
                    response = await metricUtils.getWorkloadMetrics(
                        workloadId,
                        [
                            WorkloadMetricType.VllmPromptTokensTotal,
                            WorkloadMetricType.VllmGenerationTokensTotal,
                            WorkloadMetricType.VllmCachedPromptTokensTotal
                        ],
                        start,
                        end
                    );
                } catch (error) {
                    const status = httpStatusOf(error);
                    throw Object.assign(
                        new Error(
                            `reading workload token metrics failed with ${status === undefined ? 'no HTTP status' : `HTTP status ${status}`}`
                        ),
                        { statusCode: status }
                    );
                }
                const valueOf = (type: WorkloadMetricType): number | undefined => {
                    const measurement = response.body.measurements.find((m) => m.type === String(type));
                    const value = measurement?.values?.[0]?.value;
                    return value === undefined ? undefined : parseFloat(value);
                };
                return {
                    prompt: valueOf(WorkloadMetricType.VllmPromptTokensTotal),
                    generation: valueOf(WorkloadMetricType.VllmGenerationTokensTotal),
                    cached: valueOf(WorkloadMetricType.VllmCachedPromptTokensTotal)
                };
            }

            // Polls the API until `isDone` accepts the totals. A timeout fails with the last totals. An error
            // that retrying cannot fix, such as a bad request or missing permissions, fails at once.
            async function pollApiTotals(
                description: string,
                timeoutSeconds: number,
                window: () => TimeWindow,
                isDone: (totals: Partial<TokenTotals>) => boolean
            ): Promise<{ totals: Partial<TokenTotals>; window: TimeWindow }> {
                let totals: Partial<TokenTotals> = {};
                let current: TimeWindow = window();
                try {
                    await waitUtils.waitForCondition(
                        async () => {
                            current = window();
                            try {
                                totals = await fetchApiTotals(current.start, current.end);
                            } catch (error) {
                                // No response, timeouts, rate limits and server errors clear up on their own.
                                const status = httpStatusOf(error);
                                if (
                                    status !== undefined &&
                                    status !== 408 &&
                                    status !== 429 &&
                                    status < 500
                                ) {
                                    throw error;
                                }
                                logger.warn(`${error}, retrying`);
                                return false;
                            }
                            return isDone(totals);
                        },
                        description,
                        true,
                        timeoutSeconds,
                        API_POLL_DELAY_SECONDS
                    );
                } catch (error) {
                    if (error instanceof UtilsError) {
                        throw new Error(
                            `${description}: not reached within ${timeoutSeconds}s, last totals ${JSON.stringify(totals)}`
                        );
                    }
                    throw error;
                }
                return { totals, window: current };
            }

            async function findServingPod(namespace: string): Promise<ServingPod> {
                const pods = (await kubeCli.listPodsByNamespaceAndPrefix(namespace, workloadName)).filter(
                    (pod) => pod.metadata.deletionTimestamp === undefined
                );
                expect(pods, `serving pods of ${workloadName}, expected exactly one`).to.have.length(1);
                return {
                    uid: pods[0].metadata.uid,
                    restarts: (pods[0].status?.containerStatuses ?? []).reduce(
                        (sum, container) => sum + container.restartCount,
                        0
                    )
                };
            }

            test('workload token totals match the usage vLLM reports for a controlled set of requests', async function () {
                test.setTimeout(30 * 60 * 1000);

                let namespace: string;
                let internalUrl: string;
                let servingPod: ServingPod;
                let idleWindow: TimeWindow;
                let usages: ChatCompletionUsage[];
                let expected: TokenTotals;
                let idleStart: Date;
                let period: TimeWindow;

                await test.step('Deploy vLLM', async function () {
                    const workloadSpec = {
                        image: VLLM_IMAGE,
                        // Without this flag vLLM leaves cached_tokens out of its responses.
                        args: `--model ${VLLM_MODEL} --enable-prompt-tokens-details`,
                        compute: { gpuDevicesRequest: 1 },
                        // One replica, so every request reaches the same pod.
                        autoscaling: { minReplicas: 1, maxReplicas: 1 },
                        servingPort: { container: 8000 }
                    };

                    [workloadId, workloadName] = await inferenceUtils.createInference(
                        workloadName,
                        workloadSpec,
                        String(project.id)
                    );
                    await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 6 * 60, 1);

                    const workloadDetails = await workloadsUtilsV2.getWorkloadByWorkloadId(workloadId);
                    internalUrl = inferenceUtils.getInternalUrlForInferenceWorkload(workloadDetails.body);
                    namespace = project.status.namespace;
                    servingPod = await findServingPod(namespace);
                });

                await test.step('Verify idle metrics', async function () {
                    // The workload has served nothing yet, so every total must be 0. Keep the window to prove
                    // that it stays 0 after the traffic.
                    idleStart = new Date();
                    // The API rejects a window shorter than one second with a 400.
                    await waitUtils.sleep(1000);
                    const idle = await pollApiTotals(
                        'idle token totals are collected as 0',
                        IDLE_POLL_TIMEOUT_SECONDS,
                        () => ({ start: idleStart, end: new Date() }),
                        (totals) => totals.prompt === 0 && totals.generation === 0 && totals.cached === 0
                    );
                    idleWindow = idle.window;
                });

                await test.step('Send sequential requests and confirm a cache hit', async function () {
                    usages = await inferenceUtils.sendChatCompletionsSequentially(
                        namespace,
                        internalUrl,
                        VLLM_MODEL,
                        PROMPTS
                    );
                    expected = sumUsage(usages);
                    logger.info(`usage per response: ${JSON.stringify(usages)}`);

                    // The cold prompts share no prefix. At least one prompt that reuses the second prefix must
                    // report cached tokens, or the test could not tell a cache-counting bug from none.
                    const cacheHits = usages
                        .slice(FIRST_CACHE_HIT_CANDIDATE)
                        .map((usage) => usage.cachedTokens);
                    expect(
                        cacheHits.some((cached) => cached > 0),
                        `at least one request that reuses a prefix reports cached tokens, got ${JSON.stringify(cacheHits)}`
                    ).to.equal(true);
                    expect(await findServingPod(namespace), 'serving pod during the traffic').to.deep.equal(
                        servingPod
                    );
                });

                await test.step('Wait for metrics collection', async function () {
                    logger.info(
                        `waiting ${POST_TRAFFIC_WAIT_SECONDS}s so that collections after the traffic reach the API`
                    );
                    await waitUtils.sleep(POST_TRAFFIC_WAIT_SECONDS * 1000);
                    const elapsedSeconds = (Date.now() - idleStart.getTime()) / 1000;
                    if (elapsedSeconds < MIN_PERIOD_SECONDS) {
                        await waitUtils.sleep((MIN_PERIOD_SECONDS - elapsedSeconds) * 1000);
                    }
                    // The traffic window starts with the idle window. Nothing was served in it, so the totals
                    // of the whole window are the totals of the traffic.
                    period = { start: idleStart, end: new Date() };
                });

                await test.step('Compare expected and reported token totals', async function () {
                    const periodSeconds = Math.floor((period.end.getTime() - period.start.getTime()) / 1000);
                    const extrapolationSeconds = EDGE_INTERVALS * COLLECTION_INTERVAL_SECONDS;
                    expect(
                        periodSeconds,
                        `period must be longer than the ${extrapolationSeconds}s the API can extrapolate`
                    ).to.be.greaterThan(extrapolationSeconds);
                    const upperBoundFactor = periodSeconds / (periodSeconds - extrapolationSeconds);

                    // The allowed range must reject both ways of getting the cached count wrong: adding the
                    // cached tokens to the prompt total, and returning the whole prompt total as cached.
                    expect(
                        expected.prompt + expected.cached,
                        `fixture cannot detect cached tokens added to the prompt total, upper bound ${expected.prompt * upperBoundFactor}`
                    ).to.be.greaterThan(expected.prompt * upperBoundFactor);
                    expect(
                        expected.prompt,
                        `fixture cannot detect the prompt total returned as cached, upper bound ${expected.cached * upperBoundFactor}`
                    ).to.be.greaterThan(expected.cached * upperBoundFactor);

                    // The metrics can take longer than the wait above to arrive, so poll until they reach the
                    // expected values. The end time is fixed, so late data cannot push the values above the range.
                    const polled = await pollApiTotals(
                        `workload token totals reach the expected ${JSON.stringify(expected)}`,
                        API_POLL_TIMEOUT_SECONDS,
                        () => period,
                        (totals) =>
                            totals.prompt >= expected.prompt &&
                            totals.generation >= expected.generation &&
                            totals.cached >= expected.cached
                    );
                    const actual = polled.totals;

                    logger.info(
                        [
                            'vLLM token usage check',
                            `  image: ${VLLM_IMAGE}`,
                            `  cluster version: ${process.env.OPERATOR_VERSION ?? 'unknown'}`,
                            `  period: ${period.start.toISOString()} to ${period.end.toISOString()} (${periodSeconds}s)`,
                            `  collection interval: ${COLLECTION_INTERVAL_SECONDS}s`,
                            `  allowed range: expected <= returned <= expected x ${upperBoundFactor.toFixed(3)}`,
                            `  expected (sum of response usage): ${JSON.stringify(expected)}`,
                            `  returned by the API: ${JSON.stringify(actual)}`
                        ].join('\n')
                    );

                    for (const name of ['prompt', 'generation', 'cached'] as const) {
                        expect(
                            actual[name],
                            `${name} tokens returned by the API, expected at least ${expected[name]}`
                        ).to.be.at.least(expected[name]);
                        expect(
                            actual[name],
                            `${name} tokens returned by the API, expected at most ${expected[name] * upperBoundFactor}`
                        ).to.be.at.most(expected[name] * upperBoundFactor);
                    }
                });

                await test.step('Verify the original idle window and pod stability', async function () {
                    // The idle window ended before the first request, so it must still report nothing.
                    const idleAfter = await fetchApiTotals(idleWindow.start, idleWindow.end);
                    expect(
                        [idleAfter.prompt, idleAfter.generation, idleAfter.cached],
                        'token totals of the idle window after the traffic (prompt, generation, cached)'
                    ).to.deep.equal([0, 0, 0]);
                    expect(await findServingPod(namespace), 'serving pod after the test').to.deep.equal(
                        servingPod
                    );
                });
            });
        });
    });
});
