// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

import { expect, test } from '@playwright/test';
import { createServer, IncomingMessage } from 'node:http';
import { AddressInfo } from 'node:net';
import { NodesApi } from '../../modules/api/apis/clusterApi/generated/api/nodesApi';
import { WorkloadsV2Api } from '../../modules/api/apis/workloadsManagerApi/generated/api/workloadsV2Api';
import apiRequest from 'request';

test.describe('Generated API transport', () => {
    let base: string;
    const server = createServer(async (req, res) => {
        const chunks = [];
        for await (const chunk of req) chunks.push(chunk);
        if (req.url === '/redirect') {
            res.writeHead(302, { Location: '/binary' });
            return res.end();
        }
        if (req.url === '/binary') return res.end(Buffer.from([0, 255]));
        if (req.url.includes('/nodes/count') || req.url.includes('/api/v2/workloads')) res.statusCode = 403;
        const url = new URL(req.url, base);
        res.end(
            JSON.stringify({
                path: url.pathname,
                query: [...url.searchParams],
                auth: req.headers.authorization,
                contentType: req.headers['content-type'],
                data: Buffer.concat(chunks).toString()
            })
        );
    });
    test.beforeAll(async () => {
        await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
        base = 'http://127.0.0.1:' + (server.address() as AddressInfo).port;
    });
    test.afterAll(() => {
        server.close();
    });

    function post(options: Partial<apiRequest.Options>): Promise<{ data: string; contentType: string }> {
        return new Promise<any>((resolve, reject) =>
            apiRequest(
                { uri: base, method: 'POST', headers: {}, json: true, ...options },
                (error, _, body) => (error ? reject(error) : resolve(body))
            )
        );
    }

    test('generated clients retain authentication, comma filters and HTTP error bodies', async () => {
        const api = new NodesApi(base);
        api.accessToken = 'test';
        const body = {
            path: '/api/v1/clusters/example/nodes/count',
            query: [['filterBy', 'a,b']],
            auth: 'Bearer test',
            data: ''
        };
        await expect(api.countNodes('example', ['a', 'b'])).rejects.toMatchObject({
            statusCode: 403,
            body,
            response: { body }
        });
    });

    test('serializes JSON and token forms', async () => {
        expect((await post({ body: { id: 1 } })).data).toBe('{"id":1}');
        expect(await post({ form: { code: 'a+b' } })).toMatchObject({
            data: 'code=a%2Bb',
            contentType: 'application/x-www-form-urlencoded'
        });
    });

    test('interceptor forwards the raw workload to the server', async () => {
        const api = new WorkloadsV2Api(base);
        const raw = { metadata: { name: 'example', projectId: '1' }, manifest: { unexpected: true } };
        api.addInterceptor((options) => {
            options.body = raw;
        });
        await expect(api.createWorkloadV2({ metadata: raw.metadata })).rejects.toMatchObject({
            statusCode: 403,
            body: { data: JSON.stringify(raw) }
        });
    });

    test('sends chart uploads with filename and boundary', async () => {
        const body = await post({
            formData: { chart: { value: Buffer.from('example'), options: { filename: 'chart.tgz' } } }
        });
        expect(body.contentType).toContain('multipart/form-data; boundary=');
        expect(body.data).toContain('filename="chart.tgz"');
        expect(body.data).toContain('example');
    });

    test('retains binary data and the final redirect URL', async () => {
        const result = await new Promise<{ response: IncomingMessage; body: Buffer }>((resolve, reject) =>
            apiRequest(
                { uri: base + '/redirect', method: 'GET', headers: {}, encoding: null },
                (error, response, body) => (error ? reject(error) : resolve({ response, body }))
            )
        );
        expect(result.body).toEqual(Buffer.from([0, 255]));
        expect(result.response['request'].uri.href).toBe(base + '/binary');
    });
});
