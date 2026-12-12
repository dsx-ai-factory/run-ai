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
    waitUtils,
    workloadsCrudUtils,
    workloadsUtilsV2
} from '../../../../../../../modules/helpers';
import { Project } from '../../../../../../../modules/api/apis/orgUnitApi';
import { isKnativeInstalled } from '../../../../../../../modules/helpers/utils/IsInstalledUtils';
import {
    supportedFrom,
    SupportedVersions
} from '../../../../../../../modules/helpers/utils/SupporetedEnvsUtils';
import { test } from '@playwright/test';
import { Phase } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/phase';
import { WorkloadMetricType } from '../../../../../../../modules/api/apis/workloadsApi/generated/model/workloadMetricType';
import {
    ChatCompletionUsage,
    VllmTokenCounters
} from '../../../../../../../modules/helpers/utils/inferenceUtils';

interface TokenTotals {
    prompt: number;
    generation: number;
    cached: number;
}

test.describe(`real-gpu inference workload vllm token usage tests: ${tags.resource.inferenceWorkload} ${tags.tool.api} ${tags.teams.viper} ${tags.runOn.k8sFlavWorkloadsKit}`, function () {
    // The token total metrics exist from cluster version 3.1.
    supportedFrom(SupportedVersions.V3_1)(function () {
        // Same validated vLLM release as inferenceRealGpu.test.ts. Cached token counts need vLLM 0.16.0 or later.
        const VLLM_IMAGE =
            'vllm/vllm-openai:v0.29.0@sha256:c2914767605584b6d8f45686b82de173ecc99e781897aa3d0a66dacd72c51ae1';
        const VLLM_MODEL = 'Qwen/Qwen2.5-0.5B-Instruct';

        // Prometheus scrapes vLLM and evaluates the recording rules every 30s by default, so the API can lag
        // vLLM by up to two intervals.
        const COLLECTION_INTERVAL_SECONDS = 30;
        const IDLE_WAIT_SECONDS = 3 * COLLECTION_INTERVAL_SECONDS;
        const PRE_TRAFFIC_WAIT_SECONDS = 2 * COLLECTION_INTERVAL_SECONDS;
        const POST_TRAFFIC_WAIT_SECONDS = 4 * COLLECTION_INTERVAL_SECONDS;
        const API_POLL_TIMEOUT_SECONDS = 180;
        // The API takes increase() over the period, which extrapolates the growth measured between the first
        // and last sample inside it out to the period edges. With a flat counter at both edges that can only
        // raise the result, by at most about two collection intervals' worth of the period.
        const EDGE_INTERVALS = 2.2;

        // About 600 tokens that every cache-hit request starts with.
        const SHARED_PREFIX = Array.from(
            { length: 40 },
            (_, i) => `Paragraph ${i}: the quick brown fox jumps over the lazy dog near the quiet river bank.`
        ).join(' ');
        const DISTINCT_PROMPTS = [
            'Name three primary colors.',
            'What is the capital of France?',
            'Write one sentence about the ocean.',
            'List two uses of copper.',
            'Explain what a prime number is in one sentence.'
        ];
        const SHARED_PREFIX_QUESTIONS = [
            'Summarize the text above in one sentence.',
            'How many paragraphs does the text above have?',
            'What animal is mentioned above?',
            'Which place is mentioned above?',
            'Quote the first words of the text above.'
        ];

        let project: Project;
        let workloadId: string;
        let workloadName: string;

        test.beforeAll(async function () {
            if (process.env.GPU_TYPE !== 'real') {
                logger.warn('Not a real GPU environment, skipping test');
                test.skip();
            }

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

        async function fetchApiTotals(start: Date, end: Date): Promise<Partial<TokenTotals>> {
            const response = await metricUtils.getWorkloadMetrics(
                workloadId,
                [
                    WorkloadMetricType.VllmPromptTokensTotal,
                    WorkloadMetricType.VllmGenerationTokensTotal,
                    WorkloadMetricType.VllmCachedPromptTokensTotal
                ],
                start,
                end
            );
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

        test('workload token totals match the usage vLLM reports for a controlled set of requests', async function () {
            test.setTimeout(30 * 60 * 1000);

            const workloadSpec = {
                image: VLLM_IMAGE,
                // Without this flag vLLM leaves cached_tokens out of its responses.
                args: `--model ${VLLM_MODEL} --enable-prompt-tokens-details`,
                compute: { gpuDevicesRequest: 1 },
                // One replica, so the requests and vLLM's /metrics always reach the same pod.
                autoscaling: { minReplicas: 1, maxReplicas: 1 },
                servingPort: { container: 8000 }
            };

            [workloadId, workloadName] = await inferenceUtils.createInference(
                workloadName,
                workloadSpec,
                String(project.id)
            );
            logger.info(`waiting for workload ${workloadName} (${workloadId}) to reach Running phase`);
            await waitUtils.waitForBackendWorkloadByIdAndPhase(workloadId, Phase.Running, 6 * 60, 1);

            const workloadDetails = await workloadsUtilsV2.getWorkloadByWorkloadId(workloadId);
            const internalUrl = inferenceUtils.getInternalUrlForInferenceWorkload(workloadDetails.body);
            const namespace = project.status.namespace;

            // Warm-up: confirms the model answers and makes vLLM create all of its token counters, so the
            // counters exist in the baseline below. Its tokens are collected before the period starts.
            logger.info('sending warm-up request');
            await inferenceUtils.sendChatCompletionBatch(namespace, internalUrl, VLLM_MODEL, ['Say hello.']);

            logger.info(`waiting ${IDLE_WAIT_SECONDS}s so that a collection sample holds the idle counters`);
            await waitUtils.sleep(IDLE_WAIT_SECONDS * 1000);
            const start = new Date();

            // vLLM's own counters before the traffic; the exact cross-check below needs them.
            let baseline: VllmTokenCounters | undefined;
            try {
                baseline = await inferenceUtils.readVllmTokenCounters(namespace, internalUrl);
                logger.info(`vLLM counters before traffic: ${JSON.stringify(baseline)}`);
                expect(
                    baseline.prompt !== undefined &&
                        baseline.generation !== undefined &&
                        baseline.cached !== undefined,
                    `vLLM must expose all three token counters before the traffic, got ${JSON.stringify(baseline)}`
                ).to.equal(true);
            } catch (error) {
                if (error instanceof Error && error.name === 'AssertionError') {
                    throw error;
                }
                logger.warn(
                    `vLLM /metrics is not reachable, skipping the vLLM counter cross-check: ${error}`
                );
                baseline = undefined;
            }

            logger.info(
                `waiting ${PRE_TRAFFIC_WAIT_SECONDS}s so that a collection sample follows the period start`
            );
            await waitUtils.sleep(PRE_TRAFFIC_WAIT_SECONDS * 1000);

            const prompts = [
                ...DISTINCT_PROMPTS,
                ...SHARED_PREFIX_QUESTIONS.map((question) => `${SHARED_PREFIX}\n\n${question}`)
            ];
            logger.info(`sending ${prompts.length} sequential n=1 requests`);
            const usages = await inferenceUtils.sendChatCompletionBatch(
                namespace,
                internalUrl,
                VLLM_MODEL,
                prompts
            );
            const expected = sumUsage(usages);
            logger.info(`usage per response: ${JSON.stringify(usages)}`);

            if (baseline !== undefined) {
                // Wait for vLLM to finish updating its counters, which it does when the requests finish.
                const after = await inferenceUtils.readVllmTokenCounters(namespace, internalUrl);
                logger.info(`vLLM counters after traffic: ${JSON.stringify(after)}`);
                expect(after.prompt - baseline.prompt, 'vLLM prompt token counter delta').to.equal(
                    expected.prompt
                );
                expect(
                    after.generation - baseline.generation,
                    'vLLM generation token counter delta'
                ).to.equal(expected.generation);
                expect(after.cached - baseline.cached, 'vLLM cached token counter delta').to.equal(
                    expected.cached
                );
            }

            logger.info(
                `waiting ${POST_TRAFFIC_WAIT_SECONDS}s so that collections after the traffic reach the API`
            );
            await waitUtils.sleep(POST_TRAFFIC_WAIT_SECONDS * 1000);
            const end = new Date();
            const periodSeconds = Math.floor((end.getTime() - start.getTime()) / 1000);
            const upperBoundFactor =
                periodSeconds / (periodSeconds - EDGE_INTERVALS * COLLECTION_INTERVAL_SECONDS);

            // The metrics can take longer than the wait above to arrive, so poll until they reach the expected
            // values. The end time is fixed, so late data cannot push the values above the tolerance.
            let actual: Partial<TokenTotals> = {};
            try {
                await waitUtils.waitForCondition(
                    async () => {
                        try {
                            actual = await fetchApiTotals(start, end);
                        } catch (error) {
                            logger.warn(`reading workload metrics failed, retrying: ${error}`);
                            return false;
                        }
                        return (
                            actual.prompt >= expected.prompt &&
                            actual.generation >= expected.generation &&
                            actual.cached >= expected.cached
                        );
                    },
                    'workload token totals reach the expected values',
                    true,
                    API_POLL_TIMEOUT_SECONDS,
                    10
                );
            } catch (error) {
                logger.warn(`token totals did not reach the expected values in time: ${error}`);
            }

            logger.info(
                [
                    'vLLM token usage check',
                    `  image: ${VLLM_IMAGE}`,
                    `  cluster version: ${process.env.OPERATOR_VERSION ?? 'unknown'}`,
                    `  period: ${start.toISOString()} to ${end.toISOString()} (${periodSeconds}s)`,
                    `  collection interval: ${COLLECTION_INTERVAL_SECONDS}s`,
                    `  allowed range: expected <= returned <= expected x ${upperBoundFactor.toFixed(3)}`,
                    `  expected (sum of response usage): ${JSON.stringify(expected)}`,
                    `  returned by the API: ${JSON.stringify(actual)}`
                ].join('\n')
            );

            for (const name of ['prompt', 'generation', 'cached'] as const) {
                expect(actual[name], `${name} tokens returned by the API`).to.be.a('number');
                expect(
                    actual[name],
                    `${name} tokens returned by the API, expected at least ${expected[name]}`
                ).to.be.at.least(expected[name]);
                expect(
                    actual[name],
                    `${name} tokens returned by the API, expected at most ${expected[name] * upperBoundFactor}`
                ).to.be.at.most(expected[name] * upperBoundFactor);
            }

            expect(
                expected.cached,
                'the repeated-prefix requests produced no cached tokens'
            ).to.be.greaterThan(0);
            expect(actual.cached, 'cached tokens returned by the API').to.be.greaterThan(0);
            // Cached tokens are part of the input total, so they can never exceed it.
            expect(
                actual.cached,
                'cached tokens returned by the API must not exceed input tokens'
            ).to.be.at.most(actual.prompt);
        });
    });
});
