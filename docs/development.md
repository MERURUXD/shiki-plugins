# Development and verification

Run these commands at the repository root. Quote paths that contain spaces. To use a compiled `pluginctl` from another directory, point it at the checkout with `--root`. Relative argument paths resolve from your current directory. The `verify` command can run outside a checkout.

```text
go run ./cmd/pluginctl list
go run ./cmd/pluginctl check
go run ./cmd/pluginctl check copymanga
go run ./cmd/pluginctl build --out "local modules" copymanga
go run ./cmd/pluginctl docs
go run ./cmd/pluginctl icons
```

## Validation

`check` runs native fixture tests and compiles WASI reactors. It loads the Manifest through the pinned Shiki Runtime and runs the WASM fixtures against that Runtime. Shiki's `shiki-repo` command creates a temporary Ed25519 key and signed index. The gate checks the signature, the module and icon hashes, the module sizes, and that the artifacts match the selected plugins. The full gate also checks both README tables against the built manifests and the catalog. Fixtures use fictional responses without live provider traffic.

`build` writes validated unsigned modules to `build/wasm` by default. Use a new output directory. To try a local module, a Shiki administrator can send the file to `POST /api/v1/plugins/upload` as `application/wasm`. [Shiki Go client](https://github.com/MERURUXD/shiki/blob/main/client/sources.go)

`docs` regenerates the plugin tables in both repository READMEs. Check those generated changes into the same pull request as the source or catalog change.

## Update dependencies

[go.mod](../go.mod) pins the SDK and Go version. [shiki.lock.json](../shiki.lock.json) pins the Shiki Runtime revision and module checksums. The default gate resolves both pinned modules through Go with Git credentials.

1. Choose one full Shiki commit SHA for the SDK and Runtime. Set the SDK pin with `go get github.com/MERURUXD/shiki/sdk@<commit>`.
2. Run `go mod download -json github.com/MERURUXD/shiki@<commit>`. Record the full SHA and the reported `Version`, `Sum`, and `GoModSum` in the Runtime lock file.
3. Verify the default gate from a fresh checkout with authorized credentials. Review changed artifact bytes against release history before proposing a release.

## Test a local Shiki checkout

```text
go run ./cmd/pluginctl check --shiki "/path/to/my Shiki" copymanga
```

The local override uses the SDK and Runtime from the selected checkout, including uncommitted changes. The CLI keeps the workspace temporary and leaves the committed dependency pins intact. Run the default pinned gate again before opening a pull request.

## Organize fixtures and icons

- Put fictional HTML and JSON responses next to the native tests in `plugins/<plugin-id>/testdata/`. Use provider-like route and response shapes while keeping credentials, real pages, and personal backups out of fixtures.
- Add a case to [tests/fixtures/smoke.json](../tests/fixtures/smoke.json) for each source in the Manifest. Reuse the plugin's routes and test data where practical. Assert the guest's results through the host SDK boundary.
- Use original artwork for a plugin icon. The existing embedded icons are original geometric designs. Reuse `assets/default-icon.png` when a source needs generic artwork. `go run ./cmd/pluginctl icons` checks the generated images. Use `go run ./cmd/pluginctl icons --write` to regenerate them after editing the designs. Preserve the bytes of versioned icons already distributed.

## Configure CI

Set the repository Actions secret `SHIKI_READ_TOKEN` to a read-only credential with Contents access to the private Shiki repository. The Linux, macOS, and Windows jobs use temporary signing keys. Fork pull requests require a trusted same-repository branch to complete the private dependency checks.

OpenCodeReview uses the `OCR_LLM_URL` and `OCR_LLM_AUTH_TOKEN` secrets and the `OCR_LLM_MODEL` variable. Set `OCR_LLM_USE_ANTHROPIC` or `OCR_LLM_EXTRA_BODY` when the model provider requires them. Ready pull requests from the same repository trigger automated review. Authorized collaborators can request another review with `/open-code-review`.
