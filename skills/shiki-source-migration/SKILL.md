---
name: shiki-source-migration
description: Port or update a Shiki Go/WASI source plugin from an upstream extension or documented API. Use for source qualification, Mihon backup compatibility, fictional fixtures and PR handoff.
---

# Port a Shiki source

Work in a public [shiki-plugins](https://github.com/MERURUXD/shiki-plugins) checkout. Start with the upstream URL, revision, extension path and target language or edition. Resolve missing details from public evidence. Ask if the intended edition is ambiguous. Deliver a reviewable change or a specific, evidenced reason to stop.

## Qualify before coding

- Pin the upstream commit, code license and attribution. For an API adapter, cite the API reference and identify any reused code. Check service terms and media rights separately. Never import upstream art or reader pages into fixtures.
- Map Popular, Latest, search, details, chapters, pages and any settings or login to their normal access paths. Record supported, changed and unsupported behavior in the plugin README. Separate evidence from source code, fictional tests and authorized live checks. Mark missing live evidence explicitly.
- Respect permission, authentication and rate limits. Leave restricted operations unsupported. If the core reader requires unavailable authorization, a protected path or client behavior the SDK cannot provide, stop and cite that limitation. Never bypass restrictions or simulate a successful port.
- Record exact stored manga and chapter URLs, including slashes and grouping modes. Follow the [identity and fixture notes](references/compatibility.md) before claiming backup compatibility. Keep unverified IDs unset.

## Inspect the public contracts

Run these commands at the checkout root with the Go version in [go.mod](../../go.mod). No maintainer key or token is needed.

```sh
go mod download
go run ./cmd/pluginctl list
go list -m -f '{{.Dir}}' github.com/MERURUXD/shiki/sdk
go doc github.com/MERURUXD/shiki/sdk.Source
go doc github.com/MERURUXD/shiki/sdk.SourceInfo
go doc github.com/MERURUXD/shiki/sdk.Env
```

Read `sdk.go`, `env.go` and `sdktest/` in that module. For host behavior, substitute the exact `version` from [shiki.lock.json](../../shiki.lock.json) in `go mod download -json github.com/MERURUXD/shiki@<version>`. Inspect `internal/plugin/` under the returned `Dir`. If setup fails, check Go version, workspace overrides, writable caches and module access. Report the failing command and pin mismatch. Keep both pins, checksums and shared tooling intact.

## Implement one plugin

1. Choose an example for the behavior you need. [bh3](../../plugins/bh3) parses HTML, [digimonweb](../../plugins/digimonweb) handles one series, and [copymanga](../../plugins/copymanga) uses JSON, preferences and backup aliases. Reuse patterns only where the upstream contract matches.
2. Create `plugins/<id>/main.go` in the existing Go module. Use `package main`, an empty `main()` and `sdk.Register(sdk.Plugin{...})` in `init()`. Match the directory and plugin ID. Declare a numeric `MAJOR.MINOR.PATCH` version and one `sdk.Source` per language or edition.
3. Set stable keys, language, content rating, hosts (including image hosts), rate limit and supported capabilities in `Info()`. Keep `NSFW` true for mixed and adult catalogs. Route all HTTP through `sdk.Env`. Return `sdk.ErrUnsupported` for Latest with `HasLatest: false`. Distinguish errors from empty results. Return chapters newest first and pages in reading order.
4. Add `main_test.go`, fictional `testdata/`, a plugin README and a [Runtime case per source](references/compatibility.md#exercise-the-host). Update [NOTICE](../../NOTICE) and attribution in ported files. Icons are optional. If embedding one, use an original PNG or copy [the default](../../assets/default-icon.png) to the plugin directory as `icon.png`. Embed those exact bytes.
5. Add only `"<id>": "experimental"` to [catalog.json](../../catalog.json). Preserve existing lifecycle states, IDs, aliases, stored URLs and preference keys on updates. Bump a distributed version for any WASM or icon byte change, including changes from dependencies, compiler or paths. Never overwrite a published version.

## Verify and hand off

Replace `<id>` below. Run from the root. The selected check runs native tests, builds WASI and exercises the real Runtime offline. Fix incorrect requests, fixture routes or output mappings at their source. Never relax assertions or change shared checks to pass.

```sh
go test -count=1 ./plugins/<id>
go run ./cmd/pluginctl check <id>
go run ./cmd/pluginctl docs
go run ./cmd/pluginctl check
git diff --check
```

Review both generated README tables and include them with the plugin. For a local trial, use `go run ./cmd/pluginctl build --out build/try-<id> <id>` with a fresh directory. An administrator can [upload the WASM to an isolated Shiki instance](../../docs/development.md#validation). A local `--shiki` override cannot replace the pinned gate. CI also checks tooling and icons across Linux, macOS and Windows.

Use this checklist in the [PR](../../CONTRIBUTING.md). Report failures and checks you could not run. Only maintainers can approve promotion. Do not sign or publish a distribution.

- [ ] Source, edition, plugin ID, upstream commit/path, license and attribution
- [ ] Capability differences, hosts, access limits and unverified live behavior
- [ ] Stable URLs, backup evidence or exclusions, fictional cases and failure coverage
- [ ] Experimental catalog entry or preserved status, NOTICE and both README tables
- [ ] Commands and results for selected check, docs, full check and any local trial
