---
paths:
  - "pkg/script/**"
  - "pkg/mcpserver/**"
  - "cmd/telesapr-cli/**"
  - "examples/**"
---

# Scripting, the command line and MCP

- A feature has a method on `pkg/script/api`, on the menu it belongs to (`doc.Features.Extrude`
  is Features > Extrude), to create it, to read and change every parameter the text window shows
  and to query the result, with a doc comment: `help()`, `docs.json.gz` and the reference page come
  from it. Then `make generate` (the yaegi symbol tables in `pkg/script/symbols`, through
  `scripts/generate-symbols.sh`) and `make generate-check` passing.
- An example under `examples/scripts/<name>` runs with `telesapr-cli run` and no arguments in a
  directory of its own (`TestExamplesRun` in `cmd/telesapr-cli`); a `lib` folder beside it is
  its script library. Each guide page is built on one. Its first comment sentence is its title
  in `help("examples")` and api_help (`examples/embed.go`, `TestListHasEveryExample`).
- Scripts run in yaegi v2 (`vm.Session`), from the fork `github.com/telesapr/yaegi`
  (branch `telesapr`; its `docs/TELESAPR.md` says what it adds). A fault of the interpreter is
  mended there, with a test in `tests/host`, not worked round here. To try a change, point the
  `replace` in `go.mod` at a checkout; once it is pushed, take it with `go mod edit
  -replace github.com/traefik/yaegi/v2=github.com/telesapr/yaegi/v2@<commit>`, `go mod tidy` and
  `make generate`. Lengths are mm, angles degrees. A test in `pkg/script/api` covers misuse as
  well as use, as `TestMisuse` does.
- A model written back as the script that builds it is `TestScriptRoundTrip` (`pkg/script`);
  `TELESAPR_SCRIPT_OUT=dir` keeps the scripts that fail to come back.
- `telesapr-cli regenerate` writes its result over the input file: work on a copy.
- The MCP server is `telesapr-cli mcp` (`pkg/mcpserver`, backends in `pkg/script/agent`,
  `doc/dev-notes/mcp.md`): tools, prompts (`pkg/mcpserver/prompts.go`) that carry what the
  tools give, and resources (`pkg/mcpserver/resources.go`), all through the same `agent.Backend`; a call a tool description or a prompt names is
  checked by `TestDescriptionsNameRealCalls`. The primer an AI model reads first is `api_help` with no name, and
  the user's page is `doc/guide/ai.md`. The socket protocol has a version: a change to a message
  bumps it in the command and the window together. Recorded sessions under `testdata/mcp` replay
  in tests.
