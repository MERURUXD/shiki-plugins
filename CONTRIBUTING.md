# Contribute to Shiki plugins

## Set up a checkout

Use the Go version in [go.mod](go.mod). The commands are the same on Windows, macOS, and Linux. Configure Git access to the private [Shiki repository](https://github.com/MERURUXD/shiki) and set `GOPRIVATE` to include `github.com/MERURUXD/shiki`. Use your Git credential manager or SSH configuration.

```text
go mod download
go run ./cmd/pluginctl check
```

For private dependencies, shared CI needs read access to the Shiki repository as well as the plugin repository. [Development and verification](docs/development.md)

## Change a plugin

- Put a single Go `main` package in `plugins/<plugin-id>/`. Keep one repository Go module. Put native response fixtures in that plugin's `testdata/`.
- Register the plugin with the SDK. Use the Manifest for display names, versions, languages, source keys, and capabilities. Add only the lifecycle entry in [catalog.json](catalog.json).
- Set a new plugin to experimental. Document its upstream revision and license, available operations, backup compatibility, and limits in `plugins/<plugin-id>/README.md`. Add applicable attribution to [NOTICE](NOTICE).
- Keep plugin IDs, source keys, Mihon IDs and import aliases, manga and chapter URL forms, and preference keys stable. Include fictional backup-shaped fixtures for any claimed identity or intentional compatibility migration.
- Exercise listing, search, details, chapters, and pages in native tests. Add a Runtime smoke case with fictional responses. Cover relevant pagination, unsupported capabilities, and errors.
- Generate the catalog tables and run the full gate before opening your pull request.

```text
go run ./cmd/pluginctl docs
go run ./cmd/pluginctl check
```

Describe the affected plugin IDs, scope, compatibility implications, and verification in the pull request. Use a title of the form `type(scope): subject`. Keep tokens, upstream credentials, and personal backups out of the change.

## Version and release

Change a previously distributed plugin's version whenever its WASM or icon bytes would change. This includes dependency, toolchain, and path changes. Preserve the artifacts of every distributed version. Promotion to release eligible requires explicit maintainer approval and recorded provenance, compatibility, and fixture evidence. [Release preparation](docs/releasing.md)

For upstream ports and backup compatibility changes, follow the [source migration skill](skills/shiki-source-migration/SKILL.md).
