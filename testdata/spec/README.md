# Vendored AEO Protocol examples

These files are unmodified copies of the canonical example documents from the
AEO Protocol specification repository. The conformance suite
(`conformance_test.go`) parses and validates every `*.json` file in this
folder and requires each one to pass.

| Field | Value |
|---|---|
| Source repository | https://github.com/mizcausevic-dev/aeo-protocol-spec |
| Source path | `examples/` |
| Commit | `008bffe0a1797faad86c8f0d36ffa0c0939e8c74` (main, 2026-06-11) |
| Spec version | 0.1.0 (`SPEC.md` "Version:" header), `aeo_version` "0.1" |
| License | MIT, per the `LICENSE` file at that commit. Copyright (c) 2026 Miz Causevic / Kinetic Gain LLC. |

Note: at this commit the `SPEC.md` front matter still says AGPL-3.0, while
`LICENSE` and the spec `README.md` say MIT (relicensed in spec commit
`4c3c3a1`, 2026-05-13). The `LICENSE` file is taken as authoritative here.

Files:

- `aeo-person.json`
- `aeo-organization.json`
- `aeo-product.json`

The spec repository ships no intentionally invalid examples at this commit.
The negative cases in `validate_test.go` are written in this SDK, as
mutations of these documents.

## Refreshing

Copy `examples/*.json` from a newer spec commit, update the commit above and
the `SpecVersion` doc comment in `document.go`, then run:

```bash
AEO_SPEC_DIR=/path/to/aeo-protocol-spec go test -run TestSpecExamplesMatchUpstream -v ./...
go test ./...
```

`TestSpecExamplesMatchUpstream` compares these copies byte for byte (line
endings normalized) with the spec checkout named by `AEO_SPEC_DIR`. It is
skipped when the variable is unset.
