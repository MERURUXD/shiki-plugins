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

[go.mod](../go.mod) pins the SDK and Go version. [shiki.lock.json](../shiki.lock.json) pins the Shiki Runtime revision and module checksums. The default gate resolves both pinned modules through Go from public repositories.

1. Choose one full Shiki commit SHA for the SDK and Runtime. Set the SDK pin with `go get github.com/MERURUXD/shiki/sdk@<commit>`.
2. Run `go mod download -json github.com/MERURUXD/shiki@<commit>`. Record the full SHA and the reported `Version`, `Sum`, and `GoModSum` in the Runtime lock file.
3. Verify the default gate from a fresh public checkout. Review changed artifact bytes against release history before proposing a release.

## Test a local Shiki checkout

```text
go run ./cmd/pluginctl check --shiki "/path/to/my Shiki" copymanga
```

The local override uses the SDK and Runtime from the selected checkout, including uncommitted changes. The CLI keeps the workspace temporary and leaves the committed dependency pins intact. Run the default pinned gate again before opening a pull request.

## Organize fixtures and icons

- Put fictional HTML and JSON responses next to the native tests in `plugins/<plugin-id>/testdata/`. Use provider-like route and response shapes while keeping credentials, real pages, and personal backups out of fixtures.
- Add a case to [tests/fixtures/smoke.json](../tests/fixtures/smoke.json) for each source in the Manifest. Reuse the plugin's routes and test data where practical. Assert the guest's results through the host SDK boundary.
- Use original artwork for a plugin icon. The existing embedded icons are original geometric designs. Reuse `assets/default-icon.png` when a source needs generic artwork. `go run ./cmd/pluginctl icons` checks the generated images. Use `go run ./cmd/pluginctl icons --write` to regenerate them after editing the designs. Preserve the bytes of versioned icons already distributed.

## Publish to dist

The [CI workflow](../.github/workflows/ci.yml) validates every plugin on Linux, macOS and Windows. After all three pass on the official `main` branch, it compares the complete `dist` checkout with the plugins marked `release` in [catalog.json](../catalog.json). Pull requests, forks and other refs cannot publish. A maintainer must approve any promotion.

- Push to `main` to publish changed releases automatically. An unchanged index skips the protected job.
- For a manual check, select **Actions → CI → Run workflow**, choose `main` and leave **dry_run** checked. Uncheck it to retry publication after resolving a failure.
- To reproduce preflight locally, use a fresh checkout of the distribution and a new output path.

```text
git clone --single-branch --branch dist https://github.com/MERURUXD/shiki-plugins.git build/baseline
go run ./cmd/pluginctl preflight --baseline build/baseline --public-key .github/release.pub --out build/candidate
```

Preflight verifies the baseline and checks historical file hashes for version conflicts. A change produces a candidate with current assets and a throwaway signature. Never distribute this directory. Dry runs need no release secret and never push.

To test publication locally, run `bash .github/scripts/test-publish.sh` from a committed checkout with Go, Git, jq and shasum. It uses a local bare remote and disposable keys. It checks signature rejection, a stale baseline, preservation of old files and exclusion of unrelated output.

### Verify the release key without publishing

Select **Actions → Verify release signing → Run workflow** on `main` after provisioning the environment. This uses the real signing secret. For a check without it, use the CI dry run above.

The [read-only workflow](../.github/workflows/verify-signing.yml) rebuilds the current release with `preflight --reproduce`. A different release fails before signing. A fresh protected runner verifies the candidate against the published index, runs the production signing step and checks the result against the pinned public key. Both index and signature must match `dist` byte for byte. Only the throwaway candidate travels between jobs. The workflow has no push step and never uploads the production-signed output.

### Maintainer setup

1. Protect `main` and review changes to the workflow, signing script, public key and dependency pins. Create a GitHub Actions environment named `plugin-release`. Restrict deployments to the **branch** `main`. Add required reviewers if every publication needs approval.
2. Verify the [pinned public key](../.github/release.pub) against the existing offline copy and the [published fingerprint](../README.md#install-and-update). Store the **existing** private key file contents in the environment secret `SHIKI_SIGNING_KEY`. Keep an offline backup. Never paste a key into a command, log or workflow input. If the key is unavailable, leave publication blocked. Do not generate a replacement.
3. Allow the publish job's `GITHUB_TOKEN` to push fast-forward updates to `dist`. The workflow requests `contents: write` only there. If a ruleset requires PRs or signed Git commits on `dist`, use the approved manual path below until an appropriate publishing identity is allowed.

A fresh runner checks the preflight index digest and uses the pinned Shiki tool to sign the same modules. It compares index bytes, verifies the signed files with `pluginctl verify`, preserves historical assets and checks both remote heads before committing. Publication is serialized. A rejected push leaves the remote untouched. If either branch moved or the candidate expired, start a new run on current `main`. For signature failures, verify the configured key and baseline against the trusted pin. For a same-version conflict, bump the affected version and regenerate both README tables.

## Package and distribute

Work from the approved plugin checkout. `package` checks the release-eligible plugins and uses Shiki's `shiki-repo` to sign a repository in a new directory. The default output is `dist`. For manual publication, use the existing private key from secure local storage. Save the corresponding `ed25519:` public key in a `repo.pub` file kept with the private key.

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

The packager preserves historical files and rejects different bytes for an already published version. If you encounter a conflict, bump that plugin's version, regenerate the README tables with `pluginctl docs`, and rerun the checks. Once verified, publish the output over HTTPS and retain it as the next baseline. For the official repository, check that the remote `dist` still matches your baseline. Commit the verified files on top of that branch and push without force. If it moved, package again against the new baseline. [Install and update](../README.md#install-and-update)

## Configure CI

Validation fetches the pinned Shiki modules anonymously, including for fork pull requests. Only the protected publish and signing verification jobs use the [release secret](#maintainer-setup).
