module github.com/telesapr/telesapr

go 1.27.0

toolchain go1.27.5

require (
	github.com/andybalholm/brotli v1.2.7
	github.com/go-gl/gl v0.0.0-20260331235117-4566fea9a276
	github.com/modelcontextprotocol/go-sdk v1.8.0
	github.com/reeflective/readline v1.3.0
	github.com/takigo/takigo v0.5.2
	github.com/traefik/yaegi/v2 v2.0.2
)

require (
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/mod v0.42.0 // indirect
	golang.org/x/sync v0.24.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/telemetry v0.0.0-20261009151841-97e8ea77aa2a // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	golang.org/x/vuln v1.8.0 // indirect
)

tool (
	github.com/traefik/yaegi/v2/cmd/hostexport
	golang.org/x/vuln/cmd/govulncheck
)

replace github.com/traefik/yaegi/v2 => github.com/telesapr/yaegi/v2 v2.0.3-0.20261224083828-31a819c332b8

// Copies of two modules without what this program has no use for, which
// brings net/http, crypto/tls and encoding/gob with it: third_party/README.md.
replace (
	github.com/andybalholm/brotli => ./third_party/brotli
	github.com/modelcontextprotocol/go-sdk => ./third_party/go-sdk
)
