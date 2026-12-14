# Changelog

All notable changes to this project are documented here.

## [0.4.0] - 2026-12-13

### Added
- Use `PublicClient()` for untrusted origins. It requires HTTPS, a public network destination and JSON responses. The default client remains available for trusted networks.
- Call `Document.ValidateHTTPS()` to restrict web links.

### Migration
- Parsing rejects duplicate members, invalid UTF-8 and nesting deeper than 128 levels. Direct document and file parsing have a 1 MiB input limit.
- CI and release verification include Go 1.27.5. Build consumers with a patched toolchain.

### Changed
- The release workflow job now runs in the `release` environment, which only `v*` tags may deploy to.
- CI hardening, no change to the module's code or API. Every GitHub Action in `ci.yml`, `codeql.yml` and `release.yml` is pinned to a full commit SHA with its version in a comment, on the same major versions as before. Checkout steps set `persist-credentials: false`; `gh release create` authenticates through `GH_TOKEN`.
- The pinned actions are upgraded to their current major releases, still pinned to full commit SHAs with `# vX.Y.Z` comments. The release workflow's guards, `environment: release` and permissions are unchanged.
  - `actions/checkout` in `ci.yml` and `release.yml`: `v6.1.0` (`d23441a48e516b6c34aea4fa41551a30e30af803`) -> `v7.0.1` (`3d3c42e5aac5ba805825da76410c181273ba90b1`)
  - `actions/checkout` in `codeql.yml`: `v4.4.0` (`11d5960a326750d5838078e36cf38b85af677262`) -> `v7.0.1` (`3d3c42e5aac5ba805825da76410c181273ba90b1`)
  - `actions/setup-go` in `ci.yml` and `release.yml`: `v5.6.0` (`40f1582b2485089dde7abd97c1529aa768e1baff`) -> `v7.1.0` (`d8cbb8045d7f43706b9177cceb36c1f91a6644d5`)
  - `github/codeql-action/init`, `autobuild`, `analyze`: `v3.39.6` (`bd1677e6543e453c6fa94c1e3b3227af5a7d69d6`) -> `v4.39.6` (`819595899d1cfe1cc8699600736abce75d59edb3`)
- The release workflow now checks the tag before it warms the proxy or creates a GitHub Release: the tagged commit must be an ancestor of `origin/main`, the tag without its `v` must equal `SDKVersion` in `document.go`, and `go vet ./...` and `go test ./...` must pass at the tagged commit. These checks stop the GitHub Release only. The Go module proxy can index a pushed tag regardless, so the pre-tag check stays the real control.

## [0.3.0] - 2026-12-12

### Added
- `Document.Validate()` checks every rule in the spec's `aeo.schema.json`: required members, the `aeo_version` const, the entity, verification, confidence and audit-mode enums, `uri` and `date` formats, the claim ID pattern, `minItems`, `minLength`, the `freshness_window_days` minimum, and the conditional audit fields for `signature` and `endpoint` mode. It also enforces claim ID uniqueness from SPEC.md 4.4. Errors come back as `*ValidationError` with one `ValidationIssue` (JSON path plus message) per problem. Before this release the SDK parsed documents but did not validate them.
- For parsed documents, `Validate` also reports what Go's decoder cannot see in typed fields: a claim missing `value` or `predicate`, JSON `null` where the schema does not allow it, and `freshness_window_days: 0`.
- `Claim.ValidUntilOngoing` records an explicit `"valid_until": null` (the spec's "still true"), and `Marshal` writes it back. Before, the null was dropped on parse, so a round trip turned "ongoing" into "unspecified".
- `SpecVersion` constant ("0.1.0", from SPEC.md), documented as tested against spec commit `008bffe0a1797faad86c8f0d36ffa0c0939e8c74`.
- `Claim.EffectiveConfidence()` and `Document.EffectiveEvidence(claim)` apply the spec defaults (`high`; `authority.primary_sources`).
- `Client.MaxBodyBytes` and `DefaultMaxBodyBytes` (1 MiB) cap the fetched body; larger responses fail with `ErrResponseTooLarge`. A negative value or `math.MaxInt64` disables the cap. The spec sets no limit; this guards against unbounded reads.
- Conformance suite: the spec's three canonical examples are vendored in `testdata/spec/` and must parse, validate and round-trip. 36 negative cases break one rule each. `TestSpecExamplesMatchUpstream` compares the copies with a spec checkout when `AEO_SPEC_DIR` is set.

### Changed
- `FetchWellKnown` applies the SPEC.md 3.2 redirect rule: it follows at most one 301 or 302 redirect, to the same origin only, and fails with `ErrRedirectRejected` otherwise. Go's default client followed up to 10 redirects to any origin. A `CheckRedirect` set on a caller's `http.Client` still runs after the SDK check, and the caller's client is not modified.
- `WellKnownURL` keeps only the scheme and host of an absolute origin URL, so `https://example.com/blog/` resolves to `https://example.com/.well-known/aeo.json` (RFC 8615 places well-known URIs at the origin root). Userinfo is dropped too: `https://user:pass@host` used to be requested with those credentials sent as HTTP Basic auth. Input without a scheme keeps the old behavior.
- `ParseDocument` rejects data after the JSON document. It used to read the first JSON value and ignore the rest.
- `ParseDocument` rejects member names whose spelling differs from the spec only in case, such as `"CLAIMS"` or `"Answer_Constraints"`, at any level except inside a claim `value`. Go's `encoding/json` matches field names case-insensitively and `DisallowUnknownFields` does not catch variants, so those keys were decoded into the real fields and skipped the checks that `Validate` makes on the raw JSON.

### Fixed
- `SDKVersion` now reports "0.3.0". It still said "0.1.0" in the v0.2.0 release.

## [0.2.0] - 2026-05-13

### Released
- Shipped **aeo-sdk-go** as a public artifact for teams dealing with answer-engine visibility.
- Packaged the current implementation, documentation, validation flow, and proof surfaces into a repo that can be reviewed by technical and operating stakeholders.
- Clarified the core problem the project is addressing: weak semantic packaging, inconsistent structured data, and poor answer-system discoverability.

### Why this mattered
- Existing approaches in SEO crawlers, analytics platforms, and schema validators were useful for parts of the workflow.
- They still left out a review layer that connected technical content hygiene with answer readiness and citation potential.
- This release made the repo read like an operational capability rather than a narrow technical demo.

## [0.1.0] - 2026-05-12

### Shipped
- Cut the first coherent internal version of **aeo-sdk-go** with stable domain objects, review surfaces, and decision outputs.
- Established the first reviewable version of the architecture described as: Go SDK for the AEO Protocol v0.1. Parse, build, validate, and fetch AEO declaration documents. Zero non-stdlib dependencies. Strict json.DisallowUnknownFields parsing. Context-aware HTTP client.
- Focused the repo around actionability instead of passive reporting.

## [Prototype] - 2025-09-19

### Built
- Built the first runnable prototype for the repo's main workflow and decision model.
- Validated the concept against pressure points such as answer-engine discoverability gaps, thin structured data, and inconsistent entity linking.
- Used the prototype phase to test whether the project could drive action, not just present information.

## [Design Phase] - 2026-02-13

### Designed
- Defined the system around operator-first and decision-legible outputs.
- Chose interfaces and examples that made sense for growth, search, content, and analytics teams.
- Avoided reducing the project to a generic dashboard, CRUD app, or fashionable wrapper around the stack.

## [Idea Origin] - 2025-03-13

### Observed
- The original idea surfaced while looking at how teams were handling weak semantic packaging, inconsistent structured data, and poor answer-system discoverability.
- The recurring pattern was that teams had data and tools, but still lacked a usable operating layer for the hardest decisions.

## [Background Signals] - 2022-08-09

### Context
- Earlier platform, governance, and operator-tooling work made one pattern hard to ignore: the systems that create the most drag are often the ones with partial controls and weak operational coherence, not the ones with no controls at all.
- That pattern shaped the thinking behind this repo well before the public version existed.