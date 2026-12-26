```
agent: claude
chat: runai-mcp-fake-api-guide (slug chosen by agent)
topic: runai-mcp-server
purpose: Minimal guide to run runai-mcp-server against a fake Run:ai API with an agent, no cluster needed
date: 2026-12-16
repo: dsx-ai-factory/run-ai
branch: claude/runai-mcp-setup-guide-d2185b
commit: b97f518f1
session-id: -
```

# Try the Run:ai MCP server without a cluster

`runai-mcp-server` gives an AI agent (Claude Code, Cursor) Run:ai tools. Normally it
needs a real control plane and a service account. This folder has a fake API so you
can try it with nothing but Go and Python 3.

The fake serves only what startup and two read-only tools need: `whoami` and
`list_clusters`. Every other tool returns a 404 API error. Credentials are not checked.

## Repository layout

| Path | Purpose |
|---|---|
| `fake_runai_api.py` | The fake API: token, version, permitted-scopes and cluster list endpoints |
| `README.md` | This guide |

## Configuration

| Variable | Value for the fake API | Description |
|---|---|---|
| `RUNAI_BASE_URL` | `http://localhost:9090` | Control-plane URL. Use `https://` for real environments |
| `RUNAI_CLIENT_ID` | any non-empty value | Service-account client ID. The fake does not check it |
| `RUNAI_CLIENT_SECRET` | any non-empty value | Service-account client secret. The fake does not check it |
| `RUNAI_ALLOW_WRITE_TOOLS` | unset | Leave unset: the fake has no write endpoints |

The port is the first argument of `fake_runai_api.py` (default 9090).

## 1. Start the fake API

```bash
python3 runai-mcp-server/examples/fake-runai-api/fake_runai_api.py 9090
```

## 2. Build the MCP server

```bash
cd runai-mcp-server
go build -o ~/.runai-mcp/runai-mcp-server ./cmd/runai-mcp
```

## 3. Try it without an agent (optional)

```bash
make inspect RUNAI_BASE_URL=http://localhost:9090 RUNAI_CLIENT_ID=any RUNAI_CLIENT_SECRET=any
```

Requires Node.js and npm (the target runs `npx @modelcontextprotocol/inspector`).
Open the Inspector URL it prints, click **Tools**, run `whoami` and `list_clusters`.

## 4. Connect your agent

```bash
claude mcp add runai-fake -s project \
  -e RUNAI_BASE_URL=http://localhost:9090 \
  -e RUNAI_CLIENT_ID=any -e RUNAI_CLIENT_SECRET=any \
  -- ~/.runai-mcp/runai-mcp-server serve
```

Restart the agent, then ask: *"Who am I in Run:ai, and which clusters can I see?"*
Expected: user `fake-user` and clusters `fake-cluster-a` and `fake-cluster-b`.

## Testing

With the fake running, `curl 'http://localhost:9090/api/v1/clusters/minimal?limit=1&offset=1'`
returns only `fake-cluster-b`. For the full build and test targets of the server,
see the [service README](../../README.md).

## Using a real environment later

Use an `https://` control-plane URL and a real service-account client ID and secret.
Write tools stay off unless you set `RUNAI_ALLOW_WRITE_TOOLS=true`.

## Add more fake endpoints

Add a branch in `do_GET` for the path the tool calls. Find the path in the tool's
`_test.go` file, for example `internal/tools/clusters/list_clusters_test.go`.
