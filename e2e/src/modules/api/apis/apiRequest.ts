// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES.
// SPDX-License-Identifier: Apache-2.0

import axios, { AxiosRequestConfig } from 'axios';
import FormData from 'form-data';
import type { IncomingMessage } from 'node:http';
import { stringify } from 'node:querystring';
import qs from 'qs';

// Keep the callback contract used by the typescript-node generated clients.
// eslint-disable-next-line @typescript-eslint/no-namespace -- generated clients refer to localVarRequest.Options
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

const send = async (options: apiRequest.Options): Promise<IncomingMessage & { body: unknown }> => {
    const { method, uri, auth, form, formData } = options;
    const headers = { ...options.headers };
    let data = options.data ?? options.body;
    if (formData) {
        const multipart = new FormData();
        for (const [key, file] of Object.entries(formData)) {
            if (file && typeof file === 'object' && 'value' in file) {
                multipart.append(key, file.value, file.options);
            } else {
                multipart.append(key, file);
            }
        }
        data = multipart;
        Object.assign(headers, multipart.getHeaders());
    } else if (form) {
        data = qs.stringify(form);
        headers['Content-Type'] = 'application/x-www-form-urlencoded';
    } else if (options.json && data !== undefined) {
        data = JSON.stringify(data);
        headers['Content-Type'] ??= 'application/json';
    }

    const result = await axios.request({
        url: uri,
        method: method as AxiosRequestConfig['method'],
        headers,
        auth,
        data,
        params: options.qs,
        paramsSerializer: (params) =>
            options.useQuerystring ? stringify(params) : qs.stringify(params, options.qsStringifyOptions),
        responseType: options.encoding === null ? 'arraybuffer' : options.json ? 'json' : 'text',
        maxRedirects: ['GET', 'HEAD'].includes(method) ? 10 : 0,
        // The generated clients construct HttpError from non-success responses.
        validateStatus: () => true
    });
    const response: IncomingMessage & { responseUrl?: string } = result.request.res;
    const body = result.data === '' ? undefined : result.data;
    return Object.assign(response, {
        body,
        request: { uri: new URL(response.responseUrl || axios.getUri(result.config)) }
    });
};

const apiRequest = (
    options: apiRequest.Options,
    callback: (error: Error | null, response?: IncomingMessage, body?: any) => void
): void => {
    send(options).then(
        (response) => callback(null, response, response.body),
        (error) => callback(error)
    );
};

export default apiRequest;
