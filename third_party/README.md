# Trimmed copies of two modules

`go.mod` replaces the modules here with these copies. Each is the release named below with files
and a few lines taken out: what TeleSAPR has no use for, and what brought `net/http`, `crypto/tls`,
`crypto/x509` and `encoding/gob` into the programs. Without them the command line is 3.6 MB smaller and the window 1 MB.

| Copy | From | Taken out |
|---|---|---|
| `brotli` | github.com/andybalholm/brotli v1.2.7 | everything but the decoder, which `pkg/ttf` reads WOFF2 fonts with |
| `go-sdk` | github.com/modelcontextprotocol/go-sdk v1.8.0 | the transports over HTTP (`sse.go`, `streamable*.go`, `event.go`), OAuth, the check of a tool's `x-mcp-header`, which is about HTTP headers, the examples and the tests |

What else changed in `go-sdk`:

- `internal/json` reads with the standard library's `encoding/json/v2`, in place of
  github.com/segmentio/encoding. Names of fields still match only in the case they have;
- the cursor of a list in pages is the name it stands for in base64, no longer in gob;
- `RequestExtra` has no `TokenInfo` and no `Header`.

TeleSAPR's server speaks over standard input and output and over a local socket (`doc/dev-notes/mcp.md`),
so it needs none of that.

`govulncheck` does not match advisories against a module replaced by a directory: look at the
releases of both by hand. To go back to the released modules, take the `replace` out of `go.mod`
and run `make tidy`. To move to a new release, copy its files and take the same out again; the tests
of `pkg/mcpserver`, `cmd/telesapr-cli` and `pkg/ttf` cover what is used.
