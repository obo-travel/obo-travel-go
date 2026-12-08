# Changelog

## 0.1.0

First release.

- `obotravel.Client`: one method for each of the 14 public search tools of the MCP server, plus `CallTool`, `ListTools`, `Initialize`, `Notify` and `Ping`. Every method takes a `context.Context`. Standard library only.
- Argument structs for every tool, with pointer fields where an explicit `false` or `0` must be sent. Typed results that tolerate unknown and missing fields and keep the structured answer in `Raw`.
- Errors as `*ToolError` and `*TransportError`, usable with `errors.As`, with `Retryable` and `RetryAfter`. Nothing retries or waits.
- Optional personal key sent in `X-OBO-Key`: refused over plain http to a remote host, never shown by any `fmt` verb or in error text.
- Redirects are never followed and answers are capped at 8 MB.
- `cmd/obo`: a single binary command line on the `flag` package.
- Runnable examples and a test suite that runs against an in-repo mock server.
