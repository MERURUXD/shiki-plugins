---
name: shiki-source-migration
description: Add, update, or migrate Shiki Go/WASI source plugins, including upstream provenance, stable backup identities, offline fixtures, and release eligibility.
---

# Maintain Shiki source plugins

Read the repository's [contribution guide](../../CONTRIBUTING.md) and the pinned Shiki SDK's `Source`, `SourceInfo`, and `Env` contracts. Read one plugin's native tests and its case in [tests/fixtures/smoke.json](../../tests/fixtures/smoke.json). Use `go run ./cmd/pluginctl list` to inspect the current catalog.

## Qualify an upstream source

1. Record the original repository, revision or tag, extension path, license, and required attribution. For an adapter to a documented API, record the API reference and identify any reused code. Keep media rights and service terms separate from the code license.
2. Verify normal access for the operations you plan to support. If an operation requires unavailable authorization, special client behavior, or a protected reader path, record the condition and leave the operation unsupported. Honor access restrictions and rate limits.
3. Record the original edition, language, and public URL shapes. Qualify each proposed Mihon ID using the exact upstream release metadata and representative manga and chapter URL fixtures. Leave unverified aliases unset.

## Add or update the plugin

- Add one Go `main` package at `plugins/<plugin-id>/`. Put its native fixtures in `testdata/`. Register the Manifest through the SDK and use its fields for plugin identity, version, and source capabilities.
- Add a new entry to [catalog.json](../../catalog.json) as experimental. Promotion from experimental requires explicit maintainer approval. Use paused or deprecated only when maintainers record a reason. Leave the catalog status alone during routine updates.
- Keep existing plugin IDs, source keys, Mihon IDs and import aliases, preference keys, and stored manga and chapter URLs stable. Test identities through listings, details, chapters, pages, and fictional saved records or backups. For an import-only alias, verify the import URL mapping and preserve the normal export ID.
- Route source HTTP through `sdk.Env`. Declare actual hosts and observe rate limits. Use stable manga and chapter URLs, newest-first chapters, and pages in reading order. Use `sdk.ErrUnsupported` for an unavailable Latest listing. Distinguish failed upstream responses from empty results.
- Write or update the plugin README with upstream attribution, supported operations, backup scope, and remaining limitations. Update [NOTICE](../../NOTICE) when provenance changes. Use an original icon or the repository default. Keep upstream artwork, secrets, personal backups, and actual reader pages out of fixtures.
- Change the plugin version for any change to distributed WASM or icon bytes. Runtime, SDK, compiler, and source-path changes can affect the bytes. Maintain version history and report any same-version conflict before requesting a release.

## Verify the change

1. Add native fixtures for listing, search, details, chapters, and pages. Cover the applicable edge cases, including malformed IDs, pagination, unavailable chapters, backup paths, and invalid responses. Use fictional responses and the SDK test helpers.
2. Add a WASM Runtime case for each source with expected outputs and HTTP calls. Exercise declared capabilities and backup identities. Follow the examples in [tests/fixtures/smoke.json](../../tests/fixtures/smoke.json).
3. Run the selected plugin's gate, regenerate both README tables, then run the full gate.

```text
go run ./cmd/pluginctl check <plugin-id>
go run ./cmd/pluginctl docs
go run ./cmd/pluginctl check
```

Use `--shiki "/path/to/local Shiki"` for local integration. Run the default pinned gate before handoff. The gate checks native fixtures, WASI compilation, Runtime manifests and fixture calls, and the signature and artifacts of a temporary index. Report which operations the tests exercised and which upstream behaviors still need live validation. Keep fixture results distinct from release eligibility.

In a batch migration, give each implementation owner one plugin directory and its fixtures. Have a separate reviewer check provenance, identity preservation, SDK mapping, and edge cases. Integrate shared catalog and documentation changes once, then verify all plugins together. Bring requests for release eligibility to the maintainers. [Local release guide](../../docs/development.md#package-and-distribute)
