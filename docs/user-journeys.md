---
title: "User journeys tested across npm, binary, and Docker"
description: "Walkthrough results of genieacs-mcp across npm, Go binary, and Docker over stdio and HTTP, covering read-only mode, audit logs, and readiness probes."
---

# User journeys

This page records how genieacs-mcp behaves for the people who use it, walked on its real surfaces. Each
run updates it. The last run was on 2026-12-14, on the 0.5.0 branch, against GenieACS 1.2.16.6 with
MongoDB 9.0.4 and one simulated Huawei BM632w (`drumsergio/genieacs-sim-container:1.0.1`).

## How this run worked

One agent walked every journey and also wrote the fixes. The agent had read the source, so no walk here
is blind. A blind walk by a separate agent, or by a person, is still to do. Each journey below therefore
counts as "done with help" at best. The evidence is the exact text each surface printed.

## Surfaces and personas

| Surface | Entry point | Found in |
|---|---|---|
| npm, stdio | `npx -y genieacs-mcp` | README, Getting started |
| Binary, stdio | `TRANSPORT=stdio genieacs-mcp` | Configuration |
| Binary, HTTP | `http://127.0.0.1:8080/mcp`, `/healthz`, `/readyz` | Configuration, Getting started |
| Docker, stdio and HTTP | `drumsergio/genieacs-mcp:v0.5.0` | README, Getting started |
| Demo stack | genieacs-container's `docker-compose.yml` | README quick start |
| Docs site | https://geiserx.github.io/genieacs-mcp/ | README |

- New user: has a GenieACS and an MCP client, and wants the assistant to list devices.
- ISP operator: runs the server against live customer devices, needs read-only mode and an audit trail.
- Self-hoster: runs the Docker image over HTTP behind a remapped port or a proxy.

## Journeys

| # | Persona | Goal | Surface | Outcome | Time to first useful result |
|---|---|---|---|---|---|
| 1 | New user | Start the demo ACS from the README | Demo stack | Not reached on this machine: it has no `docker compose`. The containers were started one by one with the same images | - |
| 2 | New user | List the devices and read a firmware version | Binary, stdio, 2024-11-05 | Done | under 1 s |
| 3 | New user | The same through the published package | npm, stdio (0.4.3, cold cache) | Done | 2 s |
| 4 | ISP operator | Rename a Wi-Fi network and see the change recorded with the key hidden | Binary, stdio | Done. The audit line shows `[REDACTED]` for `KeyPassphrase`, the task id and `status: done` | under 1 s |
| 5 | ISP operator | Run read-only and confirm nothing can write | Binary, stdio, 2026-07-28 | Done. `tools/list` shows 2 tools, `reboot_device` and `factory_reset` answer "tool not found", and the refusals are in the audit log | under 1 s |
| 6 | ISP operator | Clear a fault and retry a failed task | Binary, stdio | Done after fix 1 and fix 2 | under 1 s |
| 7 | Self-hoster | Serve HTTP from the container on host port 28080 | Docker, HTTP | Done with a minor issue before fix 3, done after it | under 2 s |
| 8 | Self-hoster | Probe readiness, then stop GenieACS | Binary, HTTP | Done: `/readyz` went from `200 ok` to `503 GenieACS unreachable` | 5 s for the failure |
| 9 | New user | Start with a wrong `ACS_URL`, a wrong password, an unreachable ACS | Binary, stdio | Done. Each message names what to check | at startup, or on the first call |
| 10 | New user | Bad input: `$where`, invalid JSON, a short tuple, a missing argument, an unknown tool | Binary, stdio | Done. Each call fails with a message that says what to change | under 1 s |

## Findings

| # | Severity | Finding | Status |
|---|---|---|---|
| 1 | blocker (a status that says something false) | Deleting a preset, provision, virtual parameter or fault that does not exist answered "deleted" or "cleared". GenieACS answers 200 to those deletes | Fixed in [#98](https://github.com/GeiserX/genieacs-mcp/pull/98). Re-walked: "ACS error 404: GenieACS has no preset with id "nope"" |
| 2 | major | `retry_task` with an unknown task id hung for the whole `ACS_TIMEOUT`. GenieACS never answers that request | Fixed in #98. Re-walked: an immediate 404 |
| 3 | minor | Behind a remapped port, every HTTP call got 403 `forbidden: untrusted Host header`, with no hint | Fixed in #98. Re-walked: the 403 names `127.0.0.1:28080` and `MCP_ALLOWED_HOSTS`, and with that setting the call gets 200 |
| 4 | minor | The README quick start did not create the `.env` with `GENIEACS_UI_JWT_SECRET` that the demo compose file requires | Fixed in #98 (docs) |
| 5 | minor | With stdin piped and closed at once, calls still in flight are cancelled. MCP clients keep stdin open | NEEDS-FIX, owner: maintainer (mcp-go behaviour). See [Tidy report](tidy-report.md#decisions-for-the-owner) |
| 6 | minor | genieacs-container's `mcp` compose profile pins `v0.3.3` and listens on loopback inside its container | NEEDS-FIX in genieacs-container, owner: maintainer |

## Unverified areas

- No walk was blind: the walking agent had read the source.
- `docker compose` was not on the walking machine, so the compose journey ran as single `docker run`
  containers.
- The simulated device fails a reboot with fault `cwmp.9000 Method not supported`. A real device would
  reboot. The fault path was walked, and the reboot itself was not.
- Mutual TLS was tested with an in-process TLS server in the test suite, not against a real proxy in
  front of GenieACS.
- No MCP client application (Claude Desktop, Cursor, VS Code) was driven. A script spoke JSON-RPC to the
  server over stdio and HTTP the same way those clients do.

## What held

- Both protocol eras, over stdio and over HTTP, from one binary.
- Read-only mode, on the binary and in the Docker image, with the audit log recording the refused writes.
- The HTTP Host check, the bearer token (401 without it) and the non-loopback rule (startup stops without
  a token).
- The published npm package from a cold cache.

## What an agent cannot judge

An agent cannot judge how an operator feels about the wording of the errors. It cannot judge how the
audit log fits a real SIEM either. Real CPE models and firmware, and the number of calls a real assistant
makes for a real question, need real users.

## Your own walk

Try the quick start on your own GenieACS. Tell us where you paused, guessed, waited, or saw a result you
did not trust: open an [issue](https://github.com/GeiserX/genieacs-mcp/issues).
