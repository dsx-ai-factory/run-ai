#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Fake Run:ai control-plane API for trying runai-mcp-server without a cluster.

Serves only what server startup and the read-only tools `whoami` and
`list_clusters` need.
Any other path returns 404, so other tools fail with a clear API error.
Not for production: the token is unsigned and credentials are not checked.
"""
import base64
import json
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs, urlparse

CLUSTERS = [
    {"uuid": "11111111-1111-1111-1111-111111111111", "tenantId": 1, "name": "fake-cluster-a"},
    {"uuid": "22222222-2222-2222-2222-222222222222", "tenantId": 1, "name": "fake-cluster-b"},
]


def b64(obj):
    return base64.urlsafe_b64encode(json.dumps(obj).encode()).rstrip(b"=").decode()


def fake_jwt():
    claims = {
        "sub": "fake-service-account",
        "preferred_username": "fake-user",
        "email": "fake@example.com",
        "name": "Fake User",
        "tenantId": "1",
        "typ": "Bearer",
    }
    return f"{b64({'alg': 'none', 'typ': 'JWT'})}.{b64(claims)}."


class Handler(BaseHTTPRequestHandler):
    def _send(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if urlparse(self.path).path == "/api/v2/token":
            self._send(200, {"access_token": fake_jwt(), "token_type": "Bearer", "expires_in": 3600})
        else:
            self._send(404, {"message": "not implemented by the fake API"})

    def do_GET(self):
        url = urlparse(self.path)
        if url.path == "/_version":
            self._send(200, {"version": "2.99.0-fake"})
        elif url.path == "/api/v1/authorization/permitted-scopes":
            self._send(200, {a: {"system": True} for a in ("create", "read", "update", "delete")})
        elif url.path == "/api/v1/clusters/minimal":
            q = parse_qs(url.query)
            items = CLUSTERS
            for f in q.get("filterBy", []):
                if f.startswith("name=="):
                    items = [c for c in items if c["name"] == f[6:]]
            offset = int(q.get("offset", ["0"])[0] or 0)
            limit = q.get("limit", [None])[0]
            items = items[offset:] if limit is None else items[offset:offset + int(limit)]
            self._send(200, {"clusters": items})
        else:
            self._send(404, {"message": "not implemented by the fake API"})

    def log_message(self, fmt, *args):
        sys.stderr.write("fake-runai-api: %s\n" % (fmt % args))


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 9090
    print(f"fake Run:ai API on http://localhost:{port}")
    HTTPServer(("127.0.0.1", port), Handler).serve_forever()
