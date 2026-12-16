// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

import type { AxiosRequestConfig } from 'axios';
import type { IncomingMessage } from 'node:http';
import type qs from 'qs';

declare namespace apiRequest {
    export interface Options {
        method: string;
        uri: string;
        headers: Record<string, string>;
        auth?: AxiosRequestConfig['auth'];
        qs?: Record<string, string | string[]>;
        qsStringifyOptions?: qs.IStringifyOptions;
        useQuerystring?: boolean;
        body?: unknown;
        data?: unknown;
        json?: boolean;
        encoding?: null;
        form?: Record<string, string>;
        formData?: Record<string, any>;
    }
}

declare function apiRequest(
    options: apiRequest.Options,
    callback: (error: Error | null, response?: IncomingMessage, body?: any) => void
): void;

export default apiRequest;
