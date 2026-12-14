# Security Policy

`aeo-sdk-go` parses, validates and fetches AEO Protocol declaration documents. It uses only the Go standard library. Parsing is strict: unknown or case-variant member names and trailing data after the JSON document are rejected. `FetchWellKnown` makes one HTTP GET to `/.well-known/aeo.json` at the origin you pass, follows at most one same-origin 301 or 302 redirect (SPEC.md 3.2), and caps the response body at 1 MiB by default (`DefaultMaxBodyBytes`, overridable through `Client.MaxBodyBytes`).

The default client retains support for HTTP and private hosts for trusted origins. For untrusted public origins use `PublicClient()`. It requires HTTPS and JSON media types, bypasses proxy settings and checks each resolved socket destination against private and special-use networks. Retain egress controls and a business-specific hostname allowlist. The SDK does not know your internal public ranges. Use a patched Go toolchain such as 1.27.5 or later for deployments.

## Supported Versions

Security fixes go into the latest tagged release. Go module versions cannot be replaced once published, so a fix ships as a new version, and an affected version may be retracted in `go.mod`.

| Version | Supported |
| --- | --- |
| latest `v0.x` tag | Yes |
| older tags | No |

## Reporting a Vulnerability

Do not open a public issue for an unpatched security problem. Use this repository's [private vulnerability reporting form](https://github.com/mizcausevic-dev/aeo-sdk-go/security/advisories/new) (Security tab, then **Report a vulnerability**) and include:

- affected version or commit
- a minimal input document, URL or code sample that reproduces the issue
- impact (for example: a document that passes `Validate` but breaks a schema rule, a redirect or size limit that can be bypassed, or a panic on input)
- suggested mitigation, if known

Reports are acknowledged as soon as practical, fixed in a new release, and disclosed after that release is available. No bug bounty is offered.

## Security Baseline

What this repository has today:

- CI (`.github/workflows/ci.yml`) runs `go vet` and `go test -race` on every push to `main` and every pull request to `main`, including the spec conformance suite
- CodeQL (`.github/workflows/codeql.yml`) analyzes the Go code
- GitHub Actions in all workflows are pinned to full commit SHAs, and checkout steps do not persist credentials
- the release workflow (`.github/workflows/release.yml`) runs in the `release` environment, which only `v*` tags may deploy to, and checks that the tag is on `main`, matches `SDKVersion` and passes `go vet` and `go test` before it creates a GitHub Release
- changes to `main` require a pull request with passing CI, and only repository admins can create `v*` tags
- Dependabot (`.github/dependabot.yml`) opens weekly update pull requests for GitHub Actions; secret scanning and push protection are enabled
- no dependencies outside the Go standard library
