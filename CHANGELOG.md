# Changelog

Each release's GitHub Release notes are its entry here. Releases before 0.5.0 have their notes on
[GitHub Releases](https://github.com/GeiserX/genieacs-mcp/releases).

## 0.5.0 (2026-12-14)

This release is for operators who let an assistant work on live customer devices. It records what the
assistant did. Read-only mode now holds even if a tool is registered by mistake. Errors say what to fix.
Nothing that worked in 0.4.3 changes how it is called.

### Added

- **Audit log.** Every call to a tool that acts writes one JSON line. The line holds the time, tool,
  device, task id, arguments, outcome (`ok`, `error` or `refused`), task status and duration. Wi-Fi keys,
  passwords and other secret parameter values are `[REDACTED]`. Scripts and preset bodies are logged as
  their size and SHA-256. Calls the server refuses, such as a write in read-only mode or arguments that
  fail the schema, are logged too. `GENIEACS_AUDIT_LOG` sends it to stderr (the default), a file or
  nowhere. `GENIEACS_AUDIT_READS=true` adds the reading tools. Over HTTP each line carries the client's
  address.
- **Read-only mode in the client too.** With `GENIEACS_READ_ONLY=true` the NBI client refuses every
  request that is not a `GET` before it leaves the process. A test calls every tool in read-only mode
  against a fake NBI and fails if one write gets through.
- `factory_reset` tool: reset a device to factory defaults.
- `delete_fault` tool: clear a fault so its channel's tasks and provisions run again.
- `manage_virtual_parameter` tool: create, replace or delete a virtual parameter script.
- `genieacs://files/list` and `genieacs://virtual_parameters/list` resources.
- `ACS_CA_FILE`, `ACS_CLIENT_CERT` and `ACS_CLIENT_KEY`: trust a private CA and use mutual TLS to the NBI.
- `/healthz` and `/readyz` on the HTTP transport, with no token and any `Host`, for container probes.
  `/readyz` checks the NBI at most once every 5 seconds.

### Changed

- NBI errors say what to check: `401` names `ACS_USER` and `ACS_PASS`, `404` says the id or name is
  wrong, `503` says GenieACS is busy, `504` says the device did not answer. Each still starts with
  `ACS error <code>` and ends with what GenieACS said. Go callers of the `client` package get a
  `*client.StatusError` with the code.
- A `GET` to the NBI that cannot connect, or gets 502 or 503, is tried once more after 250 ms. Requests
  that change something are never retried.
- An `ACS_URL` that is not an `http://` or `https://` URL with a host stops the server at startup with a
  message, instead of failing every call later.
- A 403 from the HTTP transport's Host or Origin check names the value it refused and the setting to
  add it to.
- mcp-go 1.7.0 to 1.9.0, and `golang.org/x/text` 0.14.0 to 0.45.0, which clears GO-2026-6629 and
  GO-2026-5970 from the module graph. The minimum Go version is 1.26.

### Fixed

- Deleting a preset, provision or fault that does not exist reported success, because GenieACS answers
  200 to such a delete. It now fails with `ACS error 404` and names what was missing.
- `retry_task` with an unknown task id waited out the whole `ACS_TIMEOUT`, because GenieACS never
  answers that request. It now fails at once with `ACS error 404`.

### For maintainers

- CI runs golangci-lint, a licence gate that allows only MIT, BSD, Apache-2.0 and ISC dependencies, and a
  90% coverage floor.
- The GitHub Release notes of each tag come from this file.
