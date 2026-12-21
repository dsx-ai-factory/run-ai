/**
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

import { expect, test } from '@playwright/test';
import { CoreV1Api, KubeConfig } from '@kubernetes/client-node';
import { ZipArchive } from 'archiver';
import { globSync } from 'glob';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs/promises';
import http from 'node:http';
import { createRequire } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import { gzipSync } from 'node:zlib';
import request from 'request';
import { getTarEntries } from '../../modules/helpers/utils/TarUtils';

test.describe('dependency compatibility', () => {
    // Keep archive fixtures identical on macOS and Linux.
    const archiveOptions = { env: { ...process.env, COPYFILE_DISABLE: '1' } };
    let directory: string;

    test.beforeEach(async () => {
        directory = await fs.mkdtemp(path.join(os.tmpdir(), 'dependency-compatibility-'));
        await fs.mkdir(path.join(directory, 'nested'));
        await fs.writeFile(path.join(directory, 'nested', 'message.txt'), 'example log\n');
    });

    test.afterEach(async () => {
        await fs.rm(directory, { recursive: true, force: true });
    });

    test('lists gzip archive entries produced by the system tar command', async () => {
        const archivePath = path.join(directory, 'logs.tar.gz');
        execFileSync('tar', ['-czf', archivePath, '-C', directory, 'nested/message.txt'], archiveOptions);
        expect(await getTarEntries(archivePath)).toEqual([{ path: 'nested/message.txt', size: 12 }]);
    });

    test('reads plain PAX archives, directories, empty files and long names', async () => {
        const longName = `${'long-name-'.repeat(15)}.log`;
        await fs.writeFile(path.join(directory, 'nested', longName), 'long path');
        await fs.writeFile(path.join(directory, 'nested', 'empty.log'), '');
        const archivePath = path.join(directory, 'logs.tar');
        execFileSync('tar', ['--format=pax', '-cf', archivePath, '-C', directory, 'nested'], archiveOptions);
        const entries = await getTarEntries(archivePath);
        expect(entries).toHaveLength(4);
        expect(entries).toEqual(
            expect.arrayContaining([
                { path: 'nested/', size: 0 },
                { path: 'nested/message.txt', size: 12 },
                { path: `nested/${longName}`, size: 9 },
                { path: 'nested/empty.log', size: 0 }
            ])
        );
    });

    test('detects gzip compression without relying on the file extension', async () => {
        const archivePath = path.join(directory, 'logs.archive');
        execFileSync('tar', ['-czf', archivePath, '-C', directory, 'nested/message.txt'], archiveOptions);
        expect(await getTarEntries(archivePath)).toEqual([{ path: 'nested/message.txt', size: 12 }]);
    });

    test('rejects malformed tar data', async () => {
        const archivePath = path.join(directory, 'invalid.tar.gz');
        await fs.writeFile(archivePath, gzipSync('not a tar archive'));
        await expect(getTarEntries(archivePath)).rejects.toThrow();
    });

    test('rejects truncated gzip data', async () => {
        const archivePath = path.join(directory, 'truncated.tar.gz');
        execFileSync('tar', ['-czf', archivePath, '-C', directory, 'nested/message.txt'], archiveOptions);
        const contents = await fs.readFile(archivePath);
        await fs.writeFile(archivePath, contents.subarray(0, contents.length - 8));
        await expect(getTarEntries(archivePath)).rejects.toThrow();
    });

    test('rejects archives whose file body is incomplete', async () => {
        const archivePath = path.join(directory, 'truncated.tar');
        execFileSync(
            'tar',
            ['--format=ustar', '-cf', archivePath, '-C', directory, 'nested/message.txt'],
            archiveOptions
        );
        const contents = await fs.readFile(archivePath);
        await fs.writeFile(archivePath, contents.subarray(0, 512 + 5));
        await expect(getTarEntries(archivePath)).rejects.toThrow();
    });

    test('rejects missing archives', async () => {
        await expect(getTarEntries(path.join(directory, 'missing.tar.gz'))).rejects.toThrow();
    });

    test('collects nested test paths with the explicit glob dependency', () => {
        expect(globSync('**/*.txt', { cwd: directory })).toEqual(['nested/message.txt']);
    });

    test('keeps Keycloak query decoding compatible with CommonJS', () => {
        const require = createRequire(import.meta.url);
        const keycloakRequire = createRequire(require.resolve('keycloak-admin'));
        const queryString = keycloakRequire('query-string');
        expect(
            queryString.parse('redirect_uri=https%3A%2F%2Fexample.test%2Fcallback&state=with%20spaces')
        ).toEqual({
            redirect_uri: 'https://example.test/callback',
            state: 'with spaces'
        });
        expect(queryString.stringify({ state: 'with spaces' })).toBe('state=with%20spaces');
    });

    test('archives nested log directories with the upgraded archiver API', async () => {
        const archive = new ZipArchive({ zlib: { level: 9 } });
        const chunks: Buffer[] = [];
        const completed = new Promise<Buffer>((resolve, reject) => {
            archive.on('data', (chunk: Buffer) => chunks.push(chunk));
            archive.on('error', reject);
            archive.on('end', () => resolve(Buffer.concat(chunks)));
        });
        archive.directory(directory, false);
        await archive.finalize();
        const zip = await completed;
        expect(zip.subarray(0, 4)).toEqual(Buffer.from([0x50, 0x4b, 0x03, 0x04]));
        expect(zip.includes(Buffer.from('nested/message.txt'))).toBe(true);
    });

    test('keeps request callback, query, JSON and authorization support for generated clients', async () => {
        const server = http.createServer(async (req, res) => {
            const chunks: Buffer[] = [];
            for await (const chunk of req) chunks.push(Buffer.from(chunk));
            res.setHeader('Content-Type', 'application/json');
            res.setHeader('Set-Cookie', 'session=example-value; Path=/');
            res.end(
                JSON.stringify({
                    method: req.method,
                    url: req.url,
                    authorization: req.headers.authorization,
                    body: JSON.parse(Buffer.concat(chunks).toString())
                })
            );
        });
        await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
        try {
            const address = server.address() as import('node:net').AddressInfo;
            const jar = request.jar();
            const result = await new Promise((resolve, reject) => {
                request(
                    {
                        method: 'POST',
                        uri: `http://127.0.0.1:${address.port}/api`,
                        qs: { name: 'with spaces' },
                        headers: { Authorization: 'Bearer test-token' },
                        jar,
                        json: true,
                        body: { enabled: true }
                    },
                    (error, response, body) => {
                        if (error) reject(error);
                        else if (response.statusCode !== 200)
                            reject(new Error(`HTTP ${response.statusCode}`));
                        else resolve(body);
                    }
                );
            });
            expect(result).toEqual({
                method: 'POST',
                url: '/api?name=with%20spaces',
                authorization: 'Bearer test-token',
                body: { enabled: true }
            });
            expect(jar.getCookieString(`http://127.0.0.1:${address.port}`)).toBe('session=example-value');
        } finally {
            await new Promise<void>((resolve, reject) =>
                server.close((error) => (error ? reject(error) : resolve()))
            );
        }
    });

    test('keeps multipart uploads for generated clients', async () => {
        const server = http.createServer(async (req, res) => {
            const chunks: Buffer[] = [];
            for await (const chunk of req) chunks.push(Buffer.from(chunk));
            res.setHeader('Content-Type', 'application/json');
            res.end(
                JSON.stringify({
                    contentType: req.headers['content-type'],
                    body: Buffer.concat(chunks).toString()
                })
            );
        });
        await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
        try {
            const address = server.address() as import('node:net').AddressInfo;
            const result = await new Promise<{ contentType: string; body: string }>((resolve, reject) => {
                request(
                    {
                        method: 'POST',
                        uri: `http://127.0.0.1:${address.port}/upload`,
                        formData: {
                            file: { value: Buffer.from('example log'), options: { filename: 'example.log' } }
                        },
                        json: true
                    },
                    (error, _response, body) => (error ? reject(error) : resolve(body))
                );
            });
            expect(result.contentType).toContain('multipart/form-data; boundary=');
            expect(result.body).toContain('filename="example.log"');
            expect(result.body).toContain('example log');
        } finally {
            await new Promise<void>((resolve, reject) =>
                server.close((error) => (error ? reject(error) : resolve()))
            );
        }
    });

    test('keeps Kubernetes client authentication, query parameters and response models', async () => {
        let receivedUrl: string;
        let receivedAuthorization: string;
        const server = http.createServer((req, res) => {
            receivedUrl = req.url;
            receivedAuthorization = req.headers.authorization;
            res.setHeader('Content-Type', 'application/json');
            res.end(
                JSON.stringify({
                    apiVersion: 'v1',
                    kind: 'NamespaceList',
                    items: [{ apiVersion: 'v1', kind: 'Namespace', metadata: { name: 'example' } }]
                })
            );
        });
        await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
        try {
            const address = server.address() as import('node:net').AddressInfo;
            const kubeConfig = new KubeConfig();
            kubeConfig.loadFromOptions({
                clusters: [
                    { name: 'example', server: `http://127.0.0.1:${address.port}`, skipTLSVerify: true }
                ],
                users: [{ name: 'example', token: 'test-token' }],
                contexts: [{ name: 'example', cluster: 'example', user: 'example' }],
                currentContext: 'example'
            });
            const api = kubeConfig.makeApiClient(CoreV1Api);
            const namespaces = await api.listNamespace({ labelSelector: 'app=example' });
            expect(namespaces.items.map((namespace) => namespace.metadata.name)).toEqual(['example']);
            expect(new URL(receivedUrl, 'http://example.test').searchParams.get('labelSelector')).toBe(
                'app=example'
            );
            expect(receivedAuthorization).toBe('Bearer test-token');
        } finally {
            await new Promise<void>((resolve, reject) =>
                server.close((error) => (error ? reject(error) : resolve()))
            );
        }
    });
});
