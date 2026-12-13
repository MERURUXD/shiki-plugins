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

## Package and distribute

Work from the approved plugin checkout. `package` checks the release-eligible plugins and uses Shiki's `shiki-repo` to sign a repository in a new directory. The default output is `dist`. Keep the private key on the maintainer's machine. Save the corresponding `ed25519:` public key in a `repo.pub` file kept with the private key.

The packager writes that key to `repo.pub` in the output, beside `index.json`, so that Shiki can add the repository by its URL alone; `verify` checks it. Publish it with the other files. Also give users the key or its fingerprint through another channel, so that they can check what they pinned. Changing the signing key makes every existing installation ask its administrator to accept the new one.

For a repository that has never distributed versioned plugin artifacts, use `shiki-repo keygen` from a Shiki checkout and save the printed public key. Then package the first release.

```text
go -C "/path/to/shiki" run ./cmd/shiki-repo keygen "/path/to/repo.key"
go run ./cmd/pluginctl package --key "/path/to/repo.key" --public-key "/path/to/repo.pub" --first-release
go run ./cmd/pluginctl verify --dir dist --public-key "/path/to/repo.pub"
```

For updates, reuse your existing key and pass the complete current distribution directory as the baseline. Keep its signed index, signature, and every previously distributed WASM and icon. Take any older files absent from the index from a trusted archive. Choose a fresh output directory.

```text
go run ./cmd/pluginctl package --key "/path/to/repo.key" --public-key "/path/to/repo.pub" --baseline dist --out build/release
go run ./cmd/pluginctl verify --dir build/release --public-key "/path/to/repo.pub"
```

The packager preserves historical files and rejects different bytes for an already published version. If you encounter a conflict, bump that plugin's version, regenerate the README tables with `pluginctl docs`, and rerun the checks. Once verified, publish the output over HTTPS and retain it as the next baseline. The official distribution is the `dist` branch of this repository: commit the new output on top of it, since merging into `main` publishes nothing. A new signing key also changes the fingerprint in both READMEs. Check for any intervening publication before distributing an update. [Install and update](../README.md#install-and-update)

## Configure CI

CI needs no repository secrets: it fetches the pinned Shiki modules anonymously, including for fork pull requests. Linux, macOS, and Windows jobs use temporary signing keys.
