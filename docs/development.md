---
title: "Run Go tests, linters, license checks, and MCP Inspector"
description: "Run gofmt, go vet, race-enabled Go tests with a 90% coverage floor, golangci-lint, go-licenses, govulncheck, and MCP Inspector against a local ACS."
---

# Development

<p>
  <a href="https://codecov.io/gh/GeiserX/genieacs-mcp"><img src="https://img.shields.io/codecov/c/github/GeiserX/genieacs-mcp?style=flat-square&logo=codecov&label=Coverage" alt="Coverage"/></a>
</p>

## Testing

The checks CI runs, in the order it runs them:

```sh
gofmt -l .                                   # prints nothing when clean
go vet ./...
go test -race -coverprofile=coverage.out ./...   # CI fails below 90% total coverage
node --test                                  # the npm installer
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./...
go run github.com/google/go-licenses/v2@v2.0.1 check ./... \
  --allowed_licenses=MIT,BSD-2-Clause,BSD-3-Clause,Apache-2.0,ISC --ignore github.com/geiserx/genieacs-mcp
go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
```

The licence check keeps every linked dependency under a permissive licence. A dependency under GPL, LGPL,
MPL or an unknown licence fails it.

`TestReadOnly_NoToolCanWrite` in `cmd/server` calls every tool in read-only mode against a fake NBI and
fails if any request other than `GET` reaches it. A new tool joins that test on its own, through
`tools.All()`. Give it arguments in `argsFor`, so that the call gets past its input schema. To exercise the server by hand, point
[MCP Inspector](https://modelcontextprotocol.io/docs/tools/inspector) at it: `npx -y
@modelcontextprotocol/inspector -e ACS_URL=http://localhost:7557 npx -y genieacs-mcp`, or connect it to a
running HTTP instance at `http://127.0.0.1:8080/mcp`. The screenshots on [Usage](usage.md) were taken that way
against the demo stack in [Getting started](getting-started.md). A change to a tool's description is a change
to what every client sees; test it with a real client before merging.

## Contributing

[Open an issue](https://github.com/GeiserX/genieacs-mcp/issues/new) or a pull request.

GenieACS-MCP follows the [Contributor Covenant](http://contributor-covenant.org/version/2/1/) Code of Conduct.

## Maintainers

[@GeiserX](https://github.com/GeiserX).

## Credits

[GenieACS](https://github.com/genieacs/genieacs) – the best open-source ACS

[MCP-GO](https://github.com/mark3labs/mcp-go) – modern MCP implementation

[GoReleaser](https://goreleaser.com/) – painless multi-arch releases
