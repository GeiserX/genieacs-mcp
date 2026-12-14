# Roadmap

> Tracks planned features, improvements, and ideas for genieacs-mcp.
> Items are roughly ordered by priority within each section. Contributions welcome.

---

## Next - Files & Monitoring

- [ ] **`upload_file` tool** - Upload firmware/config files to GenieACS (PUT /files with binary body and metadata headers)
- [ ] **`delete_file` tool** - Remove files from GenieACS storage (DELETE /files/{name})
- [ ] **`genieacs://device/{id}/summary` resource** - Return only key fields (manufacturer, model, firmware, IP, last inform) without the full device document
- [ ] **Prometheus metrics** - Expose request counts, latencies, and error rates at `/metrics`
- [ ] **Task and fault paging** - Page `genieacs://tasks/{id}` and `genieacs://faults/{id}` for devices with long histories
- [ ] **Object tasks** - `addObject` / `deleteObject` (port forwards, extra SSIDs)

## Ongoing - Quality & DX

- [ ] **Docker Compose dev environment** - Spin up GenieACS + simulator + MCP server for local development

## Ideas / Backlog

- [ ] **Device diff tool** - Compare parameter trees between two devices
- [ ] **Bulk reboot tool** - Reboot multiple devices matching a filter in a single call
- [ ] **Audit log resource** - Expose the audit log itself to the client via MCP
- [ ] **Multi-ACS support** - Connect to multiple GenieACS instances from a single MCP server
- [ ] **SSE transport** - Server-Sent Events transport as an alternative to stdio and HTTP
- [ ] **OpenTelemetry tracing** - Distributed tracing across MCP client -> MCP server -> ACS

## Done

- [x] Core MCP server with stdio and HTTP transports
- [x] `reboot_device`, `download_firmware`, `refresh_parameter` tools
- [x] `genieacs://device/{id}`, `genieacs://file/{name}`, `genieacs://tasks/{id}`, `genieacs://devices/list` resources
- [x] npm distribution with platform-specific Go binary download
- [x] Docker multi-arch image (linux/amd64, linux/arm64)
- [x] CI with tests and codecov
- [x] GoReleaser-based release pipeline
- [x] Published to Official MCP Registry, Glama, MCPServers.org, mcp.so, ToolSDK, awesome-mcp-servers
- [x] Rich TDQS-compliant tool and resource descriptions (purpose, guidelines, limitations, examples)
- [x] Dynamic MCP server version from build metadata (no more hardcoded version string)
- [x] `set_parameter`, `get_parameter` tools — full TR-069 parameter read/write
- [x] `manage_preset`, `manage_provision` tools — preset and provision CRUD
- [x] `genieacs://presets/list`, `genieacs://provisions/list`, `genieacs://faults/{id}` resources
- [x] `search_devices` tool — MongoDB-style device queries
- [x] `tag_device` tool — add/remove device tags
- [x] `connection_request` tool — wake CPE without waiting for periodic inform
- [x] `delete_task`, `retry_task` tools — task lifecycle management
- [x] Configurable device list limit via `DEVICE_LIMIT` environment variable
- [x] MCP 2026-07-28 alongside every earlier version back to 2024-11-05, stateless HTTP, protocol tests for both eras
- [x] Configurable NBI timeout (`ACS_TIMEOUT`) and response cap (`ACS_MAX_RESPONSE_BYTES`)
- [x] Read-only mode (`GENIEACS_READ_ONLY`) and tool allowlist (`GENIEACS_TOOLS`)
- [x] Accurate tool annotations, structured tool results with output schemas, `search_devices` paging and projection
- [x] JSON audit log of acting and refused tool calls, with secrets redacted (`GENIEACS_AUDIT_LOG`, `GENIEACS_AUDIT_READS`)
- [x] Read-only mode enforced in the NBI client too, proven by a test that calls every tool
- [x] `factory_reset`, `delete_fault`, `manage_virtual_parameter` tools; `genieacs://files/list` and `genieacs://virtual_parameters/list` resources
- [x] Actionable NBI errors (401, 403, 404, 503, 504, 5xx), one GET retry, existence checks before deletes and retries
- [x] Private CA and mutual TLS to the NBI (`ACS_CA_FILE`, `ACS_CLIENT_CERT`, `ACS_CLIENT_KEY`)
- [x] `/healthz` and `/readyz` probes on the HTTP transport
- [x] golangci-lint, a licence gate and a 90% coverage floor in CI; handler tests for every tool and resource
