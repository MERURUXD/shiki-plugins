# Prepare a signed release

Run the [release workflow](../.github/workflows/release.yml) on the default branch and select the confirmation input. An authorized release maintainer prepares a private release candidate through the `plugin-release` environment. Only plugins marked release eligible in [catalog.json](../catalog.json) enter the signed index. The workflow runs all fixtures against the pinned SDK and Runtime with a temporary key. The production signing step verifies and packages those same WASM files without running any fixture tests.

## Required release inputs

Restrict the `plugin-release` environment to the default branch. Enable required reviewers where your GitHub plan supports them for private repositories. The workflow always checks both the original dispatcher and the actor initiating a re-run against the configured allowlist. Keep signing offline if your repository cannot enforce its required approval process. [GitHub environment configuration](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)

Sign with the existing repository key so installed Shiki servers can continue to verify the repository. Add `SHIKI_READ_TOKEN` as a repository Actions secret for ordinary CI. Configure the other settings on the `plugin-release` environment.

| Setting | Purpose |
| --- | --- |
| Secret `SHIKI_READ_TOKEN` | Read access to the private Shiki repository for the SDK and Runtime. |
| Variable `SHIKI_RELEASE_AUTHORIZED_ACTORS` | Comma-separated GitHub usernames allowed to dispatch or re-run the release workflow. |
| Secret `SHIKI_RELEASE_BASELINE_TOKEN` | Read access to the private repository that stores release history. |
| Variable `SHIKI_RELEASE_BASELINE_REPOSITORY` | Repository that stores the history snapshot. Use `owner/name`. |
| Variable `SHIKI_RELEASE_BASELINE_COMMIT` | Full commit SHA of the verified history snapshot. |
| Variable `SHIKI_RELEASE_PUBLIC_KEY` | Trusted public key in `ed25519:…` format. |
| Secret `SHIKI_RELEASE_SIGNING_KEY` | Existing `shiki-repo` private key contents. |

At the snapshot root, keep all previously distributed versioned WASM and icon files, plus the latest signed `index.json` and signature. Initialize the snapshot from the actual artifact inventory before the first run. The signature authenticates the current index and its referenced files. The trusted snapshot commit authenticates the archived files absent from that index. Check the snapshot against the current published inventory before approving a release.

## Check the release candidate

```text
go run ./cmd/pluginctl package --key "/path/to/repo.key" --public-key "/path/to/repo.pub" --baseline "/path/to/release-history" --out "release candidate"
go run ./cmd/pluginctl verify --dir "release candidate" --public-key "/path/to/repo.pub"
```

Use a new path for `--out`. The packager calls Shiki's `cmd/shiki-repo` to create the signed index and versioned files. It requires a signed baseline and rejects an existing plugin version with different bytes. If code, dependencies, the toolchain, or build paths cause a conflict, open a change with a new plugin version. The candidate retains historical files from the baseline.

To keep separate validation and signing steps, run `pluginctl prepare --out DIR` from the approved source checkout, then pass `--candidate DIR --candidate-key DIR/verification.pub` to `package`. Take the verification key from the trusted preparation run.

The repository operator approves publication to the configured HTTPS location. Recheck the candidate against the current release history at publication time and retain the full candidate as the next snapshot. Update `SHIKI_RELEASE_BASELINE_COMMIT` after publication succeeds. A candidate prepared before an intervening publication needs to be rebuilt with the newer baseline. Shiki administrators use the deployed index URL and the trusted public key. [Install and update](../README.md#install-and-update)
