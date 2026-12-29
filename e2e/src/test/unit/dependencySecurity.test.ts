/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import axios from 'axios';
import { execFileSync } from 'node:child_process';
import http from 'node:http';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);

test.describe('dependency security', () => {
    const servers: http.Server[] = [];

    test.afterEach(async () => {
        await Promise.all(
            servers
                .splice(0)
                .map(
                    (server) =>
                        new Promise<void>((resolve, reject) =>
                            server.close((error) => (error ? reject(error) : resolve()))
                        )
                )
        );
    });

    function probe(script: string): unknown {
        // A vulnerable URI resolver can hang, so keep reproductions in a bounded child.
        return JSON.parse(
            execFileSync(process.execPath, ['--max-old-space-size=64', '-e', script], {
                timeout: 3000,
                encoding: 'utf8',
                stdio: 'pipe'
            })
        );
    }

    async function serve(handler: http.RequestListener): Promise<string> {
        const server = http.createServer(handler);
        servers.push(server);
        await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
        return `http://127.0.0.1:${(server.address() as import('node:net').AddressInfo).port}`;
    }

    for (const [name, codePoint] of [
        ['line separator', 0x2028],
        ['paragraph separator', 0x2029]
    ] as const) {
        test(`resolves URI paths containing a Unicode ${name} without hanging`, () => {
            const result = probe(`
                const { createRequire } = require('node:module');
                const uri = createRequire(require.resolve('ajv'))('uri-js');
                const result = uri.resolve('https://example.test/schema',
                    '/' + String.fromCharCode(${codePoint}) + 'item',
                    { iri: true, unicodeSupport: true });
                console.log(JSON.stringify(result));
            `);
            expect(result).toBe(
                `https://example.test/${encodeURIComponent(String.fromCodePoint(codePoint))}item`
            );
        });
    }

    test('handles a mailto URI with a missing to-header value without crashing', () => {
        const result = probe(`
            const { createRequire } = require('node:module');
            const uri = createRequire(require.resolve('ajv'))('uri-js');
            console.log(JSON.stringify(uri.parse('mailto:?to')));
        `);
        expect(result).toMatchObject({ scheme: 'mailto' });
    });

    test('preserves AJV local, encoded and relative schema references', () => {
        const Ajv = require('ajv');
        const ajv = new Ajv();
        ajv.addSchema({
            $id: 'https://example.test/types/person.json',
            type: 'object',
            properties: { firstName: { type: 'string' } },
            required: ['firstName'],
            additionalProperties: false
        });
        const validate = ajv.compile({
            $id: 'https://example.test/schemas/root.json',
            $ref: '#/definitions/Record%3Cstring%2CPerson%3E',
            definitions: {
                'Record<string,Person>': {
                    type: 'object',
                    additionalProperties: { $ref: '../types/person.json' }
                }
            }
        });
        expect(validate({ joe: { firstName: 'Joe' } })).toBe(true);
        expect(validate({ joe: { firstName: 42 } })).toBe(false);
    });

    test('still rejects invalid ESLint rule options through schema validation', async () => {
        const { ESLint } = require('eslint');
        const eslint = new ESLint({
            overrideConfigFile: true,
            overrideConfig: { rules: { 'no-constant-condition': ['error', { checkLoops: 'invalid' }] } }
        });
        await expect(eslint.lintText('const value = 1;')).rejects.toThrow(/no-constant-condition/);
    });

    for (const scheme of ['data:', 'DATA:', 'data://', 'Data://']) {
        test(`rejects an oversized ${scheme} URL before Fetch is called`, () => {
            const result = probe(`
                const axios = require('axios');
                let fetchCalls = 0;
                globalThis.fetch = async () => {
                    fetchCalls++;
                    return new Response('A'.repeat(128));
                };
                const options = { maxContentLength: 16 };
                if (typeof axios.getAdapter === 'function') options.adapter = 'fetch';
                axios.get(${JSON.stringify(scheme)} + 'text/plain,' + 'A'.repeat(128), options)
                    .then(() => console.log(JSON.stringify({ rejected: false, fetchCalls })))
                    .catch(() => console.log(JSON.stringify({ rejected: true, fetchCalls })));
            `);
            expect(result).toEqual({ rejected: true, fetchCalls: 0 });
        });
    }

    test('uses the Node HTTP adapter for E2E and Keycloak requests', () => {
        const keycloakRequire = createRequire(require.resolve('keycloak-admin'));
        const keycloakAxios = keycloakRequire('axios') as typeof axios;
        expect(axios.defaults.adapter).toBe(require('axios/lib/adapters/http'));
        expect(keycloakAxios.defaults.adapter).toBe(keycloakRequire('axios/lib/adapters/http'));
    });

    test('preserves Axios JSON requests, query parameters, authentication and HTTP errors', async () => {
        const url = await serve(async (req, res) => {
            const chunks: Buffer[] = [];
            for await (const chunk of req) chunks.push(Buffer.from(chunk));
            const target = new URL(req.url, 'http://localhost');
            res.setHeader('Content-Type', 'application/json');
            res.statusCode = target.pathname === '/error' ? 403 : 200;
            res.end(
                JSON.stringify({
                    method: req.method,
                    value: target.searchParams.get('value'),
                    authorization: req.headers.authorization,
                    body: Buffer.concat(chunks).toString()
                })
            );
        });
        const client = axios.create({ baseURL: url, headers: { Authorization: 'Bearer example-token' } });
        const response = await client.post('/json', { enabled: true }, { params: { value: 'with spaces' } });
        expect(response.data).toEqual({
            method: 'POST',
            value: 'with spaces',
            authorization: 'Bearer example-token',
            body: JSON.stringify({ enabled: true })
        });
        const error = await client.get('/error').catch((failure) => failure);
        expect(axios.isAxiosError(error)).toBe(true);
        expect(error.response.status).toBe(403);
        expect(error.response.data.method).toBe('GET');
    });

    test('enforces Axios response limits for ordinary HTTP requests', async () => {
        const url = await serve((_req, res) => res.end('A'.repeat(128)));
        await expect(axios.get(url, { maxContentLength: 16 })).rejects.toThrow(/maxContentLength/);
    });

    test('preserves Axios multipart uploads and streamed downloads', async () => {
        const url = await serve(async (req, res) => {
            const chunks: Buffer[] = [];
            for await (const chunk of req) chunks.push(Buffer.from(chunk));
            if (req.method === 'POST') {
                res.setHeader('Content-Type', 'application/json');
                res.end(
                    JSON.stringify({
                        contentType: req.headers['content-type'],
                        body: Buffer.concat(chunks).toString()
                    })
                );
            } else {
                res.end('example log');
            }
        });
        const FormData = require('form-data');
        const form = new FormData();
        form.append('file', Buffer.from('example log'), { filename: 'example.log' });
        const upload = await axios.post(url, form, { headers: form.getHeaders() });
        expect(upload.data.contentType).toContain('multipart/form-data; boundary=');
        expect(upload.data.body).toContain('filename="example.log"');
        expect(upload.data.body).toContain('example log');
        const download = await axios.get(url, { responseType: 'stream' });
        const chunks: Buffer[] = [];
        for await (const chunk of download.data) chunks.push(Buffer.from(chunk));
        expect(Buffer.concat(chunks).toString()).toBe('example log');
    });

    test('keeps Keycloak password authentication and authenticated user queries compatible', async () => {
        const requests: Array<{ url: string; authorization: string; body: string }> = [];
        const url = await serve(async (req, res) => {
            const chunks: Buffer[] = [];
            for await (const chunk of req) chunks.push(Buffer.from(chunk));
            requests.push({
                url: req.url,
                authorization: req.headers.authorization,
                body: Buffer.concat(chunks).toString()
            });
            res.setHeader('Content-Type', 'application/json');
            res.end(
                JSON.stringify(
                    req.url.includes('/token')
                        ? { access_token: 'example-access-token', refresh_token: 'example-refresh-token' }
                        : [{ id: 'example-user', username: 'alice' }]
                )
            );
        });
        const KeycloakAdminClient = require('keycloak-admin').default;
        const client = new KeycloakAdminClient({ baseUrl: url, realmName: 'master' });
        await client.auth({
            clientId: 'admin-cli',
            grantType: 'password',
            username: 'alice',
            password: 'example-password'
        });
        const users = await client.users.find({ username: 'alice' });
        expect(users).toEqual([{ id: 'example-user', username: 'alice' }]);
        expect(requests[0].url).toBe('/realms/master/protocol/openid-connect/token');
        expect(new URLSearchParams(requests[0].body).get('grant_type')).toBe('password');
        expect(requests[1].url).toBe('/admin/realms/master/users?username=alice');
        expect(requests[1].authorization).toMatch(/^bearer example-access-token$/i);
    });
});
