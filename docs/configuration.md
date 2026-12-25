---
title: "Environment variables, HTTP security, and MCP client setup"
description: "Configure ACS_URL, read-only mode, tool allowlists, mTLS, JSON audit logs, /healthz and /readyz probes, bearer auth, and MCP client blocks."
---

# Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `ACS_URL` | http://localhost:7557 | GenieACS NBI endpoint (without trailing /). It must be an `http://` or `https://` URL with a host; anything else stops the server at startup |
| `ACS_USER` | _(empty)_ | GenieACS NBI basic-auth username |
| `ACS_PASS` | _(empty)_ | GenieACS NBI basic-auth password |
| `TRANSPORT` | _(empty = HTTP)_ | Set to `stdio` for stdio transport |
| `DEVICE_LIMIT` | 500 | Max devices returned by `genieacs://devices/list` |
| `MCP_LISTEN_ADDR` | 127.0.0.1:8080 | HTTP listen address (only used when TRANSPORT is not stdio) |
| `MCP_AUTH_TOKEN` | _(empty)_ | Bearer token for HTTP transport auth. **Required** when `MCP_LISTEN_ADDR` is non-loopback |
| `MCP_ALLOWED_HOSTS` | _(empty)_ | Comma-separated extra `Host` header values to accept (e.g. a reverse-proxy domain). Loopback names on the listen port are always allowed |
| `MCP_ALLOWED_ORIGINS` | _(empty)_ | Comma-separated extra browser `Origin` values to accept (e.g. `https://my-ai-app.com`). A value that is not a plain `scheme://host[:port]` origin stops the server at startup |
| `GENIEACS_READ_ONLY` | false | `true` (or `1`, `yes`, `on`) serves only the tools that never change a device or the ACS: `search_devices` and `get_parameter`. The resources are always served |
| `GENIEACS_TOOLS` | _(empty = all)_ | Comma-separated tool names to serve, e.g. `search_devices,get_parameter,reboot_device`. An unknown name stops the server at startup and the error lists the known ones. With `GENIEACS_READ_ONLY` a tool must pass both |
| `ACS_TIMEOUT` | 30 | Seconds to wait for one GenieACS NBI request before the call fails |
| `ACS_MAX_RESPONSE_BYTES` | 4194304 (4 MiB) | Largest NBI response the server reads. A bigger one fails with a message to narrow the query or projection instead of filling memory |
| `ACS_CA_FILE` | _(empty)_ | PEM file of extra CAs to trust for an `https://` NBI behind a private CA. The system trust store stays trusted |
| `ACS_CLIENT_CERT`, `ACS_CLIENT_KEY` | _(empty)_ | PEM client certificate and key for mutual TLS to the NBI. Set both or neither |
| `GENIEACS_AUDIT_LOG` | stderr | Where the [audit log](#audit-log) goes: `stderr`, a file path (appended, created with mode 0600), or `off` |
| `GENIEACS_AUDIT_READS` | false | `true` also logs the tools that only read. By default only the tools that act are logged |

> **Security — HTTP transport.** The HTTP transport validates the `Host` and
> `Origin` headers on every request to prevent [DNS rebinding](https://en.wikipedia.org/wiki/DNS_rebinding)
> from a malicious web page reaching a local listener. Requests with an
> untrusted `Host`, or a present-but-untrusted `Origin`, are rejected with
> `403`. Loopback access works with no configuration; if you expose the server
> through a reverse proxy or a hostname, add that name to `MCP_ALLOWED_HOSTS`
> (and `MCP_ALLOWED_ORIGINS` for browser clients). The `stdio` transport is
> unaffected and remains the recommended mode for local MCP clients.
>
> Every HTTP request also passes Go's cross-origin protection, which turns away a browser request whose
> `Sec-Fetch-Site` says it came from another site. When `MCP_AUTH_TOKEN` is set the request needs the
> header `Authorization: Bearer <token>`; the scheme word is matched case-insensitively and the token in
> constant time, and anything else gets `401` with `WWW-Authenticate: Bearer`. A request body larger than
> 4 MiB is refused.

Thirteen of the fifteen tools act on a device or change the ACS. Each tool says so in its annotations
(`readOnlyHint`, `destructiveHint`, `idempotentHint`), so a client can ask before the ones that act. To
take the acting tools away altogether, set `GENIEACS_READ_ONLY=true`, or list the tools you want in
`GENIEACS_TOOLS`. A tool left out is never registered, so the client never sees it. In read-only mode the NBI
client also refuses every request that is not a `GET`. Even a tool registered by mistake then cannot change a
device or the ACS.

## Audit log

Every call to a tool that acts writes one JSON line, by default to stderr (over stdio, stdout carries the
protocol, so nothing else is written there). Set `GENIEACS_AUDIT_LOG` to a file path to keep the lines apart
from the server's other log lines, and ship that file to your log system.

```json
{"time":"2026-12-14T12:58:46.97Z","event":"tool_call","tool":"set_parameter","access":"write","device_id":"202BC1-BM632w-000000","task_id":"6b1fe806db551bc054b30ea7","args":{"device_id":"202BC1-BM632w-000000","parameter_values":[["InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID","Lab","xsd:string"],["InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.KeyPassphrase","[REDACTED]","xsd:string"]]},"outcome":"ok","status":"done","duration_ms":41,"transport":"stdio"}
```

| Field | Meaning |
|---|---|
| `time` | When the call started, UTC, RFC 3339 |
| `tool`, `access` | The tool, and `write` or `read` (`unknown` for a tool name the server does not know) |
| `device_id`, `task_id` | The device or task the call named. `task_id` is also the id of the task the call queued |
| `args` | The arguments. The value of any parameter whose path names a password, key, PSK, secret or token is `[REDACTED]`. Scripts and preset bodies are logged only as their size and SHA-256, so you can match a change to the version in your repo without the content reaching the log |
| `outcome` | `ok`, `error` (GenieACS or the device refused, with `error` saying why) or `refused` (the server turned the call away before it ran: an unregistered tool, such as a write in read-only mode, or arguments that fail the tool's schema) |
| `status` | For task tools, `done` or `queued` |
| `duration_ms`, `transport`, `remote_addr` | How long the call took, `stdio` or `http`, and for HTTP the client's address |

The log never holds the NBI credentials or the HTTP bearer token. Read-only calls are logged only with
`GENIEACS_AUDIT_READS=true`.

## Health probes

The HTTP transport also serves two probes that need no token and accept any `Host`, so a container
orchestrator can call them on the pod address:

- `GET /healthz` answers `200 ok` while the process runs.
- `GET /readyz` answers `200 ok` when the GenieACS NBI answered its last check, and `503` when it did not.
  It checks at most once every 5 seconds, whoever calls it, and says nothing about the ACS beyond that.

## Protocol versions

The server speaks MCP 2026-07-28 and the earlier versions 2025-11-25, 2025-06-18, 2025-03-26 and
2024-11-05. A new client finds it with `server/discover`, an older one with `initialize`; both work over
stdio and over HTTP. The HTTP transport is stateless and issues no `Mcp-Session-Id`.

Put them in a `.env` file (from `.env.example`) or set them in the environment.

A value that is nothing but an unexpanded placeholder, such as `${ACS_PASS}`, counts as unset. Some MCP clients
write that placeholder when an optional field is left blank; the server ignores it rather than send it to GenieACS
as a password or accept it as the HTTP auth token.

## Client configuration

Over stdio, which the npm package always uses, a client that reads an `mcpServers` block starts the
server itself:

```json
{
  "mcpServers": {
    "genieacs": {
      "command": "npx",
      "args": ["-y", "genieacs-mcp"],
      "env": { "ACS_URL": "http://localhost:7557" }
    }
  }
}
```

Add `ACS_USER` and `ACS_PASS` only if you put basic auth in front of the NBI; GenieACS itself ships the NBI
without authentication, and the `admin` / `admin` login of the web UI is not an NBI credential.

Over HTTP, for a server you already run (the Docker image, or the binary without `TRANSPORT=stdio`), a
client that supports remote servers connects to the `/mcp` endpoint. Drop `headers` if you did not set
`MCP_AUTH_TOKEN`:

```json
{
  "mcpServers": {
    "genieacs": {
      "url": "http://localhost:8080/mcp",
      "headers": { "Authorization": "Bearer <MCP_AUTH_TOKEN>" }
    }
  }
}
```
