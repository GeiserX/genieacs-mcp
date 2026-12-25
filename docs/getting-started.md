---
title: "Install and run genieacs-mcp with npm, Docker, or Go"
description: "Run the GenieACS MCP server via npx, Docker Compose, Docker, or go run, connect to your NBI on port 7557, and test your first JSON-RPC call."
---

# Getting started

You need a GenieACS instance whose NBI (port 7557 by default) the server can reach. Pick one way to run
the server; every setting is on [Configuration](configuration.md).

## npm (stdio transport)

```sh
npx -y genieacs-mcp
```

Or install globally:

```sh
npm install -g genieacs-mcp
genieacs-mcp
```

This downloads the pre-built Go binary for your platform and runs it with stdio transport, which any MCP
client can start. The client config block is on [Configuration](configuration.md#client-configuration).

## Docker Compose

The server is the `genieacs-mcp` service, behind the `mcp` profile, in
[genieacs-container](https://github.com/GeiserX/genieacs-container)'s `docker-compose.yml`:

```sh
curl -fsSLO https://raw.githubusercontent.com/GeiserX/genieacs-container/main/docker-compose.yml
docker compose --profile mcp up -d
```

It runs the HTTP transport on port 8080 (`http://localhost:8080/mcp`) and talks to the `genieacs`
service's NBI. The image on its own is `drumsergio/genieacs-mcp:v0.5.0`.

As published, the `mcp` profile listens on loopback inside its container, so `http://localhost:8080/mcp` is
reachable only once the compose file sets `MCP_LISTEN_ADDR: 0.0.0.0:8080` and an `MCP_AUTH_TOKEN`, and from
then on every HTTP client sends that token as `Authorization: Bearer <token>` (see the `headers` block in
[Configuration](configuration.md#client-configuration)) or gets a 401; until that lands in genieacs-container,
use the npm path above, the Docker image below, or run the binary on the host with `ACS_URL` pointing at
port 7557.

## Docker

The image runs the stdio transport by default, so a client can start it as a command:

```sh
# Docker Desktop (macOS / Windows)
docker run -i --rm -e ACS_URL=http://host.docker.internal:7557 drumsergio/genieacs-mcp:v0.5.0

# Linux Docker Engine (map host.docker.internal, or use --network host with ACS_URL=http://127.0.0.1:7557)
docker run -i --rm --add-host=host.docker.internal:host-gateway -e ACS_URL=http://host.docker.internal:7557 drumsergio/genieacs-mcp:v0.5.0
```

Make sure GenieACS NBI listens on an address reachable from the Docker host gateway (or use `--network host` on Linux when NBI binds `127.0.0.1`).

To serve HTTP from the container instead, listen on all interfaces inside it and set a token:

```sh
docker run -d --name genieacs-mcp -p 127.0.0.1:8080:8080 \
  --add-host=host.docker.internal:host-gateway \
  -e TRANSPORT=http -e MCP_LISTEN_ADDR=0.0.0.0:8080 -e MCP_AUTH_TOKEN=change-me \
  -e ACS_URL=http://host.docker.internal:7557 drumsergio/genieacs-mcp:v0.5.0
curl -s http://127.0.0.1:8080/readyz     # ok once GenieACS answers
```

Clients then use `http://127.0.0.1:8080/mcp` with `Authorization: Bearer change-me`. If you publish the
container on another host port, such as `-p 127.0.0.1:9090:8080`, the server sees `Host: 127.0.0.1:9090`
and answers 403 until you add `-e MCP_ALLOWED_HOSTS=127.0.0.1:9090`. The 403 names the value to add.

## Local build

```sh
git clone https://github.com/GeiserX/genieacs-mcp
cd genieacs-mcp

# (optional) create .env from the sample
cp .env.example .env && $EDITOR .env

go run ./cmd/server
```

## First run

Add the server to your client, then ask it to list the devices, or read the `genieacs://devices/list`
resource yourself. Over stdio the exchange looks like this (one JSON-RPC message per line). This is a
2025-06-18 client; a 2026-07-28 client can skip `initialize` and send its version on every request,
which the server also accepts:

```text
-> {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}
<- {"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","capabilities":{"resources":{},"tools":{}},"serverInfo":{"name":"GenieACS MCP Bridge","title":"GenieACS",...}}}
-> {"jsonrpc":"2.0","method":"notifications/initialized"}
-> {"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"genieacs://devices/list"}}
<- {"jsonrpc":"2.0","id":2,"result":{"contents":[{"uri":"genieacs://devices/list","mimeType":"application/json","text":"[{\"_id\":\"202BC1-BM632w-000000\"}]"}]}}
```

When the ACS answers, `text` holds one entry per device, or `[]` when none is registered yet. When
`ACS_URL` points at the wrong host or port, `initialize` still succeeds and the read fails with the
connection error, for example:

```text
<- {"jsonrpc":"2.0","id":2,"error":{"code":-32603,"message":"cannot reach the GenieACS NBI; check ACS_URL and that the NBI is running"}}
```

The message names no host or address; the full error, with the URL, is in the server's log. An `ACS_URL`
that is not a URL at all, such as `localhost:7557` without `http://`, stops the server at startup instead.
A GenieACS that refuses the credentials answers `ACS error 401: GenieACS refused the credentials; check
ACS_USER and ACS_PASS`.

The server also logs a warning at startup when `ACS_USER` and `ACS_PASS` are not set.
