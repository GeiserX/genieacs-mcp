---
title: "GenieACS MCP server for TR-069 and CWMP device management"
description: "Connect Claude Desktop, Cursor, or any MCP client to GenieACS over stdio or HTTP to search devices, read parameters, and run TR-069 tasks."
hide:
  - navigation
---

# genieacs-mcp { .gm-visually-hidden }

<p align="center">
  <img src="images/banner.svg" alt="genieacs-mcp" width="100%">
</p>

<p align="center">
  <a href="https://www.npmjs.com/package/genieacs-mcp"><img alt="npm" src="https://img.shields.io/npm/v/genieacs-mcp?style=flat-square&logo=npm"></a>
  <a href="https://hub.docker.com/r/drumsergio/genieacs-mcp"><img alt="Docker Pulls" src="https://img.shields.io/docker/pulls/drumsergio/genieacs-mcp?style=flat-square&logo=docker"></a>
  <a href="https://github.com/GeiserX/genieacs-mcp/stargazers"><img alt="GitHub Stars" src="https://img.shields.io/github/stars/GeiserX/genieacs-mcp?style=flat-square&logo=github"></a>
  <a href="https://github.com/GeiserX/genieacs-mcp/blob/main/LICENSE"><img alt="License: GPL-3.0-or-later" src="https://img.shields.io/github/license/GeiserX/genieacs-mcp?style=flat-square"></a>
</p>

---

**genieacs-mcp** is an MCP server for [GenieACS](https://github.com/genieacs/genieacs), the open-source TR-069 ACS that manages routers, ONTs and other CPE devices. Add it to Claude Desktop, Cursor or any other MCP client and ask in plain words: which devices stopped informing last night, what firmware serial 000003 runs, reboot the ones tagged `pilot`. The assistant reads and acts through your GenieACS NBI with 9 resources and 15 tools; one Go binary, no database of its own. Start with [Getting started](getting-started.md), then [Usage](usage.md) for what the assistant can read and do.

<div class="grid cards" markdown>

-   :material-download: **[Getting started](getting-started.md)**

    ---

    npm, Docker Compose or a local build, a demo ACS with simulated devices, and what the first exchange looks like.

-   :material-connection: **[Connect your client](configuration.md#client-configuration)**

    ---

    The `mcpServers` block for Claude Desktop, Cursor and Claude Code over stdio, and the `url` block for a server you already run over HTTP.

-   :material-chat-question-outline: **[Usage](usage.md)**

    ---

    Example prompts, the 9 resources, the 15 tools with their arguments, and which of them change a device or the ACS.

-   :material-format-list-bulleted: **[Configuration](configuration.md)**

    ---

    Every environment variable with its default, and the HTTP transport's security model.

</div>

## What the assistant sees

![MCP Inspector connected to genieacs-mcp: the search_devices tool run with the query _tags residential, and the result listing simulated Huawei BM632w devices with their ids, manufacturer, last inform and tags](images/screenshots/search-devices.png)

An MCP client sees 9 resources it can read (`genieacs://devices/list`, `genieacs://device/{id}`, tasks, faults, a file, the file list, presets, provisions, virtual parameters) and 15 tools it can call. `search_devices` takes a MongoDB-style filter, so "devices tagged residential" or "devices that last informed before yesterday" is one call. The tool list, the resource catalogue and a `set_parameter` call are shown on [Usage](usage.md).

## Read versus act

- `search_devices`, `get_parameter` and the nine resources only read the ACS; `get_parameter` answers from the ACS cache without contacting the device.
- The other thirteen tools queue a task on a device (reboot, factory reset, firmware download, refresh or set a parameter), wake it with a connection request, or change the ACS (tags, presets, provisions, virtual parameters, tasks, faults). GenieACS sends the connection request at once, so a reachable device runs the task within seconds.
- Each tool's annotations say whether it reads, acts, or destroys something, so a client can ask before the ones that act. `GENIEACS_READ_ONLY=true` serves only the two reading tools, and `GENIEACS_TOOLS` serves only the tools you name; see [Configuration](configuration.md). [Usage](usage.md#tools) marks every tool.
- Read-only mode holds twice: the acting tools are never registered, and the NBI client refuses every request that is not a `GET` before it leaves the process. A test calls every acting tool in read-only mode and fails if one request reaches GenieACS.
- Every call to an acting tool writes one JSON line to an audit log: the tool, the device, the arguments with Wi-Fi keys and passwords redacted, the outcome and the task id. Calls the server refuses, such as a write in read-only mode, are logged too. See [Configuration](configuration.md#audit-log).

## How it runs

```mermaid
flowchart LR
    C[MCP client<br/>Claude Desktop, Cursor, Claude Code]
    S[genieacs-mcp<br/>one Go binary]
    N[GenieACS NBI<br/>port 7557]
    D[CPE devices<br/>TR-069]
    C <-->|MCP over stdio or HTTP /mcp| S
    S <-->|HTTP| N
    N <-->|CWMP| D
```

- Over stdio the client starts the binary itself; that is what `npx -y genieacs-mcp` does, and it is the mode for a local client.
- Over HTTP the binary serves `/mcp` on `127.0.0.1:8080`. Listening on any other address requires `MCP_AUTH_TOKEN`, and every request's `Host` and `Origin` are checked against DNS rebinding. See [Configuration](configuration.md).
- One static binary for Linux, macOS and Windows on amd64 and arm64, also an npm package and the Docker image `drumsergio/genieacs-mcp`, one version number for all three.

## What it does not do

- It does not talk to devices directly. Everything goes through the GenieACS NBI, so a device the ACS cannot reach (NAT, offline) fails the same way it would in the GenieACS UI: a `connection_request` returns 504 and a queued task waits.
- It reports whether a task ran but not its effect. A task tool answers `done` when the device ran the task during the call and `queued` when it waits for the next inform; the device's own state, read afterwards from `genieacs://device/{id}`, is the proof of the result.
- It does not store anything. No database, no cache of its own; `get_parameter` reads the ACS's cache.
- It does not upload or delete files on the ACS; `genieacs://files/list` reads what is stored. Uploads are on the [roadmap](https://github.com/GeiserX/genieacs-mcp/blob/main/ROADMAP.md).

## Getting help

- A call fails with 403 `untrusted Host header`: the client reached the server with a `Host` the server does not know; add it to `MCP_ALLOWED_HOSTS` on [Configuration](configuration.md).
- A call fails with 401: the server has `MCP_AUTH_TOKEN` set and the client sent no `Authorization: Bearer` header; see [Connect your client](configuration.md#client-configuration).
- `initialize` succeeds and every read fails with a connection error: `ACS_URL` points at the wrong host or port; [Getting started](getting-started.md#first-run) shows what that looks like. An `ACS_URL` that is not an `http://` or `https://` URL stops the server at startup with a message.
- A call fails with `ACS error 401`: GenieACS, or the proxy in front of it, refused `ACS_USER` and `ACS_PASS`.
- Something else: open an [issue](https://github.com/GeiserX/genieacs-mcp/issues) with the server's log lines. A security problem goes through the [security policy](https://github.com/GeiserX/genieacs-mcp/blob/main/SECURITY.md), never a public issue.
- Building, testing with MCP Inspector and sending a fix: [Development](development.md). The GenieACS family, other MCP servers and where this one is listed: [Related projects](related.md).

## Useful tools & discounts

Mini PCs to run GenieACS at home, a VPS to run it with this MCP server, and other tools from the same author: see [Tools & Discounts](tools.md).

## License

genieacs-mcp is released under the [GPL-3.0-or-later](https://github.com/GeiserX/genieacs-mcp/blob/main/LICENSE) license. It is built on [mcp-go](https://github.com/mark3labs/mcp-go).
