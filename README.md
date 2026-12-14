# aeo-sdk-go

[![Go Reference](https://pkg.go.dev/badge/github.com/mizcausevic-dev/aeo-sdk-go.svg)](https://pkg.go.dev/github.com/mizcausevic-dev/aeo-sdk-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/mizcausevic-dev/aeo-sdk-go)](https://goreportcard.com/report/github.com/mizcausevic-dev/aeo-sdk-go)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](https://opensource.org/licenses/MIT)

Go SDK for the [AEO Protocol v0.1](https://github.com/mizcausevic-dev/aeo-protocol-spec) — parse, build, validate, and fetch AEO declaration documents. **Zero non-stdlib dependencies.**

## Install

```bash
go get github.com/mizcausevic-dev/aeo-sdk-go@v0.4.0
```

## Quickstart

```go
package main

import (
    "context"
    "fmt"
    "log"

    aeo "github.com/mizcausevic-dev/aeo-sdk-go"
)

func main() {
    // Fetch and parse from a live well-known URL
    doc, err := aeo.FetchWellKnown("https://mizcausevic-dev.github.io")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(doc.Entity.Name)                              // "Miz Causevic"
    fmt.Println(doc.ClaimIDs())                               // [current-role location ...]
    fmt.Println(doc.FindClaim("years-experience").Value)      // 30

    // Check the schema rules (required members, enums, formats, patterns)
    if err := doc.Validate(); err != nil {
        log.Fatal(err) // *aeo.ValidationError lists every issue with its JSON path
    }

    // Parse from bytes
    doc2, _ := aeo.ParseDocumentString(`{"aeo_version":"0.1", ...}`)

    // Custom HTTP client with context
    ctx := context.Background()
    client := aeo.DefaultClient()
    _, _ = client.FetchWellKnown(ctx, "https://example.com")

    _ = doc2
}
```

## What it does

- **Parse**: `ParseDocument(bytes)`, `ParseDocumentString(s)`, `LoadDocument(path)`. All use `json.DisallowUnknownFields` and reject data after the JSON document
- **Validate**: `doc.Validate()` checks every rule in `aeo.schema.json` (required members, `aeo_version` const, enums, `uri` and `date` formats, the claim ID pattern, `minItems` / `minLength` / `minimum`, the conditional audit fields) plus claim ID uniqueness from SPEC.md 4.4. It returns a `*ValidationError` listing each issue with its JSON path. For parsed documents it also catches what Go's decoder hides: a claim missing `value` or `predicate`, a `null` where the schema forbids it, and `freshness_window_days: 0`.
- **Build**: `Document`, `Entity`, `Authority`, `Claim`, `Verification`, `CitationPreferences`, `AnswerConstraints`, `Audit` are all exported struct types with proper JSON tags
- **Serialize**: `doc.Marshal()` returns pretty-printed JSON. `"valid_until": null` (ongoing) survives a parse and marshal round trip via `Claim.ValidUntilOngoing`.
- **Fetch**: `aeo.FetchWellKnown(origin)` does HTTP discovery against `/.well-known/aeo.json` at the origin root with `Accept: application/aeo+json, application/json`. Either response media type is accepted. Redirects follow SPEC.md 3.2: at most one 301 or 302, same origin only; anything else fails with `ErrRedirectRejected`. Response bodies are capped at 1 MiB by default (`Client.MaxBodyBytes`). Custom `Client` lets you bring your own `*http.Client` and pass a `context.Context`. Use the default client only for trusted origins.
- For untrusted origins, use `aeo.PublicClient().FetchWellKnown(ctx, origin)`. This opts into HTTPS, direct public-address dialing without environment proxies and a JSON media type check. Apply your own domain allowlist and outbound network policy. Build with patched Go, such as 1.27.5 or later.
- `ParseDocument` and `LoadDocument` cap input at 1 MiB. Network fetches use the configured client limit. All reject duplicate members, invalid UTF-8 and nesting beyond 128 levels. Use `doc.ValidateHTTPS()` for a stricter link policy before web use. Schema-only `Validate()` still accepts absolute URIs such as URNs. Neither validates arbitrary text or HTML inside claims.
- **Query**: `doc.ClaimIDs()`, `doc.FindClaim(id)`, and the spec defaults `claim.EffectiveConfidence()` (absent means `high`) and `doc.EffectiveEvidence(claim)` (absent means `authority.primary_sources`)

## Spec compatibility

Implements AEO Protocol spec version **0.1.0** (`aeo.SpecVersion`, documents with `aeo_version` "0.1"), tested against [aeo-protocol-spec@008bffe](https://github.com/mizcausevic-dev/aeo-protocol-spec/tree/008bffe0a1797faad86c8f0d36ffa0c0939e8c74).

**Conformance suite.** The spec's canonical examples are vendored unmodified in [`testdata/spec/`](testdata/spec/) (source commit and MIT license noted in its README). `go test` parses and validates each one, requires it to pass, and checks that a marshal round trip keeps its meaning. `validate_test.go` adds 36 negative cases, each a spec example broken in one rule (schema, or claim ID uniqueness from SPEC.md), and asserts `Validate` reports it at the right path. To check the vendored copies against a newer spec checkout: `AEO_SPEC_DIR=/path/to/aeo-protocol-spec go test -run TestSpecExamplesMatchUpstream ./...`

## Conformance

Supports the AEO Protocol at **conformance Level 1 (Declare)**. `Validate` checks that Level 2 and Level 3 audit fields are present and well formed; it does not verify the detached JWS (Level 2) or post audit reports (Level 3).

## Dependencies

None. Uses only the standard library: `encoding/json`, `net/http`, `net/url`, `context`, `io`, `regexp`, `time`.

## Development

```bash
go vet ./...
go test -race -v ./...
go build ./...
```

## Specification

Full spec at [github.com/mizcausevic-dev/aeo-protocol-spec](https://github.com/mizcausevic-dev/aeo-protocol-spec).

## License

MIT-licensed. Free for commercial and non-commercial use with attribution. The AEO Protocol specification this SDK implements is also MIT (see [aeo-protocol-spec](https://github.com/mizcausevic-dev/aeo-protocol-spec)).

## Kinetic Gain Protocol Suite

| Spec | Implementation |
|---|---|
| [AEO Protocol](https://github.com/mizcausevic-dev/aeo-protocol-spec) | [aeo-sdk-python](https://github.com/mizcausevic-dev/aeo-sdk-python) · [aeo-sdk-typescript](https://github.com/mizcausevic-dev/aeo-sdk-typescript) · [aeo-sdk-rust](https://github.com/mizcausevic-dev/aeo-sdk-rust) · **aeo-sdk-go** (this) · [aeo-cli](https://github.com/mizcausevic-dev/aeo-cli) · [aeo-crawler](https://github.com/mizcausevic-dev/aeo-crawler) |
| [Prompt Provenance](https://github.com/mizcausevic-dev/prompt-provenance-spec) | — |
| [Agent Cards](https://github.com/mizcausevic-dev/agent-cards-spec) | — |
| [AI Evidence Format](https://github.com/mizcausevic-dev/ai-evidence-format-spec) | — |
| [MCP Tool Cards](https://github.com/mizcausevic-dev/mcp-tool-card-spec) | — |

---

**Connect:** [LinkedIn](https://www.linkedin.com/in/mirzacausevic/) · [Kinetic Gain](https://kineticgain.com) · [Medium](https://medium.com/@mizcausevic/) · [Skills](https://mizcausevic.com/skills/)
