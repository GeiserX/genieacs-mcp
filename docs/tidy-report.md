---
title: "Repository tidy report, audit findings, and test guards"
description: "Audit log of the 0.5.0 sweep covering code layout, correctness and security fixes, regression guards, CI checks, and open maintainer decisions."
---

# Tidy report, 0.5.0

This report records the sweep that led to 0.5.0. It lists what was checked and what changed. It also
lists the guards that keep the fixed problems away, and what is left for a decision. The user journeys are in
[User journeys](user-journeys.md).

How it ran: one agent ran every audit lens and every fix, on 2026-12-14, from commit `104a86a` (0.4.3 plus
a tracker fix). No second agent verified the findings. The tests, the guard red proofs and the walks
against a real GenieACS are the evidence for each finding.

## Map

| Path | What it holds |
|---|---|
| `cmd/server/` | The entry point. `setup` reads the environment, `newMCPServer` registers the resources and tools, and `run` serves stdio or stateless HTTP (`/mcp`, `/healthz`, `/readyz`) |
| `internal/tools/` | One file per tool. `tools.All()` is the registry |
| `internal/resources/` | The read-only resources |
| `internal/audit/` | The audit log (new in 0.5.0) |
| `client/` | The GenieACS NBI client, also importable by other Go code |
| `config/` | Environment loading and validation, also importable |
| `version/` | Build metadata set by the linker |
| `install.js`, `run.js`, `postinstall.js` | The npm wrapper that downloads and checks the release binary |
| `.github/` | CI, release, docs site, registry publishing, Dependabot |
| `docs/`, `zensical.toml`, `overrides/` | The documentation site |

Out of scope:

- `.beads/`: the issue tracker, managed by `bd`.
- `go.sum`: changes only through `go mod tidy`.
- `docs/images/`: binary assets.
- `LICENSE` and `SECURITY.md`: policy text.

## Baseline

On `104a86a` every check passed:

- `gofmt -l .` printed nothing, and `go vet ./...` was clean.
- `go test -race ./...` passed: client 90.2%, cmd/server 88.5%, config, resources and version 100%,
  tools 96.4%.
- `node --test` passed 5 of 5.
- `govulncheck` found no called vulnerability. It found two advisories, GO-2026-6629 and GO-2026-5970, in
  `golang.org/x/text` 0.14.0 in the module graph, in code the server does not call.

## Contract

The contract is what a user or another program sees. In 0.4.3 it is:

- the 7 resources and the 12 tools, with their names, arguments, annotations and output schemas
- the environment variables on [Configuration](configuration.md)
- the stdio and stateless HTTP transports, MCP 2026-07-28 back to 2024-11-05, and the HTTP security checks
- the exported Go API of `client` and `config`
- the npm package, the Docker image and `server.json`.

After the sweep, every item in that list still works as it did. The intended changes are:

- Added: 3 tools, 2 resources, 5 environment variables, 2 HTTP probes, the audit log, and the exported
  `client.StatusError`, `client.ErrReadOnly`, `SetReadOnly`, `ReadOnly`, `SetTLSConfig`, `FactoryReset`,
  `DeleteFault`, `ListFiles`, `ListVirtualParameters`, `PutVirtualParameter`, `DeleteVirtualParameter`,
  `Ping`, `ACSConfig.Validate`, `ACSConfig.TLSConfig`, `AuditConfig` and `LoadAuditConfig`.
- Bug fixes, each with a regression test:
  - A delete of a missing item now fails. It reported success.
  - A retry of an unknown task fails at once. It hung until the timeout.
  - A malformed `ACS_URL` stops the server at startup. Every call failed later with a vague message.
- Message text: NBI errors add a hint after `ACS error <code>` and keep the GenieACS text at the end. The
  HTTP 403 names the refused value and the setting to change.

The Go API of `client` kept every exported name and signature. The `client` methods return the same
values, and the error of a status of 400 or above is now a `*client.StatusError` (its text changed as
described above).

## Findings

Each finding names its lens and says whether its fix stays inside the contract.

| # | Lens | Finding | Evidence | Fix | Contract |
|---|---|---|---|---|---|
| 1 | Correctness | `manage_preset`, `manage_provision` and the new `manage_virtual_parameter` and `delete_fault` reported "deleted" for an item that did not exist | GenieACS 1.2.16 answers 200 to `DELETE /presets/nope`, `/provisions/nope`, `/virtual_parameters/nope` and `/faults/nope:default` | The client looks the item up first and returns a 404 `StatusError` | Bug fix |
| 2 | Correctness | `retry_task` with an unknown id waited the whole `ACS_TIMEOUT` (30 s) | GenieACS never answers `POST /tasks/<unknown>/retry` (curl exit 28) | Same lookup first | Bug fix |
| 3 | Boundaries | A malformed `ACS_URL` such as `localhost:7557` started the server, and every call then failed with "the request to the GenieACS NBI failed" | `url.Parse` accepts it with scheme `localhost` | `ACSConfig.Validate` at startup | Bug fix |
| 4 | Security | Read-only mode depended on one filter in `selectTools`, and nothing below it stopped a write | Code reading | `ACSClient.SetReadOnly` refuses every non-GET with no network traffic | Inside |
| 5 | Security | Nothing recorded what an assistant did on the ACS | No log line per tool call | `internal/audit` | Added |
| 6 | Error handling | NBI errors were `ACS error 401: <body>` with no hint | `client/acs.go` before the change | `StatusError` with a hint per status | Message text |
| 7 | Dependencies | `golang.org/x/text` 0.14.0 carried GO-2026-6629 and GO-2026-5970, and mcp-go was two releases behind | `govulncheck -show verbose`, `go list -m -u all` | Upgraded. govulncheck now reports none in the module graph | Inside |
| 8 | Duplication | `manage_provision` held a put/delete handler that the new virtual parameter tool needed too. Three list resources repeated one body | `provision.go`, `presets.go`, `provisions.go`, `catalogue.go` | `scriptHandler` and `addList` | Inside |
| 9 | Build and CI | No linter beyond `go vet`, no licence check, no coverage floor | `ci.yml` | `lint` and `licenses` jobs and a 90% floor | Inside |
| 10 | Build and CI | Release notes came from the commit list, and the repo had no `CHANGELOG.md` | `release.yml`, repo root | `CHANGELOG.md` and `.github/scripts/release-notes.sh` | Inside |
| 11 | Docs | The README quick start skipped the `GENIEACS_UI_JWT_SECRET` that the demo compose file requires | The compose file refuses to start without it | One line added to the quick start | Docs |
| 12 | Usability | Behind a remapped port, the HTTP transport answered 403 `untrusted Host header` with no hint | Walk 7 in [User journeys](user-journeys.md) | The 403 names the value and `MCP_ALLOWED_HOSTS` | Message text |

## Guards

Each guard was run once against the problem it guards and went red.

| Guard | What it stops | Red proof |
|---|---|---|
| `TestReadOnly_NoToolCanWrite` (`cmd/server`) | A write reaching GenieACS in read-only mode | With the read-only filter in `selectTools` disabled, it failed and listed 13 tools that are not read-only. With the client guard disabled, it failed: "read-only mode sent writes to GenieACS: [POST /devices/d/tasks ... DELETE /faults/d:default]" |
| `TestReadOnlyRefusesEveryWriteWithoutTraffic` (`client`) | A client write method that skips the guard | Failed with the client guard disabled |
| `TestAllTools_declare_title_and_accurate_hints` | A new tool without reviewed annotations | Failed for `manage_virtual_parameter` and `delete_fault` before their expectations were added |
| `TestDeletesOfMissingItemsAre404s`, `TestDeleteFault` | A delete that reports success for a missing item | Fail without the lookup |
| `TestRedact`, `TestAudit_LogsWritesThroughTheServer` | A secret in the audit log | Each checks that `hunter2` and the other test secrets never appear |
| CI `lint` (golangci-lint 2.16.0, `.golangci.yml`) | Unchecked errors, non-wrapping `%v` of an error, bodies left open, requests without a context | Its first run reported 6 issues, among them a real `%v` that should wrap |
| CI `licenses` (go-licenses 2.0.1) | A GPL, LGPL, MPL or unknown licence among the linked dependencies | Without `--ignore` of this module it failed: "Not allowed license 'GPL-3.0' found for library 'github.com/geiserx/genieacs-mcp'" |
| CI coverage floor | A change that ships untested code | The same `awk` check exits 1 for 85.0 and 0 for the real 94.9 |
| `release-notes.sh` in `check-version` | A tag with no CHANGELOG entry | `release-notes.sh v0.4.9` exits 1 with "CHANGELOG.md has no '## 0.4.9 ' entry" |

## Decisions for the owner

1. **Piped stdin cancels calls in flight.** `printf '<initialize>\n<resources/read>\n' | genieacs-mcp`
   answers the read with "the request was cancelled before GenieACS answered". mcp-go's stdio server
   cancels open requests when stdin reaches EOF, on purpose. 0.4.3 does the same. MCP clients keep stdin
   open, so only one-shot shell pipes meet it.
   Accept when a one-shot pipe gets every answer: an mcp-go option to drain on EOF, or a wrapper that
   counts open requests.
2. **The demo compose file in genieacs-container pins `drumsergio/genieacs-mcp:v0.3.3`** for its `mcp`
   profile, and that profile listens on loopback inside its container. That repo is out of scope here.
   Accept when its `mcp` profile runs the current tag with `MCP_LISTEN_ADDR=0.0.0.0:8080` and a token.
3. **GenieACS never answers a retry of an unknown task.** This server now checks first. Upstream
   GenieACS should answer 404. Accept when an issue goes to `genieacs/genieacs` with the curl
   reproduction from finding 2.
4. **File uploads.** `upload_file` and `delete_file` stay on the roadmap. Firmware images are large, and
   sending them through a model's tool arguments is the wrong path. Accept when a design names where the
   bytes come from, such as a URL that the server fetches.

## Pull requests

- The sweep, the fixes and 0.5.0: [#98](https://github.com/GeiserX/genieacs-mcp/pull/98).
