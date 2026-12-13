# Shiki plugins

[简体中文](README.zh-CN.md)

Source plugins for [Shiki](https://github.com/MERURUXD/shiki), a manga library server. Each plugin adapts an upstream catalog and reader using the Shiki Go SDK. Shiki runs the plugins as WASI modules.

## Install and update

1. As a Shiki administrator, add the repository by the URL below, or by the HTTPS URL of a signed `index.json` from another operator.
2. Select a plugin from the index and install it.
3. To update, refresh the same repository and apply the available update to the installed plugin.

```text
https://raw.githubusercontent.com/MERURUXD/shiki-plugins/dist/index.json
```

The Shiki server must be able to reach `raw.githubusercontent.com`, directly or through its proxy setting. This repository signs with the key of fingerprint `SHA256:ZuysRFbeXZfiadi3PgersEFFfvtB8fMEq44GS21t648`.

### Public keys

With only the URL, Shiki takes the Ed25519 public key from `repo.pub` beside the index over HTTPS and pins it. This needs a Shiki server at API level 10 or later, and it trusts whoever serves the files when you add the repository.

To verify instead, obtain the public key or its `SHA256:` fingerprint from the operator through another channel. Enter the key when you add the repository, or compare the fingerprint Shiki shows afterwards. Older servers require the key.

If a repository starts signing with another key, Shiki keeps the pinned one and refuses refreshes, installs and updates. Confirm the change with the operator before accepting the new fingerprint.

The `main` branch holds the plugin source code; the signed release is served from the `dist` branch. Administrators using the API can use `POST /api/v1/repos`, `POST /api/v1/plugins`, `POST /api/v1/repos/{id}/refresh`, and `POST /api/v1/plugins/{id}/update`. [Shiki API types](https://github.com/MERURUXD/shiki/blob/main/api/api.go)

## Plugins

Versions and languages come from the manifests in this checkout. **Release eligible** means the plugin is included in the signed release build. **Experimental** means the plugin is available for development and fixture testing. **Paused** and **deprecated** entries remain in the catalog for reference. Check the operator's signed index for the versions you can actually install.

<!-- pluginctl:catalog:start -->

| Source | Source key | Version | Language | Status |
| --- | --- | --- | --- | --- |
| [《崩坏3》IP站](plugins/bh3/) | `bh3` | 1.0.1 | `zh` | Experimental |
| [拷贝漫画](plugins/copymanga/) | `copymanga` | 1.3.1 | `zh` | Release eligible |
| [Digimon Web](plugins/digimonweb/) | `digimonweb-zh` | 1.0.1 | `zh` | Experimental |
| [咚漫](plugins/dongmanmanhua/) | `dongmanmanhua` | 1.0.1 | `zh` | Experimental |
| [漫画社](plugins/manhuashe/) | `manhuashe` | 1.0.1 | `zh` | Experimental |
| [泰拉记事社](plugins/terrahistoricus/) | `terrahistoricus` | 1.0.1 | `zh` | Experimental |
| [我爱漫画](plugins/woaimanhua/) | `woaimanhua` | 1.0.1 | `zh` | Experimental |
| [xkcd 中文翻譯](plugins/xkcdtw/) | `xkcdtw` | 1.0.1 | `zh-Hant` | Experimental |
| [再漫画](plugins/zaimanhua/) | `zaimanhua` | 1.3.1 | `zh` | Release eligible |
| [杂志迷](plugins/zazhimi/) | `zazhimi` | 1.0.1 | `zh` | Experimental |

<!-- pluginctl:catalog:end -->

## Compatibility

Use a Shiki server with the ABI and manifest features required by the plugin. The build checks this checkout against a pinned Shiki runtime. Each plugin's README describes its supported backup identities, settings, and upstream access limits. Actual browsing and reading depend on the upstream service.

## Develop and contribute

Run `go run ./cmd/pluginctl check` to verify the checkout. Read the [contribution guide](CONTRIBUTING.md) for private dependency access, local Shiki development, fixtures, and the release process. Report bugs through [GitHub Issues](https://github.com/MERURUXD/shiki-plugins/issues) if you have repository access. Include the plugin ID, version, and a reproduction with credentials removed.

## License

Plugin code is licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) and each plugin's README for upstream attributions and separate terms covering source media.
