# Contribute to Shiki plugins

## Set up a checkout

Use the Go version in [go.mod](go.mod). The commands are the same on Windows, macOS, and Linux. The build downloads the pinned [Shiki](https://github.com/MERURUXD/shiki) SDK and Runtime as public Go modules.

```text
go mod download
```

## Port or update a source

Start with the [source migration skill](skills/shiki-source-migration/SKILL.md). It covers source qualification, implementation, offline tests and PR evidence. Any coding agent can read the file directly from this checkout. For example, replace the placeholders and paste this request into a fresh session at the repository root.

```text
Port <source and language> from <upstream extension URL at a specific revision>
using skills/shiki-source-migration/SKILL.md. Leave an experimental change for
review, or explain the blocker with evidence. Use fictional fixtures. Do not publish.
```

For local installation and the CI checks, see [Development and verification](docs/development.md). Use a PR title of the form `type(scope): subject`.

## Version and release

Change a previously distributed plugin's version whenever its WASM or icon bytes would change. This includes dependency, toolchain, and path changes. Preserve the artifacts of every distributed version. Promotion to release eligible requires explicit maintainer approval and recorded provenance, compatibility, and fixture evidence. [Local release guide](docs/development.md#package-and-distribute)
